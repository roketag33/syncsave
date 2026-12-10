---
title: "L'application et le Démon s'installent sur Windows et Linux et se mettent à jour par une distribution signée"
type: feature
ticket: '1'
created: '2026-12-09'
status: built
baseline_revision: '2077e3d7d16c0422d71a80c079d363ce6a0dd6bd'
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
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-l-application-et-le-demon-s-installent-sur-windows-et-linux.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - .github/workflows/ci.yml
  - deploy/roketlab/compose.dev.yaml
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - contracts/catalog/signed-catalog.md
warnings: [oversized]
deferred:
  - summary: >-
      Aucune vérification périodique ni proposition dans l'application : une mise à jour ne part que de la ligne de commande ou de l'API locale.
    evidence: |-
      Ops.UpdateCheck et Ops.UpdateApply ne sont appelés que par syncsave update check|apply et POST /v1/update/check|apply ; l'application n'affiche available_version nulle part. Quand vérifier, et s'il faut installer sans geste du joueur, revient au fondateur ; l'écran « À propos » est porté par la story 4.6.
    location: >-
      internal/client/daemon/update.go ; apps/desktop/src
    severity: medium
  - summary: >-
      La clé publique de licence n'est pas encore embarquée ni affichée par syncsave update keys (licence: none).
    evidence: |-
      La paire de licence appartient à la story 7.2, construite en parallèle et absente de cet arbre ; à la fusion, lire sa liste de clés dans cmd/syncsave/update.go et resserrer le contrôle des jobs package-linux et package-windows de ci.yml sur un key_id réel.
    location: >-
      cmd/syncsave/update.go ; .github/workflows/ci.yml
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E04-REQ-23, E04-REQ-24, E04-REQ-25, E04-REQ-26, E04-REQ-27, E04-REQ-28, E04-REQ-29, E04-REQ-30, E04-REQ-31, E04-REQ-32, E04-REQ-33, E04-REQ-34, E04-REQ-35, E04-REQ-36, E04-REQ-37 ; INV-3, INV-9, INV-16

**Problem:** L'application de la 4.4 et le Démon ne s'installent pas encore : pas d'installateur, pas de paquet Linux, pas d'unité systemd, et aucun moyen sûr de livrer une nouvelle version ; E05, E06 et E08 attendent le Démon empaqueté et la distribution signée d'AD-24.

**Approach:** Un manifeste des binaires signé en Ed25519 (clé distincte du catalogue), produit par un outil du fondateur `cmd/release-tool`, servi sans jeton par le Service depuis un dossier en lecture seule, vérifié par le Démon (`syncsave update check|apply`, API locale) avant toute installation ; un installateur NSIS par utilisateur et une AppImage construits par Tauri dans la CI, plus le Démon Linux seul avec son unité systemd utilisateur.

## Boundaries & Constraints

**Always:** INV-3 : une mise à jour s'installe sous le verrou des opérations du Démon (`Ops.mu`), donc jamais pendant un envoi ni une écriture de Sauvegarde, et ne touche ni l'état local ni un dossier de sauvegarde ; la désinstallation garde `%LOCALAPPDATA%\SyncSave`, `$XDG_STATE_HOME/syncsave` et chaque dossier de sauvegarde. INV-9 : un refus de mise à jour est rendu avec un `code` stable (jamais un chemin ni une clé) et listé dans Problèmes par l'application tant qu'il dure. INV-16 : seule la version du manifeste ordonne les versions ; aucune heure d'Appareil, aucune date de fichier. Signature vérifiée avant toute lecture du manifeste ; taille et SHA-256 vérifiées avant toute installation ; un binaire refusé n'est jamais installé et la version en place reste intacte. Sans clé publique de distribution embarquée, aucune requête de mise à jour n'est émise. `CGO_ENABLED=0` et les compilations croisées du job `go` inchangées ; le catalogue garde sa clé et son format (AD-09) ; `compose.dev.yaml` reste valide.

**Never:** aucune clé privée réelle dans le dépôt, sur roketlab ni dans la CI (paires générées en mémoire par les tests, ou à la volée par la CI) ; ne jamais lancer ici `go test`, `go run`, `cargo`, `tauri build` ni un binaire construit (règle Defender) ; pas de module de mise à jour de Tauri (une seule clé, une seule vérification) ; pas de signature de code payante ni d'identité d'éditeur réelle (OQ-24, OQ-31) ; pas de paquets ARM (E06), pas de SteamOS mode Jeu (E05) ; pas d'écran de réglages « démarrage avec la session » (4.6) ; pas d'écran de conflit ni d'historique (4.2) ; pas de mise en route (4.5).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-28 | signer | `release-tool sign` avec une clé de distribution de test, une version, des binaires | enveloppe signée qui s'ouvre avec la clé publique | aucune |
| E04-REQ-29 | clé du catalogue | `release-tool sign` avec une clé listée dans les clés de confiance du catalogue | refus, code de sortie 1, rien d'écrit | message sans chemin de clé |
| E04-REQ-30 | servir | `GET /v1/releases/manifest` et `GET /v1/releases/files/{name}` sans jeton | enveloppe telle que publiée ; binaire nommé par le manifeste | 404 `release_not_found` si rien n'est publié ou nom absent du manifeste |
| E04-REQ-31 | version plus récente | manifeste valide 0.3.0, Démon 0.2.0 | `update check` → `available` ; `apply` → binaire vérifié puis installé | aucune |
| E04-REQ-32 | signature fausse | enveloppe modifiée d'un octet ou signée par une clé inconnue | `refused`, `update_invalid_signature` ou `update_untrusted_key` ; rien de téléchargé | échec listé dans `status.update_failure` |
| E04-REQ-32 | binaire modifié | octet changé dans le binaire servi | `refused`, `update_digest_mismatch` (ou `update_size_mismatch`) ; exécutable en place identique octet pour octet | fichier partiel supprimé |
| E04-REQ-33 | retour en arrière | manifeste valide 0.1.0, Démon 0.2.0 | `refused`, `update_downgrade` | aucune installation |
| E04-REQ-33 | rejeu | manifeste valide de la version installée | `up_to_date`, aucune installation | aucune |
| E04-REQ-34 | sans clé | aucune clé de distribution embarquée | `disabled`, `update_no_trusted_key`, aucune requête au Service | aucune |
| E04-REQ-36 | envoi en cours | `apply` pendant qu'une synchro tient `Ops.mu` | l'installation attend la fin de la synchro | aucune |
| INV-3 | désinstallation | désinstallation silencieuse après une synchro simulée | état local et dossier de sauvegarde toujours présents | test d'installation en CI |

</intent-contract>

## Code Map

- `internal/core/catalogsign/catalogsign.go` -- modèle à suivre (enveloppe base64, préfixe de domaine, `KeySet`, `ParseKeys`, `decodeStrict`, codes stables). Ne pas modifier.
- `catalog/catalog.go`, `catalog/keys.json` -- clés du catalogue embarquées ; `catalogsign.EmbeddedKeys()` les lit. Ne pas modifier.
- `cmd/catalog-tool/{main.go,keyfile_windows.go,keyfile_other.go}` -- `keygen` (refus dans un dépôt Git, DACL Windows, 0600), `readPrivateKey`, `writeAtomic`, `cause` : à recopier pour `cmd/release-tool` (Design Notes). Ne pas modifier.
- `internal/buildinfo/buildinfo.go` -- `Version` posée par `-ldflags -X` ; ajouter `Packaging`.
- `internal/server/api/api.go` (partagé) -- `routes`, `publicRoutes`, `handlers`, `Options`, `server` : ajouts en fin de bloc seulement. `dispatch` répond 503 `sync_disabled` sans blobs, y compris pour les routes publiques : ne pas changer. `handlers.go:extendDeadlines` : allonger les délais pour un binaire.
- `internal/server/api/contract_test.go` + `internal/contracttest` -- chaque route de `api.Routes()` doit figurer dans `contracts/openapi/syncsave-v1.yaml`, et inversement.
- `internal/server/config/config.go` -- variables `SYNCSAVE_*` ; `BlobDir` donne le modèle d'un chemin absolu facultatif.
- `cmd/syncsave-server/main.go` (partagé) -- `serve` construit `api.Options` : ajout d'un champ en fin de littéral.
- `internal/client/daemon/daemon.go` (partagé) -- `Executor` (ajouter en fin « Operations of story 4.1 (update.go) »), `Config` (champs en fin), `Ops` (champs en fin), `New` (défauts en fin). `catalog.go` : modèle d'une requête au Service hors de `o.mu` (`beginCatalogCheck`/`endCatalogCheck`).
- `internal/client/daemon/sync.go` -- `StatusResult`, `Ops.Status` (sous `o.mu`) : ajouter `UpdateFailure` en fin de struct.
- `internal/client/service/service.go` -- `sendWith`, `problemOf`, `maxResponseBytes` ; nouveau fichier `releases.go` pour les deux appels.
- `internal/client/localapi/{localapi.go,client.go}` (partagés) -- table des routes (l. ~88), `mux.HandleFunc`, `s.method`, méthodes du client : ajouts en fin.
- `cmd/syncsave/main.go` (partagé) -- `switch` des commandes (l. ~160-176), `runDaemon` (l. 185) ; nouveau fichier `cmd/syncsave/update.go`.
- `apps/desktop/src-tauri/{tauri.conf.json,src/daemon.rs,src/lib.rs}` -- la coque cherche le Démon à côté de son exécutable (`syncsave`/`syncsave.exe`) : c'est là que Tauri pose un `externalBin`. `bundle.active` reste `false` dans la configuration de base (le job `desktop` ne change pas).
- `apps/desktop/src/model/problems.ts`, `apps/desktop/src/api/generated/*` -- 4.2 travaille en parallèle dans `src/` : ajout localisé seulement (entrée Problèmes de `update_failure`), client régénéré par `npm run generate`.
- `.github/workflows/ci.yml` (partagé) -- jobs `go`, `windows`, `docker`, `desktop` : ne pas changer leurs étapes ; ajouter des jobs en fin de fichier.
- `deploy/roketlab/{compose.dev.yaml,compose_test.go,.env.example}` -- volume des binaires en lecture seule ; `compose_test.go` vérifie limites et montages : le relire.

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/releasesign/{releasesign.go,releasesign_test.go}`, `packaging/keys/{keys.go,distribution.json,keys_test.go}`, `internal/buildinfo/buildinfo.go` -- format, signature, vérification, versions, clés embarquées vides -- REQ-28, 31 à 35, INV-16.
- [x] `contracts/distribution/manifest.md` -- contrat du manifeste, de l'enveloppe, des clés, des codes -- REQ-28, story.
- [x] `cmd/release-tool/{main.go,keyfile_windows.go,keyfile_other.go,main_test.go}` -- `keygen`, `sign` (refus de la clé du catalogue), `verify` -- REQ-28, REQ-29.
- [x] `internal/server/releases/{releases.go,releases_test.go}`, `internal/server/api/{releases.go,releases_test.go}` + ajouts `api.go`, `internal/protocol/protocol.go` (code `release_not_found`), `internal/server/config/config.go` (+test), `cmd/syncsave-server/main.go`, `contracts/openapi/syncsave-v1.yaml`, `deploy/roketlab/{compose.dev.yaml,.env.example}` -- service public des binaires -- REQ-30.
- [x] `internal/client/service/releases.go` (+test), `internal/client/daemon/{update.go,update_install*.go,update_test.go}` + ajouts `daemon.go`, `sync.go` -- vérification, téléchargement vérifié, installation sous `o.mu`, refus visibles -- REQ-31 à 34, 36, INV-3, INV-9.
- [x] `internal/client/localapi/{localapi.go,client.go}` (+test), `contracts/localapi/localapi-v1.yaml`, `cmd/syncsave/{update.go,update_test.go}` + `main.go` -- `POST /v1/update/check`, `POST /v1/update/apply`, `syncsave update check|apply|keys`, `status.update_failure` -- REQ-31, 35, story.
- [x] `packaging/linux/{syncsave.service,install-daemon.sh,uninstall-daemon.sh,tauri.linux.json,test-install.sh}`, `packaging/windows/{tauri.windows.json,installer-hooks.nsh,sign-installer.ps1,test-install.ps1}`, `apps/desktop/src-tauri/src/autostart.rs` (+ branchement `lib.rs`), `.gitignore` -- paquets, démarrage avec la session, désinstallation sans perte, signature facultative -- REQ-23 à 27, 37.
- [x] `.github/workflows/ci.yml` -- jobs `package-linux` et `package-windows` ajoutés en fin -- REQ-23 à 27, 35, 37.
- [x] `apps/desktop/src/model/problems.ts` (+test), `i18n/{en,fr,es}/desktop.json`, client régénéré -- refus de mise à jour dans Problèmes -- REQ-32, INV-9.

**Acceptance Criteria:**
- E04-REQ-35: WHEN the CI builds the Daemon with a test distribution key written to `packaging/keys/distribution.json`, `syncsave update keys` shall print that key id and the catalogue key ids read from the repository.
- E04-REQ-23, E04-REQ-26, E04-REQ-27: WHEN the `package-windows` job installs the NSIS installer silently and then uninstalls it, the job shall find the application and `syncsave.exe` installed without elevation, a `Run` entry under `HKCU` after install, and the Daemon state folder and a save folder still present after uninstall.
- E04-REQ-24, E04-REQ-25: WHEN the `package-linux` job runs, it shall produce an amd64 AppImage holding the Daemon and a Daemon-only archive whose systemd user unit passes `systemd-analyze verify`, and the install then uninstall scripts shall keep the state folder.
- E04-REQ-37: WHEN no certificate secret is given, the `package-windows` job shall pass with an unsigned installer; WHEN a self-signed test certificate is given, the signed copy shall carry an Authenticode signature.
- E04-REQ-32, INV-9: WHILE the last update check or apply was refused, `GET /v1/status` shall carry `update_failure.code` and the application shall list it in Problèmes.

## Implementation Notes

- Vérifié ici : `gofmt -l` vide ; `go vet ./...` sur l'hôte, `GOOS=windows` et `GOOS=linux` ; `go mod verify`, `go mod tidy -diff` ; `CGO_ENABLED=0 go build ./...` et compilations croisées (Service linux/amd64 ; Démon linux/amd64, windows/amd64, linux/arm64, linux/armv7 ; `release-tool` linux et windows), jamais exécutées ; dans `apps/desktop` : `npm run generate`, `typecheck`, `lint`, `test` (150 tests verts) ; `ci.yml`, les deux contrats et `compose.dev.yaml` relus par le paquet `yaml`. Tests Go, Rust, scripts d'installation et jobs de paquet : CI seulement (règle Defender) ; `docker compose config -q` non lancé (Docker absent du poste).
- La vérification d'une mise à jour lit l'état sous `o.mu` le temps d'un `state.Load`, comme le catalogue ; la requête, le téléchargement et la vérification se font hors du verrou ; seule l'installation le reprend. Le test de E04-REQ-36 prend donc le verrou pendant le téléchargement.
- `[HYPOTHÈSE : 404 sur le manifeste = rien de publié → up_to_date]` ; `[HYPOTHÈSE : version du Démon illisible (« dev ») → refused/update_downgrade, aucun ordre prouvable]` ; `[HYPOTHÈSE : installateur NSIS lancé en /S /R, /R pour relancer l'application]` ; `[HYPOTHÈSE : l'AppImage désignée par $APPIMAGE est inscriptible et remplacée en place]` ; `[HYPOTHÈSE : clé de licence absente jusqu'à la story 7.2, « licence: none »]`.
- L'entrée Problèmes d'un refus a pour action « Vérifier de nouveau » (`POST /v1/update/check`), pas « Réessayer » qui lance une synchro.
- Après la revue (correctifs appliqués par le coordinateur, faute de temps pour réengager le sous-agent) : seul un 404 `release_not_found` vaut « rien de publié » (l'hypothèse ci-dessus est resserrée) ; seul le genre `daemon` relance le Démon après installation (`desktop` : l'installateur NSIS arrête le Démon et relance l'application, l'AppImage remplacée tourne au lancement suivant) ; le Service accorde 30 minutes de lecture et d'écriture à un binaire, comme le Démon.
- `[HYPOTHÈSE : déclenchement des mises à jour à la demande seulement (ligne de commande, API locale) ; vérification périodique, proposition dans l'application (« À propos », 4.6) et installation automatique ou non restent une décision du fondateur]`.
- `[HYPOTHÈSE : clés de distribution dans le paquet Go packaging/keys, à reporter dans la section Monorepo de l'arch-spine, comme le demande l'epic]`.
- Audit de la matrice : chaque ligne a son test (`TestSignThenVerify`, `TestSignRefusesACatalogueKey`, `TestAPIReleases`/`TestManifestAndFiles`/`TestNotFound`, `TestUpdateCheckThenApplyNewerVersion`, `TestUpdateRefusesBadSignature`, `TestNoOverwriteUpdateRefusesModifiedBinary`, `TestUpdateRefusesDowngradeAndReplay`, `TestUpdateDisabledWithoutKeyOrAccount`, `TestNoOverwriteUpdateWaitsForSynchronisation`, `packaging/windows/test-install.ps1` et `packaging/linux/test-install.sh`) ; aucun n'a tourné ici (règle Defender, consigne du coordinateur) : la première CI est leur exécution.

## Plan Change Log

### 2026-12-09 — Fusion dans `main` (après 3.3, 3.5, 4.2, 4.4, 7.2, 8.1)
- Fusion `--no-ff` de la branche de la story (b0294ca) dans `main` (8adde64) : 24 fichiers en conflit, résolus en gardant les deux comportements.
- Listes mises bout à bout (Executor, Config, Options et routes du Service, routes et opérations de l'API locale, client Go, faux Service, aide et `switch` de la CLI, clés i18n, configuration du Service) : ce que `main` apporte (licence 7.2, stockage du joueur 8.1, export) d'abord, la 4.1 ensuite ; `UpdateFailure` reste le dernier champ de `StatusResult`, après `Licence`.
- `cmd/syncsave/main.go` : la détection au démarrage reste dans la goroutine de `main` (l'API locale sert tout de suite) ; la boucle part de `daemonCtx`, que la 4.1 annule après une installation.
- Compose : `SYNCSAVE_RELEASES_DIR` rejoint l'environnement avant le bloc `secrets:` du service ; le volume `releases` (monté `:ro`) rejoint l'unique bloc `volumes:` de premier niveau, avant l'unique bloc `secrets:` (`licence_signing_key`, `syncsave_storage_key`). `.env.example` garde les deux sections.
- Contrats : `localapi-v1.yaml` et `syncsave-v1.yaml` reconstruits depuis la version de `main`, avec les blocs de la 4.1 insérés (paragraphe d'en-tête, chemins `/v1/update/*` et `/v1/releases/*`, schémas, propriété `update_failure` après `licence`) ; références vérifiées ; client de bureau régénéré (`npm run generate`), `local-api-routes.json` compris.
- `App.tsx` : la structure de `main` (contenu par écran, dialogues, toasts) est gardée ; `updateFailure` entre dans `allProblems` et `ProblemsView` reçoit `onCheckUpdate`. Le test de la 4.1 suit le nom accessible de `main` (`desktop.action.view_problems`).
- `daemon.rs` : forme rustfmt de `main`, commentaire de la 4.1. `autostart.rs` relu pour `cargo fmt` / `clippy -D warnings` de la 4.4 : une chaîne de trois appels repliée à la manière de rustfmt (largeur de chaîne 60) ; Rust n'est pas installé ici, la CI tranche.
- Collision de nom de test : `tamper` (licence 7.2) contre `tamper` (4.1) dans `internal/client/daemon` ; celui de la 4.1 devient `tamperEnvelope`.
- Report levé (revue, E04-REQ-35) : `syncsave update keys` lit maintenant les clés de licence embarquées (`licence.EmbeddedKeys`, `internal/core/licence/keys.json`) et affiche `licence: <ids|none>` ; tests adaptés et `TestUpdateKeysPrintsLicenceKeyIDs` ajouté ; les jobs `package-linux` et `package-windows` comparent la ligne à `keys.json` comme pour le catalogue ; `contracts/distribution/manifest.md` mis à jour.

## Review Triage Log

### 2026-12-09 — Review pass
- verdicts: 9 findings — high 0, medium 4, low 4, false 1, maybe-false 0
- findings:
  - `[medium]` `[defer]` Aucun chemin produit ne déclenche une mise à jour (ni vérification périodique, ni proposition dans l'application ; seulement la ligne de commande et l'API locale) — réel ; la story n'exige que la vérification avant installation et l'exposition par l'API locale et la sous-commande ; quand vérifier et s'il faut installer sans geste du joueur est une décision produit du fondateur, et l'écran « À propos » appartient à 4.6 ; reporté avec `[HYPOTHÈSE]` (liste `deferred`).
  - `[medium]` `[patch]` Mise à jour `desktop` sous Linux : le Démon se relançait, et la coque relançait l'ancien Démon de l'AppImage encore montée — `UpdateApply` n'appelle `Restart` que pour le genre `daemon` ; `restart_required` documenté (« l'application redémarre ») ; `TestUpdateDesktopKind` vérifie zéro relance du Démon.
  - `[medium]` `[patch]` Le Service coupait un binaire à 10 minutes (délai des envois) alors que le Démon en accorde 30 — `handleReleaseFile` pose ses propres délais de lecture et d'écriture à 30 minutes (`releaseDownloadTimeout`). La reprise par `Range` reste offerte par le Service et non utilisée par le Démon : sans perte, le téléchargement repart de zéro.
  - `[medium]` `[defer]` E04-REQ-35 : la clé de licence n'est pas lue dans le dépôt (`licence: none` écrit en dur) et le contrôle de la CI l'accepte — réel ; la paire de licence appartient à la story 7.2, construite en parallèle, absente de cet arbre ; à brancher à la fusion (liste `deferred`).
  - `[false]` `[reject]` `filepath.IsAbs` sur `$APPIMAGE` sous un `GOOS` simulé — le chemin sert ensuite à de vraies opérations de fichier sur l'hôte : `TestSystemInstallerDesktop` le construit par `filepath.Join(t.TempDir(), …)`, donc absolu pour l'hôte, y compris dans le job `windows` ; `path.IsAbs` y refuserait `C:\…` et casserait le test ; en production `GOOS` est celui de l'hôte.
  - `[medium]` `[patch]` Tout 404 sur le manifeste passait pour « rien de publié » et effaçait un refus signalé (INV-9) — seul `404 release_not_found` donne `up_to_date` ; tout autre 404 donne `refused`/`update_unreachable` ; scénario ajouté dans `TestUpdateNoFileUnreachableNothingPublished` (404 en texte d'un proxy).
  - `[low]` `[reject]` « Vérifier de nouveau » attend derrière un `syncsave update apply` lancé en même temps en ligne de commande (même `updateMu`), et le relais de la coque abandonne à 10 minutes — rare (deux déclenchements manuels simultanés) ; le corriger demande un essai de verrou et un nouvel état, plus de complexité que le défaut n'en vaut.
  - `[low]` `[reject]` E04-REQ-26 sous Linux : l'entrée de démarrage est écrite au premier lancement de l'AppImage, pas « à la fin de l'installation » — une AppImage n'a pas d'installateur : son premier lancement est son installation ; couvert par les tests Rust de `autostart.rs`.
  - `[low]` `[reject]` Paquet Go `packaging/keys` importé par le Cœur, hors de la section Monorepo — choix écrit dans le plan ; aucun appelant n'en souffre ; l'epic demande déjà de reporter l'emplacement dans l'arch-spine (`[HYPOTHÈSE]` ajoutée aux notes).

## Design Notes

**Contraintes d'exécution.** Rien ne tourne ici sauf `gofmt`, `go vet`, `go build`, `go mod tidy -diff`, `npm ci`, `tsc`, ESLint, Vitest, le générateur. Tests Go, Rust, scripts d'installation et jobs de paquet ne tournent qu'en CI : les écrire complets, les relire ligne à ligne. Toute écriture contenant `\` passe par Edit/Write. Fichiers partagés : ajouts localisés en fin de bloc. Règle Defender (ASR) : ne lancer ni `go test`, ni `go run`, ni `cargo`, ni `tauri build`, ni aucun binaire construit ici ; ne rien contourner (pas de WASM, pas de copie de binaire, pas d'autre interpréteur) ; si un outil permis est bloqué, le noter et laisser le contrôle à la CI. Chemins absolus du worktree seulement ; ne pas changer de branche, ne pas commiter (le parent commite). Budget : environ 35 minutes. Écrire d'abord `releasesign` et `packaging/keys` (interfaces communes), puis trois sous-tâches parallèles possibles, aux fichiers disjoints : (1) outil, Service, contrat OpenAPI, Compose ; (2) Démon, API locale, CLI, contrat local ; (3) paquets, coque, CI, interface et i18n. Si le temps manque, livrer dans cet ordre : `releasesign` → Démon et API locale → Service → outil → paquets et CI → interface, l'arbre toujours compilable, et dire ce qui manque. Si le contrat local change, lancer `npm run generate` dans `apps/desktop`.

**Manifeste (charge signée, JSON compact canonique, fichiers triés par `name`, aucune date).**
```json
{"format":"syncsave-release-manifest-v1","version":"0.3.0","files":[
 {"kind":"daemon","target":"linux-amd64","name":"syncsave-0.3.0-linux-amd64","size":123,"sha256":"<64 hex>"}]}
```
`kind` : `daemon` (Démon seul) ou `desktop` (installateur de l'application et du Démon : NSIS sous `windows-amd64`, AppImage sous `linux-amd64`). `target` : `windows-amd64`, `linux-amd64`, `linux-arm64`, `linux-armv7`. `version` : `X.Y.Z` strict (sans préfixe ni zéro de tête). `name` : `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`. 1 à 64 fichiers, noms uniques, couple (`kind`, `target`) unique, taille 1 octet à 2 Gio. Enveloppe `{"format":"syncsave-signed-release-v1","key_id","manifest":"<base64>","signature":"<base64>"}`, message signé `"syncsave-signed-release-v1\n"` + octets du manifeste (préfixe distinct de celui du catalogue). Clés de confiance : `packaging/keys/distribution.json`, format `syncsave-release-keys-v1`, entrées `{key_id, public_key, note}` comme `catalog/keys.json`, liste vide au départ `[HYPOTHÈSE : le fondateur y ajoute sa clé de production générée par release-tool keygen sur son poste]`.

**Versions.** Précédence semver sur `X.Y.Z[-pre][+build]` : une préversion précède sa version (`0.1.0-dev` < `0.1.0`), le `+build` est ignoré. Manifeste plus récent → `available` ; égal → `up_to_date` (rejeu sans installation) ; plus ancien → `refused`/`update_downgrade`.

**Codes stables** (exposés tels quels, jamais de chemin ni de clé) : `update_invalid_manifest`, `update_no_trusted_key`, `update_untrusted_key`, `update_invalid_signature`, `update_size_mismatch`, `update_digest_mismatch` (package `releasesign`) ; `update_downgrade`, `update_no_file`, `update_unreachable`, `update_install_failed`, `not_enrolled` (Démon). Service : `release_not_found`.

**release-tool.** `keygen --out FILE` (copie fidèle de catalog-tool : hors de tout dépôt Git, 0600 ou DACL) ; `sign --key FILE --version X.Y.Z --file KIND:TARGET:PATH ... --out DIR` écrit `DIR/manifest.json` et copie chaque binaire dans `DIR` sous son nom (dossier prêt à monter sur le Service) ; refuse (code 1, rien d'écrit) une clé dont l'id figure dans les clés du catalogue (`catalogKeys = catalogsign.EmbeddedKeys`, remplaçable par les tests) ou passée par `--catalog-keys FILE` ; `verify --dir DIR [--public-key B64]` vérifie signature, tailles et empreintes. Recopier le code de clé de catalog-tool plutôt que de le factoriser : catalog-tool ne bouge pas pendant les constructions parallèles ; factorisation notée pour plus tard.

**Service.** `SYNCSAVE_RELEASES_DIR` (absolu, facultatif). `releases.Dir` lit `manifest.json` (≤ 1 Mio) et sert les fichiers que nomme ce manifeste (lu sans vérifier la signature, juste pour les noms : le Démon vérifie). Routes publiques `GET /v1/releases/manifest` (`application/json`, `Cache-Control: no-store`, octets tels que publiés) et `GET /v1/releases/files/{name}` (`application/octet-stream`, `Content-Length`, `http.ServeContent` sans date, délai d'écriture allongé). Sans dossier, sans manifeste ou nom absent → 404 `release_not_found`. Comme toute route de `/v1`, 503 `sync_disabled` sans blobs `[HYPOTHÈSE : toujours configuré sur roketlab]`. Compose : volume `releases` monté en `:ro` sur `/var/lib/syncsave/releases`.

**Démon.** `Config` : `ReleaseKeys *releasesign.KeySet` (nil → embarquées), `Packaging string` (""→`buildinfo.Packaging`), `Target string` (""→ GOOS/GOARCH), `Installer Installer` (nil → installateur du système), `Restart func()` (nil → rien). Genre installé : `desktop` si `Packaging == "desktop"`, sinon `daemon`. `UpdateCheck` : sans clé → `disabled` sans requête ; non inscrit → `disabled`/`not_enrolled` ; requête hors de `o.mu` ; ouvre, compare, cherche (`kind`, `target`). `UpdateApply` : refait la vérification, télécharge dans `<état>/updates/<name>.part` en limitant à `size+1`, vérifie taille et SHA-256, renomme ; puis prend `o.mu` (attend la fin de tout envoi ou écriture, REQ-36) et appelle `Installer.Install`. Installateur du système : `daemon` → remplace `os.Executable()` par `<exe>.new` puis renommages (`<exe>`→`<exe>.old`, `.new`→`<exe>`, retour arrière si échec), puis `Restart` ; `desktop` → Windows : lance l'installateur NSIS vérifié détaché en `/S` `[HYPOTHÈSE]` ; Linux : remplace le fichier `$APPIMAGE` de la même façon `[HYPOTHÈSE]`. Le dernier refus (code) est gardé en mémoire et rendu par `Status` dans `update_failure`, effacé par un succès. `runDaemon` branche `Restart` sur l'arrêt propre du Démon après la réponse ; systemd (`Restart=always`) ou l'application le relance. Résultat : `{state: up_to_date|available|installed|refused|disabled, current_version, available_version?, kind, target, code?, restart_required}`.

**Paquets.** Configurations Tauri fusionnées par `--config` (jamais `tauri.<os>.conf.json` dans `src-tauri`, qui changerait le job `desktop`) : `bundle.active: true`, `externalBin: ["binaries/syncsave"]` (binaire Go `CGO_ENABLED=0` posé par la CI en `src-tauri/binaries/syncsave-<triple>[.exe]`, `-X buildinfo.Packaging=desktop`), Windows `nsis.installMode: "currentUser"` et `installerHooks` (`NSIS_HOOK_POSTINSTALL` écrit `HKCU\...\Run`, `NSIS_HOOK_PREUNINSTALL` arrête le Démon, `NSIS_HOOK_POSTUNINSTALL` retire l'entrée ; l'état `%LOCALAPPDATA%\SyncSave` n'est jamais nommé). Linux : `autostart.rs` écrit `~/.config/autostart/syncsave.desktop` vers `$APPIMAGE` au lancement d'une AppImage `[HYPOTHÈSE : le réglage pour le couper vient avec 4.6]`. Démon seul : archive `syncsave-<version>-linux-amd64.tar.gz` (binaire, `syncsave.service`, scripts) ; unité `ExecStart=%h/.local/bin/syncsave daemon`, `Restart=always`, `RestartSec=5`. Identité de l'éditeur : emplacements `[HYPOTHÈSE : OQ-31]`. Signature : `sign-installer.ps1` lit `SYNCSAVE_SIGN_PFX_BASE64` et `SYNCSAVE_SIGN_PFX_PASSWORD`, ne fait rien sans eux.

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun diagnostic
- `go mod tidy -diff` et `go mod verify` -- expected: aucun écart
- `CGO_ENABLED=0 go build ./...` puis `./cmd/syncsave-server` (linux/amd64), `./cmd/syncsave` (linux/amd64, windows/amd64), `./cmd/release-tool` -- expected: succès
- `docker compose --env-file deploy/roketlab/.env.example -f deploy/roketlab/compose.dev.yaml config -q` -- expected: succès si Docker est présent, sinon laissé à la CI
- `cd apps/desktop && npm ci && npm run generate && git status --porcelain -- src/api/generated src-tauri/local-api-routes.json` -- expected: seulement les écarts voulus, stables à une seconde génération
- `cd apps/desktop && npm run typecheck && npm run lint && npm test` -- expected: verts
- YAML de `ci.yml` lu par le paquet `yaml` -- expected: jobs `go`, `windows`, `docker`, `desktop`, `package-linux`, `package-windows`

**Manual checks (if no CLI):**
- Relecture des tests Go, du Rust, des scripts et des jobs de paquet (CI seulement). Contrôles différés du fondateur : installation, démarrage avec la session et désinstallation sur un Windows et un Linux réels ; signature de l'installateur avant la bêta publique.

## Auto Run Result

Status: in-review

- Résumé : distribution signée des clients (AD-24) : format et vérification du manifeste (`internal/core/releasesign`), clés de distribution embarquées vides (`packaging/keys`), outil du fondateur `cmd/release-tool` (`keygen`, `sign` qui refuse une clé du catalogue, `verify`), routes publiques du Service `GET /v1/releases/manifest` et `GET /v1/releases/files/{name}` servies depuis `SYNCSAVE_RELEASES_DIR` (volume `:ro`), vérification et installation par le Démon (`syncsave update check|apply|keys`, `POST /v1/update/check|apply`, `status.update_failure`) sous le verrou des opérations ; paquets : NSIS par utilisateur, AppImage, Démon Linux seul avec unité systemd utilisateur, démarrage avec la session, désinstallation sans perte, signature Windows facultative ; jobs CI `package-linux` et `package-windows`. Statut laissé `in-review` à la demande du coordinateur, qui posera `built` après une CI verte.
- Fichiers : `internal/core/releasesign/*` (format, signature, versions, codes) ; `packaging/keys/*` (clés de confiance) ; `cmd/release-tool/*` (outil) ; `internal/server/{releases,api}/*releases*`, `api.go`, `config`, `protocol.go`, `cmd/syncsave-server/main.go`, `contracts/openapi/syncsave-v1.yaml`, `deploy/roketlab/*` (Service) ; `internal/client/{service/releases.go,daemon/update*.go,daemon/daemon.go,daemon/sync.go,localapi/*,servicetest/servicetest.go}`, `cmd/syncsave/{update.go,main.go}`, `contracts/localapi/localapi-v1.yaml` (Démon) ; `contracts/distribution/manifest.md` (contrat) ; `packaging/{linux,windows}/*`, `apps/desktop/src-tauri/src/{autostart.rs,lib.rs,daemon.rs}`, `.gitignore`, `.github/workflows/ci.yml` (paquets, CI) ; `apps/desktop/src/{model/problems.ts,components/ProblemsView.tsx,App.tsx}`, client généré, `i18n/*/desktop.json` (refus dans Problèmes).
- Revue (Quick) : 9 constats ; 3 corrigés (3 medium : relance du Démon après une mise à jour `desktop`, délai du Service pour un binaire, 404 quelconque pris pour « rien de publié ») ; 2 reportés (medium : déclenchement des mises à jour par le produit ; clé de licence de 7.2) ; 4 rejetés (`filepath.IsAbs` : faux, le chemin est un chemin de l'hôte ; attente derrière un `apply` simultané : low, rare ; démarrage avec la session au premier lancement d'une AppImage : low, une AppImage n'a pas d'installateur ; paquet `packaging/keys` : low, choix du plan, à reporter dans l'arch-spine).
- Revue de suivi recommandée : oui. Correctifs appliqués, par entrée : 0 high, 3 medium, 0 low. Risque non vérifié : aucun test Go, Rust, script d'installation ni job de paquet n'a tourné (règle Defender) ; la première CI est leur vraie vérification, en particulier `TestNoOverwriteUpdateWaitsForSynchronisation` (délais réels) et les jobs `package-windows`/`package-linux` jamais exécutés.
- Vérifications : `gofmt -l` vide ; `go vet ./...` et `GOOS=windows go vet ./...` sans diagnostic ; `go mod tidy -diff` vide ; `go mod verify` ; `CGO_ENABLED=0 go build ./...` et compilations de `./cmd/syncsave-server` (linux/amd64), `./cmd/syncsave` (linux/amd64, windows/amd64), `./cmd/release-tool` ; `npm ci`, `npm run generate` stable (diff identique octet pour octet), `typecheck`, `lint`, Vitest 150 tests verts ; YAML de `ci.yml` valide (`go`, `windows`, `docker`, `desktop`, `package-linux`, `package-windows`). Non lancés ici : `go test`, `cargo test`, `tauri build`, scripts d'installation, `docker compose config -q` (Docker absent).
- Risques résiduels : hypothèses NSIS `/S /R` et AppImage remplacée en place à confirmer sur des machines réelles ; `productName` absent, donc installation sous `%LOCALAPPDATA%\syncsave-desktop` ; ajouts dans `App.tsx`, `ProblemsView.tsx`, `problems.ts` et le contrat local, que la story 4.2 touche aussi (conflits de fusion possibles).

## Revue de suivi (2026-12-10)

Lecture critique du diff de la story (b0294ca, fusions 2c8c71e et 2de7ff5, df9ca00) contre les critères d'acceptation, E04-REQ-23 à 37 et INV-3, INV-9, INV-16, partie par l'échec du job CI « Windows installer (NSIS) » : `FAIL: the uninstaller did not stop the running Daemon`. Sources de Tauri lues au tag `tauri-cli-v2.13.0` (`crates/tauri-bundler/src/bundle/windows/nsis/installer.nsi`, `includes/process.nsh`) et de NSIS (`Source/scriptpp.cpp`, `${__LINE__}` dans une macro), en lecture seule.

### Cause de l'échec NSIS

Dans Tauri 2.13, `CheckIfAppIsRunning` ne cherche plus les processus par nom (`nsis_tauri_utils::FindProcessCurrentUser`, versions anciennes) : il prend le **chemin complet** d'un exécutable (`installer.nsi` l'appelle avec `"$INSTDIR\${MAINBINARYNAME}.exe"`), l'inscrit au Restart Manager (`RmRegisterResources`), lui demande quels processus tiennent ce fichier (`RmGetList`) puis les arrête (`RmShutdown`, `RmForceShutdown`). Les crochets lui passaient le nom nu `syncsave.exe` : aucun processus ne tient ce « fichier », la macro ne fait rien, en silence, et le Démon continue de tourner. La désinstallation laissait donc le Démon actif (et son fichier, verrouillé) ; le même défaut existait au `NSIS_HOOK_PREINSTALL` : une mise à jour par-dessus un Démon actif ne pouvait pas remplacer `syncsave.exe`. La variante `un.` et le mode silencieux n'y sont pour rien : `/S` arrête sans demander.

### Constats corrigés

- `[high]` `[patch]` Démon jamais arrêté par l'installateur ni le désinstallateur (cause ci-dessus) — `packaging/windows/installer-hooks.nsh` : macro `SYNCSAVE_STOP_DAEMON`, appelée par `NSIS_HOOK_PREINSTALL` et `NSIS_HOOK_PREUNINSTALL`, qui passe `"$INSTDIR\syncsave.exe"` à `CheckIfAppIsRunning` (Restart Manager : seul le processus qui exécute le fichier installé est visé, quel que soit son dossier d'état ; un Démon console reçoit `CTRL_C_EVENT`, que `signal.NotifyContext` traite comme un arrêt propre, puis est forcé s'il ne répond pas), puis attend jusqu'à 10 s que le fichier se libère (ouverture en écriture refusée tant qu'un processus l'exécute). Repli si le fichier reste tenu (session du Restart Manager impossible, par exemple) : `taskkill /F /IM syncsave.exe /FI "USERNAME eq %USERNAME%"` par `nsExec`, nouvelle attente de 10 s, puis abandon (message, `Abort`) plutôt qu'une installation à moitié retirée ou remplacée. Ni le dossier d'état ni un dossier de sauvegarde ne sont nommés (E04-REQ-27, INV-3). Gardes `!error` si `MAINBINARYNAME`, `PRODUCTNAME` ou `CheckIfAppIsRunning` disparaissent d'une future version de Tauri.
- `[medium]` `[patch]` Ordre d'arrêt : Tauri arrête l'application *après* le crochet ; entre l'arrêt du Démon et celui de l'application, la coque pouvait relancer le Démon (`ensure`), qui aurait de nouveau tenu `syncsave.exe` — le crochet arrête maintenant l'application d'abord (même macro, chemin `$INSTDIR\${MAINBINARYNAME}.exe` ; en sortant, elle arrête aussi le Démon qu'elle a lancé), puis le Démon. Deux insertions de la macro dans un même crochet ne se heurtent pas : `${__LINE__}` y vaut « ligne.ligne_de_macro » (NSIS `set_line_predefine`), donc des étiquettes distinctes.
- `[medium]` `[patch]` Test faux sur un point : `test-install.ps1` lançait le Démon par `Start-Process -NoNewWindow`, dans la console du script ; le Restart Manager arrête un processus console par `CTRL_C_EVENT`, qui aurait aussi atteint le script — le Démon est lancé comme la coque le lance (`CREATE_NO_WINDOW`, donc une console à lui, `ProcessStartInfo` avec `ArgumentList`), sa sortie vidée en continu (`ReadToEndAsync`) pour qu'il ne bloque jamais sur un tube plein. L'assertion reste la même (Démon arrêté, fichiers retirés, état et sauvegardes identiques octet pour octet) ; le test ajoute une ligne avec le code de sortie du Démon arrêté.

### Constats vérifiés sans défaut

- E04-REQ-27 sous Windows : la case « Supprimer les données de l'application » du désinstallateur de Tauri (`/DELETEAPPDATA`) vise `$APPDATA\${BUNDLEID}` et `$LOCALAPPDATA\${BUNDLEID}`, soit `app.syncsave.desktop`, jamais `%LOCALAPPDATA%\SyncSave` du Démon.
- `releasesign` : signature vérifiée avant toute lecture du manifeste, préfixe de domaine distinct du catalogue, taille lue à `size+1` au plus, versions ordonnées par le seul manifeste (INV-16) ; rejeu de la version installée → `up_to_date`.
- Service : fichiers ouverts par `os.Root`, seuls les noms du manifeste publié sont servis, aucune date envoyée.
- CLI : avec un Démon actif, `syncsave update apply` passe par l'API locale, donc par le même `Ops.mu` (E04-REQ-36) ; sans Démon, il prend le verrou du dossier d'état.
- Scripts Linux : `uninstall-daemon.sh` ne retire que deux fichiers (`rm -f` sans `-r`) et garde l'état.

### Constats restants (faibles, non corrigés)

- `[low]` Mise à jour `desktop` sous Windows : le Démon rend `Ops.mu` dès l'installateur lancé ; une synchro peut commencer avant que l'installateur ne l'arrête. L'arrêt est propre d'abord (`CTRL_C_EVENT`) et les écritures passent par un fichier temporaire et un renommage (`internal/core/fsx`) : aucune version locale n'est remplacée (INV-3). Garder le verrou jusqu'à l'arrêt demanderait un délai de garde si l'installateur échoue.
- `[low]` Repli `taskkill` par nom d'image : il viserait aussi un autre `syncsave.exe` du même utilisateur hors du dossier d'installation (copie de développement, par exemple), mais seulement quand le Restart Manager a échoué et que le fichier installé reste tenu. `[HYPOTHÈSE : ce repli par nom et l'abandon après 20 s sont acceptables ; à confirmer par l'utilisateur]`
- `[low]` Message d'abandon du repli en anglais seulement (« SyncSave Daemon is still running. »), hors des fichiers de langue de Tauri ; les cas courants passent par les messages traduits de `CheckIfAppIsRunning`.
- `[low]` Mise à jour silencieuse lancée par le Démon (`/S /R`) sans `/UPDATE` : l'installateur de Tauri recrée le raccourci du bureau en mode silencieux (`CreateOrUpdateDesktopShortcut`), même si le joueur l'avait supprimé.
- `[low]` `NSIS_HOOK_POSTUNINSTALL` retire la valeur `Run` même en mode `/UPDATE` ; le `NSIS_HOOK_POSTINSTALL` du nouvel installateur la réécrit : sans effet visible.
- `[low]` Mise à jour `daemon` sous Windows (non livrée : le Démon de l'installateur est du genre `desktop`) : `syncsave.exe.old` resterait dans le dossier d'installation et empêcherait `RMDir "$INSTDIR"`.
- `[low]` `release-tool sign` refuse une clé du catalogue (E04-REQ-29) mais pas une clé de licence (7.2) ; les préfixes de domaine empêchent toute confusion de signature.

### Désinstallation silencieuse intermittente (2026-12-10)

Symptôme : environ un passage sur quatre du job « Windows installer (NSIS) », `test-install.ps1` étape 5 échoue sur `FAIL: timed out waiting for the uninstaller to remove itself` au bout de 120 s, juste après `device simulated; installed Daemon running`. Les journaux de la CI ne sont pas lisibles d'ici (dépôt privé) ; diagnostic par lecture de `process.nsh` et `installer.nsi` (Tauri `tauri-cli-v2.13.0`), de `Win\RestartManager.nsh` (NSIS) et du test.

**Cause supposée** `[HYPOTHÈSE : à confirmer par le diagnostic que la CI affiche désormais]` : la désinstallation s'arrête par un `Abort` (code 2) dans `NSIS_HOOK_PREUNINSTALL`, avant tout retrait, ce qui laisse `uninstall.exe`, l'entrée de désinstallation et la valeur `Run` ; le test, qui lançait `uninstall.exe` (il se copie dans TEMP et rend la main aussitôt), ne voyait ni le code de sortie ni le message (écrit par `WriteErrorToConsole` sur une console qu'il n'a pas) et attendait 120 s un fichier qui ne partirait jamais. L'`Abort` le plus probable vient du `CheckIfAppIsRunning` de Tauri appelé sur le fichier du Démon : il arrête **tous** les détenteurs du fichier et abandonne toute l'opération, en silence avec `/S`, dès que l'un d'eux ne peut être fermé (raison `RmRebootReasonPermissionDenied` : processus protégé ou d'un autre compte, par exemple un analyseur qui lit le binaire que le test vient de lancer) ou que `RmShutdown` rend autre chose que 0 (erreur passagère du Restart Manager, `ERROR_SEM_TIMEOUT`, ou `ERROR_FAIL_SHUTDOWN`) — le repli du crochet (attente, `taskkill`) ne s'exécute alors jamais. Autre `Abort` possible, moins probable : le nôtre, après 10 s + 10 s, si le fichier restait pris (runner chargé, lecteur sans partage d'écriture). Écartés : processus enfants du Démon (il n'en lance pas : `procs_windows.go` lit la liste par `CreateToolhelp32Snapshot`) ; arrêt long du Démon (l'API locale n'a aucune connexion ouverte dans le test).

**Correctif** (`packaging/windows/installer-hooks.nsh`, même macro pour la mise à jour et la désinstallation) :

- `CheckIfAppIsRunning` de Tauri reste pour l'application seule (Tauri l'appelle de toute façon après le crochet) ; le Démon passe par une macro propre, `SYNCSAVE_RM_STOP_DAEMON`, qui n'abandonne jamais : une session du Restart Manager liste les détenteurs du fichier (`RmGetList`, 16 au plus), chaque détenteur dont l'image (`QueryFullProcessImageNameW`) est le Démon installé (chemin long, sans casse) est inscrit **par processus**, avec son heure de départ, dans une seconde session, que `RmShutdown(RmForceShutdown)` arrête (`CTRL_C_EVENT`, puis arrêt forcé). Aucun autre détenteur n'est touché (l'Explorateur qui lit une icône, un analyseur, le processus d'un autre compte) — `CheckIfAppIsRunning` les aurait fermés ou aurait abandonné.
- Le fichier tranche ensuite : attente jusqu'à 30 s (au lieu de 10 s) ; s'il reste pris, repli `taskkill /F /IM syncsave.exe /FI "USERNAME eq %USERNAME%"` inchangé (session du Restart Manager impossible), attente de 15 s (au lieu de 10 s), puis abandon ; le message d'abandon écrit sur la console donne le chemin, le nombre de processus du Démon arrêtés par le Restart Manager et le résultat de `RmShutdown`. `[HYPOTHÈSE : 45 s d'attente au plus avant l'abandon remplacent les 20 s de la revue de suivi ; à confirmer par l'utilisateur]`
- E04-REQ-27, INV-3 : le crochet ne nomme toujours ni le dossier d'état ni un dossier de sauvegarde ; il ne lit que `$INSTDIR\syncsave.exe` et ne vise que les processus qui l'exécutent.

**Test** (`packaging/windows/test-install.ps1`) : il fait lui-même ce que fait `uninstall.exe` (copie dans TEMP, lancement avec `/S _?=<dossier d'installation>`), attend la fin de la désinstallation (300 s au plus) et lit son code de sortie et sa sortie console ; tout code non nul échoue aussitôt avec un diagnostic : code de sortie (2 = abandon par le script), sortie de la copie, état du Démon lancé par le test (code de sortie, stderr), processus `syncsave.exe` (parent, propriétaire, chemin, ligne de commande), ouverture du fichier du Démon comme le crochet l'ouvre, **détenteurs du fichier selon le Restart Manager** (type, statut, service, raisons), fichiers restants, entrée de désinstallation et valeur `Run`. Les vérifications ne s'assouplissent pas : désinstallateur, entrée et valeur `Run` retirés dès la fin du processus (sans attente), Démon arrêté (5 s au plus pour que le processus disparaisse, le fichier étant déjà libéré), fichiers retirés, état et sauvegardes identiques octet pour octet. Seule différence avec le lancement par `UninstallString` : la copie dans TEMP est faite par le test au lieu de l'amorce de NSIS.

**À confirmer par la CI** : NSIS 3.13 compile les crochets (`IntPtrOp`, appels `System::Call` au Restart Manager) ; plusieurs passages verts du job `package-windows` ; la ligne `the uninstaller finished with code 0 in N s` donne la durée réelle ; en cas d'échec, le bloc « diagnosis of the uninstall » nomme la cause (détenteur inattendu, `RmShutdown`, Démon encore actif).

### Journal

- 2026-12-10 — `_bmad/custom/config.user.toml` recréé (ignoré par git). Sources de Tauri 2.13.0 et de NSIS lues ; cause trouvée ; `installer-hooks.nsh` et `test-install.ps1` corrigés ; plan complété. Vérifié ici : `gofmt -l .` vide, `go vet ./...`, `GOOS=windows go vet ./...`, `CGO_ENABLED=0 go build ./...` (aucun fichier Go modifié). Non lancés (règle Defender) : `makensis`, `tauri build`, l'installateur, le test d'installation ; le job `package-windows` de la CI tranche.
- 2026-12-10 — Désinstallation intermittente (section ci-dessus) : `_bmad/custom/config.user.toml` recréé ; `process.nsh`, `installer.nsi`, `console.nsh` (Tauri 2.13.0) et `Win\RestartManager.nsh` (NSIS) relus ; arrêt du Démon par le Restart Manager restreint à ses propres processus, sans abandon, attentes portées à 30 s + 15 s ; test qui lit le code de sortie du désinstallateur et affiche un diagnostic. Syntaxe PowerShell et NSIS vérifiée par lecture seulement ; rien n'a été lancé ici (règle Defender, aucun fichier Go modifié) ; le job `package-windows` tranche.
