package main

import (
	"context"
	"fmt"
	"os"

	"github.com/reactorlog/api/internal/ingestion/nrc"
)

func runNRCIngestion(ctx context.Context) error {
	db, err := openPostgres(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	count, err := nrc.Import(ctx, db)
	if err != nil {
		return fmt.Errorf("ingest NRC reference data: %w", err)
	}
	fmt.Printf("Imported %d NRC reactors.\n", count)
	return nil
}
