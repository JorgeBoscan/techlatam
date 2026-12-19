package main

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

func TestCompaniesOption_Builds(t *testing.T) {
	pool := lazyPool(t)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	src := settings.NewAuthSource(settings.NewStore(pool, v))

	if opt, err := companiesOption(
		&config.Config{},
		pool,
		src,
		newLogger(&syncBuffer{}, "info"),
	); err != nil ||
		opt == nil {
		t.Errorf("companiesOption = %v, %v; want an option", opt, err)
	}
}

func TestCompaniesOption_RefusesABadEventAge(t *testing.T) {
	t.Setenv(keyMaxEventAge, "0")

	pool := lazyPool(t)
	v, _ := schema.New()
	src := settings.NewAuthSource(settings.NewStore(pool, v))

	if _, err := companiesOption(&config.Config{}, pool, src, newLogger(&syncBuffer{}, "info")); err == nil {
		t.Error("a zero INGEST_MAX_EVENT_AGE_SECONDS was accepted")
	}
}
