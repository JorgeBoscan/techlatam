-- M4 — companies and jobs. Shape proved: INSERT ... RETURNING. Proves
-- generation only, not a feature (C-002).

-- name: CreateJob :one
INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, url, status, first_seen_at;
