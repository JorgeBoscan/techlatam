package usage_test

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/usage"
)

func TestSummaryTimeUTC(t *testing.T) {
	str := func(s string) *string { return &s }

	for _, tc := range []struct {
		expr string
		want *string
	}{
		{"cron(30 3 * * ? *)", str("03:30")},
		{"cron(0 0 * * ? *)", str("00:00")},
		{"cron(59 23 * * ? *)", str("23:59")},
		{"cron(5 7 * * ? *)", str("07:05")},
		{"", nil},
		{"rate(1 day)", nil},
		{"cron(60 3 * * ? *)", nil},
		{"cron(30 24 * * ? *)", nil},
		{"cron(0,30 3 * * ? *)", nil},
		{"cron(0-30 3 * * ? *)", nil},
		{"cron(*/5 3 * * ? *)", nil},
		{"cron(30 3,15 * * ? *)", nil},
		{"cron(30 * * * ? *)", nil},
		{"cron(30 3 ? * MON *)", nil},
		{"cron(30 3 1 * ? *)", nil},
		{"cron(30 3 * * ? 2026)", nil},
		{" cron(30 3 * * ? *)", nil},
		{"cron(-1 3 * * ? *)", nil},
		{"cron(030 3 * * ? *)", nil},
	} {
		got := usage.SummaryTimeUTC(tc.expr)

		switch {
		case got == nil && tc.want == nil:
		case got == nil || tc.want == nil || *got != *tc.want:
			t.Errorf("SummaryTimeUTC(%q) = %v, want %v", tc.expr, orNil(got), orNil(tc.want))
		}
	}
}

func orNil(s *string) string {
	if s == nil {
		return "<nil>"
	}

	return *s
}
