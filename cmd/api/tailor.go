package main

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/tailor"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// init sets the CV tailoring hook (F22), in its own file like the CV part's. Tailoring needs the rank part's allowance
// count, so it is only built with it.
func init() {
	newTailorPart = func(base Base, shared airun.Shared, rank airun.RankPart) (httpapi.TailorService, error) {
		used, ok := rank.(tailor.Allowance)
		if !ok {
			return nil, errors.New("tailor: the rank part does not count the allowance")
		}

		answer, err := tailor.AnswerSchema()
		if err != nil {
			return nil, fmt.Errorf("tailor: %w", err)
		}

		// The same time budget as the CV read: the api function's timeout less the margins, with one retry inside it.
		_, budget := httpapi.CVTimeouts(base.Config.APITimeout)

		return &tailor.Service{
			Shared:       shared,
			Jobs:         base.Jobs,
			Used:         used,
			Queries:      base.Queries,
			Pool:         base.Pool,
			Policy:       limitsPolicy(base.Config),
			Validator:    base.Validator,
			AnswerSchema: answer,
			Log:          slog.Default(),
			Now:          time.Now,
			Total:        budget,
			Attempt:      base.Config.AICallTimeout,
		}, nil
	}
}
