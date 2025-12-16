# Makefile
.PHONY: up down logs test test-v clean

# Variables
DB_DSN ?= postgres://test:test@localhost:54321/notes_test?sslmode=disable

# Comandos de Docker Compose
up:
	@echo "Levantando base de datos de prueba..."
	docker-compose up -d
	@echo "Esperando a que la base de datos esté lista..."
	@sleep 3
	@docker-compose ps

down:
	@echo "Deteniendo base de datos de prueba..."
	docker-compose down -v
	@echo "Base de datos detenida"

logs:
	docker-compose logs -f

status:
	docker-compose ps

# Comandos de pruebas
test:
	@echo "Ejecutando pruebas de integración..."
	DB_DSN=$(DB_DSN) go test -v ./integration/... -count=1

test-v:
	@echo "Ejecutando pruebas de integración con detalles..."
	DB_DSN=$(DB_DSN) go test -v ./integration/... -count=1 -timeout=5m

test-short:
	@echo "Ejecutando pruebas rápidas..."
	DB_DSN=$(DB_DSN) go test ./integration/... -short

# Comando completo: levanta BD, ejecuta pruebas, baja BD
test-all: up test down

# Limpieza
clean:
	@echo "Limpiando archivos temporales..."
	go clean -testcache
	rm -f coverage.out

# Ayuda
help:
	@echo "Comandos disponibles:"
	@echo "  make up       - Levantar base de datos de prueba"
	@echo "  make down     - Detener base de datos de prueba"
	@echo "  make logs     - Ver logs de la base de datos"
	@echo "  make test     - Ejecutar pruebas de integración"
	@echo "  make test-all - Levantar BD, ejecutar pruebas, bajar BD"
	@echo "  make clean    - Limpiar cache de pruebas"