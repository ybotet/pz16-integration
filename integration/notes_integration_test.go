// integration/notes_integration_test.go
package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/ybotet/pz16-integration/internal/db" // Importar el paquete db
	"github.com/ybotet/pz16-integration/internal/httpapi"
	"github.com/ybotet/pz16-integration/internal/repo"
	"github.com/ybotet/pz16-integration/internal/service"
)

// withPostgres crea un contenedor PostgreSQL y devuelve el DSN
func withPostgres(t *testing.T) (dsn string, cleanup func()) {
	t.Helper()

	ctx := context.Background()

	// Configurar el contenedor PostgreSQL
	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("notes_test"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}

	// Obtener host y puerto
	host, err := pgContainer.Host(ctx)
	if err != nil {
		t.Fatalf("failed to get host: %v", err)
	}

	port, err := pgContainer.MappedPort(ctx, "5432")
	if err != nil {
		t.Fatalf("failed to get port: %v", err)
	}

	// Construir DSN
	dsn = fmt.Sprintf("postgres://test:test@%s:%s/notes_test?sslmode=disable",
		host, port.Port())

	// Función de limpieza
	cleanup = func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("failed to terminate container: %v", err)
		}
	}

	// Esperar a que la BD esté lista
	if err := waitForDB(dsn, 10*time.Second); err != nil {
		cleanup()
		t.Fatalf("database not ready: %v", err)
	}

	return dsn, cleanup
}

// waitForDB espera hasta que la BD esté lista para conexiones
func waitForDB(dsn string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for database")
		default:
			db, err := sql.Open("postgres", dsn)
			if err != nil {
				time.Sleep(100 * time.Millisecond)
				continue
			}

			if err := db.Ping(); err == nil {
				db.Close()
				return nil
			}

			db.Close()
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// newTestServer crea un servidor HTTP de prueba
func newTestServer(t *testing.T, dbConn *sql.DB) *httptest.Server {
	t.Helper()

	// Aplicar migraciones - FORMA CORRECTA
	db.MustApplyMigrations(dbConn) // db es el paquete, dbConn es la conexión

	// Configurar Gin en modo test
	gin.SetMode(gin.TestMode)
	r := gin.Default()

	// Crear servicio y router
	noteRepo := &repo.NoteRepo{DB: dbConn}
	svc := &service.Service{Notes: *noteRepo}
	router := &httpapi.Router{Svc: svc}

	// Registrar rutas
	router.Register(r)

	return httptest.NewServer(r)
}

// TestCreateAndGetNote prueba la creación y obtención de una nota
func TestCreateAndGetNote(t *testing.T) {
	// 1. Levantar PostgreSQL
	dsn, cleanup := withPostgres(t)
	defer cleanup()

	// 2. Conectar a la BD
	dbConn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("failed to connect to database: %v", err)
	}
	defer dbConn.Close()

	// 3. Crear servidor de prueba
	srv := newTestServer(t, dbConn)
	defer srv.Close()

	// 4. Crear una nota
	t.Run("Create note", func(t *testing.T) {
		reqBody := `{"title": "Test Note", "content": "This is a test note"}`

		resp, err := http.Post(srv.URL+"/notes", "application/json",
			strings.NewReader(reqBody))
		if err != nil {
			t.Fatalf("failed to make request: %v", err)
		}
		defer resp.Body.Close()

		// Verificar código de estado
		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			t.Errorf("expected status 201, got %d. Body: %s",
				resp.StatusCode, string(body))
		}

		// Verificar respuesta JSON
		var response map[string]interface{}
		body, _ := io.ReadAll(resp.Body)

		if err := json.Unmarshal(body, &response); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}

		// Verificar campos
		if _, ok := response["id"]; !ok {
			t.Error("response missing 'id' field")
		}
		if response["title"] != "Test Note" {
			t.Errorf("expected title 'Test Note', got %v", response["title"])
		}
	})

	// 5. Obtener nota existente
	t.Run("Get existing note", func(t *testing.T) {
		// Primero crear una nota
		reqBody := `{"title": "Get Test", "content": "Content for get test"}`

		resp, err := http.Post(srv.URL+"/notes", "application/json",
			strings.NewReader(reqBody))
		if err != nil {
			t.Fatalf("failed to create note: %v", err)
		}
		defer resp.Body.Close()

		var created map[string]interface{}
		body, _ := io.ReadAll(resp.Body)
		json.Unmarshal(body, &created)

		noteID := int64(created["id"].(float64))

		// Ahora obtenerla
		resp2, err := http.Get(fmt.Sprintf("%s/notes/%d", srv.URL, noteID))
		if err != nil {
			t.Fatalf("failed to get note: %v", err)
		}
		defer resp2.Body.Close()

		if resp2.StatusCode != http.StatusOK {
			t.Errorf("expected status 200, got %d", resp2.StatusCode)
		}

		var note map[string]interface{}
		body2, _ := io.ReadAll(resp2.Body)
		json.Unmarshal(body2, &note)

		if note["id"].(float64) != float64(noteID) {
			t.Errorf("expected id %d, got %v", noteID, note["id"])
		}
	})

	// 6. Obtener nota inexistente
	t.Run("Get non-existent note", func(t *testing.T) {
		resp, err := http.Get(fmt.Sprintf("%s/notes/99999", srv.URL))
		if err != nil {
			t.Fatalf("failed to make request: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("expected status 404, got %d", resp.StatusCode)
		}
	})
}

// TestUpdateNote prueba la actualización de una nota
func TestUpdateNote(t *testing.T) {
	dsn, cleanup := withPostgres(t)
	defer cleanup()

	dbConn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer dbConn.Close()

	srv := newTestServer(t, dbConn)
	defer srv.Close()

	// Crear nota primero
	createReq := `{"title": "Original", "content": "Original content"}`
	resp, err := http.Post(srv.URL+"/notes", "application/json",
		strings.NewReader(createReq))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var created map[string]interface{}
	body, _ := io.ReadAll(resp.Body)
	json.Unmarshal(body, &created)
	noteID := int64(created["id"].(float64))

	// Actualizar nota
	updateReq := `{"title": "Updated", "content": "Updated content"}`
	req, err := http.NewRequest("PUT",
		fmt.Sprintf("%s/notes/%d", srv.URL, noteID),
		strings.NewReader(updateReq))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp2, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp2.StatusCode)
	}

	// Verificar que se actualizó
	var updated map[string]interface{}
	body2, _ := io.ReadAll(resp2.Body)
	json.Unmarshal(body2, &updated)

	if updated["title"] != "Updated" {
		t.Errorf("expected title 'Updated', got %v", updated["title"])
	}
}

// TestDeleteNote prueba la eliminación de una nota
func TestDeleteNote(t *testing.T) {
	dsn, cleanup := withPostgres(t)
	defer cleanup()

	dbConn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer dbConn.Close()

	srv := newTestServer(t, dbConn)
	defer srv.Close()

	// Crear nota
	createReq := `{"title": "To Delete", "content": "Will be deleted"}`
	resp, err := http.Post(srv.URL+"/notes", "application/json",
		strings.NewReader(createReq))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var created map[string]interface{}
	body, _ := io.ReadAll(resp.Body)
	json.Unmarshal(body, &created)
	noteID := int64(created["id"].(float64))

	// Eliminar nota
	req, err := http.NewRequest("DELETE",
		fmt.Sprintf("%s/notes/%d", srv.URL, noteID), nil)
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{}
	resp2, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusNoContent {
		t.Errorf("expected status 204, got %d", resp2.StatusCode)
	}

	// Verificar que no existe
	resp3, err := http.Get(fmt.Sprintf("%s/notes/%d", srv.URL, noteID))
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()

	if resp3.StatusCode != http.StatusNotFound {
		t.Errorf("expected status 404 after deletion, got %d", resp3.StatusCode)
	}
}

// TestCreateNoteValidation prueba la validación de entrada
func TestCreateNoteValidation(t *testing.T) {
	dsn, cleanup := withPostgres(t)
	defer cleanup()

	dbConn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer dbConn.Close()

	srv := newTestServer(t, dbConn)
	defer srv.Close()

	testCases := []struct {
		name     string
		body     string
		expected int
	}{
		{"Empty title", `{"title": "", "content": "Valid"}`, 400},
		{"Missing title", `{"content": "Valid"}`, 400},
		{"Missing content", `{"title": "Valid"}`, 400},
		{"Empty json", `{}`, 400},
		{"Invalid json", `{not json}`, 400},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(srv.URL+"/notes", "application/json",
				strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.expected {
				t.Errorf("expected status %d, got %d", tc.expected, resp.StatusCode)
			}
		})
	}
}
