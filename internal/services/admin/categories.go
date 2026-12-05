package admin

import (
	"context"
	"math"
	"strings"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

const (
	maxCategoryPage  = 1_000_000
	maxCategoryLimit = 100
)

func validateCategory(in *entity.CategoryInput, create bool) error {
	if in.Name == nil && (create || in.Position == nil) {
		return errs.ErrInvalid
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || strings.ContainsRune(name, 0) {
			return errs.ErrInvalid
		}
		in.Name = &name
	}
	if in.Position != nil && (*in.Position < 0 || int64(*in.Position) > math.MaxInt32) {
		return errs.ErrInvalid
	}
	return nil
}

func (s *Service) Categories(ctx context.Context, f entity.CategoryFilter) (entity.CategoryPage, error) {
	if f.Page < 1 || f.Page > maxCategoryPage || f.Limit < 1 || f.Limit > maxCategoryLimit {
		return entity.CategoryPage{}, errs.ErrInvalid
	}
	switch f.Sort {
	case "", "name", "-name", "position", "-position":
	default:
		return entity.CategoryPage{}, errs.ErrInvalid
	}
	if strings.ContainsRune(f.Search, 0) {
		return entity.CategoryPage{}, errs.ErrInvalid
	}
	items, err := s.categories.Categories(ctx, f)
	return entity.CategoryPage{Items: items, Page: f.Page, Limit: f.Limit}, err
}

func (s *Service) Category(ctx context.Context, id int64) (entity.Category, error) {
	if id <= 0 {
		return entity.Category{}, errs.ErrInvalid
	}
	return s.categories.Category(ctx, id)
}

func (s *Service) CreateCategory(ctx context.Context, in entity.CategoryInput) (entity.Category, error) {
	if err := validateCategory(&in, true); err != nil {
		return entity.Category{}, err
	}
	return s.categories.CreateCategory(ctx, in)
}

func (s *Service) UpdateCategory(ctx context.Context, id int64, in entity.CategoryInput) (entity.Category, error) {
	if id <= 0 {
		return entity.Category{}, errs.ErrInvalid
	}
	if err := validateCategory(&in, false); err != nil {
		return entity.Category{}, err
	}
	return s.categories.UpdateCategory(ctx, id, in)
}

func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	if id <= 0 {
		return errs.ErrInvalid
	}
	return s.categories.DeleteCategory(ctx, id)
}
