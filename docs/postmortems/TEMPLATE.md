# Postmortem: <short title>

Copy this file to `docs/postmortems/YYYY-MM-DD-<slug>.md`. Blameless: describe what the system and the process did, never who. **Put no CV text, contact details, user identifiers or private settings values in a postmortem**; it is published in the repository.

- **Date (UTC):**
- **Environment:** dev / prod
- **Status:** draft / final
- **Authors:**

## Summary
Two or three sentences: what failed, for how long, how it was fixed.

## Impact
- **Who** was affected, and how many.
- **What** they could not do, or got wrong.
- **How long** (start to recovery).
- **Error budget spent**, per objective in `docs/SLO.md` (SLO 1 on time, SLO 2 latency, SLO 3 sources failing): in days, hours or runs, and what is left.

## Timeline (UTC)
Mark the three that matter: **detection**, **mitigation**, **recovery**.

| Time | Event | Marker |
|---|---|---|
| | | |

Time to detect: . Time to mitigate: . Time to recover: .

## Root cause and trigger
What was wrong underneath, and what set it off. Say "the process allowed" rather than naming a person.

## Detection
What fired and how it reached us (alarm email, dashboard, trace, user report). What should have fired and did not.

## What worked
Things that made it better or faster. Keep them; they are easy to lose.

## What didn't
Things that slowed detection, mitigation or recovery, or made it worse.

## Where we got lucky
What could have made it worse and did not.

## Follow-up actions

| Action | Owner | Due date | Tracking link |
|---|---|---|---|
| | | | |

## Lessons
One short paragraph: what we now believe that we did not before, and what we will do differently.
