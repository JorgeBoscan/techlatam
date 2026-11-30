-- M4 — companies and jobs (ARCHITECTURE §15, §6; data-model.md M4).

-- +goose Up
CREATE TABLE companies (
    id uuid PRIMARY KEY,
    name text NOT NULL,
    source text NOT NULL,
    board text NOT NULL,
    status text NOT NULL DEFAULT 'discovered'
        CHECK (status IN ('discovered', 'active', 'disabled')),
    discovered_via text,
    note text,
    last_ok_at timestamptz
);

COMMENT ON TABLE companies IS
    'Loaded from companies/seed.yaml (C-008). Snapshot fields in the seed '
    'file (e.g. latam_jobs) are informational and ignored by the loader '
    '(ARCHITECTURE §15) — they have no column here.';

CREATE TABLE jobs (
    id uuid PRIMARY KEY,
    company_id uuid REFERENCES companies (id),
    source text NOT NULL,
    external_id text,
    -- UNIQUE is what makes F3's "each job appears once even if found in
    -- two sources" enforceable in the database, not only in dedup code.
    url text NOT NULL UNIQUE,
    title text,
    summary text,
    content_hash text,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    posted_at timestamptz,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    missed_runs int NOT NULL DEFAULT 0,
    closed_at timestamptz
);

COMMENT ON COLUMN jobs.url IS
    'UNIQUE: the database, not only dedup code, enforces that the same '
    'posting cannot appear twice even if seen from two sources (F3).';

-- For the Today list (data-model.md M4 [added]).
CREATE INDEX jobs_status_posted_at_idx ON jobs (status, posted_at DESC);

COMMENT ON COLUMN jobs.status IS
    'open -> closed only (ARCHITECTURE §5). A closed posting that '
    'reappears is a new row, because url is unique.';

CREATE TABLE job_features (
    -- One row per job; job_id is the primary key (not a surrogate id).
    job_id uuid PRIMARY KEY REFERENCES jobs (id) ON DELETE CASCADE,
    features_json jsonb,
    eligibility_json jsonb,
    sources_json jsonb NOT NULL,
    rules_version text,
    parsed_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON COLUMN job_features.sources_json IS
    'Where the source.v1 object(s) for this job live (schemas/source.v1.json) '
    '— the attribution contract every job-shaped payload must carry '
    '(ARCHITECTURE §4, §11, FR-008/FR-009).';

-- +goose Down
DROP TABLE job_features;
DROP TABLE jobs;
DROP TABLE companies;
