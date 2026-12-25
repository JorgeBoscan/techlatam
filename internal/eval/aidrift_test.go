package main

import (
	"os"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// loadAIModel reads four fields of the settings itself, because this package must not import internal/settings (it
// reaches the network). This test, which is not part of the import tree, pins that it reads what the service reads.
func TestLoadAIModel_ReadsWhatInternalSettingsReads(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	set, err := settings.Load(os.DirFS(sampleData), v)
	if err != nil {
		t.Fatal(err)
	}

	got, err := loadAIModel(os.DirFS(sampleData))
	if err != nil {
		t.Fatal(err)
	}

	ai := set.Global.AI

	var want settings.AIModel

	for _, m := range ai.Models {
		if m.ID == ai.Model {
			want = m
		}
	}

	if want.ID == "" {
		t.Fatalf("settings has no model %q in ai.models", ai.Model)
	}

	if got.ID != want.ID || got.Display != want.Display || got.Effort != ai.RankReasoningEffort ||
		got.PricePerM.Input != want.PricePerM.Input || got.PricePerM.Output != want.PricePerM.Output {
		t.Errorf("loadAIModel = %+v, internal/settings has %q %q effort %q price %+v",
			got, want.ID, want.Display, ai.RankReasoningEffort, want.PricePerM)
	}
}
