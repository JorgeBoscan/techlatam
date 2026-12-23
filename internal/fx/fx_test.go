package fx

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

func fixture(t *testing.T) *os.File {
	t.Helper()

	f, err := os.Open("testdata/eurofxref-daily.xml")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = f.Close() })

	return f
}

func TestParse_PerUSDDirection(t *testing.T) {
	date, rates, err := Parse(fixture(t), now)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := date.Format(time.DateOnly); got != "2026-12-22" {
		t.Errorf("date = %s, want 2026-12-22", got)
	}

	if rates["USD"] != 1 {
		t.Errorf("USD = %v, want 1", rates["USD"])
	}

	// 6.0686 BRL and 1.0690 USD per EUR: about 5.68 BRL per USD.
	if got := rates["BRL"]; math.Abs(got-6.0686/1.0690) > 1e-9 || got < 5 || got > 6 {
		t.Errorf("BRL = %v, want %v (units per USD)", got, 6.0686/1.0690)
	}

	if got := rates["EUR"]; math.Abs(got-1/1.0690) > 1e-9 {
		t.Errorf("EUR = %v, want %v", got, 1/1.0690)
	}

	for _, code := range []string{"MXN", "GBP", "JPY"} {
		if rates[code] <= 0 {
			t.Errorf("%s missing", code)
		}
	}
}

func doc(date string, rows ...string) string {
	return `<?xml version="1.0"?><gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" ` +
		`xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref"><Cube><Cube time='` + date + `'>` +
		strings.Join(rows, "") + `</Cube></Cube></gesmes:Envelope>`
}

func row(code, rate string) string { return `<Cube currency='` + code + `' rate='` + rate + `'/>` }

func TestParse_Rejects(t *testing.T) {
	many := make([]string, 0, 66)
	many = append(many, row("USD", "1.1"))

	for i := range 64 {
		many = append(many, row(string(rune('A'+i/26))+string(rune('A'+i%26))+"X", "2"))
	}

	cases := map[string]string{
		"no USD row":    doc("2026-12-22", row("BRL", "6.0")),
		"bad code":      doc("2026-12-22", row("USD", "1.1"), row("br", "6.0")),
		"long code":     doc("2026-12-22", row("USD", "1.1"), row("BRLL", "6.0")),
		"zero rate":     doc("2026-12-22", row("USD", "1.1"), row("BRL", "0")),
		"negative rate": doc("2026-12-22", row("USD", "1.1"), row("BRL", "-6")),
		"NaN rate":      doc("2026-12-22", row("USD", "1.1"), row("BRL", "NaN")),
		"Inf rate":      doc("2026-12-22", row("USD", "1.1"), row("BRL", "Inf")),
		"text rate":     doc("2026-12-22", row("USD", "1.1"), row("BRL", "abc")),
		"duplicate":     doc("2026-12-22", row("USD", "1.1"), row("BRL", "6"), row("BRL", "7")),
		"EUR row":       doc("2026-12-22", row("USD", "1.1"), row("EUR", "1")),
		"future date":   doc("2026-12-24", row("USD", "1.1")),
		"bad date":      doc("not-a-date", row("USD", "1.1")),
		"too many rows": doc("2026-12-22", many...),
		"not xml":       "hello",
		"empty":         "",
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := Parse(strings.NewReader(body), now); err == nil {
				t.Errorf("Parse accepted %q", name)
			}
		})
	}
}

func TestParse_TodayIsNotFuture(t *testing.T) {
	if _, _, err := Parse(strings.NewReader(doc("2026-12-23", row("USD", "1.1"))), now); err != nil {
		t.Errorf("a file dated today is refused: %v", err)
	}
}

func TestConvert(t *testing.T) {
	r := Rates{Date: now, PerUSD: map[string]float64{"USD": 1, "BRL": 5, "EUR": 0.9}}

	if got, ok := r.Convert(100, "BRL", "USD"); !ok || got != 20 {
		t.Errorf("BRL to USD = %v %v, want 20", got, ok)
	}

	if got, ok := r.Convert(100, "usd", " brl"); !ok || got != 500 {
		t.Errorf("USD to BRL = %v %v, want 500", got, ok)
	}

	if _, ok := r.Convert(1, "CLP", "USD"); ok {
		t.Error("CLP converted without a rate")
	}

	if _, ok := (Rates{}).Convert(1, "USD", "USD"); ok {
		t.Error("the zero value converts")
	}
}
