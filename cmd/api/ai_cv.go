package main

import (
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/cvread"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// init sets the CV-reading hook (the CV part of the AI run). It is the one sanctioned use of init here: it keeps this
// file apart from the ranking part's, which sets its own hook in its own file.
func init() {
	newCVPart = func(base Base, shared airun.Shared) (airun.CVPart, error) {
		_, budget := httpapi.CVTimeouts(base.Config.APITimeout)

		return &cvread.Service{
			Shared:    shared,
			Profiles:  base.Profiles,
			Policy:    limitsPolicy(base.Config), // an admin has no CV cooldown (ARCHITECTURE §16, FR-008)
			Contents:  base.Queries,
			Validator: base.Validator,
			// The same lists the profile write checks against, told to the model in the system instructions (v1-58).
			Vocabulary: base.Vocabulary,
			Now:        time.Now,
			Total:      budget,
		}, nil
	}
}
