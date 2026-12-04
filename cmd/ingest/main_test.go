package main

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
)

// setEnv clears every setting the program can read, so a developer's .env
// (which make test exports) cannot change the result, then sets only vars.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, k := range config.Keys() {
		t.Setenv(k, "")
	}
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func ingestEnv() map[string]string {
	//nolint:gosec // fake fixture credentials for a test, never real (C-010)
	return map[string]string{
		"DATABASE_URL": "postgres://u:p@localhost:5432/db", "DATA_DIR": "./data-sample", "LOG_LEVEL": "info",
	}
}

func TestRequiredSettings_AreExactlyWhatIngestUses(t *testing.T) {
	setEnv(t, ingestEnv())
	if _, err := loadConfig(); err != nil {
		t.Fatalf("Load() = %v with only DATABASE_URL, DATA_DIR and LOG_LEVEL, want nil", err)
	}
	for _, drop := range []string{"DATABASE_URL", "DATA_DIR", "LOG_LEVEL"} {
		env := ingestEnv()
		delete(env, drop)
		setEnv(t, env)
		_, err := loadConfig()
		if err == nil || !strings.Contains(err.Error(), drop) {
			t.Errorf("Load() without %s = %v, want an error naming it", drop, err)
		}
	}
}

// Ingest does not use the parameter store: a parameter alone must not start it.
func TestRequiredSettings_ParameterAloneDoesNotStartIngest(t *testing.T) {
	env := ingestEnv()
	delete(env, "DATABASE_URL")
	env["DATABASE_URL_PARAMETER"] = "/techlatam/dev/database-url"
	setEnv(t, env)
	_, err := loadConfig()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("Load() = %v, want an error naming DATABASE_URL", err)
	}
}
