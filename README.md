# Axiom

Go HTTP tools for Alcovia’s assistant. Requires Go 1.22+ and the supplied `data/` folder. No external dependencies or credentials.

**Run** `go run .` from the repository root. Axiom listens on `127.0.0.1:8080` (override with `PORT`). **Test** with `go test ./...`. For coverage use `go test "-coverpkg=./internal/..." -cover ./...`. For concurrency use `go test -race ./...` on a supported toolchain.

`GET /tools` lists eight tools and their argument schemas. For example, POST this JSON to `/tools/list_sessions`.

```json
{"caller_id":"P001","role":"parent","args":{"student_id":"ST001","status":"upcoming"}}
```

Read `ok` and `data` or `error` on HTTP 200. Malformed envelopes and routing errors use 4xx. Storage failures use 500. The app authenticates the caller. Keep the unauthenticated test endpoint `POST /reset` private. It restores the schedule and clears the log and quotas.

## Findings and decisions

- **Privacy.** Teens see themselves. Parent and coach links must agree both ways. Unknown and inaccessible records get identical denials to prevent discovery. Name searches ignore case and outer spaces, returning both Aaravs for C02. Only family summaries are exposed, with blanks as null. S010’s prompt injection and S012’s private note stay out.
- **Records.** Progress ranges include both dates. Normalize day-first dates and lowercase source IDs. Requests require exact IDs. Empty lists are valid. ST015 has no roadmap (`not_found`). Limited phrase matching checks the latest explicit milestone evidence. A denial wins same-day ties. Disputed completion (ST002, L057) requires clarification.
- **Time.** Use `meta.json` (21 Dec 2026, 10 AM IST). Count S057 once and treat S006 as past. History preserves S068, but upcoming requests require confirmation during the 30 Dec–3 Jan closure.
- **Policy.** FAQ search (512 characters) matches supported topics against current answers (F017, F018). Unfamiliar wording may miss matches. Internal answers are coach-only. All authorized roles can move active students’ future scheduled sessions. Require 12 hours’ notice on both starts. Reject unchanged times, closures and overlaps with recorded student or mentor bookings. Assume a one-year booking horizon from now. Later dates require coach confirmation. Paused students retain reads and support.
- **Actions.** Allow three successful changes per student per IST action month across callers, including repeat moves. Start at zero. One process replays private `actions_log.jsonl`. If replay fails, inspect the reported line before restarting. Escalations reject placeholder details. Tasks and feedback stay local.
