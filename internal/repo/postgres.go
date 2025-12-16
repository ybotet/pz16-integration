package repo

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/ybotet/pz16-integration/internal/models"
)

type NoteRepo struct {
	DB *sql.DB
}

func (r *NoteRepo) Create(ctx context.Context, n *models.Note) error {
	query := `
		INSERT INTO notes (title, content) 
		VALUES ($1, $2) 
		RETURNING id, created_at, updated_at
	`

	err := r.DB.QueryRowContext(ctx, query, n.Title, n.Content).
		Scan(&n.ID, &n.CreatedAt, &n.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create note: %w", err)
	}
	return nil
}

func (r *NoteRepo) Get(ctx context.Context, id int64) (models.Note, error) {
	var n models.Note

	query := `
		SELECT id, title, content, created_at, updated_at 
		FROM notes 
		WHERE id = $1
	`

	err := r.DB.QueryRowContext(ctx, query, id).
		Scan(&n.ID, &n.Title, &n.Content, &n.CreatedAt, &n.UpdatedAt)

	if err == sql.ErrNoRows {
		return models.Note{}, fmt.Errorf("note not found")
	}
	if err != nil {
		return models.Note{}, fmt.Errorf("failed to get note: %w", err)
	}

	return n, nil
}

// Métodos adicionales (opcionales para empezar)
func (r *NoteRepo) Update(ctx context.Context, n *models.Note) error {
	query := `
		UPDATE notes 
		SET title = $1, content = $2 
		WHERE id = $3
		RETURNING updated_at
	`

	err := r.DB.QueryRowContext(ctx, query, n.Title, n.Content, n.ID).
		Scan(&n.UpdatedAt)

	if err == sql.ErrNoRows {
		return fmt.Errorf("note not found")
	}
	if err != nil {
		return fmt.Errorf("failed to update note: %w", err)
	}

	return nil
}

func (r *NoteRepo) Delete(ctx context.Context, id int64) error {
	query := `DELETE FROM notes WHERE id = $1`

	result, err := r.DB.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete note: %w", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("note not found")
	}

	return nil
}
