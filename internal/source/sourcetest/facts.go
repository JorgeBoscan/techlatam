package sourcetest

import (
	"fmt"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// FactCase is one posting with its facts stated as JSON object members
// (Fields, e.g. `"location": null`) and the Facts the adapter must return
// for it.
type FactCase struct {
	Name   string
	Fields string
	Want   source.Facts
}

// RunFactCases is the one-bad-fact-never-rejects check, run the same way for
// every adapter. list serves one posting made of the adapter's plain members
// plus fields and returns the one job it produced; it must fail the test
// itself if the reply errs, or the posting is rejected or missing. Besides
// each case's Want, every case must give the same job as the plain posting
// everywhere except Facts and the retrieval moment: same link, title,
// description, date, employer and source object.
func RunFactCases(t *testing.T, list func(t *testing.T, fields string) source.RawJob, cases []FactCase) {
	t.Helper()
	plain := list(t, "")
	if !reflect.DeepEqual(plain.Facts, source.Facts{}) {
		t.Fatalf("plain posting has facts %+v, want none", plain.Facts)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			got := list(t, c.Fields)
			if !reflect.DeepEqual(got.Facts, c.Want) {
				t.Errorf("Facts = %s, want %s", dump(got.Facts), dump(c.Want))
			}
			if !sameBesidesFacts(plain, got) {
				t.Errorf("job changed beyond Facts:\n got %+v\nwant %+v", got, plain)
			}
		})
	}
}

// sameBesidesFacts reports whether a and b are equal except for Facts and
// the moment of retrieval.
func sameBesidesFacts(a, b source.RawJob) bool {
	a.Facts, b.Facts = source.Facts{}, source.Facts{}
	a.Attribution.RetrievedAt, b.Attribution.RetrievedAt = time.Time{}, time.Time{}
	return reflect.DeepEqual(a, b)
}

// F is a pointer to v, for stating a salary bound.
func F(v float64) *float64 { return &v }

func dump(f source.Facts) string {
	s := ""
	if f.Salary != nil {
		s = " salary{"
		if f.Salary.Min != nil {
			s += "min=" + ftoa(*f.Salary.Min) + " "
		}
		if f.Salary.Max != nil {
			s += "max=" + ftoa(*f.Salary.Max) + " "
		}
		s += f.Salary.Currency + "/" + f.Salary.Interval + "}"
	}
	return "{loc=" + quote(f.Locations) + " codes=" + quote(f.CountryCodes) + " mode=" + f.WorkMode +
		" dept=" + strconv.Quote(f.Department) + " lang=" + strconv.Quote(f.Language) +
		" emp=" + strconv.Quote(f.EmploymentType) + " tags=" + quote(f.Tags) +
		" extra=" + quote(f.ExtraText) + s + "}"
}

func ftoa(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func quote(s []string) string { return fmt.Sprintf("%q", s) }
