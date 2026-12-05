package admin

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"project/internal/domain/entity"
	"project/internal/domain/errs"
)

func (s *Service) Login(ctx context.Context, login, password string) (string, error) {
	admin, err := s.admins.ByLogin(ctx, login)
	if errors.Is(err, errs.ErrNotFound) {
		return "", fmt.Errorf("admin.Login.credentials: %w", errs.ErrUnauthorized)
	}
	if err != nil {
		return "", fmt.Errorf("admin.Login.findAdmin: %w", err)
	}
	if !admin.IsActive || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)) != nil {
		return "", fmt.Errorf("admin.Login.credentials: %w", errs.ErrUnauthorized)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("admin.Login.generateSession: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.sessions.Create(ctx, token, admin.ID, s.ttl); err != nil {
		return "", fmt.Errorf("admin.Login.createSession: %w", err)
	}
	return token, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (entity.Admin, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return entity.Admin{}, fmt.Errorf("admin.Authenticate.session: %w", errs.ErrUnauthorized)
	}
	id, err := s.sessions.AdminID(ctx, token)
	if errors.Is(err, errs.ErrNotFound) {
		return entity.Admin{}, fmt.Errorf("admin.Authenticate.session: %w", errs.ErrUnauthorized)
	}
	if err != nil {
		return entity.Admin{}, fmt.Errorf("admin.Authenticate.getSession: %w", err)
	}
	admin, err := s.admins.ByID(ctx, id)
	if errors.Is(err, errs.ErrNotFound) || (err == nil && !admin.IsActive) {
		return entity.Admin{}, fmt.Errorf("admin.Authenticate.admin: %w", errs.ErrUnauthorized)
	}
	if err != nil {
		return entity.Admin{}, fmt.Errorf("admin.Authenticate.getAdmin: %w", err)
	}
	return admin, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if err := s.sessions.Delete(ctx, token); err != nil {
		return fmt.Errorf("admin.Logout.deleteSession: %w", err)
	}
	return nil
}
