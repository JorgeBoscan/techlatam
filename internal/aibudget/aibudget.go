// Package aibudget is the global monthly AI budget guard (ARCHITECTURE §16, "Global guards"). F12 and F22 call
// Check before every model call. It takes no user and no role on purpose: the budget applies to everyone, admins
// included, and nothing here can tell them apart.
package aibudget

import (
	"context"
	"errors"
	"fmt"
)

// ErrBudgetSpent means this month's AI spend has reached the monthly budget.
var ErrBudgetSpent = errors.New("aibudget: monthly AI budget spent")

// SpentFunc returns this UTC month's AI spend in USD. store.Queries.AiSpendThisMonth fits.
type SpentFunc func(ctx context.Context) (float64, error)

// Guard compares this month's spend with the monthly budget.
type Guard struct {
	spent     SpentFunc
	budgetUSD float64
}

// New builds a Guard. The budget must be positive: a zero budget is a configuration mistake, not "no AI".
func New(spent SpentFunc, budgetUSD float64) (*Guard, error) {
	if spent == nil {
		return nil, errors.New("aibudget: a spend source is required")
	}

	if budgetUSD <= 0 {
		return nil, fmt.Errorf("aibudget: the monthly budget must be positive, got %v", budgetUSD)
	}

	return &Guard{spent: spent, budgetUSD: budgetUSD}, nil
}

// Check returns ErrBudgetSpent when the spend has reached the budget. A spend that cannot be read is an error
// too, never a pass: the guard fails closed.
func (g *Guard) Check(ctx context.Context) error {
	spent, budget, err := g.Status(ctx)
	if err != nil {
		return err
	}

	if spent >= budget {
		return ErrBudgetSpent
	}

	return nil
}

// Status returns this month's spend and the monthly budget, both in USD.
func (g *Guard) Status(ctx context.Context) (spent, budget float64, err error) {
	spent, err = g.spent(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("aibudget: reading the month's spend: %w", err)
	}

	return spent, g.budgetUSD, nil
}
