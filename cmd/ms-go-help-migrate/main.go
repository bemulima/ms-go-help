package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/bemulima/ms-go-help/db/migrations"
	"github.com/jackc/pgx/v5"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "status") {
		log.Fatal("usage: ms-go-help-migrate up|status")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cfg, err := pgx.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || os.Getenv("DATABASE_URL") == "" {
		log.Fatal("invalid DATABASE_URL")
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		log.Fatal("database unavailable")
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(ctx)
	if err != nil {
		log.Fatal("migration transaction unavailable")
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('ms-go-help-migrations'))"); err != nil {
		log.Fatal("migration lock unavailable")
	}
	if os.Args[1] == "up" {
		if _, err = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS help_schema_migrations(version integer PRIMARY KEY,checksum text NOT NULL,applied_at timestamptz NOT NULL DEFAULT now())"); err != nil {
			log.Fatal("migration ledger unavailable")
		}
	}
	var exists bool
	if err = tx.QueryRow(ctx, "SELECT to_regclass('help_schema_migrations') IS NOT NULL").Scan(&exists); err != nil {
		log.Fatal("migration ledger unavailable")
	}
	for i, sql := range []string{migrations.CatalogUp, migrations.SealUp, migrations.SearchUp} {
		version := i + 1
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(sql)))
		var stored string
		if exists {
			err = tx.QueryRow(ctx, "SELECT checksum FROM help_schema_migrations WHERE version=$1", version).Scan(&stored)
		} else {
			err = pgx.ErrNoRows
		}
		switch {
		case err == nil:
			if stored != digest {
				log.Fatal("migration checksum drift")
			}
			fmt.Printf("%03d applied\n", version)
		case err == pgx.ErrNoRows:
			if os.Args[1] == "status" {
				fmt.Printf("%03d pending\n", version)
				continue
			}
			if _, err = tx.Exec(ctx, sql); err != nil {
				log.Fatalf("migration %03d failed: %v", version, err)
			}
			if _, err = tx.Exec(ctx, "INSERT INTO help_schema_migrations(version,checksum) VALUES($1,$2)", version, digest); err != nil {
				log.Fatal("migration ledger write failed")
			}
			fmt.Printf("%03d applied\n", version)
		default:
			log.Fatal("migration ledger read failed")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		log.Fatal("migration transaction failed")
	}
}
