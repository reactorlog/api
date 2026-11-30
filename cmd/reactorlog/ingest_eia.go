package main

import (
	"context"
	"fmt"
	"os"

	"github.com/reactorlog/api/internal/ingestion/eia"
)

func runEIAPlantIngestion(ctx context.Context) error {
	db, err := openPostgres(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()

	result, err := eia.Import(ctx, db)
	if err != nil {
		return fmt.Errorf("ingest EIA plant data: %w", err)
	}
	fmt.Printf(
		"Enriched %d sites from EIA plants (%d site rows updated, %d reactor capacities updated, %d unused plants).\n",
		result.Matched,
		result.Updated,
		result.ReactorsUpdated,
		result.Skipped,
	)
	return nil
}
