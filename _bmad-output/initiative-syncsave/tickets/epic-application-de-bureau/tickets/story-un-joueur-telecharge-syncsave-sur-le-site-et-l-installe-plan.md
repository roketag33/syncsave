---
title: "Un joueur télécharge SyncSave sur le site et l'installe"
type: feature
ticket: '7'
created: '2026-12-22'
status: in-progress
baseline_revision: 'c6e2b6ed35b12aeff7923ff8d9f039d333351397'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-un-joueur-telecharge-syncsave-sur-le-site-et-l-installe.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/distribution/manifest.md
  - contracts/openapi/syncsave-v1.yaml
  - deploy/roketlab/compose.yaml
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E04-REQ-108, E04-REQ-109, E04-REQ-110, E04-REQ-111, E04-REQ-112, E04-REQ-113, E04-REQ-114, E04-REQ-115, E04-REQ-116, E04-REQ-117, E04-REQ-118, E04-REQ-119, E04-REQ-120, E04-REQ-121, E04-REQ-122, E04-REQ-123, E04-REQ-124 ; INV-9, INV-13, INV-16

**Problem:** Aucun joueur ne peut obtenir SyncSave, et un Démon installé refuserait tout manifeste qui nomme un genre de fichier qu'il ne connaît pas : le premier fichier Android bloquerait toutes les mises à jour.

**Approach:** Une page `/{lang}/download` rendue par le Service, qui ne montre que ce qu'un manifeste à la signature valide nomme et que le dossier publié contient ; un lecteur de manifeste tolérant aux genres et cibles inconnus de forme valide, et un outil de signature qui reste strict.

## Boundaries & Constraints

**Always:** INV-9 : un genre inconnu n'est pas un refus, un refus reste signalé ; INV-13 : trois langues complètes ; INV-16 : aucune date affichée ni comparée. Signature vérifiée avant toute lecture du manifeste. Présence et taille des fichiers seulement, jamais de SHA-256 calculé par requête. Tests verts que la liste de clés embarquées soit vide ou non.

**Never:** changer l'enveloppe, son préfixe, l'ordre des contrôles ou les deux routes `/v1/releases` ; accepter un champ JSON inconnu ; nommer une marque Nintendo ou un émulateur Switch ; construire la chaîne de publication ou toucher aux clés (4.8) ; signer l'installateur Windows (OQ-24).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-108 | trois langues | `/en/download`, `/fr/download`, `/es/download` ; `/download` | 200, texte de la langue, aucun script ; `/download` mène à la langue du visiteur | langue inconnue : 404 |
| E04-REQ-109, 110, 111 | version publiée | manifeste signé par la clé de test, quatre plateformes | version, quatre liens qui rendent les octets annoncés, tailles lisibles, SHA-256, étapes | aucune |
| E04-REQ-112 | plateforme absente | aucun fichier `muos` | plateforme muOS non proposée, les autres restent | aucune |
| E04-REQ-113 | fichier absent ou tronqué | fichier nommé mais absent, puis plus court | plateforme non proposée, 200 | avertissement au journal |
| E04-REQ-114 | rien de valide | dossier vide, signature fausse, clé inconnue, aucune clé | « aucune version disponible », lien vers la liste d'attente, aucun lien de fichier | code du refus au journal |
| E04-REQ-115, 116 | première version | installateur Windows publié | conseil de copie, explication SmartScreen | aucune |
| E04-REQ-117, 118 | non annoncée | variable absente, vide ou `false` | `noindex` ; aucun lien dans les autres pages | autre valeur : le Service ne démarre pas |
| E04-REQ-119, 120 | annoncée | `SYNCSAVE_DOWNLOAD_PUBLIC=true` | lien dans l'accueil, pas de `noindex` | aucune |
| E04-REQ-121 | plugin Decky | `sign --file decky:linux-amd64:…` | signé, vérifié, servi | aucune |
| E04-REQ-122 | genre inconnu | manifeste signé plus récent, avec `android` / `android-arm64` | mise à jour installée ; seulement des genres inconnus : `update_no_file` | aucune |
| E04-REQ-123 | forme invalide | genre ou cible vide, en majuscules, de 33 caractères | `update_invalid_manifest` | rien n'est installé |
| E04-REQ-124 | outil strict | `sign` avec un genre ou une cible inconnus | code 1, rien d'écrit | message avec le genre |

</intent-contract>

## Code Map

- `internal/core/releasesign/releasesign.go` -- `Manifest.Validate` (lecteur), `Canonical`/`Sign` (signature), listes `kinds` et `targets`.
- `cmd/release-tool/main.go` -- `sign` valide avant de lire les binaires ; aide.
- `internal/server/releases/releases.go` -- `Dir`, `readManifest`, `openRegular` : à réutiliser pour lister sans lire les binaires.
- `internal/server/web/{server.go,render.go,buy.go}`, `web/landing/templates/{layout,page}.html` -- routes, `view`, gabarits ; `buy.go` : modèle de la redirection `/buy`.
- `internal/server/config/config.go`, `cmd/syncsave-server/main.go` -- variables et branchement.
- `internal/client/daemon/update*.go`, `internal/client/localapi/localapi.go` -- chemin de mise à jour du client, à relire.
- `contracts/distribution/manifest.md`, `contracts/openapi/syncsave-v1.yaml` -- contrats ; un changement du second demande `npm run generate` dans `apps/desktop`.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/core/releasesign/*`, `cmd/release-tool/*` -- genre `decky`, lecteur tolérant, signature stricte, tests -- REQ-121 à 124
- [ ] `internal/server/releases/*` -- `Dir.Published` : manifeste vérifié et fichiers présents à la bonne taille, tests -- REQ-109, 113, 114
- [ ] `internal/server/web/*`, `web/landing/*`, `i18n/*` -- page, lien d'accueil, `noindex`, textes, tests -- REQ-108 à 120
- [ ] `internal/server/config/*`, `cmd/syncsave-server/main.go`, `deploy/roketlab/{compose.yaml,compose.dev.yaml,.env.example,compose_test.go,README.md}` -- `SYNCSAVE_DOWNLOAD_PUBLIC` -- REQ-117
- [ ] `internal/client/daemon/*_test.go`, `internal/e2e/*` -- Démon et genre inconnu ; page et liens de bout en bout -- REQ-110, 122
- [ ] `contracts/*`, `apps/desktop/src/api/generated/*` -- contrats et client régénéré -- REQ-121, 122
- [ ] relecture critique du chemin de mise à jour du client -- ce que la première version fige

**Acceptance Criteria:**
- E04-REQ-108: WHEN a visitor opens `/{lang}/download`, the page shall answer 200 in that language without any script.
- E04-REQ-110: WHEN a visitor follows a link of the page, the Service shall answer the bytes whose size and SHA-256 the page shows.
- E04-REQ-122: WHEN a signed manifest also names an unknown kind, the Daemon shall install the file of its own kind.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

- `Manifest.Validate` juge la forme seulement (lecteur) ; `ValidateKnown` y ajoute les genres et cibles connus, et `Canonical`, donc `Sign`, passe par lui. Un seul endroit décide de chaque règle.
- La page reçoit `web.Download{Source, Public}` ; `Source` est une interface que remplit `releases.Dir` avec ses clés, donc les tests injectent leur clé et la liste du dépôt peut être vide ou non.

## Verification

**Commands:**
- `gofmt -l .`, `go vet ./...` (linux, windows), `go build ./...`, `go mod tidy -diff` -- expected: aucun écart
- `gh workflow run ci --ref story-4.7` -- expected: tous les jobs verts (les tests ne tournent pas sur ce poste)

**Manual checks (if no CLI):**
- Différé : installer depuis la page sur un Windows, un Linux, un Steam Deck et une console muOS réels.
