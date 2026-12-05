package getonbrd

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// TestResolveCompanyName_FetchesNameAndCachesIt is Cycle 2's T077: the
// employer name comes from Get on Board's own company endpoint, through
// the shared *source.Client (never a client of this test's own), and a
// second call for the same id makes no further request -- it is this
// Adapter's cache, not Get on Board, answering the second time.
func TestResolveCompanyName_FetchesNameAndCachesIt(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForFixture(t, sourceKey, "testdata/company_found.json")
	defer cleanup()

	a := New(client, "Get on Board")
	name, err := a.resolveCompanyName(t.Context(), 4161)
	if err != nil {
		t.Fatalf("resolveCompanyName(4161) = %v, want nil", err)
	}
	if name != "Improving" {
		t.Errorf("name = %q, want %q", name, "Improving")
	}
	if uris := reqs.URIs(); len(uris) != 1 || uris[0] != "/api/v0/companies/4161" {
		t.Fatalf("requests = %v, want exactly one to /api/v0/companies/4161", uris)
	}

	if _, err := a.resolveCompanyName(t.Context(), 4161); err != nil {
		t.Fatalf("second resolveCompanyName(4161) = %v, want nil (cached)", err)
	}
	if uris := reqs.URIs(); len(uris) != 1 {
		t.Fatalf("requests after second call = %v, want still exactly 1: the id must be cached", uris)
	}
}

// TestResolveCompanyName_FailureIsReportedAndCached proves a company
// endpoint reply that has no "data" object (here, a JSON:API error
// reply) is an error, cached like a successful lookup would be, so a
// company whose endpoint keeps failing is asked for once per run, not
// retried for every posting that names it (Cycle 2, T077).
func TestResolveCompanyName_FailureIsReportedAndCached(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForFixture(t, sourceKey, "testdata/company_not_found.json")
	defer cleanup()

	a := New(client, "Get on Board")
	if _, err := a.resolveCompanyName(t.Context(), 9999); err == nil {
		t.Fatal("resolveCompanyName(9999) = nil error, want one: the fixture has no \"data\" key")
	}
	if _, err := a.resolveCompanyName(t.Context(), 9999); err == nil {
		t.Fatal("second resolveCompanyName(9999) = nil error, want the cached failure repeated")
	}
	if uris := reqs.URIs(); len(uris) != 1 {
		t.Fatalf("requests = %v, want exactly 1: a failed fetch must still be cached, not retried", uris)
	}
}

// TestResolveCompanyName_EmptyNameIsError is the maintainer's cycle-3
// finding 2: a company reply that decodes cleanly but whose
// data.attributes.name is "" must error, never resolve to an employer
// name translateOne would store as "" -- exactly what T077 refuses to
// let this adapter do (resolveEmployer, getonbrd.go) and what the
// maintainer declined to weaken in translateOne.
func TestResolveCompanyName_EmptyNameIsError(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, sourceKey, "testdata/company_empty_name.json")
	defer cleanup()

	a := New(client, "Get on Board")
	if _, err := a.resolveCompanyName(t.Context(), 5151); err == nil {
		t.Fatal("resolveCompanyName(5151) = nil error, want one: the fixture's data.attributes.name is empty")
	}
}

// TestPrimeCompanyName_SkipsTheRequest proves the test-only seam that
// docs/source-adapter-contract.md's shared harness needs (see
// PrimeCompanyName's own doc) makes no request at all: this test's
// fixture server, built from an unrelated fixture that is never read,
// confirms it by recording zero requests.
func TestPrimeCompanyName_SkipsTheRequest(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForFixture(t, sourceKey, "testdata/company_found.json")
	defer cleanup()

	a := New(client, "Get on Board")
	a.PrimeCompanyName(4161, "A Primed Name")
	name, err := a.resolveCompanyName(t.Context(), 4161)
	if err != nil {
		t.Fatalf("resolveCompanyName(4161) = %v, want nil", err)
	}
	if name != "A Primed Name" {
		t.Errorf("name = %q, want the primed value %q, not the fixture's own", name, "A Primed Name")
	}
	if uris := reqs.URIs(); len(uris) != 0 {
		t.Fatalf("requests = %v, want none: a primed id must never be fetched", uris)
	}
}
