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
