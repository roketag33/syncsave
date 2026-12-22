---
title: "Le Cœur Go lit et écrit une sauvegarde par SAF sur un émulateur Android"
type: feature
ticket: '1'
created: '2026-12-22'
status: built
baseline_revision: '2f289bbdd00b52e0caa60d3b96e38a831a222aa9'
route: 'full'
route_source: 'auto'
risk: 'high'
review: 'quick'
review_source: 'pinned'
lenses_ran: [self]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/archive/version-format.md
  - internal/core/fsx/fsx.go
  - internal/core/fsx/file.go
  - internal/core/version/version.go
  - internal/core/detect/detect.go
  - .github/workflows/ci.yml
warnings: [oversized]
deferred:
  - summary: >-
      Un fichier créé par l'émulateur de jeu entre le dernier contrôle et le renommage est remplacé sans signe sur les fournisseurs qui renomment par-dessus.
    evidence: |-
      Prouvé par QuirksTest.renamingMayReplaceAFileCreatedAtTheLastMoment. SAF n'a pas de renommage exclusif ; la même fenêtre existe sur PC. La fermeture établie de l'émulateur la ferme (10.2).
    location: >-
      internal/core/fsx/file.go, ApplyFile
    severity: medium
  - summary: >-
      AGENTS.md ne décrit pas encore le workflow android ni les dossiers mobile/ et apps/android/.
    evidence: |-
      Fichier de contexte d'agent, laissé au coordinateur.
    severity: low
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
- [x] `internal/core/{savefs,version,fsx,detect}` -- interface et pilote du système de fichiers -- CA-3
- [x] `internal/core/savefs/conform` -- suite de conformité, coupures, suite aléatoire -- CA-4 à CA-7, CA-9
- [x] `mobile/` -- façade et adaptateur -- CA-1
- [x] `apps/android/` -- pilote SAF, faux fournisseurs, tests instrumentés -- CA-4 à CA-12
- [x] `.github/workflows/android.yml` -- AAR, alignement, matrice d'émulateurs -- CA-1, CA-2, CA-13
- [x] epic, Notes -- décision et effets -- CA-14

**Acceptance Criteria:** les quatorze critères du ticket, repris sans changement ; leur résultat est dans Auto Run Result.

## Implementation Notes

- `savefs.FS` remplace les appels à `os` dans `version`, `fsx` et `detect`. Les signatures publiques d'avant restent et prennent `Host`. Dans les tests existants, seuls des appels à des fonctions internes ont reçu le pilote ; aucune attente n'a changé.
- `go.mod` : `gomobile` et `gobind` comme outils (révision du 2026-12-10). `x/net` 0.64 vers 0.65 et `x/term` 0.48 vers 0.49 suivent.
- Job Android : une action de préparation remet `/usr/bin`, et son Go 1.26, devant le PATH ; `setup-go` passe donc en dernier.
- Émulateurs : la boîte « ne répond pas » du lanceur couvrait le sélecteur ; elle est masquée.
- La suite de conformité a trouvé une faute pendant la construction : l'archive du coffre, sur le système de fichiers, était renommée par le pilote.
- Implémentation et revue faites dans la session principale, sans sous-agent, à la demande de l'appelant ; la skill en prévoit un.

## Plan Change Log

## Review Triage Log

### 2026-12-22 — Review pass
- verdicts: 6 findings — high 1, medium 3, low 2, false 0, maybe-false 0
- findings:
  - `[high]` `[patch]` Le pilote SAF tenait un renommage pour réussi dès que le nouveau nom existait ; un fichier créé au dernier moment par l'émulateur passait pour le fichier renommé — trouvé par QuirksTest sur les API 30 et 34 ; le pilote compare maintenant l'identifiant du document, et le test est vert partout.
  - `[medium]` `[patch]` Le pilote gardait le client du fournisseur pour toujours, donc le processus de l'émulateur en vie — `SafDocuments` est `AutoCloseable`.
  - `[medium]` `[defer]` Remplacement silencieux d'un fichier créé entre le contrôle et le renommage — limite de SAF, écrite dans l'epic.
  - `[medium]` `[reject]` Un dossier de sauvegarde qui contient un fichier refusé n'est jamais écrit sur Android — choix voulu par le critère 9 : l'échange obligerait à ouvrir ce fichier. Échec visible (`denied_inside`), écrit dans l'epic.
  - `[low]` `[reject]` Deux fichiers dont les noms ne diffèrent que par la casse bloquent l'écriture — refus sûr ; le lever demanderait de connaître le système de fichiers du fournisseur.
  - `[low]` `[defer]` `AGENTS.md` ne mentionne pas le workflow android — fichier de contexte d'agent.

## Design Notes

- Un pilote non natif (`FS.Native() == false`) confie les opérations à un autre programme. Le Cœur relit alors ce qu'il a écrit avant l'échange, garde l'ancien contenu tant que le nouveau n'est pas vu en place, et renomme dans un seul dossier : le voisin d'un fichier seul est un fichier, pas un dossier.
- Une absence n'est affirmée que si le dossier parent a été lu ; sinon la reprise pourrait remettre un vieux dossier par-dessus un dossier illisible.
- Lecture et écriture passent par un descripteur de fichier donné à Go, sans copie par le lien gomobile.

## Verification

**Commands:**
- `gofmt -l .` ; `go vet ./...` ; `GOOS=windows go vet ./...` ; `go mod tidy -diff` ; `CGO_ENABLED=0 go build ./...` -- expected: rien à signaler
- `gh workflow run ci --ref story-10.1` ; `gh workflow run android --ref story-10.1` -- expected: tout vert sur le dernier commit

## Auto Run Result

Status: built

**Résumé :** le Cœur Go lié par gomobile lit et écrit une sauvegarde par SAF, avec l'écriture sûre d'AD-07, sur trois faux fournisseurs et le stockage partagé, des API 30 à 36. Aucun repli n'a servi.

**Critères :** 1 à 14 tenus ; tableau par version et durées dans l'epic, section Résultats du spike 10.1.

**Fichiers :** `internal/core/savefs` (interface, suite), `internal/core/{version,fsx,detect}` (passage par l'interface), `mobile/` (façade), `apps/android/` (pilote, application d'essai, faux fournisseurs, scripts), `.github/workflows/android.yml`, `go.mod`.

**Revue :** 2 correctifs (1 high, 1 medium), 2 reports, 2 rejets, avec leurs raisons ci-dessus. Une seconde revue indépendante est conseillée : celle-ci a été faite par l'auteur. Le risque précis est l'écriture à travers un fournisseur réel, que rien n'a encore exercée.

**Vérification :** run android 51121228034 vert (construction et six émulateurs) sur le dernier commit de code ; run ci 51117470996 vert sur le même code Go. Les deux sont rejoués sur le commit final.

**Risques résiduels :** vrais émulateurs de jeu, exécution `arm64`, coupure de courant, carte SD et durée sur console ne sont pas prouvés ; remplacement silencieux au renommage d'un fichier.
