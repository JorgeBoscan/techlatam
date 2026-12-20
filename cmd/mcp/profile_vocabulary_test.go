//go:build !stdio

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// The production wiring of the MCP server (newServices) gives the profile service the active settings set's
// vocabulary: a role family outside the taxonomy is refused (v1-46).
func TestNewServices_ProfilesRefuseARoleFamilyOutsideTheActiveTaxonomy(t *testing.T) {
	_, pool := migratedPool(t)
	ctx := context.Background()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = settings.NewStore(pool, v).Activate(
		ctx, os.DirFS("../../data-sample"), "local:test", "cli:test", "settings.load",
	); err != nil {
		t.Fatal(err)
	}

	owner := uuid.New()
	if _, err = pool.Exec(ctx, "INSERT INTO users (id, email) VALUES ($1, $2)", owner, "o@example.test"); err != nil {
		t.Fatal(err)
	}

	services, err := newServices(&config.Config{ProfileCVCooldownDays: 30, ProfileCorrectionWindowHours: 24}, pool)
	if err != nil {
		t.Fatal(err)
	}

	body := `{"schema":"profile.v1","role_families":["astronaut"],"target_titles":["Engineer"],"seniority":"senior",` +
		`"skills":[{"name":"Go"}],"languages":[{"code":"en","level":"B2"}],"location":{"country":"CL"},` +
		`"work_modes":["remote"]}`

	_, err = services.Profiles.SetProfile(ctx, owner, json.RawMessage(body))

	var bad *profile.ErrInvalid
	if !errors.As(err, &bad) {
		t.Fatalf("set_profile with an unknown role family: %v, want ErrInvalid", err)
	}
}
