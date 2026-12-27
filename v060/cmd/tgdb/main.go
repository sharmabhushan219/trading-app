// tgdb checks the local PostgreSQL connection and applies embedded migrations.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"trading-gate-offline-data-proof/internal/persistence"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	command := os.Args[1]
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, err := persistence.ConfigFromEnvironment()
	if err != nil {
		fatal(err)
	}
	switch command {
	case "ping":
		db, err := persistence.Open(ctx, cfg)
		if err != nil {
			fatal(err)
		}
		sqlDB, err := db.DB()
		if err != nil {
			fatal(err)
		}
		defer sqlDB.Close()
		fmt.Println("PostgreSQL: CONNECTED")
	case "migrate-up":
		if err := persistence.MigrateUp(ctx, cfg.DSN); err != nil {
			fatal(err)
		}
		fmt.Println("PostgreSQL migrations: APPLIED")
	case "version":
		version, dirty, err := persistence.MigrationVersion(ctx, cfg.DSN)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("Migration version: %d | dirty=%t\n", version, dirty)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: go run ./cmd/tgdb <ping|migrate-up|version>")
	fmt.Fprintln(os.Stderr, "Requires TRADING_GATE_DATABASE_URL. No broker credentials are used.")
}

func fatal(err error) {
	log.Fatal(err)
}
