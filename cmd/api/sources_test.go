package main

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/ingestrun"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// With no INGEST_FUNCTION_NAME (local) a re-run runs in this process; with one it is an async invoke of that function.
func TestIngestStarter_LocalWithoutAFunctionNameLambdaWithOne(t *testing.T) {
	pool := lazyPool(t)
	logger := newLogger(&syncBuffer{}, "info")

	if _, ok := ingestStarter(&config.Config{}, pool, logger).(ingestrun.Local); !ok {
		t.Error("an empty INGEST_FUNCTION_NAME did not give the in-process starter")
	}

	cfg := &config.Config{IngestFunctionName: "techlatam-dev-ingest"}

	got, ok := ingestStarter(cfg, pool, logger).(*ingestrun.Lambda)
	if !ok || got.Function != "techlatam-dev-ingest" {
		t.Errorf("starter = %#v, want a Lambda starter for techlatam-dev-ingest", got)
	}
}

func TestSourcesOption_Builds(t *testing.T) {
	pool := lazyPool(t)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	src := settings.NewAuthSource(settings.NewStore(pool, v))

	if opt, err := sourcesOption(
		&config.Config{},
		pool,
		src,
		newLogger(&syncBuffer{}, "info"),
	); err != nil ||
		opt == nil {
		t.Errorf("sourcesOption = %v, %v; want an option", opt, err)
	}
}
