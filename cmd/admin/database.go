package main

import (
	"context"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
)

// readParameter fetches a decrypted parameter store value; tests replace it.
var readParameter = secrets.ReadParameter

// connect loads the settings a command needs plus the database address, from
// DATABASE_URL (local) or DATABASE_URL_PARAMETER (AWS, read from the parameter
// store) the same way cmd/api does, and opens the pool. A non-zero code is the
// exit code after the message has been printed; no message carries the address.
func connect(ctx context.Context, keys ...string) (cfg *config.Config, pool *pgxpool.Pool, closePool func(), code int) {
	cfg, err := config.Load(append([]string{config.DatabaseSource}, keys...)...)
	if err != nil {
		say(stderr, "admin: %v", err)
		return nil, nil, nil, exitFailed
	}
	if cfg.DatabaseURLParameter != "" {
		value, readErr := readParameter(ctx, cfg.DatabaseURLParameter)
		if readErr != nil {
			say(stderr, "admin: the database address could not be read from the parameter store")
			return nil, nil, nil, exitFailed
		}
		if err = cfg.SetDatabaseURL(value); err != nil {
			say(stderr, "admin: the database address in the parameter store is not valid")
			return nil, nil, nil, exitFailed
		}
	}
	pool, closePool, err = db.New(ctx, cfg)
	if err != nil {
		say(stderr, "admin: %v", err)
		return nil, nil, nil, exitFailed
	}
	return cfg, pool, closePool, exitOK
}

// namedAddress returns a database address that exactly one of two names gives: urlKey (the address itself) or paramKey
// (the name of a parameter store entry holding it). It is connect's rule for two addresses at once, with the same
// checks (config.SetDatabaseURL). A non-zero code is the exit code after the message has been printed; no message
// carries the address, the parameter's value or the reader's error. usedKey is the name that supplied the address.
func namedAddress(ctx context.Context, urlKey, paramKey string) (address, usedKey string, code int) {
	raw, param := strings.TrimSpace(os.Getenv(urlKey)), strings.TrimSpace(os.Getenv(paramKey))
	if (raw == "") == (param == "") {
		say(stderr, "admin: set exactly one of %s or %s", urlKey, paramKey)
		return "", "", exitUsageError
	}

	used := urlKey
	if param != "" {
		used = paramKey

		value, err := readParameter(ctx, param)
		if err != nil {
			say(stderr, "admin: the address could not be read from the parameter store (%s)", used)
			return "", used, exitFailed
		}

		raw = value
	}

	var cfg config.Config
	if err := cfg.SetDatabaseURL(raw); err != nil {
		say(stderr, "admin: the address in %s is not valid", used)
		return "", used, exitFailed
	}

	return cfg.DatabaseURL, used, exitOK
}
