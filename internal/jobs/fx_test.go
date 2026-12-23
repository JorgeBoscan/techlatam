package jobs

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

var (
	rateDate = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	today    = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
)

// seedRates stores 5 BRL and 0.9 EUR per US dollar for the rate date and fixes the service's clock.
func (e *env) seedRates() {
	e.t.Helper()

	for code, v := range map[string]float64{"USD": 1, "BRL": 5, "EUR": 0.9} {
		e.exec("INSERT INTO fx_rates (date, currency, usd_rate) VALUES ($1, $2, $3)", rateDate, code, v)
	}

	e.svc.now = func() time.Time { return today }
}

func pay(low, high float64, currency, period string) parse.Salary {
	return parse.Salary{Min: &low, Max: &high, Currency: currency, Period: period, Basis: "gross"}
}

func (e *env) setMinimum(amount float64, currency string) {
	e.t.Helper()

	body, _ := json.Marshal(map[string]any{"min_salary": map[string]any{"amount": amount, "currency": currency}})
	if _, err := e.profile.PutPreferences(context.Background(), e.user, body); err != nil {
		e.t.Fatalf("PutPreferences: %v", err)
	}
}

// fxJobs: 40,000 USD a year; 100,000 BRL a year (20,000 USD); 90,000,000 CLP a year (no rate); no pay at all.
func (e *env) fxJobs() (usdJob, brlJob, clpJob, noPay uuid.UUID) {
	usdJob = e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(40000, 40000, "USD", "year")})
	brlJob = e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(100000, 100000, "BRL", "year")})
	clpJob = e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(9e7, 9e7, "CLP", "year")})
	noPay = e.seed(jobSpec{title: "Senior Backend Engineer"})

	return usdJob, brlJob, clpJob, noPay
}

func sorted(in []uuid.UUID) []uuid.UUID {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })

	return out
}

func TestList_MinSalaryIsYearlyUSD(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	usdJob, brlJob, clpJob, noPay := e.fxJobs()

	// Without stored rates only the USD job can be compared; the BRL job is kept as unknown.
	got := ids(e.list(Query{MinSalary: intp(50000)}))
	if want := sorted([]uuid.UUID{brlJob, clpJob, noPay}); !slices.Equal(sorted(got), want) {
		t.Errorf("no rates: got %v, want %v", got, want)
	}

	e.seedRates()

	got = ids(e.list(Query{MinSalary: intp(30000)}))
	if want := sorted([]uuid.UUID{usdJob, clpJob, noPay}); !slices.Equal(sorted(got), want) {
		t.Errorf("30000 USD: got %v, want the BRL job (20000 USD) hidden: %v", got, want)
	}

	got = ids(e.list(Query{MinSalary: intp(15000)}))
	if len(got) != 4 {
		t.Errorf("15000 USD: got %d jobs, want all 4", len(got))
	}

	e.svc.now = func() time.Time { return today.AddDate(0, 0, 8) } // rates older than fx_max_age_days (7)

	got = ids(e.list(Query{MinSalary: intp(30000)}))
	if want := sorted([]uuid.UUID{usdJob, brlJob, clpJob, noPay}); !slices.Equal(sorted(got), want) {
		t.Errorf("stale rates: got %v, want the BRL job kept again: %v", got, want)
	}
}

func TestList_SortSalaryIsYearlyHighInUSD(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	e.seedRates()

	small := e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(40000, 40000, "USD", "year")})
	big := e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(300000, 300000, "BRL", "year")}) // 60,000 USD
	clp := e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(9e7, 9e7, "CLP", "year")})

	if got := ids(e.list(Query{Sort: SortSalary})); !slices.Equal(got, []uuid.UUID{big, small, clp}) {
		t.Errorf("salary sort = %v, want [big small clp] = [%v %v %v]", got, big, small, clp)
	}
}

func TestGet_ConvertedSalary(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	e.seedRates()

	usdJob := e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(3000.4, 4000.6, "USD", "month")})
	brlJob := e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(1, 2, "BRL", "month")})
	clpJob := e.seed(jobSpec{title: "Senior Backend Engineer", salary: pay(1, 2, "CLP", "month")})
	noPay := e.seed(jobSpec{title: "Senior Backend Engineer"})

	get := func(id uuid.UUID) Item {
		t.Helper()

		it, err := e.svc.Get(context.Background(), e.user, id, "")
		if err != nil {
			t.Fatalf("Get: %v", err)
		}

		return it
	}

	if get(usdJob).Converted != nil {
		t.Error("converted without a profile minimum")
	}

	e.setMinimum(15000, "BRL")

	c := get(usdJob).Converted
	if c == nil || c.Currency != "BRL" || *c.Min != 15002 || *c.Max != 20003 || c.Period != "month" ||
		!c.RateDate.Equal(rateDate) {
		t.Fatalf("converted = %+v, want BRL 15002-20003 per month at 2026-12-22", c)
	}

	if get(brlJob).Converted != nil {
		t.Error("converted when the job is already in the user's currency")
	}

	if get(clpJob).Converted != nil {
		t.Error("converted for a currency with no rate")
	}

	if get(noPay).Converted != nil {
		t.Error("converted for a job with no pay")
	}

	e.setMinimum(1, "CLP")

	if get(usdJob).Converted != nil {
		t.Error("converted into a currency with no rate")
	}

	e.setMinimum(15000, "BRL")

	for _, it := range e.list(Query{}).Items {
		if it.Converted != nil {
			t.Errorf("a list item carries a converted salary: %+v", it.Converted)
		}
	}

	e.svc.now = func() time.Time { return today.AddDate(0, 0, 8) }

	if get(usdJob).Converted != nil {
		t.Error("converted with stale rates")
	}
}
