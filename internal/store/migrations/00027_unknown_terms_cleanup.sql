-- M27 -- one-off cleanup of the review queue (v1-04): the junk skill terms and work-mode words that earlier runs
-- recorded in unknown_terms and that the fixed ingestion no longer records.
--
-- Expand-safe: rows are deleted from one table, nothing is altered. The queue is rebuilt by later runs (the parser and
-- rules versions change in the same release, so every stored job is read again), and a real term that was deleted
-- by mistake would only be counted again.
--
-- The lists below are a one-off copy of the v1-04 skill_term_ignore data (data-sample/parsing/rules.yaml: equal
-- opportunity words, CSS and HTML words, the example customers) and of the work-mode words of the same file. They are
-- spelled out because a migration cannot read data files. Junk that turns up later is stopped at ingestion (the
-- markup check, the ignore rules in the data repository, the company's own name), never added here.

-- +goose Up

-- Skill terms: markup left in an item ("p> <p>&nbsp", "li&amp") or a word the ignore list names. An "&" with a
-- single letter after it ("at&t") is not markup, the same shape the ingestion check uses.
DELETE FROM unknown_terms
WHERE kind = 'skill'
  AND (
      term ~ '[<>]'
      OR term ~ '&(#[0-9]+|[a-z]{2,});?'
      OR term = ANY (ARRAY[
          -- equal opportunity wording (en, es, pt, with and without accents)
          'race', 'color', 'colour', 'creed', 'religion', 'sex', 'national origin', 'sexual orientation',
          'gender identity', 'gender expression', 'age', 'disability', 'marital status', 'pregnancy',
          'veteran status', 'genetic information',
          'raza', 'religión', 'sexo', 'origen nacional', 'orientación sexual', 'orientacion sexual', 'edad',
          'discapacidad',
          'raça', 'raca', 'cor', 'religião', 'religiao', 'origem nacional', 'orientação sexual', 'orientacao sexual',
          'idade', 'deficiência', 'deficiencia',
          -- CSS and HTML words, and the entity names an escaped tag leaves
          'sans-serif', 'serif', 'arial', 'helvetica', 'span', 'li', 'ul', 'em', 'div', 'strong', 'nbsp', 'amp', 'lt',
          'gt', 'quot',
          -- customers named in one posting's example list
          'bayer', 'rivian', 'unilever', 'mastercard'
      ])
  );

-- Locations that are only a work-mode word ("Hybrid"): wording about the job, not a place.
DELETE FROM unknown_terms
WHERE kind = 'location'
  AND lower(term) = ANY (ARRAY[
      'hybrid', 'híbrido', 'híbrida', 'hibrido', 'hibrida',
      'remote', 'fully remote', 'remoto', 'remota', 'totalmente remoto', 'trabajo remoto', 'trabalho remoto',
      'presencial', 'onsite', 'on-site', 'in-office', 'in office'
  ]);

-- +goose Down
-- Nothing to restore: the deleted rows were junk with counts that later runs rebuild for the real terms. The step
-- is a no-op so that goose can still go down past this version.
SELECT 1;
