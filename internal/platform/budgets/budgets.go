// Package budgets reads this month's AWS spend from the one configured AWS budget (docs/ARCHITECTURE.md §16, AGENTS.md
// exception 4). It makes one read-only DescribeBudget call, free of charge, on a budget fixed by configuration and
// never by a request. Only this package imports the Budgets SDK.
package budgets

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awsbudgets "github.com/aws/aws-sdk-go-v2/service/budgets"
	"github.com/aws/aws-sdk-go-v2/service/budgets/types"
)

// callTimeout limits one DescribeBudget call.
const callTimeout = 5 * time.Second

// region is where AWS Budgets lives: it is a global service whose only endpoint is in us-east-1.
const region = "us-east-1"

// ErrUnavailable is all an error says. The provider's own error is dropped, because its text can name the account,
// the budget or a credential, and the metrics service logs what it is given.
var ErrUnavailable = errors.New("budgets: this month's spend is unavailable")

// DescribeBudgetAPI is the one call used; tests pass a fake.
type DescribeBudgetAPI interface {
	DescribeBudget(
		ctx context.Context, in *awsbudgets.DescribeBudgetInput, opts ...func(*awsbudgets.Options),
	) (*awsbudgets.DescribeBudgetOutput, error)
}

// Source is this month's actual AWS spend in USD, cached for ttl.
type Source struct {
	client            DescribeBudgetAPI
	accountID, budget string
	ttl               time.Duration
	now               func() time.Time

	mu      sync.Mutex
	value   float64
	fetched time.Time
	have    bool
}

// New wraps client for the one account and budget. New's ttl is how long a fetched value is served.
func New(client DescribeBudgetAPI, accountID, budgetName string, ttl time.Duration) *Source {
	return &Source{client: client, accountID: accountID, budget: budgetName, ttl: ttl, now: time.Now}
}

// NewAWS builds the production source (the default AWS credential chain, i.e. the Lambda role). Building the
// client makes no network call.
func NewAWS(ctx context.Context, accountID, budgetName string, ttl time.Duration) (*Source, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("budgets: load AWS configuration: %w", err)
	}

	return New(awsbudgets.NewFromConfig(cfg), accountID, budgetName, ttl), nil
}

// MonthSpendUSD is the budget's actual spend for the current month. A value is served from the cache while it is
// younger than the ttl; after that, or when the call fails, no old value is returned.
func (s *Source) MonthSpendUSD(ctx context.Context) (float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.have && s.now().Sub(s.fetched) < s.ttl {
		return s.value, nil
	}
	s.have = false

	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	out, err := s.client.DescribeBudget(ctx, &awsbudgets.DescribeBudgetInput{
		AccountId: &s.accountID, BudgetName: &s.budget,
	})
	if err != nil {
		return 0, ErrUnavailable
	}

	v, ok := actualUSD(out)
	if !ok {
		return 0, ErrUnavailable
	}
	s.value, s.fetched, s.have = v, s.now(), true

	return v, nil
}

// actualUSD is the budget's actual spend, only if it is a non-negative USD amount.
func actualUSD(out *awsbudgets.DescribeBudgetOutput) (float64, bool) {
	spend := actualSpend(out)
	if spend == nil || spend.Unit == nil || *spend.Unit != "USD" || spend.Amount == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(*spend.Amount, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false
	}

	return v, true
}

func actualSpend(out *awsbudgets.DescribeBudgetOutput) *types.Spend {
	if out == nil || out.Budget == nil || out.Budget.CalculatedSpend == nil {
		return nil
	}

	return out.Budget.CalculatedSpend.ActualSpend
}
