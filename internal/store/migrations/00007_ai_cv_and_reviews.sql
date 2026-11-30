-- M7 — AI, CV content and reviews (ARCHITECTURE §15, §14; data-model.md M7).
--
-- Privacy invariant across this whole migration (C-009): no column in any
-- of these tables may hold a name, email, phone, address, ID number, date
-- of birth, age, gender, nationality, marital status, photo or profile
-- link, nor raw CV text. `cv_contents.content_json` is constrained by
-- cv_content.v1 (schemas/cv_content.v1.json), whose schema sets
-- `additionalProperties: false` at every level and defines no such field
-- — the prohibition is enforced by that schema plus review, not by this
-- migration alone. The contact.v1 shape (name, email, phone, city, links)
-- exists only for the HTTP response and has NO table here: that absence
-- is a design statement, not an omission. Do not add one.

-- +goose Up
CREATE TABLE ai_rankings (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- First day of the calendar month this ranking covers.
    month date NOT NULL,
    input_job_ids uuid[] NOT NULL,
    output_json jsonb NOT NULL,
    model text NOT NULL,
    vote text CHECK (vote IN ('ai', 'algo') OR vote IS NULL),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE ai_usage (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose text NOT NULL,
    model text NOT NULL,
    input_tokens int,
    output_tokens int,
    -- numeric(10,4): real token cost tracked against the global monthly
    -- AI budget (ARCHITECTURE §14.2) (data-model.md M7 [added type]).
    cost_usd numeric(10, 4),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE cv_contents (
    -- One current cv_content per user; user_id is the primary key.
    user_id uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    content_json jsonb NOT NULL,
    schema_version text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON COLUMN cv_contents.content_json IS
    'Holds cv_content.v1 ONLY (schemas/cv_content.v1.json). That schema has '
    'no personal fields by construction (additionalProperties: false at '
    'every level) — the schema is the privacy guarantee, this column is '
    'not separately constrained. Deleted with the account or when the '
    'ai_run consent is withdrawn (ARCHITECTURE §15).';

CREATE TABLE tailorings (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    job_id uuid REFERENCES jobs (id),
    -- A hash, never the tailored text (F22) (ARCHITECTURE §14.3).
    content_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON COLUMN tailorings.content_hash IS
    'Only a hash of the tailored CV is stored; the tailored text itself is '
    'never persisted (ARCHITECTURE §14.3).';

CREATE TABLE service_reviews (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ai_ranking_id uuid NOT NULL UNIQUE REFERENCES ai_rankings (id) ON DELETE CASCADE,
    stars int NOT NULL CHECK (stars BETWEEN 1 AND 5),
    comment text CHECK (length(comment) <= 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE service_reviews IS
    'One review per AI ranking (UNIQUE ai_ranking_id), editable during the '
    'same month. Shown only to admins (F12) — never published without the '
    'user''s explicit permission. Deleted with the account.';

CREATE TABLE review_prompts (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ai_ranking_id uuid NOT NULL REFERENCES ai_rankings (id) ON DELETE CASCADE,
    dismissed_at timestamptz,
    -- data-model.md M7 [added]: one dismissal state per (user, ranking).
    PRIMARY KEY (user_id, ai_ranking_id)
);

-- +goose Down
DROP TABLE review_prompts;
DROP TABLE service_reviews;
DROP TABLE tailorings;
DROP TABLE cv_contents;
DROP TABLE ai_usage;
DROP TABLE ai_rankings;
