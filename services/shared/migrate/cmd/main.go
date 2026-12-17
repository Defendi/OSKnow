package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/osknow/osknow/services/shared/migrate"
)

func main() {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "erro: variável DATABASE_URL é obrigatória")
		os.Exit(1)
	}

	migrationsDir := strings.TrimSpace(os.Getenv("MIGRATIONS_DIR"))
	if migrationsDir == "" {
		migrationsDir = "./migrations"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := migrate.RunDir(ctx, databaseURL, migrationsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "falha ao executar migrações: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("migrações concluídas: aplicadas=%d (%v), ignoradas=%d (%v)\n",
		len(res.Applied), res.Applied, len(res.Skipped), res.Skipped)
}
