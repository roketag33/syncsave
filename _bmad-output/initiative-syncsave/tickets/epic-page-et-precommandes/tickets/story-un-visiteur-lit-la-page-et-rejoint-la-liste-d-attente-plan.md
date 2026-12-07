---
title: "Un visiteur lit la page dans sa langue et rejoint la liste d'attente"
type: feature
ticket: '1'
created: '2026-12-07'
status: built
baseline_revision: '505eac3ba64b6fa41a1ad840637c189ee7022498'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - AGENTS.md
warnings: [oversized]
deferred:
  - summary: >-
      The Compose stack (INV-10 acceptance criterion, story Verify) has never been started, so the distroless image, read_only root, healthcheck subcommand and Postgres 19 volume are unproven together.
    evidence: |-
      Quick lens, 2026-12-07 review pass, verdict maybe-false. CI run 47823584985 only runs `docker compose -f deploy/roketlab/compose.dev.yaml config -q` and `docker build`; the integration tests use embedded Postgres, not the image or Compose. Inspection found no defect (volume at /var/lib/postgresql as Postgres 18+ images expect, healthcheck calls /syncsave-server healthcheck). Settle with `docker compose -f deploy/roketlab/compose.dev.yaml up -d --wait`, then GET /fr?c=test, a signup, "Passer", and a check that the row has language fr, a variant and community test; or add a CI job doing the same.
    location: >-
      deploy/roketlab/compose.dev.yaml
    severity: medium (unverified)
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
- [x] `go.mod`, `go.sum`, `cmd/syncsave-server/main.go`, `internal/server/config/` -- skeleton, subcommands, config -- tracer bullet first: binary builds and serves `/fr`.
- [x] `internal/server/store/`, `internal/server/store/migrations/0001_waitlist.sql`, `internal/server/pgtest/` -- schema, migration runner, signup and survey writes, store integration tests -- E01-REQ-06, 09, 10, 12.
- [x] `i18n/` -- catalogue (EN/FR/ES, UX strings verbatim where EXPERIENCE.md gives them), loader, checker, tests incl. removed-key case -- E01-REQ-31, INV-13.
- [x] `web/landing/` -- templates and CSS for the 9 sections, waitlist form in the hero, survey, confirmation, legal/privacy/contact pages -- E01-REQ-02, 11, 13, 15, 16, 17, 32.
- [x] `internal/server/web/` -- handlers and middleware; unit tests for every I/O row without DB; integration tests for E01-REQ-05/06/07/09/10/11/12 on pgtest -- whole matrix.
- [x] `deploy/roketlab/` -- Dockerfile (golang:1.27.4-alpine3.24 build, `gcr.io/distroless/static-debian13:nonroot` run), compose.dev.yaml (postgres 0.30 CPU / 512M, server 0.40 / 256M, healthchecks, json-file log rotation 10m x3, Postgres `shared_buffers=128MB`, `max_connections=20`, ports bound to 127.0.0.1), `.env.example` with dev-only values, `compose_test.go` -- INV-12.
- [x] `.github/workflows/ci.yml` -- gofmt check, `go vet`, named "i18n completeness" step, `go test ./...` (embedded Postgres on ubuntu), `CGO_ENABLED=0` build; job 2: `docker compose -f deploy/roketlab/compose.dev.yaml config -q` and `docker build` -- E01-REQ-31.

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
- 2026-12-07, CI evidence (resumed run): commit `7f7a2821e2dc58aaeb06f19f2ebc3ba523ca50e0` (implementation `fa2d026f55a186df0c7facdc3a4f08989f12c8ae` plus this plan) was pushed to `main`; GitHub Actions run 47823584985 (workflow `ci`) completed successfully, both jobs. Job "Go checks, tests and build": gofmt, `go vet ./...`, `go mod verify`, i18n completeness step (`ok github.com/roketag33/syncsave/i18n`), `go test -count=1 ./...` -> `ok` for `cmd/syncsave-server`, `deploy/roketlab` (Compose limits), `i18n`, `internal/server/config`, `internal/server/store` (4.458s, embedded Postgres 19.0.0), `internal/server/web` (4.082s, embedded Postgres); `internal/server/pgtest` and `web/landing` have no test files; then `CGO_ENABLED=0 go build ./...` and the linux/amd64 build. Job "Compose config and image build": `docker compose ... config -q` and `docker build` succeeded. 76 test functions, none calls `t.Skip`. The step 3 matrix test audit is satisfied by this CI run: every matrix row's covering tests ran and passed. Status reset from `blocked` to `in-review` with `tickets.py mark 1.1 in-review`; the run resumes at step 4 (review).
- The story Verify with `compose.dev.yaml` (manual Compose smoke test) was not run anywhere: no Docker on this PC, and CI only checks `config -q` and the image build. Not verified locally.
- 2026-12-07, review pass (Quick lens), patches applied in the main session (the step 3 subagent of the earlier run could not be re-engaged): GET `/{lang}/waitlist` and `/{lang}/waitlist/survey` now answer 303 to `/{lang}` with the query kept (new test `TestFormAddressesLeadBackToThePage`); JSON logs of `serve` and `admin migrate` go to stdout per AD-21 (`TestServeAndMigrateNeedTheDatabaseURL` now reads stdout); error pages keep `c` from the posted form or the query; the mobile sticky bar uses `button-secondary` (one primary button per screen); `i18n.Check` comment says a key repeated inside one file is not detected; `.env.example` says the dev password must be URL-safe.
- `[HYPOTHÈSE : le texte de la page Confidentialité (privacy.body_1 à body_4) répond en partie à OQ-15, que l'epic réserve à l'utilisateur : finalités limitées à prévenir du lancement et à savoir quels appareils comptent, aucun service tiers, droits exercés par la page Contact. À valider ou réécrire par l'utilisateur avant la mise en ligne.]`
- `[HYPOTHÈSE : la typographie de la page s'écarte des jetons de DESIGN.md : --text-body 16px (DESIGN 14px), --text-meta 14px (DESIGN 12px), titre du héros 40px au-delà de 768px (DESIGN display 32px), tailles 28px et 18px hors échelle. Gardé parce qu'un champ sous 16px fait zoomer Safari iOS au focus et que la page vise le mobile ; DESIGN.md donne lui-même sa typographie comme proposition. À trancher par l'utilisateur.]`

## Plan Change Log

## Review Triage Log

### 2026-12-07 — Review pass
- verdicts: 15 findings — high 0, medium 2, low 9, false 3, maybe-false 1
- findings:
  - `[medium]` `[patch]` GET on `/{lang}/waitlist` and `/{lang}/waitlist/survey` (the address bar after each post) gave a 404, so a reload, a restored tab or a mobile share of the address led to a dead page — added `handleFormAddress` (303 to `/{lang}`, query kept, unsupported language 404) on both GET routes, plus `TestFormAddressesLeadBackToThePage`.
  - `[low]` `[reject]` A duplicate signup returns the existing row's survey token, so someone who knows a signed-up address can answer that person's survey first — the plan's Design Notes chose to read the existing token; abuse needs a known address and a motive, unlikely in everyday use, and the fix adds a branch and changes covered behaviour (`TestIntegrationDuplicate`).
  - `[low]` `[patch]` `serve` and `admin migrate` wrote JSON logs to stderr while AD-21 says standard output — `run` now passes stdout to both; `TestServeAndMigrateNeedTheDatabaseURL` reads stdout.
  - `[low]` `[patch]` `renderError` built its view without the community, so links on 404/400/403/413/500 pages dropped `?c=` (a re-signup after a 500 lost attribution) — `renderError` takes `c` from an already parsed form, else from the query, normalised; the body is never parsed there.
  - `[false]` `[reject]` Notes added to two other ticket files break "Do not edit ticket files" — the workflow's ticket resolution allows exactly this one channel (`tickets.py note` for something a later ticket of the epic must act on); no code defect.
  - `[medium]` `[patch]` The privacy page copy partly answers OQ-15 (purposes, no third party, rights through Contact), which the epic reserves to the user, without a `[HYPOTHÈSE]` mark — no code change; recorded as `[HYPOTHÈSE]` in Implementation Notes and listed for the user in Auto Run Result.
  - `[low]` `[patch]` CSS variables named after DESIGN.md tokens carry other values (body 16px vs 14px, meta 14px vs 12px, hero 40px vs display 32px, 28px and 18px off-scale), undocumented — values kept (under 16px, iOS Safari zooms on input focus); deviation recorded as `[HYPOTHÈSE]` in Implementation Notes for the user.
  - `[low]` `[patch]` On mobile the hero submit and the sticky CTA bar were both `button-primary` on one screen, against DESIGN.md "un seul bouton principal par écran" — sticky bar link now `button-secondary`; the keyboard-covers-the-form sub-claim was not observed (sticky bar sits at the end of `main`), not acted on.
  - `[false]` `[reject]` Language choice only in the footer breaks EXPERIENCE "Choix de langue toujours visible" — that sentence is item 9, « Pied de page », of the page narrative; the footer on every page carries the EN/FR/ES links (E01-REQ-32); the ECR-01 mock-up is indicative.
  - `[low]` `[patch]` `i18n.Check`'s comment promised duplicate-key detection, but a key repeated inside one file is silently overwritten by `json.Unmarshal` — comment corrected to say only keys defined in two files of one language are detected.
  - `[false]` `[reject]` `render` answers a template failure or unknown page with English plain text, breaking INV-13 — both branches need a programming error (templates parsed at startup and rendered by tests, page names are constants); a loud failure there is correct.
  - `[low]` `[patch]` `compose.dev.yaml` inserts `POSTGRES_PASSWORD` raw into the database URL, so a password with `@:/?#%` breaks it with an unclear error — `.env.example` now says letters, digits, `-` and `_` only.
  - `[maybe-false]` `[defer]` INV-10 criterion and the story Verify are unproven: no job starts the Compose stack — inspection found no defect; would be medium if the stack fails; settle with `docker compose ... up -d --wait` and the Verify flow (deferred list).
  - `[low]` `[reject]` Nothing limits scripted signups (no rate limit, honeypot or trace), which could inflate the OKR-1 count — the intent asks for none; abuse of a niche pre-launch waitlist is unlikely in everyday use and the fix adds new mechanisms; listed for the user under residual risks.
  - `[low]` `[reject]` Plan state inconsistent (tasks unticked, Auto Run Result still `blocked`) — about this plan file, no code defect; Finalize ticks the tasks and rewrites the result.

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
- `go test ./...` -- expected in CI: all pass; locally blocked by the ASR rule. Passed in GitHub Actions run 47823584985 on `7f7a2821e2dc58aaeb06f19f2ebc3ba523ca50e0` (see Implementation Notes); after a review patch, the orchestrator pushes and CI re-runs it.
- `go mod tidy -diff` -- expected: no output.

**Manual checks (if no CLI):**
- Read the CI workflow: i18n step, tests, build, compose config and docker build jobs present.
- Story Verify with `compose.dev.yaml` (`/fr?c=test`, signup, skip, row with `fr`, variant, `test`): not runnable here and not run in CI. The integration tests cover the same flow on embedded Postgres, but not the image or the Compose stack (deferred).

## Auto Run Result

Status: built

- Summary: the `syncsave-server` Go module renders the EN/FR/ES landing page server-side with the title A/B cookie, community tracking, the waitlist form, the 3-question survey with « Passer » and the confirmation; Postgres via pgx with migrations at startup; `admin migrate`; the `i18n/` catalogue with its completeness check; CI; dev Compose stack with limits. Implementation `fa2d026f55a186df0c7facdc3a4f08989f12c8ae` (baseline `505eac3ba64b6fa41a1ad840637c189ee7022498`), resumed after `blocked` once CI run 47823584985 on `7f7a2821e2dc58aaeb06f19f2ebc3ba523ca50e0` passed every test (matrix test audit satisfied by CI).
- Files changed: as in the Code Map (46 files from the implementation). Review patches: `internal/server/web/server.go` and `handlers.go` (GET on form addresses → 303 to the page), `internal/server/web/web_test.go` (test for it), `internal/server/web/render.go` (error pages keep `c`), `cmd/syncsave-server/main.go` and `main_test.go` (logs on stdout, AD-21), `web/landing/templates/page.html` (sticky bar secondary button), `i18n/i18n.go` (Check comment), `deploy/roketlab/.env.example` (URL-safe password note).
- Review (Quick lens only, review pinned to `quick`): 15 findings. Patched 8 (medium 2: form addresses 404, privacy copy marked as hypothesis; low 6: stdout logs, error-page community, sticky-bar button, Check comment, .env note, typography marked as hypothesis). Deferred 1: Compose stack never started (medium, unverified). Rejected 6: duplicate signup reuses the existing survey token (low, plan-chosen, unlikely, fix changes covered behaviour); ticket notes (false, sanctioned `tickets.py note`); language choice in header (false, EXPERIENCE item 9 is the footer); English plain-text render failure (false, needs a programming error); no anti-abuse on signups (low, not in the intent, fix adds mechanisms); plan state inconsistent (low, plan-only, fixed by Finalize).
- Follow-up review recommended: true (first pass, 2 medium patched, 0 high). Unverified risk: the new GET redirect routes and the stdout logging change ship with tests (`TestFormAddressesLeadBackToThePage`, updated `TestServeAndMigrateNeedTheDatabaseURL`) that have not run yet; the CI run after the orchestrator's push must pass.
- Verification: locally after the patches, `gofmt -l .` (empty), `go vet ./...` (type-checks tests), `CGO_ENABLED=0 go build ./...`, the linux/amd64 build, `go mod verify`, `go mod tidy -diff` (empty) all pass. `go test ./...` passed in CI run 47823584985 before the patches; after the patches it is pending the orchestrator's push (blocked locally by the Defender ASR rule, not worked around). The story Verify with `compose.dev.yaml` was not run anywhere (no Docker here).
- Residual risks: Compose stack never started (deferred); nothing limits scripted signups that could inflate the OKR-1 count (decide in story 3 or before launch); duplicate signups receive the existing survey token.
- For the user: privacy page copy (OQ-15, `[HYPOTHÈSE]`), retention period (OQ-15), typography values versus DESIGN.md (`[HYPOTHÈSE]`), legal page lacks the publisher's identity, FR/ES register (UXQ-1), Switch emulators in the FAQ and survey (UXQ-2), storage providers named on the page (OQ-25).
