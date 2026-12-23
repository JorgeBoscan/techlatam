-- Daily exchange rates (v1-59): the ECB reference file, stored as units of each currency per 1 US dollar. Public data,
-- no user link. See internal/fx and ARCHITECTURE §16.

-- name: UpsertFxRate :exec
-- One row per (rate date, currency); a re-run of the same date overwrites it and never duplicates.
INSERT INTO fx_rates (date, currency, usd_rate)
VALUES (@date::date, @currency::text, @usd_rate::float8)
ON CONFLICT (date, currency) DO UPDATE SET usd_rate = EXCLUDED.usd_rate;

-- name: LatestFxRates :many
-- Every rate of the newest stored date.
SELECT date, currency, usd_rate::float8 AS usd_rate
FROM fx_rates
WHERE date = (SELECT max(date) FROM fx_rates);
