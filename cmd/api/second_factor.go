package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// secondFactorOption turns on the admin second factor. The sealing key comes from ADMIN_TOTP_KEY (local) or from the
// SSM parameter ADMIN_TOTP_KEY_PARAMETER (AWS), read once at startup: a key that cannot be read or is the wrong length
// stops the API, so the admin area is never served without a factor. No error carries the key or the parameter value.
func secondFactorOption(
	ctx context.Context, cfg *config.Config, pool *pgxpool.Pool, readParameter parameterReader,
) (httpapi.ServerOption, error) {
	raw := cfg.AdminTOTPKey

	if raw == "" {
		if cfg.AdminTOTPKeyParameter == "" {
			return nil, errors.New("the admin second-factor key is not configured")
		}

		var err error
		if raw, err = readParameter(ctx, cfg.AdminTOTPKeyParameter); err != nil {
			return nil, fmt.Errorf("admin second-factor key: parameter %s could not be read", cfg.AdminTOTPKeyParameter)
		}
	}

	key, err := config.ParseAdminTOTPKey(raw)
	if err != nil {
		return nil, fmt.Errorf("admin second-factor key: %w", err)
	}

	svc, err := auth.NewSecondFactor(pool, key)
	if err != nil {
		return nil, fmt.Errorf("admin second-factor key: %w", err)
	}

	return httpapi.WithSecondFactor(svc), nil
}
