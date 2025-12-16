package service

import (
	"context"
	"fmt"

	"github.com/ybotet/pz16-integration/internal/models"
	"github.com/ybotet/pz16-integration/internal/repo"
)

type Service struct {
	Notes repo.NoteRepo
}

func (s *Service) Create(ctx context.Context, n *models.Note) error {
	// Validación simple
	if n.Title == "" || n.Content == "" {
		return fmt.Errorf("title and content are required")
	}

	return s.Notes.Create(ctx, n)
}

func (s *Service) Get(ctx context.Context, id int64) (models.Note, error) {
	if id <= 0 {
		return models.Note{}, fmt.Errorf("invalid id")
	}

	return s.Notes.Get(ctx, id)
}

// Métodos adicionales
func (s *Service) Update(ctx context.Context, n *models.Note) error {
	if n.ID <= 0 {
		return fmt.Errorf("invalid id")
	}
	if n.Title == "" || n.Content == "" {
		return fmt.Errorf("title and content are required")
	}

	return s.Notes.Update(ctx, n)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("invalid id")
	}

	return s.Notes.Delete(ctx, id)
}
