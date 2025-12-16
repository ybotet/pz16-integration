package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/ybotet/pz16-integration/internal/db"
	"github.com/ybotet/pz16-integration/internal/httpapi"
	"github.com/ybotet/pz16-integration/internal/repo"
	"github.com/ybotet/pz16-integration/internal/service"
)

func main() {
	// Obtener DSN de variable de entorno
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://user:password@localhost:5432/notes_db?sslmode=disable"
	}

	// Conectar a la base de datos
	database, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}
	defer database.Close()

	// Aplicar migraciones
	db.MustApplyMigrations(database)

	// Crear servicios
	noteRepo := &repo.NoteRepo{DB: database}
	svc := &service.Service{Notes: *noteRepo}

	// Configurar router
	router := gin.Default()
	apiRouter := &httpapi.Router{Svc: svc}
	apiRouter.Register(router)

	// Iniciar servidor
	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	log.Printf("Server starting on port %s", port)
	if err := http.ListenAndServe(":"+port, router); err != nil {
		log.Fatal("Server failed:", err)
	}
}
