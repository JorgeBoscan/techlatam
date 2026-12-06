package budgets_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsbudgets "github.com/aws/aws-sdk-go-v2/service/budgets"
	"github.com/aws/aws-sdk-go-v2/service/budgets/types"

	"github.com/JorgeBoscan/techlatam/internal/platform/budgets"
)

const (
	account = "123456789012"
	name    = "tl-prod-budget-10-secretname"
)

type clock struct{ t time.Time }

// emptyClient answers a budget with no calculated spend.
type emptyClient struct{}

// fake is the one DescribeBudget call, with a canned answer.
type fake struct {
	amount, unit string
	err          error
	calls        int
	in           *awsbudgets.DescribeBudgetInput
}

func (f *fake) DescribeBudget(
	_ context.Context, in *awsbudgets.DescribeBudgetInput, _ ...func(*awsbudgets.Options),
) (*awsbudgets.DescribeBudgetOutput, error) {
	f.calls++
	f.in = in
	if f.err != nil {
		return nil, f.err
	}

	return &awsbudgets.DescribeBudgetOutput{Budget: &types.Budget{CalculatedSpend: &types.CalculatedSpend{
		ActualSpend: &types.Spend{Amount: aws.String(f.amount), Unit: aws.String(f.unit)},
	}}}, nil
}

func (c *clock) now() time.Time { return c.t }

func source(f *fake) (*budgets.Source, *clock) {
	c := &clock{t: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	s := budgets.New(f, account, name, time.Hour)
	s.SetClock(c.now)

	return s, c
}

func TestMonthSpendUSD_ParsesTheActualSpendOfTheOneBudget(t *testing.T) {
	f := &fake{amount: "3.4567", unit: "USD"}
	s, _ := source(f)
	got, err := s.MonthSpendUSD(context.Background())
	if err != nil || got != 3.4567 {
		t.Fatalf("MonthSpendUSD = %v, %v; want 3.4567, nil", got, err)
	}
	if aws.ToString(f.in.AccountId) != account || aws.ToString(f.in.BudgetName) != name {
		t.Error("DescribeBudget must name the configured account and budget")
	}
}

func TestMonthSpendUSD_CachesForTheTTL(t *testing.T) {
	f := &fake{amount: "1", unit: "USD"}
	s, c := source(f)
	ctx := context.Background()
	for range 3 {
		if _, err := s.MonthSpendUSD(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if f.calls != 1 {
		t.Fatalf("calls within the ttl = %d, want 1", f.calls)
	}
	f.amount = "2"
	c.t = c.t.Add(time.Hour)
	got, err := s.MonthSpendUSD(ctx)
	if err != nil || got != 2 || f.calls != 2 {
		t.Errorf("after the ttl: %v, %v, %d calls; want 2, nil, 2", got, err, f.calls)
	}
}

// An error is returned (never a stale value), and what it says holds neither the account, the budget nor the
// provider's own text, which can carry either.
func TestMonthSpendUSD_ErrorsCarryNothingSecretAndNoStaleValue(t *testing.T) {
	f := &fake{amount: "1", unit: "USD"}
	s, c := source(f)
	ctx := context.Background()
	if _, err := s.MonthSpendUSD(ctx); err != nil {
		t.Fatal(err)
	}
	f.err = errors.New("AccessDenied for " + account + " budget " + name + " key AKIAEXAMPLE")
	c.t = c.t.Add(2 * time.Hour)
	got, err := s.MonthSpendUSD(ctx)
	if err == nil || got != 0 {
		t.Fatalf("after the ttl with a failing call: %v, %v; want an error and no stale value", got, err)
	}
	for _, bad := range []string{account, name, "AKIA", "AccessDenied"} {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("the error %q contains %q", err, bad)
		}
	}
}

func TestMonthSpendUSD_RefusesWhatIsNotUSD(t *testing.T) {
	for _, tc := range []fake{{amount: "1", unit: "EUR"}, {amount: "abc", unit: "USD"}, {amount: "-1", unit: "USD"}} {
		s, _ := source(&tc)
		if _, err := s.MonthSpendUSD(context.Background()); err == nil {
			t.Errorf("amount %q unit %q: want an error", tc.amount, tc.unit)
		}
	}
}

func TestMonthSpendUSD_AnswerWithoutSpendIsAnError(t *testing.T) {
	s := budgets.New(emptyClient{}, account, name, time.Hour)
	if _, err := s.MonthSpendUSD(context.Background()); err == nil {
		t.Error("a budget with no calculated spend must be an error")
	}
}

func (emptyClient) DescribeBudget(
	context.Context, *awsbudgets.DescribeBudgetInput, ...func(*awsbudgets.Options),
) (*awsbudgets.DescribeBudgetOutput, error) {
	return &awsbudgets.DescribeBudgetOutput{Budget: &types.Budget{}}, nil
}
