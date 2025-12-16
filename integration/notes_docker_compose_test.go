package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/ybotet/pz16-integration/internal/db"
	"github.com/ybotet/pz16-integration/internal/httpapi"
	"github.com/ybotet/pz16-integration/internal/repo"
	"github.com/ybotet/pz16-integration/internal/service"
)

// getTestDSN obtiene el DSN de conexión para pruebas
func getTestDSN(t *testing.T) string {
	t.Helper()

	// Intentar obtener de variable de entorno
	dsn := os.Getenv("DB_DSN")
	if dsn != "" {
		return dsn
	}

	// Valor por defecto para Docker Compose
	defaultDSN := "postgres://test:test@localhost:54321/notes_test?sslmode=disable"

	// Verificar si podemos conectar
	if canConnect(defaultDSN) {
		return defaultDSN
	}

	t.Skip("DB_DSN no configurado y no se puede conectar a la BD. Ejecuta 'make up' primero.")
	return ""
}

// canConnect verifica si podemos conectar a la base de datos
func canConnect(dsn string) bool {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return false
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return false
	}

	return true
}

// setupTestDatabase configura la base de datos para pruebas
func setupTestDatabase(t *testing.T) *sql.DB {
	t.Helper()

	dsn := getTestDSN(t)

	// Conectar a la base de datos
	dbConn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("No se pudo conectar a la base de datos: %v", err)
	}

	// Verificar conexión
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := dbConn.PingContext(ctx); err != nil {
		dbConn.Close()
		t.Fatalf("No se pudo hacer ping a la base de datos: %v", err)
	}

	// Aplicar migraciones
	db.MustApplyMigrations(dbConn)

	// Limpiar datos existentes antes de cada prueba
	cleanDatabase(t, dbConn)

	t.Cleanup(func() {
		// Limpiar datos después de cada prueba
		cleanDatabase(t, dbConn)
		dbConn.Close()
	})

	return dbConn
}

// cleanDatabase limpia todas las tablas de prueba
func cleanDatabase(t *testing.T, db *sql.DB) {
	t.Helper()

	// Deshabilitar triggers temporalmente para TRUNCATE
	_, err := db.Exec("ALTER TABLE notes DISABLE TRIGGER ALL")
	if err != nil {
		t.Logf("No se pudieron deshabilitar triggers: %v", err)
	}

	// Truncar tabla (más rápido que DELETE)
	_, err = db.Exec("TRUNCATE TABLE notes RESTART IDENTITY CASCADE")
	if err != nil {
		t.Logf("No se pudo truncar tabla: %v", err)
		// Fallback a DELETE si TRUNCATE falla
		_, err = db.Exec("DELETE FROM notes")
		if err != nil {
			t.Logf("No se pudo limpiar tabla: %v", err)
		}
	}

	// Rehabilitar triggers
	_, err = db.Exec("ALTER TABLE notes ENABLE TRIGGER ALL")
	if err != nil {
		t.Logf("No se pudieron habilitar triggers: %v", err)
	}
}

// createTestServer crea un servidor HTTP de prueba
func createTestServer(t *testing.T, db *sql.DB) *httptest.Server {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.Default()

	// Configurar repositorio y servicio
	noteRepo := &repo.NoteRepo{DB: db}
	svc := &service.Service{Notes: *noteRepo}

	// Configurar rutas
	apiRouter := &httpapi.Router{Svc: svc}
	apiRouter.Register(router)

	return httptest.NewServer(router)
}

// TestCreateNote_DockerCompose prueba creación de nota con Docker Compose
func TestCreateNote_DockerCompose(t *testing.T) {
	// Configurar base de datos
	db := setupTestDatabase(t)
	defer db.Close()

	// Crear servidor de prueba
	server := createTestServer(t, db)
	defer server.Close()

	// Datos de prueba
	noteData := map[string]string{
		"title":   "Mi primera nota",
		"content": "Contenido de prueba",
	}

	jsonData, _ := json.Marshal(noteData)

	// Realizar petición POST
	resp, err := http.Post(server.URL+"/notes", "application/json",
		strings.NewReader(string(jsonData)))
	if err != nil {
		t.Fatalf("Error en petición POST: %v", err)
	}
	defer resp.Body.Close()

	// Verificar código de estado
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Errorf("Expected status 201, got %d. Response: %s", resp.StatusCode, string(body))
	}

	// Verificar respuesta JSON
	var response map[string]interface{}
	body, _ := io.ReadAll(resp.Body)

	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("Error parseando JSON: %v", err)
	}

	// Verificar campos
	if id, ok := response["id"]; !ok {
		t.Error("La respuesta no contiene campo 'id'")
	} else {
		t.Logf("Nota creada con ID: %v", id)
	}

	if title, ok := response["title"]; !ok || title != noteData["title"] {
		t.Errorf("Título incorrecto. Esperado: %s, Obtenido: %v", noteData["title"], title)
	}
}

// TestGetNote_DockerCompose prueba obtención de nota
func TestGetNote_DockerCompose(t *testing.T) {
	db := setupTestDatabase(t)
	defer db.Close()

	server := createTestServer(t, db)
	defer server.Close()

	// 1. Crear una nota primero
	noteData := map[string]string{
		"title":   "Nota para obtener",
		"content": "Contenido de la nota",
	}

	jsonData, _ := json.Marshal(noteData)

	createResp, err := http.Post(server.URL+"/notes", "application/json",
		strings.NewReader(string(jsonData)))
	if err != nil {
		t.Fatal(err)
	}
	defer createResp.Body.Close()

	var createdNote map[string]interface{}
	createBody, _ := io.ReadAll(createResp.Body)
	json.Unmarshal(createBody, &createdNote)

	noteID := int64(createdNote["id"].(float64))

	// 2. Obtener la nota
	getResp, err := http.Get(fmt.Sprintf("%s/notes/%d", server.URL, noteID))
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()

	// Verificar código de estado
	if getResp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", getResp.StatusCode)
	}

	// Verificar contenido
	var retrievedNote map[string]interface{}
	getBody, _ := io.ReadAll(getResp.Body)
	json.Unmarshal(getBody, &retrievedNote)

	if retrievedNote["title"] != noteData["title"] {
		t.Errorf("Título incorrecto. Esperado: %s, Obtenido: %v",
			noteData["title"], retrievedNote["title"])
	}

	if retrievedNote["content"] != noteData["content"] {
		t.Errorf("Contenido incorrecto. Esperado: %s, Obtenido: %v",
			noteData["content"], retrievedNote["content"])
	}
}

// TestGetNonExistentNote_DockerCompose prueba obtención de nota inexistente
func TestGetNonExistentNote_DockerCompose(t *testing.T) {
	db := setupTestDatabase(t)
	defer db.Close()

	server := createTestServer(t, db)
	defer server.Close()

	// Intentar obtener nota que no existe
	resp, err := http.Get(fmt.Sprintf("%s/notes/%d", server.URL, 99999))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	// Debería devolver 404
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("Expected status 404 for non-existent note, got %d", resp.StatusCode)
	}
}

// TestUpdateNote_DockerCompose prueba actualización de nota
func TestUpdateNote_DockerCompose(t *testing.T) {
	db := setupTestDatabase(t)
	defer db.Close()

	server := createTestServer(t, db)
	defer server.Close()

	// 1. Crear nota
	createData := map[string]string{
		"title":   "Nota original",
		"content": "Contenido original",
	}

	jsonData, _ := json.Marshal(createData)

	createResp, err := http.Post(server.URL+"/notes", "application/json",
		strings.NewReader(string(jsonData)))
	if err != nil {
		t.Fatal(err)
	}
	defer createResp.Body.Close()

	var createdNote map[string]interface{}
	createBody, _ := io.ReadAll(createResp.Body)
	json.Unmarshal(createBody, &createdNote)

	noteID := int64(createdNote["id"].(float64))

	// 2. Actualizar nota
	updateData := map[string]string{
		"title":   "Nota actualizada",
		"content": "Contenido actualizado",
	}

	updateJSON, _ := json.Marshal(updateData)

	req, err := http.NewRequest("PUT",
		fmt.Sprintf("%s/notes/%d", server.URL, noteID),
		strings.NewReader(string(updateJSON)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	updateResp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer updateResp.Body.Close()

	// Verificar actualización
	if updateResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(updateResp.Body)
		t.Errorf("Expected status 200, got %d. Response: %s", updateResp.StatusCode, string(body))
	}
}

// TestDeleteNote_DockerCompose prueba eliminación de nota
func TestDeleteNote_DockerCompose(t *testing.T) {
	db := setupTestDatabase(t)
	defer db.Close()

	server := createTestServer(t, db)
	defer server.Close()

	// 1. Crear nota
	noteData := map[string]string{
		"title":   "Nota a eliminar",
		"content": "Esta nota será eliminada",
	}

	jsonData, _ := json.Marshal(noteData)

	createResp, err := http.Post(server.URL+"/notes", "application/json",
		strings.NewReader(string(jsonData)))
	if err != nil {
		t.Fatal(err)
	}
	defer createResp.Body.Close()

	var createdNote map[string]interface{}
	createBody, _ := io.ReadAll(createResp.Body)
	json.Unmarshal(createBody, &createdNote)

	noteID := int64(createdNote["id"].(float64))

	// 2. Eliminar nota
	req, err := http.NewRequest("DELETE",
		fmt.Sprintf("%s/notes/%d", server.URL, noteID), nil)
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{}
	deleteResp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteResp.Body.Close()

	// Verificar eliminación (204 No Content)
	if deleteResp.StatusCode != http.StatusNoContent {
		t.Errorf("Expected status 204, got %d", deleteResp.StatusCode)
	}

	// 3. Verificar que la nota ya no existe
	getResp, err := http.Get(fmt.Sprintf("%s/notes/%d", server.URL, noteID))
	if err != nil {
		t.Fatal(err)
	}
	defer getResp.Body.Close()

	if getResp.StatusCode != http.StatusNotFound {
		t.Errorf("Expected status 404 after deletion, got %d", getResp.StatusCode)
	}
}

// TestCreateNoteValidation_DockerCompose prueba validaciones
func TestCreateNoteValidation_DockerCompose(t *testing.T) {
	db := setupTestDatabase(t)
	defer db.Close()

	server := createTestServer(t, db)
	defer server.Close()

	testCases := []struct {
		name        string
		requestBody string
		expected    int
		description string
	}{
		{
			name:        "Título vacío",
			requestBody: `{"title": "", "content": "Contenido válido"}`,
			expected:    http.StatusBadRequest,
			description: "El título no puede estar vacío",
		},
		{
			name:        "Contenido vacío",
			requestBody: `{"title": "Título válido", "content": ""}`,
			expected:    http.StatusBadRequest,
			description: "El contenido no puede estar vacío",
		},
		{
			name:        "JSON inválido",
			requestBody: `{not valid json}`,
			expected:    http.StatusBadRequest,
			description: "JSON mal formado",
		},
		{
			name:        "Campos faltantes",
			requestBody: `{"title": "Solo título"}`,
			expected:    http.StatusBadRequest,
			description: "Falta campo content",
		},
		{
			name:        "JSON vacío",
			requestBody: `{}`,
			expected:    http.StatusBadRequest,
			description: "JSON vacío",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(server.URL+"/notes", "application/json",
				strings.NewReader(tc.requestBody))
			if err != nil {
				t.Fatalf("%s: Error en petición: %v", tc.name, err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tc.expected {
				body, _ := io.ReadAll(resp.Body)
				t.Errorf("%s: Esperado status %d, obtenido %d. Response: %s",
					tc.name, tc.expected, resp.StatusCode, string(body))
			}
		})
	}
}

// TestConcurrentRequests_DockerCompose prueba requests concurrentes
func TestConcurrentRequests_DockerCompose(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping concurrent test in short mode")
	}

	db := setupTestDatabase(t)
	defer db.Close()

	server := createTestServer(t, db)
	defer server.Close()

	// Número de requests concurrentes
	concurrentCount := 5

	// Canal para resultados
	results := make(chan error, concurrentCount)

	// Función para crear notas concurrentemente
	createNoteWorker := func(workerID int) {
		noteData := map[string]string{
			"title":   fmt.Sprintf("Nota worker %d", workerID),
			"content": fmt.Sprintf("Contenido del worker %d", workerID),
		}

		jsonData, _ := json.Marshal(noteData)

		resp, err := http.Post(server.URL+"/notes", "application/json",
			strings.NewReader(string(jsonData)))
		if err != nil {
			results <- fmt.Errorf("worker %d: %v", workerID, err)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			body, _ := io.ReadAll(resp.Body)
			results <- fmt.Errorf("worker %d: status %d, body: %s",
				workerID, resp.StatusCode, string(body))
			return
		}

		results <- nil
	}

	// Lanzar workers
	for i := 0; i < concurrentCount; i++ {
		go createNoteWorker(i)
	}

	// Recolectar resultados
	var errors []string
	for i := 0; i < concurrentCount; i++ {
		if err := <-results; err != nil {
			errors = append(errors, err.Error())
		}
	}

	// Verificar que no hubo errores
	if len(errors) > 0 {
		t.Errorf("Errores en requests concurrentes:\n%s", strings.Join(errors, "\n"))
	}
}
