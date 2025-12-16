package db

import (
	"database/sql"
	"fmt"
	"log"
)

func MustApplyMigrations(db *sql.DB) {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS notes (
			id BIGSERIAL PRIMARY KEY,
			title TEXT NOT NULL,
			content TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP NOT NULL DEFAULT NOW()
		)`,
		`CREATE OR REPLACE FUNCTION set_updated_at() RETURNS TRIGGER AS $$
		BEGIN 
			NEW.updated_at = NOW(); 
			RETURN NEW; 
		END; 
		$$ LANGUAGE plpgsql`,
		`DROP TRIGGER IF EXISTS trg_notes_updated ON notes`,
		`CREATE TRIGGER trg_notes_updated 
		 BEFORE UPDATE ON notes
		 FOR EACH ROW EXECUTE FUNCTION set_updated_at()`,
	}

	for i, migration := range migrations {
		log.Printf("Applying migration %d...", i+1)
		_, err := db.Exec(migration)
		if err != nil {
			panic(fmt.Sprintf("Migration %d failed: %v", i+1, err))
		}
	}
	log.Println("Migrations applied successfully")
}
