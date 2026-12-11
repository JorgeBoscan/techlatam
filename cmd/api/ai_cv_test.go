package main

import (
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
	base := Base{Config: cfg, Profiles: profile.NewService(nil, nil, 30*24*time.Hour, time.Hour)}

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

	if got := svc.Policy.For(false).CVCooldown; got != 30*24*time.Hour {
		t.Errorf("a user's CV cooldown = %v, want the configured 30 days", got)
	}

	if got := svc.Policy.For(true).CVCooldown; got != 0 {
		t.Errorf("an admin's CV cooldown = %v, want none", got)
	}
}
