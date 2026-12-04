// Package ingest: this file (regions.go, mission v0-03 WP06) stores the
// configured regions.
package ingest

import (
	"context"
	"fmt"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// replaceRegions makes the regions table equal to the gazetteer's merged
// regions (FR-015), in one transaction, before any source is started or
// contacted. A region removed from the data disappears; on any failure the
// transaction rolls back, the old regions stay, and the run stops. It does
// nothing when no parser is configured. A gazetteer without LATAM or
// worldwide is not an error here: such places come out unknown (FR-021).
//
// The error names the type of the failure only: the regions are curated
// data and a database error can quote the value that broke it.
func replaceRegions(ctx context.Context, deps Deps) error {
	if !deps.parsing().active() {
		return nil
	}
	tx, err := deps.DB.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ingest: run: replace regions: begin (%s)", errType(err))
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op once Commit has succeeded

	q := store.New(tx)
	if err := q.DeleteRegions(ctx); err != nil {
		return fmt.Errorf("ingest: run: replace regions: delete (%s)", errType(err))
	}
	for _, region := range deps.Gazetteer.Regions() {
		countries := make([]string, len(region.Countries))
		for i, c := range region.Countries {
			countries[i] = cleanString(c)
		}
		if err := q.InsertRegion(ctx, store.InsertRegionParams{
			Name: cleanString(region.Name), Countries: countries,
		}); err != nil {
			return fmt.Errorf("ingest: run: replace regions: insert (%s)", errType(err))
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("ingest: run: replace regions: commit (%s)", errType(err))
	}
	return nil
}
