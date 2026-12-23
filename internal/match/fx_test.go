package match_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/fx"
	"github.com/JorgeBoscan/techlatam/internal/match"
)

// testRates: 5 BRL and 900 CLP-less world: only USD, BRL and EUR have a rate.
func testRates() fx.Rates {
	return fx.Rates{
		Date:   time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
		PerUSD: map[string]float64{"USD": 1, "BRL": 5, "EUR": 0.9},
	}
}

func withRates(cfg *match.Config, r fx.Rates) *match.Config {
	c := *cfg
	c.Rates = r

	return &c
}

func salaryState(cfg *match.Config, p match.Profile, j match.Job) string {
	for _, c := range cfg.Rank(p, j).Components {
		if c.Key == match.KeySalary {
			return c.State
		}
	}

	return ""
}

func TestCompareSalary_AcrossCurrencies(t *testing.T) {
	cfg := withRates(loadSample(t), testRates())

	minimum := func(amount float64, currency, basis string) match.Profile {
		p := baseProfile()
		p.MinSalary = &match.Salary{Amount: amount, Currency: currency, Period: "month", Basis: basis}

		return p
	}

	job := func(low, high float64, currency, basis string) match.Job {
		j := baseJob()
		j.Features.Salary = usd(low, high, "month", basis)
		j.Features.Salary.Currency = currency

		return j
	}

	cases := []struct {
		name string
		p    match.Profile
		j    match.Job
		want string
	}{
		// 15,000 BRL a month is 3,000 USD a month at 5 BRL per USD.
		{
			"BRL minimum, USD job above it",
			minimum(15000, "BRL", "gross"),
			job(3000, 4000, "USD", "gross"),
			match.StateYes,
		},
		{
			"BRL minimum, USD range reaching it",
			minimum(15000, "BRL", "gross"),
			job(2000, 4000, "USD", "gross"),
			match.StateNear,
		},
		{
			"BRL minimum, USD job below it",
			minimum(15000, "BRL", "gross"),
			job(1000, 2900, "USD", "gross"),
			match.StateNo,
		},
		{"USD minimum, BRL job", minimum(3000, "USD", "gross"), job(20000, 25000, "BRL", "gross"), match.StateYes},
		{"EUR minimum, USD job", minimum(2700, "EUR", "gross"), job(3000, 3000, "USD", "gross"), match.StateYes},
		{
			"CLP minimum has no rate",
			minimum(3000000, "CLP", "gross"),
			job(3000, 4000, "USD", "gross"),
			match.StateUnknown,
		},
		{"CLP job has no rate", minimum(3000, "USD", "gross"), job(3000, 4000, "CLP", "gross"), match.StateUnknown},
		{"gross minimum, net job", minimum(15000, "BRL", "gross"), job(3000, 4000, "USD", "net"), match.StateUnknown},
		{"unknown basis", minimum(15000, "BRL", "gross"), job(3000, 4000, "USD", "unknown"), match.StateUnknown},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := salaryState(cfg, tc.p, tc.j); got != tc.want {
				t.Errorf("state = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestCompareSalary_NoRatesIsToday(t *testing.T) {
	base := loadSample(t)
	p := baseProfile()
	p.MinSalary = &match.Salary{Amount: 15000, Currency: "BRL", Period: "month", Basis: "gross"}

	j := baseJob()
	j.Features.Salary = usd(3000, 4000, "month", "gross")

	if got := salaryState(base, p, j); got != match.StateUnknown {
		t.Errorf("zero-value Rates: state = %s, want unknown (NFR-004)", got)
	}

	// Same-currency pairs rank the same with and without rates.
	p.MinSalary = minUSD(5000, "month", "gross")

	if !reflect.DeepEqual(base.Rank(p, j), withRates(base, testRates()).Rank(p, j)) {
		t.Error("rates changed a same-currency ranking")
	}
}

func TestCompareSalary_DoesNotMutateTheSharedConfig(t *testing.T) {
	base := loadSample(t)
	_ = withRates(base, testRates())

	if base.Rates.PerUSD != nil {
		t.Error("the shared Config was changed")
	}
}
