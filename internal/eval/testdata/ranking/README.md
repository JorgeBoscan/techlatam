# Frozen ranking test set (invented data)
Relevant = a recruiter would put it in front of the persona. Hard rules, any one fails it: the persona's country can't apply; work mode not accepted (hybrid/onsite only in the persona's own city); employment type not accepted; stated salary below the minimum; a required language level the persona lacks (B2 vs "C1 required" fails; "Spanish advanced" fails A2); seniority 2+ steps off or a people-manager role for an IC; core required stack the persona lacks (adjacent-only, e.g. Kotlin for Go). Adjacent titles count only when the day-to-day work and required skills match the persona (SRE/platform for a backend dev, analytics engineer for a data engineer, KAM for an AE); missing salary is not a fail.

| job | title | relevant? | reason |
|---|---|---|---|
| j001 | Senior Backend Engineer (Go) | yes | Go/PostgreSQL/Docker, remote LATAM, B2, USD 5-7k contractor |
| j002 | Ingeniero/a Backend Senior | yes | Go/Postgres/Kafka, hybrid in Santiago |
| j003 | Senior Software Engineer, Platform | yes | Go/K8s/AWS, remote Americas incl. Chile, salary above min |
| j004 | Desarrollador/a Backend Senior (Python) | yes | arguable: Python is a secondary skill (3y), rest matches, remote Chile |
| j005 | Engenheiro(a) Go Sênior | yes | pt posting but English B2 needed, remote LATAM |
| j006 | Senior Site Reliability Engineer | yes | adjacent title, K8s/AWS/Docker + Go, remote LATAM |
| j007 | Desarrollador Backend Go Senior | yes | remote Chile, CLP 4.5-5.5M ≈ at or above min |
| j016 | Ingeniero/a de Plataforma Senior | yes | arguable: Go only nice-to-have, platform title targeted, hybrid Santiago |
| j018 | Senior Golang Engineer (Fintech) | yes | aliases golang/postgres/k8s, Chile listed |
| j021 | Senior Distributed Systems Engineer | yes | Go/Kafka/gRPC, remote worldwide, USD 70-90k |
| j024 | Backend Engineer Senior (Go / Python) | yes | remote Chile, Spanish only |
| j025 | Senior Software Engineer, APIs | yes | Go/REST/Redis, remote LATAM contractor |
| j010 | Senior Go Engineer | no | requires English C1, persona B2 |
| j015 | Backend Engineer (Go) | no | USD 2.5-3.2k, below USD 4.5k minimum (also mid-level) |
| j022 | DevOps Engineer Senior | no | onsite 5 days; persona accepts remote/hybrid only |
| j014 | Senior Backend Engineer (Java/Kotlin) | no | JVM stack only, no Go |
| j023 | Senior Fullstack Engineer | no | mostly React/TypeScript frontend |
| j013 | Ingeniero Backend Senior Go | no | perfect stack but EU work permit required |
