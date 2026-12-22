---
title: "8.2 — Un joueur synchronise par son Google Drive"
type: feature
ticket: '2'
created: '2026-12-22'
status: built
baseline_revision: '5d35bee953072e256e4ad1895d471064733761c3'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/tickets/story-un-joueur-synchronise-par-son-google-drive.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
warnings: [oversized]
deferred:
  - summary: >-
      Les journaux d'accès de Traefik, s'ils sont activés sur roketlab, notent l'adresse complète du retour de Google, donc le code d'autorisation et le state.
    evidence: |-
      Les journaux de SyncSave n'écrivent que le chemin. Le code ne sert qu'une fois, avec le PKCE et le secret client, et le state est lié à la session. À trancher en regardant la configuration de Traefik, hors du dépôt.
    location: >-
      deploy/roketlab, configuration de Traefik
    severity: low (unverified)
  - summary: >-
      Un lien d'accès à l'espace compte envoyé à quelqu'un d'autre lui fait ouvrir le compte de l'expéditeur, où il pourrait connecter son propre Google Drive.
    evidence: |-
      Vient de la 7.3 (liens d'accès) : la page de confirmation dit déjà d'où vient le lien. Avec la 8.2, l'expéditeur recevrait un accès court aux seuls fichiers créés par SyncSave. Une mention du nom de l'appareil d'origine sur la page de confirmation l'éviterait mieux. Traité par la story 8.6 : un stockage qui garde déjà les sauvegardes d'un autre compte est refusé.
    location: >-
      internal/server/web/account.go, handleAccountOpenPage
    severity: medium (unverified)
  - summary: >-
      Un Appareil qui reçoit une Version que la recherche de Google n'annonce pas encore la montre « pas encore disponible » et attend la synchro suivante.
    evidence: |-
      `playerBlob` lit « absent », donc `fetch_unavailable`, que `retryable` ne relance pas. Aucune perte : rien n'est écrit et la prochaine synchro ou le prochain lancement relit. Le délai réel de la recherche de Google est inconnu ; à mesurer à l'essai avec un vrai compte avant de choisir un nouvel essai automatique.
    location: >-
      internal/client/daemon/prepare.go, fetch
    severity: medium (unverified)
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
- [x] `internal/client/blobtargets/` -- interface commune ; Démon et élagage la prennent
- [x] `internal/client/blobtargets/gdrive/` -- client et faux serveurs (E08-REQ-46, 55, 56, 58)
- [x] `internal/server/storageoauth/`, `config`, migration -- (E08-REQ-43, 47, 49, 52, 53)
- [x] `internal/server/web/` -- connexion, retour, confidentialité (E08-REQ-48, 50, 51, 59, 64)
- [x] `internal/server/api/` -- jeton court, genres proposés, élagage (E08-REQ-45, 57)
- [x] `internal/client/daemon/`, `cmd/syncsave/` -- (E08-REQ-54, 60, 61, 62)
- [x] `apps/desktop/` -- (E08-REQ-47, 62)
- [x] `internal/e2e/` -- bout en bout, secrets cherchés partout (E08-REQ-63)

**Acceptance Criteria:** les exigences E08-REQ-43 à 64 de la story, contrôlées par son tableau Verification.

## Implementation Notes

- Écart demandé par l'invocation : aucun sous-agent. L'implémentation et la revue rapide ont été faites dans la session.
- Les erreurs et les codes communs sont passés de `webdav` à `blobtargets` ; `webdav` les réexporte, ses tests n'ont pas changé.
- `GET /v1/storage/kinds` est une route nouvelle : le bureau et la CLI y lisent si Google Drive est proposé. Un Service plus ancien répond 404, lu comme « non proposé ».
- Un Appareil ne peut pas marquer un stockage OAuth en erreur : seul `invalid_grant`, reçu par le Service, le fait.
- `compose.yaml` prend `/dev/null` comme secret par défaut : la stack démarre sur roketlab sans créer de fichier.
- Un fichier que la recherche de Google n'annonce pas encore est relu par son identifiant, tant que le même client vit.
- Les textes d'aide de la page de présentation (« Google Drive plus tard ») ne changent pas : hors de la story.

## Plan Change Log

## Review Triage Log

### 2026-12-22 — Review pass
- verdicts: 9 findings — high 0, medium 5, low 2, false 1, maybe-false 1
- findings:
  - `[medium]` `[patch]` Une image plus ancienne, après un retour en arrière, aurait pu ouvrir le jeton de rafraîchissement comme un mot de passe et l'envoyer aux Appareils — l'ancien `handleGetStorage` ne regarde pas le genre. Corrigé : données liées distinctes (`OAuthStorageAAD`), testé dans `TestGoogleConnect`.
  - `[medium]` `[patch]` La recherche de Google peut ne pas annoncer un fichier tout juste écrit : l'essai de connexion échouait et laissait un fichier — corrigé par une relecture par identifiant, testé dans `TestSearchLags`.
  - `[medium]` `[patch]` Un jeton court refusé deux fois mettait le stockage en erreur sur l'Appareil sans que l'accès soit retiré — contraire à E08-REQ-52. Corrigé : seul le refus annoncé par le Service compte, sinon échec temporaire.
  - `[medium]` `[patch]` Après une reconnexion sur le web, l'état d'un Appareil sans Version en attente restait « en erreur » — corrigé : `StorageStatus` redemande l'accès au Service.
  - `[medium]` `[patch]` Au bureau, un stockage retiré ou d'un genre inconnu n'affichait que la cause générique — deux textes ajoutés en trois langues (INV-9).
  - `[low]` `[patch]` Un refus du Service (jeton d'Appareil révoqué) pendant la demande d'un jeton court était montré comme « hors ligne » — corrigé : la cause du Service passe.
  - `[false]` `[reject]` La page de retour pourrait rediriger ailleurs (redirection ouverte) — elle ne redirige jamais ; la langue vient d'une liste fermée et le formulaire mène à un chemin fixe du même site (`TestGoogleReturnMalformed`).
  - `[low]` `[defer]` Le code d'autorisation peut entrer dans les journaux d'accès de Traefik — hors du dépôt ; voir `deferred`.
  - `[maybe-false]` `[defer]` Connecter son Google Drive dans le compte d'un autre par un lien d'accès reçu — vient de la 7.3 ; il faudrait vérifier ce que la page de confirmation fait comprendre au joueur ; voir `deferred`.

### 2026-12-22 — Follow-up review pass (indépendante, branche `review-8.2`)
- lentilles jouées par un seul relecteur, sans sous-agent (consigne de l'invocation)
- verdicts: 13 findings — high 1, medium 5, low 4, false 2, maybe-false 1
- findings:
  - `[high]` `[patch]` La recherche de Google peut encore annoncer un fichier tout juste supprimé par l'élagage : le contrôle d'après commit le croyait présent, et la Tête pouvait nommer une archive disparue (INV-8). Un envoi pouvait aussi supprimer son propre fichier au profit d'un fantôme. Corrigé : le fichier de référence est relu par son identifiant avant qu'on s'y fie (`TestSearchListsDeletedFiles`, `TestE2EGoogleSearchBehind`).
  - `[medium]` `[patch]` Chaque opération du Démon ouvre un client neuf, qui oubliait le fichier tout juste écrit : si la recherche tarde, le contrôle d'après commit renvoyait toute l'archive et laissait un doublon. Corrigé : mémoire partagée `gdrive.Written` (`TestWrittenShared`, `TestE2EGoogleSearchBehind`).
  - `[medium]` `[patch]` Stockage en erreur remplacé par un genre inconnu : le Démon demandait une reconnexion au lieu d'une mise à jour (E08-REQ-61), défaut figé chez les joueurs. Corrigé dans l'état, l'envoi, la lecture et la restauration (`TestE2EUnknownStorageKindElsewhere`).
  - `[medium]` `[patch]` Un Appareil qui ne fait que recevoir montrait `fetch_failed` pour un genre inconnu. Corrigé : `behind` avec `storage_kind_unsupported`, contrat local mis à jour (même test).
  - `[medium]` `[patch]` Au bureau, les réglages disaient « reconnectez » pour un genre inconnu. Corrigé, testé dans `settings.test.tsx`.
  - `[medium]` `[patch]` Au bureau, quota plein et stockage muet n'affichaient que la cause générique (INV-9). Deux textes ajoutés en trois langues.
  - `[maybe-false]` `[defer]` Un Appareil qui reçoit avant que la recherche annonce le fichier attend la synchro suivante — voir `deferred`.
  - `[low]` `[reject]` Un envoi altéré dont la suppression échoue aussi (réseau coupé au même instant) laisse un fichier invalide sous la clé, et la Version reste en file (`storage_blob_invalid`). Rien n'est perdu ni validé ; supprimer un fichier trouvé là irait contre « ne jamais supprimer celui d'un autre ».
  - `[low]` `[reject]` Un stockage en erreur fait appeler le Service par `StorageStatus` : réponse plus lente quand il est muet. Borné à 30 s, sans effet sur les sauvegardes.
  - `[low]` `[reject]` Si le stockage passe de Google à WebDAV pendant un envoi et que WebDAV refuse aussitôt l'accès, ce refus n'est pas signalé au Service. Le Démon le montre, et l'élagage le signalera.
  - `[low]` `[reject]` `admin_policy_enforced` (compte Google d'entreprise) est journalisé comme une erreur de configuration du Service. Le joueur voit bien un refus et rien n'est enregistré.
  - `[false]` `[reject]` Accord obtenu d'un autre joueur, ou réponse d'un autre compte glissée à une victime — `state` et PKCE tiennent à la session, et l'adresse de retour ne décide rien.
  - `[false]` `[reject]` Régression WebDAV par l'interface commune — mêmes erreurs, mêmes codes, tests `webdav` inchangés.
- hors de la story : `TestFetchWriteErrorIsLocal` échouait au hasard et a mis `main` au rouge (run 51123489013). Il cherchait dans le journal un nom de dossier à trois chiffres, que l'heure d'une ligne peut contenir. Corrigé sur `main` (b6ca626).
- comparaison avec la revue de l'auteur : ses 6 corrections sont confirmées. Celle de la recherche en retard ne couvrait que l'ajout, dans un même client. Le lien d'accès envoyé à une victime (`deferred`) pèse plus qu'écrit : si la victime garde déjà ses propres sauvegardes SyncSave dans ce Drive, le jeton court les ouvre aussi. À trancher avant d'activer Google Drive, pas avant de publier les clients.

## Design Notes

- La ligne `storage_connections` garde ses colonnes. Pour Google : `url` vaut `https://drive.google.com/`, `username` l'identifiant stable du compte (`permissionId`), `account_label` l'adresse e-mail affichée. Les contrôles « même stockage » (commits, changement refusé, archive enregistrée sous verrou) marchent alors sans cas particulier.
- Le jeton de rafraîchissement est scellé avec des données liées différentes de celles d'un mot de passe : une image plus ancienne, après un retour en arrière, ne peut pas l'ouvrir et donc jamais l'envoyer à un Appareil.
- Le Démon garde le jeton dans `state.json` et son échéance en mémoire seulement, en temps monotone. Après un redémarrage l'échéance est inconnue : il en demande un autre au Service et ne se sert de l'ancien que si le Service ne répond pas.

## Verification

**Commands:**
- `gofmt -l .` ; `go vet ./...` ; `GOOS=windows go vet ./...` ; `go build ./...` ; `go mod tidy -diff` -- vides
- `npm test`, `npm run lint`, `npm run generate` dans `apps/desktop` -- verts, client commité à jour
- workflow `ci` sur `story-8.2` -- tous les jobs verts

## Auto Run Result

Status: built

**Résumé :** le joueur connecte Google Drive depuis l'espace compte, ouvert au besoin par le bureau ou `syncsave storage connect --google`. Le Service garde le jeton de rafraîchissement scellé et remet aux Appareils un jeton court. Le client `gdrive` passe la suite de conformité commune. L'élagage, l'export sans Service et la page de confidentialité suivent.

**Fichiers principaux :**
- `internal/client/blobtargets/` : interface commune ; `gdrive/` : client ; `gdrive/gdrivetest/` : faux Google.
- `internal/server/storageoauth/`, `internal/server/web/storage_google.go`, `cmd/syncsave-server/googlestorage.go` : chemin OAuth.
- `internal/server/api/storage.go`, `internal/server/api/prune.go`, migration `0017` : jeton court, genres proposés, élagage.
- `internal/client/daemon/storage_google.go`, `storage.go`, `export.go`, `cmd/syncsave/storage.go` : Démon et CLI.
- `apps/desktop/src/hooks/useGoogleDrive.ts`, `Onboarding.tsx`, `SettingsView.tsx` : bureau.
- `contracts/`, `i18n/`, `deploy/roketlab/` : contrats, textes, configuration.

**Revue :** 9 constats ; 6 corrigés (5 medium, 1 low), 2 reportés (`deferred`), 1 rejeté (redirection ouverte : la page de retour ne redirige jamais).

**Seconde revue conseillée :** oui (5 corrections medium). Risque précis : aucun essai n'a eu lieu avec le vrai Google ; le délai de sa recherche et la date `createdTime` d'un fichier restent supposés.

**Vérification :** `gofmt`, `go vet` (Linux et Windows), `go build`, `go mod tidy -diff` sans défaut ; vitest du bureau et de Decky verts ; workflow `ci` lancé sur le dernier commit de `story-8.2` (numéro du run dans le rapport de fin) ; un passage précédent, 51116681311, avait déjà ses tests Go verts. Les tests Go ne tournent que dans la CI (poste bloqué par Defender).

**Risques restants :**
- Essai avec l'application Google de l'éditeur et un vrai compte : à faire par l'utilisateur.
- Un Appareil retiré garde son jeton court jusqu'à une heure (hypothèse acceptée dans la story).
- Texte de confidentialité à relire avec les mentions légales (OQ-31).
