---
title: "8.2 — Un joueur synchronise par son Google Drive"
type: feature
ticket: '2'
created: '2026-12-22'
status: in-progress
baseline_revision: '5d35bee953072e256e4ad1895d471064733761c3'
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
  - _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/tickets/story-un-joueur-synchronise-par-son-google-drive.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E08-REQ-43, E08-REQ-45, E08-REQ-46, E08-REQ-47, E08-REQ-48, E08-REQ-49, E08-REQ-50, E08-REQ-51, E08-REQ-52, E08-REQ-53, E08-REQ-54, E08-REQ-55, E08-REQ-56, E08-REQ-57, E08-REQ-58, E08-REQ-59, E08-REQ-60, E08-REQ-61, E08-REQ-62, E08-REQ-63, E08-REQ-64 ; OKR-3, OKR-5 ; INV-3, INV-8, INV-9, INV-11, INV-13, INV-15, INV-16, INV-20

**Problem:** Le joueur ne peut garder ses sauvegardes que dans un WebDAV. Le Démon et l'élagage du Service appellent `webdav.Store` en direct.

**Approach:** Une interface commune des stockages du joueur, un client Google Drive v3 conforme à `BlobStore`, et un chemin OAuth tenu par le Service, qui ne remet aux Appareils qu'un jeton d'accès court.

## Boundaries & Constraints

**Always:** INV-3 (Version locale intacte tant que le stockage refuse), INV-8, INV-9, INV-11, INV-13, INV-15, INV-16 (durée du jeton en temps monotone), INV-20. WebDAV et Nextcloud marchent comme avant. Migration additive.

**Never:** Dropbox (8.5) ; portée plus large que `drive.file` ; sélecteur de fichiers Google ; déplacement de blobs ; déconnexion sans remplaçant ; appel réel à Google ; jeton de rafraîchissement donné à un Appareil.

## I/O & Edge-Case Matrix

La section Verification de la story fait foi, ligne par ligne.

</intent-contract>

## Code Map

- `internal/client/blobtargets/blobtargets.go` -- interface commune `Store` (blob.Store + Upload + Test), erreurs et codes, repris de `webdav`
- `internal/client/blobtargets/gdrive/` -- client Google Drive ; `gdrivetest/` faux OAuth et faux Drive v3
- `internal/server/storageoauth/` -- client OAuth de Google du Service : adresse d'accord, code, rafraîchissement
- `internal/server/store/migrations/0017_google_drive_storage.sql` -- genre `google_drive`, nom affiché
- `internal/server/web/storage_google.go`, `internal/server/api/storage.go`, `internal/server/api/prune.go`
- `internal/client/daemon/storage.go`, `storage_google.go`, `export.go` ; `cmd/syncsave/storage.go`
- `apps/desktop/src/components/Onboarding.tsx`, `SettingsView.tsx`

## Tasks & Acceptance

**Execution:**
- [ ] `internal/client/blobtargets/` -- interface commune ; Démon et élagage la prennent
- [ ] `internal/client/blobtargets/gdrive/` -- client et faux serveurs (E08-REQ-46, 55, 56, 58)
- [ ] `internal/server/storageoauth/`, `config`, migration -- (E08-REQ-43, 47, 49, 52, 53)
- [ ] `internal/server/web/` -- connexion, retour, confidentialité (E08-REQ-48, 50, 51, 59, 64)
- [ ] `internal/server/api/` -- jeton court, genres proposés, élagage (E08-REQ-45, 57)
- [ ] `internal/client/daemon/`, `cmd/syncsave/` -- (E08-REQ-54, 60, 61, 62)
- [ ] `apps/desktop/` -- (E08-REQ-47, 62)
- [ ] `internal/e2e/` -- bout en bout, secrets cherchés partout (E08-REQ-63)

**Acceptance Criteria:** les exigences E08-REQ-43 à 64 de la story, contrôlées par son tableau Verification.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

- La ligne `storage_connections` garde ses colonnes. Pour Google : `url` vaut `https://drive.google.com/`, `username` l'identifiant stable du compte (`permissionId`), `account_label` l'adresse e-mail affichée. Les contrôles « même stockage » (commits, changement refusé, archive enregistrée sous verrou) marchent alors sans cas particulier.
- Le jeton de rafraîchissement est scellé avec des données liées différentes de celles d'un mot de passe : une image plus ancienne, après un retour en arrière, ne peut pas l'ouvrir et donc jamais l'envoyer à un Appareil.
- Le Démon garde le jeton dans `state.json` et son échéance en mémoire seulement, en temps monotone. Après un redémarrage l'échéance est inconnue : il en demande un autre au Service et ne se sert de l'ancien que si le Service ne répond pas.

## Verification

**Commands:**
- `gofmt -l .` ; `go vet ./...` ; `GOOS=windows go vet ./...` ; `go build ./...` ; `go mod tidy -diff` -- vides
- `npm test`, `npm run lint`, `npm run generate` dans `apps/desktop` -- verts, client commité à jour
- workflow `ci` sur `story-8.2` -- tous les jobs verts
