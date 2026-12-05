package main

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// loadParsing reads the parsing rules and the places before any source is contacted, so bad data stops the run
// with nothing requested. For a problem in one entry of a list file the loaders name the file and the entry
// number; the alias file and broken YAML give the file only (FR-017). They never give its contents.
// The region check (FR-020) is not run here: a region missing from the data gives unknown jobs at run time
// (FR-021), and the run still starts.
func loadParsing(fsys fs.FS) (*parse.Parser, *geo.Gazetteer, error) {
	p, err := parse.Load(fsys)
	if err != nil {
		return nil, nil, fmt.Errorf("ingest: %w", err)
	}
	g, err := geo.Load(fsys)
	if err != nil {
		return nil, nil, fmt.Errorf("ingest: %w", err)
	}
	if err := checkLoaded(p, g); err != nil {
		return nil, nil, err
	}
	return p, g, nil
}

// checkLoaded refuses a missing parser or gazetteer: a parser without places would stop the run later, after
// the sources had been contacted.
func checkLoaded(p *parse.Parser, g *geo.Gazetteer) error {
	if p == nil || g == nil {
		return errors.New("ingest: the parsing rules and the places must both be loaded")
	}
	return nil
}
