# TechLatam — Decision log

Non-obvious decisions, newest last. Add a row for every new one (see `AGENTS.md`).

| Date | Decision | Reason |
|---|---|---|
| 2026-11-27 | Source policy as in PRD §8; terms reviewed that day | Use only sources whose terms allow it |
| 2026-11-27 | MCP-first; no server-side AI except F12 | Keep cost near zero; the user's own AI does the reasoning |
| 2026-11-27 | Deterministic parsing, eligibility and ranking | Explainable, testable, no AI cost |
| 2026-11-27 | Neon (Postgres, free plan) instead of RDS | RDS would cost ~US$12–15/month on its own |
| 2026-11-27 | Local first; AWS deployed last via Terraform | US$0 while building; AWS isolated behind interfaces |
| 2026-11-27 | Public code, private curated data | Showcase the engine without giving away the data |
| 2026-11-27 | Domain `techlatam.dev` at Porkbun | Cheapest renewal; DNS on Route 53 |
| 2026-11-27 | Spec Kitty 4.x (release candidate, pinned exact version) for spec-driven, parallel work | Worktrees, work-package lanes and review gates built in; upgrades done deliberately between features |
| 2026-11-28 | Public country pages with aggregate numbers only, rebuilt daily (F19) | Search traffic without republishing the sources' listings |
| 2026-11-28 | OpenAPI + JSON Schema as source of truth; generated Go and TS types | One contract for API, MCP, web and tests |
| 2026-11-28 | Backward-compatible migrations, run before code deploys | Zero-downtime deploys on Lambda; safe rollbacks |
| 2026-11-28 | `dev` and `prod` in one AWS account, separate state and prefixes; Neon branches | Isolation without a second account's overhead |
| 2026-11-28 | Standard `AGENTS.md` per repo (project rules first, shared conventions section copied between repos); decision log in `docs/DECISIONS.md` | Follows the AGENTS.md convention, so every coding tool finds the project rules in one file |
| 2026-11-28 | Two roles (user, admin) via a Cognito group; admin only through MFA web sessions, never personal tokens; admin actions audited | Least privilege; MCP clients can't escalate |
| 2026-11-28 | 1–5 star service review after the AI ranking, private to admins | Feedback at a moment of value, without public testimonials |
| 2026-11-28 | Website CV upload inside the monthly AI run: structured output (profile + CV content without personal fields + contact block), scrubber, CV discarded | Site users need CV-based ranking without the service storing CVs or contact details |
| 2026-11-28 | Contact details kept only in the user's browser; tailored CV files generated client-side | The finished CV with contact details never exists on the server |
| 2026-11-28 | Separate consents per purpose; CV statistics opt-in with groups of at least 20 | Valid consent under Ley 19.628/21.719; no one can be singled out |
| 2026-11-28 | Privacy center: every data right self-service; export and delete in v0 | No manual processes; legal deadlines met by design |
| 2026-11-28 | Ley 21.719 in force 2027-10-15 (Ley 21.855, published 2026-11-23); Ley 19.628 applies now | Postponed by law; design to 21.719 from day one anyway |
| 2026-11-28 | License FSL-1.1-ALv2 | Blocks competing products while allowing any other use; each version opens up as Apache 2.0 after two years |
| 2026-11-28 | Agent tooling: nested AGENTS.md, docs index, architecture skill, log-reader subagent, gotestsum, RTK hook (no tests/lint); CodeGraph enabled after the v0 release | Smaller context per session without lossy compression; measure before adding a code index |
| 2026-11-28 | English default; automatic language from browser, then country (CloudFront header); explicit choice saved in localStorage or account settings | Right language on first visit without location permission or third-party geolocation; SEO-safe URLs |
| 2026-11-28 | Light and dark themes, following the system by default; override saved like the language | User comfort; same storage rules everywhere |
| 2026-11-28 | Responsive web app is mandatory (360 px to desktop), tested at phone and desktop sizes in CI | Many users will check jobs on their phones |
| 2026-11-28 | English, Spanish and Portuguese (Brazilian) all in v0, including legal pages and country pages; CI fails on missing translation keys | Brazil is the largest tech market in the region; adding a language later means retrofitting every page |
| 2026-11-28 | All website colors live only in `web/src/styles/colors.css` as semantic variables for both themes; color literals anywhere else fail CI (Stylelint, ESLint, `check:colors`), with no way to disable the rule | One place to change the palette; both themes stay consistent and contrast-checked |
| 2026-11-28 | When the cost kill switch pauses the service, account settings, data export and account deletion stay available (allowlisted API routes, low reserved concurrency); the maintenance page keeps a header with only working options | Data rights must never pause, and users should be able to manage or leave their account during an outage |
| 2026-11-29 | AWS region split: `us-east-2` for regional services (Cognito, SSM, Lambda, SES), `us-east-1` only for ACM/CloudFront/Route 53/WAF | The account is on the "Sign up for AWS (new)" path, where an AWS-managed SCP (`UsEast1Partitional`) denies all regional services in `us-east-1`; `us-east-2` is the project's selected region |
