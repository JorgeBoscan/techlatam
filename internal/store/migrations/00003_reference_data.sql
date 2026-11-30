-- M3 — curated reference data (ARCHITECTURE §15, §8, §9; data-model.md M3).
--
-- Every table in this migration is loaded from a curated data file, never
-- from code (C-008, ARCHITECTURE §19): `admin load-data` validates and
-- upserts `/data-sample` (local/CI) or the private data repo (deploy) into
-- these tables. This migration creates structure only — it inserts no
-- rows, which keeps it idempotent and keeps curated content out of the
-- code repository. ARCHITECTURE §15 does not spell out columns for most of
-- these tables beyond their names; the columns below are filled in from
-- §8/§9 and data-model.md M3 and are therefore [added] in full.

-- +goose Up
CREATE TABLE gazetteer_countries (
    id uuid PRIMARY KEY,
    iso2 text NOT NULL UNIQUE,
    name_en text NOT NULL,
    name_es text NOT NULL,
    name_pt text NOT NULL,
    -- Slugs for the F19 country-page routes (ARCHITECTURE §12.2), one per
    -- locale because the localized route path can differ from the English
    -- one (e.g. "united-states" vs "estados-unidos").
    slug_en text NOT NULL UNIQUE,
    slug_es text NOT NULL UNIQUE,
    slug_pt text NOT NULL UNIQUE
);

CREATE TABLE gazetteer_cities (
    id uuid PRIMARY KEY,
    country_id uuid NOT NULL REFERENCES gazetteer_countries (id),
    name text NOT NULL,
    metro_area text,
    population int
);

CREATE TABLE regions (
    name text PRIMARY KEY,
    countries text[] NOT NULL
);

CREATE TABLE taxonomy_occupations (
    id uuid PRIMARY KEY,
    name text NOT NULL UNIQUE,
    -- Role family (ARCHITECTURE §9: engineering, data, product, design,
    -- devops/SRE, security, QA, IT, sales, marketing, customer
    -- success/support, operations, finance, people/HR, legal).
    family text NOT NULL
);

CREATE TABLE taxonomy_skills (
    id uuid PRIMARY KEY,
    name text NOT NULL UNIQUE
);

CREATE TABLE taxonomy_aliases (
    id uuid PRIMARY KEY,
    alias text NOT NULL,
    canonical text NOT NULL,
    kind text NOT NULL,
    UNIQUE (alias, kind)
);

CREATE TABLE skill_relations (
    a text NOT NULL,
    b text NOT NULL,
    weight numeric NOT NULL,
    -- Symmetric pairs (e.g. Java <-> Kotlin) are stored once. CHECK (a < b)
    -- means the pair cannot be inserted twice in opposite order
    -- (data-model.md M3 [added]).
    CHECK (a < b),
    PRIMARY KEY (a, b)
);

CREATE TABLE parse_rules (
    id uuid PRIMARY KEY,
    kind text NOT NULL,
    lang text NOT NULL CHECK (lang IN ('en', 'es', 'pt')),
    pattern text NOT NULL,
    output_json jsonb NOT NULL,
    active boolean NOT NULL DEFAULT true
);

CREATE TABLE unknown_terms (
    term text NOT NULL,
    kind text NOT NULL,
    count int NOT NULL DEFAULT 0,
    last_seen_at timestamptz NOT NULL,
    PRIMARY KEY (term, kind)
);

COMMENT ON TABLE unknown_terms IS
    'Runtime findings, not curated data: terms the parser or taxonomy '
    'could not resolve. Stays in the database until promoted by hand via '
    '`admin export-data` (ARCHITECTURE §19).';

CREATE TABLE fx_rates (
    date date NOT NULL,
    currency text NOT NULL,
    usd_rate numeric NOT NULL,
    PRIMARY KEY (date, currency)
);

-- +goose Down
DROP TABLE fx_rates;
DROP TABLE unknown_terms;
DROP TABLE parse_rules;
DROP TABLE skill_relations;
DROP TABLE taxonomy_aliases;
DROP TABLE taxonomy_skills;
DROP TABLE taxonomy_occupations;
DROP TABLE regions;
DROP TABLE gazetteer_cities;
DROP TABLE gazetteer_countries;
