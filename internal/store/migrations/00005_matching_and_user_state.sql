-- M5 — matching and per-user state (ARCHITECTURE §15, §10; data-model.md M5).

-- +goose Up
CREATE TABLE user_jobs (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    job_id uuid NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    score int CHECK (score BETWEEN 0 AND 100),
    breakdown_json jsonb,
    confidence text,
    why text,
    -- NOT constrained with a CHECK. Deliberately: F9's applications board
    -- (Saved / Applied / Interview / Offer / Closed) and its discard
    -- reasons are the matching mission's design, not this one's. An
    -- immutable guessed CHECK would box that mission in under C-007. Do
    -- not "fix" this by adding a CHECK — see data-model.md §5 and
    -- ARCHITECTURE §5, which flag this as intentional.
    status text,
    discard_reason text,
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- A user's ranked view of a shared job: one row per (user, job)
    -- (data-model.md M5 [added — §15 lists the columns, not the key]).
    PRIMARY KEY (user_id, job_id)
);

COMMENT ON COLUMN user_jobs.status IS
    'Deliberately unconstrained text, no CHECK: F9 (applications board) '
    'owns this value set and is not designed yet. Do not add a CHECK here.';

CREATE TABLE added_jobs (
    id uuid PRIMARY KEY,
    -- Private to one user (F18). NOT NULL and CASCADE: every row belongs
    -- to exactly one account and disappears when that account is deleted.
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    url text NOT NULL,
    site_domain text,
    company text,
    title text,
    location_text text,
    salary_text text,
    notes text,
    features_json jsonb,
    eligibility_json jsonb,
    -- Same reasoning as user_jobs.status: no CHECK, F9's design owns it.
    status text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE added_jobs IS
    'Kept as a separate table from jobs ON PURPOSE, so no shared query can '
    'reach it (F18). Three invariants, carried as schema and comment here '
    'and as tests elsewhere: (1) user_id is NOT NULL and every query on '
    'this table must filter on it; (2) the stored url is never fetched by '
    'any server code (ARCHITECTURE §16, SSRF); (3) rows are deleted with '
    'the account (ON DELETE CASCADE above). There is NO foreign key to '
    'jobs — an added job is not a shared job — and there must never be a '
    'view that unions this table with jobs: that union is exactly the '
    'privacy leak this separate table exists to prevent. Do not add one.';

CREATE TABLE job_reports (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    job_id uuid NOT NULL REFERENCES jobs (id),
    problem text NOT NULL,
    note text,
    parsed_snapshot_json jsonb,
    status text,
    created_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz
);

-- +goose Down
DROP TABLE job_reports;
DROP TABLE added_jobs;
DROP TABLE user_jobs;
