package main

import (
	"os"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/eval/rankset"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// A fixture job's department reaches the parser, as it does at ingestion: the department wins over the title.
func TestItem_DepartmentClassifiesTheRoleFamily(t *testing.T) {
	parser, err := parse.Load(os.DirFS(dataDir))
	if err != nil {
		t.Fatal(err)
	}

	got := item(rankset.Job{ID: "x", Title: "Product Designer", Department: "Engineering"}, parser).Features.RoleFamily
	if got.Value != "engineering" || got.Origin != "api" {
		t.Errorf("role family = %+v, want engineering from the department (origin api)", got)
	}

	got = item(rankset.Job{ID: "x", Title: "Product Designer"}, parser).Features.RoleFamily
	if got.Value == "engineering" {
		t.Errorf("role family without a department = %+v, want the title's family", got)
	}
}
