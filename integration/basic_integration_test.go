package integration

import (
	"database/sql"

	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/ybotet/pz16-integration/internal/db"
)

func TestDatabaseConnection(t *testing.T) {
	// Obtener DSN de variable de entorno o usar valor por defecto
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "postgres://test:test@localhost:54321/notes_test?sslmode=disable"
		t.Log("Usando DSN por defecto:", dsn)
	}

	// Conectar a la base de datos
	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("No se pudo conectar a la BD. Ejecuta 'make up' primero. Error: %v", err)
	}
	defer conn.Close()

	// Verificar conexión
	if err := conn.Ping(); err != nil {
		t.Skipf("No se pudo hacer ping a la BD. Ejecuta 'make up' primero. Error: %v", err)
	}

	t.Log("✅ Conexión a la base de datos exitosa")

	// Aplicar migraciones
	db.MustApplyMigrations(conn)
	t.Log("✅ Migraciones aplicadas correctamente")

	// Verificar que la tabla existe
	var tableExists bool
	err = conn.QueryRow(`
		SELECT EXISTS (
			SELECT FROM information_schema.tables 
			WHERE table_schema = 'public' 
			AND table_name = 'notes'
		)
	`).Scan(&tableExists)

	if err != nil {
		t.Fatalf("Error verificando tabla: %v", err)
	}

	if !tableExists {
		t.Error("❌ La tabla 'notes' no existe después de aplicar migraciones")
	} else {
		t.Log("✅ Tabla 'notes' verificada correctamente")
	}
}

func TestDatabaseCleanup(t *testing.T) {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = "postgres://test:test@localhost:54321/notes_test?sslmode=disable"
	}

	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skip("Base de datos no disponible")
	}
	defer conn.Close()

	// Aplicar migraciones
	db.MustApplyMigrations(conn)

	// Limpiar tabla
	_, err = conn.Exec("TRUNCATE TABLE notes RESTART IDENTITY")
	if err != nil {
		t.Logf("Nota: No se pudo truncar tabla (puede no existir aún): %v", err)
	}

	// Insertar datos de prueba
	_, err = conn.Exec(`
		INSERT INTO notes (title, content) 
		VALUES 
			('Nota 1', 'Contenido 1'),
			('Nota 2', 'Contenido 2'),
			('Nota 3', 'Contenido 3')
	`)
	if err != nil {
		t.Fatalf("Error insertando datos de prueba: %v", err)
	}

	// Verificar inserción
	var count int
	err = conn.QueryRow("SELECT COUNT(*) FROM notes").Scan(&count)
	if err != nil {
		t.Fatalf("Error contando registros: %v", err)
	}

	if count != 3 {
		t.Errorf("Se esperaban 3 registros, se encontraron %d", count)
	} else {
		t.Logf("✅ Insertados %d registros de prueba", count)
	}

	// Limpiar después de la prueba
	_, err = conn.Exec("TRUNCATE TABLE notes RESTART IDENTITY")
	if err != nil {
		t.Fatalf("Error limpiando tabla: %v", err)
	}

	t.Log("✅ Limpieza de base de datos completada")
}
