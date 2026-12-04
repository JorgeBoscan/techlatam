# data-sample

Small, invented versions of the eight curated data files TechLatam loads
(ARCHITECTURE §19). They exist so tests and a local run work without the
private data repository, `techlatam-data`.

The real files are never in this repository. The deploy pipeline checks
`techlatam-data` out to `./data` (gitignored, so private data reaches the
working tree but never version control) and runs `admin load-data ./data`.
Local runs and public CI instead set `DATA_DIR=./data-sample` (`.env.example`
default) and load these files.

Every file here is minimal but exercises every field its schema requires
(`schemas/data/**`), and contains no real company, person or data from the
private repository (C-008).

Data validation (`internal/datafile`) checks more than the schemas: every rule
pattern in `parsing/rules.yaml` must compile, a `work_mode` output must be
`remote`, `hybrid` or `onsite`, and `geo/regions.yaml` must define `LATAM` and
`worldwide`, with worldwide including every LATAM country. Its error messages
name the file and the entry number or YAML line, never the file's contents.

`parsing/rules.yaml` also carries the location words, as data and not as code:
- `location_exclusion` (except, not, sin, menos): the text after a match is the
  excluded part. RE2 has no lookaround and `\b` is ASCII only. The older words
  (except, excluding, excepto, excluyendo, exceto, excluindo) use `\b`, so
  they are not safe beside accented letters. The newer ones (not, sin, menos)
  are wrapped in the start/end of the text or one character that is not a
  letter, digit or mark, on each side; they can't match inside another word,
  also beside accented letters. Their matches include that neighbor
  character (a space, a comma, a bracket), and the text after the match is
  exactly the excluded part.
- `location_remote` (remoto, remota) and `location_separator` (o in Spanish,
  ou in Portuguese; never e): the sample patterns are plain words, and `o`
  matches inside any word that has an o. The neighbor check is done by the code, not by
  the pattern: a match counts only when neither neighbor is a Unicode letter,
  digit or mark, so the `o` in "Mexico" is never a separator.

`geo/aliases.yaml` maps `Anywhere` to `worldwide`; no alias may turn a US
state code (in any letter case) into a country.
