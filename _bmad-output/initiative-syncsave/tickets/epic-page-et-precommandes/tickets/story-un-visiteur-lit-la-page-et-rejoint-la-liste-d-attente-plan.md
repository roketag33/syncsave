---
title: "Un visiteur lit la page dans sa langue et rejoint la liste d'attente"
type: feature
ticket: '1'
created: '2026-12-07'
status: blocked
baseline_revision: '505eac3ba64b6fa41a1ad840637c189ee7022498'
route: full
route_source: auto
risk: medium
review: ''
review_source: ''
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - AGENTS.md
warnings: [oversized]
deferred: []
blocked_at: "2026-12-07"
blocked_reason: "matrix test audit failed: no test could run on this PC (Defender ASR rule 01443614-CD74-433A-B99E-2ECDC07BFC25 blocks freshly built executables); run CI after push, then re-dispatch for review"
---

<intent-contract>

## Intent

**Traces:** E01-REQ-01, E01-REQ-02, E01-REQ-03, E01-REQ-04, E01-REQ-05, E01-REQ-06, E01-REQ-07, E01-REQ-08, E01-REQ-09, E01-REQ-10, E01-REQ-11, E01-REQ-12, E01-REQ-13, E01-REQ-14, E01-REQ-15, E01-REQ-16, E01-REQ-17, E01-REQ-31, E01-REQ-32 ; INV-1, INV-2, INV-10, INV-12, INV-13 ; OKR-1

**Problem:** The repository holds no code; the validation gate needs a page in EN/FR/ES where community visitors join a waitlist (OKR-1), served by the Service skeleton later epics extend.

**Approach:** Create the single Go module with the `syncsave-server` binary rendering the landing page server-side (html/template, embedded assets, no JS needed, no Node runtime), Postgres via pgx with numbered SQL migrations applied at startup, an `admin` subcommand, the `i18n/` JSON catalogue with a completeness check, GitHub Actions CI and a dev Compose stack with limits.

## Boundaries & Constraints

**Always:** INV-1 and INV-2 are promised by the page (never-synced block, hero subtitle). INV-10: everything runs in Docker containers, no third-party cloud. INV-12: every Compose service declares `deploy.resources.limits.cpus` and `.memory`, CPU sum <= 1.0. INV-13: every visitor-facing string lives in `i18n/{en,fr,es}/*.json`; French uses "vous", Spanish neutral "tú" (UXQ-1 open, so text stays in the catalogue). Code, identifiers, comments in English. Config via `SYNCSAVE_*` env vars; logs JSON with `ts`, `level`, `msg`, `component`, `request_id`, never the e-mail. Entity ids are UUIDv7. Migrations additive. Binaries build with `CGO_ENABLED=0`. Pin Go 1.27.4 and Postgres 19.0 (image `postgres:19.0-alpine3.24`, embedded test binaries `19.0.0`).

**Never:** no public admin route (AD-19); no e-mail sending code or dependency (E01-REQ-14); no third-party resource (fonts, CDN, analytics, scripts) and no cookie other than the Service's own title-variant cookie; no Nintendo name, logo, font or colour, including the words Nintendo, Switch, GameCube, Wii, Game Boy, Mario, Zelda, Pokémon in rendered pages or the catalogue; no prices, preorder flow or "Précommander" action (story 2, ref 1.2); no production `compose.yaml`, Traefik labels, counters or `admin` counter command (story 3, ref 1.3); no `/v1` JSON API or OpenAPI file. Do not edit PRD, architecture, UX or ticket files. Do not try to run, or work around the blocking of, locally built executables (see Verification).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E01-REQ-01 | three addresses | GET `/en`, `/fr`, `/es` | 200, `<html lang>` matches, text in that language | other segment → 404; GET `/` → 302 to Accept-Language match (en default), query kept |
| E01-REQ-02, E01-REQ-15 | narrative | GET `/fr` | sections hero, problem, steps, safety, devices, never-synced, pricing, faq, footer in that order (`data-section`); never-synced is its own section, outside FAQ | — |
| E01-REQ-03, E01-REQ-04 | title A/B | 1 000 cookie-less visits; then a visit with the returned cookie | each title 400–600 times; returning visitor sees the same title | invalid cookie value → redrawn |
| E01-REQ-05, E01-REQ-10 | community and context | GET `/es?c=Reddit-SD` then valid signup | row with language `es`, variant `a`/`b`, community `reddit-sd` | community normalised to `[a-z0-9_-]{1,64}`, else NULL |
| E01-REQ-06, E01-REQ-11 | signup | valid e-mail, consent checked | one row; response shows survey (3 questions) with visible "Passer" | DB error → 500 page, translated generic error |
| E01-REQ-07 | no consent | valid e-mail, consent unchecked | 422, form re-rendered with consent error, no row | — |
| E01-REQ-08 | invalid e-mail | `abc@` on `/fr` | 422, « Cette adresse ne semble pas valide. », no row | — |
| E01-REQ-09 | duplicate | same e-mail twice (any case) | one row; second request gets the same survey screen | — |
| E01-REQ-12 | survey | answers posted with signup token | answers stored on that row (first write wins) | unknown token → confirmation, nothing written |
| E01-REQ-11, E01-REQ-13 | skip | "Passer" posted | no write, no new row; confirmation | — |
| E01-REQ-13 | confirmation | after survey or skip | « Vous êtes sur la liste », what happens next, share link to `/{lang}`; no other button or form | — |
| E01-REQ-16, E01-REQ-17 | brand and third parties | any rendered page, any language; catalogue values | no forbidden brand word; every `src`/`href` of `link`, `script`, `img` is same-origin; CSP `default-src 'self'` | — |
| E01-REQ-31 | catalogue check | key removed from `es` | check reports the missing key and fails | placeholder mismatch also fails |
| E01-REQ-32 | footer | any page | language links (EN/FR/ES, current marked), legal, privacy, contact | — |
| INV-12 | compose limits | every `deploy/**/compose*.yaml` | each service has CPU and memory limits; CPU sum <= 1.0 | test fails naming the service |

</intent-contract>

## Code Map

Greenfield: no Go code, no CI, no Compose file exist at `505eac3`. Create, per the arch-spine Monorepo section:

- `go.mod` -- module `github.com/roketag33/syncsave`, `go 1.27.4`; deps pgx/v5 v5.13.0, google/uuid v1.6.0, fergusstrange/embedded-postgres v1.34.0 (tests), go.yaml.in/yaml/v3 v3.0.6 (tests).
- `cmd/syncsave-server/main.go` -- subcommands: none or `serve` (HTTP), `admin migrate`, `admin` usage, `healthcheck` (GET local `/healthz`, for distroless Compose healthcheck).
- `internal/server/config/` -- env: `SYNCSAVE_DATABASE_URL` or `SYNCSAVE_DATABASE_URL_FILE` (required), `SYNCSAVE_HTTP_ADDR` (`:8080`), `SYNCSAVE_PUBLIC_URL` (optional, share link base), `SYNCSAVE_CONTACT_EMAIL` (optional).
- `internal/server/store/` -- pgxpool (max 10 conns), `Migrate` (embedded `migrations/NNNN_*.sql`, `schema_migrations`, under `pg_advisory_lock`), `CreateSignup`, `SaveSurvey`; `migrations/0001_waitlist.sql`.
- `internal/server/pgtest/` -- test helper: starts embedded Postgres 19.0.0 once per test binary on a free port, gives each test a fresh migrated database.
- `internal/server/web/` -- routes, middleware (request id, JSON access log, security headers, body limit 16 KiB), language negotiation, title-variant cookie, e-mail validation, handlers; unit tests with a fake store, integration tests on pgtest.
- `i18n/i18n.go` -- embeds `en|fr|es/*.json`; `Load`, `Check`, `T(lang, key, args)`; `{product}` resolved from `product.name`.
- `i18n/{en,fr,es}/common.json`, `landing.json` -- flat stable keys, ICU simple arguments.
- `web/landing/landing.go` -- embeds `templates/` and `static/` (Go embed cannot reach parent dirs, so the embed lives here).
- `web/landing/templates/*.html`, `web/landing/static/styles.css` -- layout, page, survey, confirmation, info pages; DESIGN.md tokens as CSS variables, dark, system fonts.
- `deploy/roketlab/compose.dev.yaml`, `.env.example`, `Dockerfile`, `compose_test.go`.
- `.github/workflows/ci.yml`, `.dockerignore`, `.gitignore` (build outputs).

## Tasks & Acceptance

**Execution:**
- [ ] `go.mod`, `go.sum`, `cmd/syncsave-server/main.go`, `internal/server/config/` -- skeleton, subcommands, config -- tracer bullet first: binary builds and serves `/fr`.
- [ ] `internal/server/store/`, `internal/server/store/migrations/0001_waitlist.sql`, `internal/server/pgtest/` -- schema, migration runner, signup and survey writes, store integration tests -- E01-REQ-06, 09, 10, 12.
- [ ] `i18n/` -- catalogue (EN/FR/ES, UX strings verbatim where EXPERIENCE.md gives them), loader, checker, tests incl. removed-key case -- E01-REQ-31, INV-13.
- [ ] `web/landing/` -- templates and CSS for the 9 sections, waitlist form in the hero, survey, confirmation, legal/privacy/contact pages -- E01-REQ-02, 11, 13, 15, 16, 17, 32.
- [ ] `internal/server/web/` -- handlers and middleware; unit tests for every I/O row without DB; integration tests for E01-REQ-05/06/07/09/10/11/12 on pgtest -- whole matrix.
- [ ] `deploy/roketlab/` -- Dockerfile (golang:1.27.4-alpine3.24 build, `gcr.io/distroless/static-debian13:nonroot` run), compose.dev.yaml (postgres 0.30 CPU / 512M, server 0.40 / 256M, healthchecks, json-file log rotation 10m x3, Postgres `shared_buffers=128MB`, `max_connections=20`, ports bound to 127.0.0.1), `.env.example` with dev-only values, `compose_test.go` -- INV-12.
- [ ] `.github/workflows/ci.yml` -- gofmt check, `go vet`, named "i18n completeness" step, `go test ./...` (embedded Postgres on ubuntu), `CGO_ENABLED=0` build; job 2: `docker compose -f deploy/roketlab/compose.dev.yaml config -q` and `docker build` -- E01-REQ-31.

**Acceptance Criteria:**
- E01-REQ-14: The Service shall contain no e-mail sending code and no SMTP or mail-relay dependency in `go.mod`.
- INV-10: WHEN `compose.dev.yaml` is started, the system shall run the Service and Postgres as containers only, with migrations applied by the binary at startup.
- AD-19: The Service shall expose administration only through `syncsave-server admin`; no HTTP route shall perform administration.
- E01-REQ-31: IF a catalogue key is missing in any language, THEN the CI workflow's i18n step shall fail.

## Implementation Notes

- 2026-12-07, implementing subagent: all seven tasks written (46 files, about 5 700 lines; files as in the Code Map, plus `cmd/syncsave-server/main_test.go`, `internal/server/web/{forms,handlers,lang,logging,middleware,render}.go`, `helpers_test.go`, `integration_test.go`). Pinned: Go 1.27.4 (`go.mod`, `golang:1.27.4-alpine3.24`), Postgres 19.0 (`postgres:19.0-alpine3.24`, embedded `19.0.0`, Linux and Windows binaries checked on Maven Central). CI actions pinned to checkout v7, setup-go v7, cache v6 (latest releases checked).
- Choices where the plan was silent: an all-empty survey writes nothing (like "Passer"); `/fr/` → 301 `/fr`; share link is `SYNCSAVE_PUBLIC_URL` + `/{lang}` (relative when unset), without the community; cookie `Secure` only when the public URL is https; Go `http.CrossOriginProtection` on POST (translated 403) and panic recovery added; Compose dev service names `postgres` and `server` (production names belong to story 3); the conflict-card illustration reuses EXPERIENCE `conflict.*` strings with `{game}`, `{device}`, `{duration}`.
- Copy facts traced to the PRD: 10 versions kept (INV-8), storage providers WebDAV/Nextcloud, Google Drive, Dropbox (PRD scope). `[HYPOTHÈSE : la FAQ et la carte Licence nomment ces fournisseurs ; OQ-25 demande si la page peut décrire le mode stockage]`.
- `[HYPOTHÈSE : la liste d'attente passe par des formulaires HTML, sans route /v1 ; la partie liste d'attente du contrat OpenAPI attend la première route /v1]`.
- Surprise: an IT-managed Defender ASR rule (01443614-CD74-433A-B99E-2ECDC07BFC25) blocks every freshly built executable on this PC, `go test` binaries included; running the tests through another runtime was refused as circumventing it. No test has run locally; `gofmt`, `go vet ./...` (type-checks tests), both `CGO_ENABLED=0` builds, `go mod verify` and `go mod tidy -diff` pass.
- Notes left with `tickets.py note`: story 3 (ref 1.3) — `/healthz` still public, only `compose.dev.yaml` exists, production `compose.yaml` to create; story 2 (ref 1.2) — no « Précommander » action yet, prices show `pricing.pending`.
- Step 3 matrix test audit: every matrix row has covering tests (`internal/server/web/web_test.go`, `integration_test.go`, `internal/server/store/store_test.go`, `i18n/i18n_test.go`, `deploy/roketlab/compose_test.go`), but none ran, so the audit fails and the run halts before review.

## Plan Change Log

## Review Triage Log

## Design Notes

- Form posts, no JS: `POST /{lang}/waitlist` (email, consent, hidden `variant`, hidden `c`) renders the survey directly on success or duplicate (survey token in a hidden field, never in a URL); `POST /{lang}/waitlist/survey` with `skip` button → confirmation without write, else answers → confirmation. AD-22 allows translated text on the page, so no `/v1` endpoint now [HYPOTHÈSE : la partie liste d'attente du contrat OpenAPI attend la première route `/v1`].
- Table `waitlist_signups`: `id uuid` (v7, from Go), `email text`, unique index on `lower(email)`, `language` check en/fr/es, `title_variant` check a/b, `community text null`, `consent_at`, `created_at timestamptz` (Service clock), `survey_token text unique` (128-bit random hex), `survey_devices text[]`, `survey_emulators text[]`, `survey_source text`, `survey_answered_at`. Insert with `ON CONFLICT ((lower(email))) DO NOTHING`, then read the existing token.
- Title variant cookie `syncsave_title` (`a`/`b`, HttpOnly, SameSite=Lax, 90 days), drawn with crypto randomness; the community is not stored in a cookie: it travels in `?c=`, the hidden field and the language links.
- Survey options as stable codes: devices `windows_pc, linux_pc, steam_deck, linux_handheld, android_handheld, mac, other`; emulators `retroarch, dolphin, pcsx2, ppsspp, duckstation, other` (no Switch emulator named: UXQ-2); source free text <= 200 chars. Unknown codes dropped.
- E-mail valid when trimmed length <= 254, `net/mail.ParseAddress` yields the same bare address, and the domain has an inner dot. Stored as entered (trimmed).
- Copy: hero titles, subtitle, problem line, ECR-02 error, ECR-05 title from EXPERIENCE.md verbatim; other copy written in the voice rules (calm, factual, short). Pricing shows « Prix en attente » for licence and yearly hosted option, plus free trial. FAQ via `<details>`: storage location (avoid "vos sauvegardes restent chez vous", OQ-25), offline, emulators (« liste publiée avant le lancement »), open source, Android, refund (« publiée avec les prix »). Legal/privacy/contact pages state only known facts; contact shows `SYNCSAVE_CONTACT_EMAIL` when set.

## Verification

This PC has no Docker, no WSL, no local Postgres, and an IT-managed Microsoft Defender ASR rule (01443614-CD74-433A-B99E-2ECDC07BFC25, low-prevalence executables) blocks every freshly built executable, including `go test` binaries. Do not run them and do not work around the rule; tests run in CI.

**Commands:**
- `gofmt -l .` -- expected: no output.
- `go vet ./...` -- expected: exit 0 (type-checks test files too).
- `CGO_ENABLED=0 go build ./...` and `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o NUL ./cmd/syncsave-server` -- expected: exit 0.
- `go mod verify` -- expected: all modules verified.
- `go test ./...` -- expected in CI: all pass; locally blocked by the ASR rule.

**Manual checks (if no CLI):**
- Read the CI workflow: i18n step, tests, build, compose config and docker build jobs present.
- Story Verify with `compose.dev.yaml` (`/fr?c=test`, signup, skip, row with `fr`, variant, `test`): not runnable here; covered by the integration tests in CI.

## Auto Run Result

Status: blocked
Blocking condition: matrix test audit failed: no test could run on this PC (Defender ASR rule 01443614-CD74-433A-B99E-2ECDC07BFC25 blocks freshly built executables); run CI after push, then re-dispatch for review

- Implementation commit: `fa2d026f55a186df0c7facdc3a4f08989f12c8ae` (all seven tasks; baseline `505eac3ba64b6fa41a1ad840637c189ee7022498`).
- Passed locally: `gofmt -l .` (empty), `go vet ./...`, `CGO_ENABLED=0 go build ./...`, `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/syncsave-server`, `go mod verify`, `go mod tidy -diff`.
- Not run: `go test ./...` (unit, embedded-Postgres integration, i18n completeness, Compose limits), the local smoke test, `docker compose config`, `docker build`, and the story Verify with `compose.dev.yaml` (no Docker here). Each matrix row has covering tests; CI on push runs them all.
- Not reached: step 4 review (no review lens ran). Next: push, read the CI result, fix any failure, then re-dispatch this plan; with `status: blocked`, reset it to `in-review` first so the run resumes at review.
- For the user: legal page lacks the publisher's identity; retention period (OQ-15), FR/ES register (UXQ-1), Switch emulators in the FAQ and survey (UXQ-2), storage providers named on the page (OQ-25) remain open in the catalogue.
