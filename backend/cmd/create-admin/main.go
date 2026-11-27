package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/hdmavani/mailvault/internal/auth"
	"github.com/hdmavani/mailvault/internal/config"
	"github.com/hdmavani/mailvault/internal/db"
	"github.com/hdmavani/mailvault/internal/user"
)

func main() {
	configPath := flag.String("config", "configs/maild.yaml", "Path to config file")
	username := flag.String("username", "admin", "Admin username")
	password := flag.String("password", "", "Admin password")
	email := flag.String("email", "", "Admin email (optional)")
	flag.Parse()

	if *password == "" {
		log.Fatal("password is required")
	}

	name := user.NormalizeUsername(*username)
	for _, err := range []error{
		user.ValidateUsername(name),
		user.ValidateEmail(*email),
		user.ValidatePassword(*password),
	} {
		if err != nil {
			log.Fatal(err)
		}
	}

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize database
	database, err := db.New(cfg.Database.Type, cfg.Database.DSN)
	if err != nil {
		log.Fatalf("failed to initialize database: %v", err)
	}
	defer database.Close()

	ctx := context.Background()

	// Initialize repository
	userRepo := user.NewRepository(database)

	// Check if user exists
	_, err = userRepo.GetByUsername(ctx, name)
	if err == nil {
		log.Fatalf("User '%s' already exists", name)
	} else if err != user.ErrUserNotFound {
		log.Fatalf("Failed to check user existence: %v", err)
	}

	// Hash password
	hashedPassword, err := auth.HashPassword(*password)
	if err != nil {
		log.Fatalf("Failed to hash password: %v", err)
	}

	// Create the operator account
	u := &user.User{
		Username:     name,
		Email:        *email,
		PasswordHash: hashedPassword,
		Role:         user.RoleAdmin,
		Status:       user.StatusActive,
	}
	if err := userRepo.Create(ctx, u); err != nil {
		log.Fatalf("Failed to create user: %v", err)
	}

	fmt.Printf("User created successfully!\nID: %s\nUsername: %s\nRole: %s\n", u.ID, u.Username, u.Role)
}
