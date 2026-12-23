package main

import (
	"context"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/cvread"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/profile"
)

func TestCVPartHookIsSetWithTheLimitsPolicy(t *testing.T) {
	t.Parallel()

	if newCVPart == nil {
		t.Fatal("ai_cv.go must set newCVPart")
	}

	cfg := &config.Config{ProfileCVCooldownDays: 30, ProfileCorrectionWindowHours: 24}
	base := Base{
		Config:   cfg,
		Profiles: profile.NewService(nil, nil, 30*24*time.Hour, time.Hour),
		Vocabulary: func(context.Context) ([]string, []string, error) {
			return []string{"backend"}, []string{"senior"}, nil
		},
	}

	part, err := newCVPart(base, airun.Shared{})
	if err != nil {
		t.Fatal(err)
	}

	svc, ok := part.(*cvread.Service)
	if !ok {
		t.Fatalf("got %T", part)
	}

	if svc.Profiles != cvread.Profiles(base.Profiles) {
		t.Error("the CV is saved through the configured profile service")
	}

	if families, levels, err := svc.Vocabulary(context.Background()); err != nil ||
		len(families) != 1 || len(levels) != 1 {
		t.Error("the CV read is told the allowed values of the base's vocabulary")
	}

	if got := svc.Policy.For(false).CVCooldown; got != 30*24*time.Hour {
		t.Errorf("a user's CV cooldown = %v, want the configured 30 days", got)
	}

	if got := svc.Policy.For(true).CVCooldown; got != 0 {
		t.Errorf("an admin's CV cooldown = %v, want none", got)
	}
}
