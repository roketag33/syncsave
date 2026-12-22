---
title: "Le Cœur Go lit et écrit une sauvegarde par SAF sur un émulateur Android"
type: feature
ticket: '1'
created: '2026-12-22'
status: in-progress
baseline_revision: '2f289bbdd00b52e0caa60d3b96e38a831a222aa9'
route: 'full'
route_source: 'auto'
risk: 'high'
review: 'quick'
review_source: 'pinned'
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/archive/version-format.md
  - internal/core/fsx/fsx.go
  - internal/core/fsx/file.go
  - internal/core/version/version.go
  - internal/core/detect/detect.go
  - .github/workflows/ci.yml
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** INV-1, INV-2, INV-3, INV-7, INV-16

**Problem:** La documentation désigne gomobile et SAF, mais rien ne prouve que l'écriture sûre d'AD-07 tient sur un fournisseur de documents. Les stories 10.3 et 10.4 attendent la réponse.

**Approach:** Faire passer les accès du Cœur aux dossiers de sauvegarde par une interface, écrire en Kotlin un pilote SAF appelé par le lien gomobile, et jouer la même suite de conformité sur le système de fichiers et sur SAF, dans des émulateurs Android de GitHub Actions.

## Boundaries & Constraints

**Always:** INV-1, INV-2 : aucun fichier de la liste de refus ouvert à travers SAF. INV-3 : jamais d'écrasement d'une version locale non envoyée. INV-7 : copie au coffre avant toute écriture. INV-16 : aucune horloge d'appareil dans une décision. Aucune attente d'un test existant ne change. `ci.yml` reste intact, les autres binaires restent en `CGO_ENABLED=0`. Données inventées seulement.

**Never:** application du joueur, compte et appairage (10.3) ; choix des dossiers et catalogue Android (10.4) ; fermeture de l'émulateur dans le parcours (10.2) ; root, accès à tous les fichiers ; exécution locale d'un binaire construit.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| CA-4 | Même arborescence | dossier et fichier seul, noms NFC et NFD | même identifiant par les deux pilotes | aucun |
| CA-5, INV-7 | Écriture | base exacte | Version en place, ancienne au coffre, voisins intacts | aucun |
| CA-6, INV-3 | Changement entre contrôle et échange | l'émulateur écrit avant le renommage | contenu laissé en place | `ErrLocalChanged` |
| CA-7, INV-3 | Coupure | processus tué à chaque moment | ancienne ou nouvelle Version entière après reprise | reprise |
| CA-8 | Nom rendu différent | collision au dernier moment | rien sous un mauvais nom | échec |
| CA-9, INV-2 | Liste de refus | ROM, clé, firmware factices | jamais ouverts | `ErrDeniedInside` si le dossier à échanger en contient |
| CA-11 | Arrêt forcé puis lancement | autre application | `FLAG_STOPPED` vrai puis faux | résultat écrit par version |

</intent-contract>

## Code Map

- `internal/core/savefs/` -- interface `FS`, pilote `Host`, parcours ; `conform/` : suite partagée.
- `internal/core/version/`, `internal/core/fsx/`, `internal/core/detect/` -- passent par `savefs.FS` ; les signatures publiques d'avant restent.
- `mobile/` -- façade liée par gomobile : `Documents` (écrite en Kotlin), `Saves`. `mobile/mobiletest` : la suite, pour l'application d'essai seulement.
- `apps/android/saf/` -- pilote SAF. `apps/android/trial/` : application d'essai et tests instrumentés. `apps/android/providers/` : trois faux fournisseurs.
- `.github/workflows/android.yml`, `apps/android/ci/` -- jobs ; `.github/workflows/ci.yml` ne change pas.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/core/{savefs,version,fsx,detect}` -- interface et pilote du système de fichiers -- CA-3
- [ ] `internal/core/savefs/conform` -- suite de conformité, coupures, suite aléatoire -- CA-4 à CA-7, CA-9
- [ ] `mobile/` -- façade et adaptateur -- CA-1
- [ ] `apps/android/` -- pilote SAF, faux fournisseurs, tests instrumentés -- CA-4 à CA-12
- [ ] `.github/workflows/android.yml` -- AAR, alignement, matrice d'émulateurs -- CA-1, CA-2, CA-13
- [ ] epic, Notes -- décision et effets -- CA-14

**Acceptance Criteria:** les quatorze critères du ticket, repris sans changement ; leur résultat est dans Auto Run Result.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

- Un pilote non natif (`FS.Native() == false`) confie les opérations à un autre programme. Le Cœur relit alors ce qu'il a écrit avant l'échange, garde l'ancien contenu tant que le nouveau n'est pas vu en place, et renomme dans un seul dossier : le voisin d'un fichier seul est un fichier, pas un dossier.
- Une absence n'est affirmée que si le dossier parent a été lu ; sinon la reprise pourrait remettre un vieux dossier par-dessus un dossier illisible.
- Lecture et écriture passent par un descripteur de fichier donné à Go, sans copie par le lien gomobile.

## Verification

**Commands:**
- `gofmt -l .` ; `go vet ./...` ; `GOOS=windows go vet ./...` ; `go mod tidy -diff` ; `CGO_ENABLED=0 go build ./...` -- expected: rien à signaler
- `gh workflow run ci --ref story-10.1` ; `gh workflow run android --ref story-10.1` -- expected: tout vert sur le dernier commit
