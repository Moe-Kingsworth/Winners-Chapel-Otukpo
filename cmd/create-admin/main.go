package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/auth"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/config"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/database"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

func main() {
	email := flag.String("email", "", "administrator email address")
	name := flag.String("name", "", "administrator display name")
	role := flag.String("role", "admin", "role: admin or editor")
	password := flag.String("password", "", "password (or set ADMIN_PASSWORD); minimum 10 characters")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if *password == "" {
		*password = os.Getenv("ADMIN_PASSWORD")
	}
	emailValue := strings.ToLower(strings.TrimSpace(*email))
	nameValue := strings.TrimSpace(*name)
	roleValue := strings.TrimSpace(*role)
	if emailValue == "" || nameValue == "" || len(*password) < 10 {
		fmt.Fprintln(os.Stderr, "usage: create-admin -email user@example.org -name \"Full Name\" -role admin [-password ...] (or set ADMIN_PASSWORD, minimum 10 characters)")
		os.Exit(2)
	}
	if roleValue != "admin" && roleValue != "editor" {
		fmt.Fprintln(os.Stderr, "role must be admin or editor")
		os.Exit(2)
	}
	hash, err := auth.HashPassword(*password)
	if err != nil {
		fmt.Fprintln(os.Stderr, "password error:", err)
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration error:", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "database error:", err)
		os.Exit(1)
	}
	defer db.Close()
	user := &models.AdminUser{Email: emailValue, Name: nameValue, Role: roleValue, IsActive: true}
	if err := store.New(db).CreateAdminUser(ctx, user, hash); err != nil {
		if err == store.ErrConflict {
			fmt.Fprintln(os.Stderr, "an administrator with that email already exists")
		} else {
			fmt.Fprintln(os.Stderr, "create administrator failed:", err)
		}
		os.Exit(1)
	}
	logger.Info("administrator created", "id", user.ID, "email", user.Email, "role", user.Role)
}
