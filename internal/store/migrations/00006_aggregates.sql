-- M6 — aggregates (ARCHITECTURE §15, §12.2; data-model.md M6).

-- +goose Up
CREATE TABLE metrics_daily (
    date date NOT NULL,
    metric text NOT NULL,
    value numeric NOT NULL,
    PRIMARY KEY (date, metric)
);

CREATE TABLE country_stats (
    date date NOT NULL,
    country text NOT NULL,
    stats_json jsonb NOT NULL,
    PRIMARY KEY (date, country)
);

COMMENT ON TABLE country_stats IS
    'Aggregates only, and PUBLIC (F19 country pages, ARCHITECTURE §12.2). '
    'This table has NO column capable of holding a job title, URL or '
    'summary — that absence is how "no job text on public pages" becomes '
    'a structural guarantee rather than a rendering convention. Do not add '
    'a column here that could hold job-shaped text.';

-- +goose Down
DROP TABLE country_stats;
DROP TABLE metrics_daily;
