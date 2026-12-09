# data-sample

Small, invented versions of the curated data files techlatam loads
(ARCHITECTURE §19). They exist so tests and a local run work without the
private data repository.

The real files are never in this repository. The deploy pipeline checks
the private data repo out to `./data` (gitignored, so private data reaches the
working tree but never version control) and runs `admin load-data ./data`.
Local runs and public CI instead run `admin load-data ./data-sample`.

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

## Settings (`settings/`)

The ingestion settings live in their own folder, validated by
`schemas/data/settings/*.json` (one shared list of attributes, every one optional):

- `settings/global.yaml`: the run limits (`run`), the remote words and
  separators per language (`words`), the attributes every job site and company
  starts from (`defaults`), the admins' emails (`admin_emails`, lowercase, none
  when absent) and the cap on active users (`max_active_users`, no cap when absent).
- `settings/sites/<key>.yaml`: one job site per file (greenhouse, lever, ashby, gem,
  teamtailor, workday, getonbrd, himalayas, remoteok, jobicy): host, kind, rate, attribution (required for a board),
  and any attribute. `company_hosts: true` (teamtailor, workday) means each company's
  `id` names the host its jobs are read from: a career site such as
  `careers.example.com` for Teamtailor, `<tenant>.wd<N>.myworkdayjobs.com/<site>` for Workday.
  `max_pages: N` (a board) walks only its newest N pages and treats them as the whole board (himalayas).
- `settings/companies/*.yaml`: companies, any grouping into files; each file is a list.
  An entry has a `name`, a non-empty `match` list of `{site, id}`, an optional `note`,
  an optional `task_timeout` (at most `10m`; replaces `run.task_timeout` for that
  company, e.g. a big Workday tenant) and any attribute. `X` replaces the lower layers' list; `add_X` appends to it.
  Both in one entry is an error. An empty list `[]` is "present and empty".

The sample is invented: `dev-admin@example.test` and the companies are not real.

### Moving from the old layout

| Old | New |
|---|---|
| `sources/limits.yaml` `run` block | `settings/global.yaml` `run`, same fields and bounds |
| `sources/limits.yaml` `sources[]` entry (key, kind, host, rate, attribution) | `settings/sites/<key>.yaml`, one file per entry |
| `sources/limits.yaml` `sources[].enabled` | the `enabled` attribute in the site file (absent means on) |
| `companies/seed.yaml` entry `source` + `board` | `match: [{site: <source>, id: <board>}]` in a `settings/companies/*.yaml` entry |
| `companies/seed.yaml` `note` | `note` (`discovered_via` and `latam_jobs` are dropped) |
| source name `getonboard` | `getonbrd` |

`prod.tfvars` no longer belongs in the data repository. `companies/seed.yaml` and
`sources/limits.yaml` are gone: they are no longer read or valid.

Only `.yaml` files are data. The validator and the refresh ignore, without reading them, every
path with a dot-prefixed folder or file name (`.git`, `.github`, `.claude`, `.editorconfig`) and every
file that is not `.yaml` (`README.md`, `AGENTS.md`, `LICENSE`, ...). A `.yaml` file with no schema is an error, and so is a `.yml` or `.YAML` file outside a dot-folder (use `.yaml`).
