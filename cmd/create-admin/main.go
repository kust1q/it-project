package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"project/internal/config"
	"project/internal/repository/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 || strings.TrimSpace(os.Args[1]) == "" {
		return fmt.Errorf("create-admin.run.arguments: specify a login")
	}
	password, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && len(password) == 0 {
		return fmt.Errorf("create-admin.run.readPassword: %w", err)
	}
	password = strings.TrimRight(password, "\r\n")
	if len(password) < 8 || len(password) > 72 {
		return fmt.Errorf("create-admin.run.validatePassword: password must contain 8 to 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("create-admin.run.hashPassword: %w", err)
	}
	cfg, err := config.LoadForAdminCreation()
	if err != nil {
		return fmt.Errorf("create-admin.run.loadConfig: %w", err)
	}
	repo, err := postgres.New(&cfg.Postgres)
	if err != nil {
		return fmt.Errorf("create-admin.run.connect: %w", err)
	}
	defer repo.Close()
	if err := repo.CreateInitialAdmin(context.Background(), strings.TrimSpace(os.Args[1]), string(hash)); err != nil {
		return fmt.Errorf("create-admin.run.create: %w", err)
	}

	fmt.Println("Administrator created")
	return nil
}
