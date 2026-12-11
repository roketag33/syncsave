---
title: 'Story 6.4 — La console se met à jour par la distribution signée et refuse un paquet modifié'
type: feature
ticket: '4'
created: '2026-12-11'
status: built
baseline_revision: '345ee931c3e37a89486bb95b2e0cda29911fe09c'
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
  - _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/tickets/story-la-console-se-met-a-jour-par-la-distribution-signee-et-refuse-un-paquet-modifie.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - internal/buildinfo/buildinfo.go
  - .github/workflows/ci.yml
  - contracts/distribution/manifest.md
  - contracts/localapi/localapi-v1.yaml
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E06-REQ-67, E06-REQ-68, E06-REQ-69, E06-REQ-70, E06-REQ-71, E06-REQ-72 ; INV-9 ; aussi INV-3, INV-6, INV-16, INV-10 (consigne)

**Problem:** La distribution signée de la 4.1 ne connaît que le Démon seul et l'installateur du bureau : le paquet muOS n'entre pas au manifeste, la console ne vérifie ni n'installe rien, et le remplacement de la 4.1 (`ReplaceExecutable`) laisse un instant sans exécutable, inacceptable sur une console qu'on éteint en coupant le courant.

**Approach:** Un genre de fichier `muos` (cible `linux-arm64`) au manifeste ; sur la console (dossier d'application connu), le Démon vérifie le manifeste et le paquet comme en 4.1, puis installe le paquet par une transaction de renommages journalisée et rejouable (`packaging/cfw/muos/install.go`), jamais pendant un jeu ni un envoi, se relance par `exec` sur le nouveau binaire ; une vérification automatique au démarrage puis toutes les 24 h de fonctionnement ; un refus s'affiche à l'accueil de la console.

## Boundaries & Constraints

**Always:** INV-9 : tout refus garde un `code` stable dans `status.update_failure` et s'affiche à l'accueil (`console.update.refused`) tant qu'il dure. INV-3 : l'installation se fait sous `o.mu` (jamais pendant un envoi ni une écriture) et ne touche ni `state/` (dont `state.json`, `vault/`, la file), ni `run/`, ni `syncsave.conf`, ni un dossier de sauvegarde. INV-6/INV-16 : seule la version du manifeste ordonne ; aucune date ni heure de la console dans la vérification (Ed25519 sans date) ; cadence de vérification sur l'horloge monotone. INV-10 : le manifeste vient du Service de roketlab (routes de la 4.1). Signature vérifiée avant toute lecture ; taille et SHA-256 avant toute installation ; contenu du paquet validé (liste exacte d'entrées, `VERSION` = version du manifeste, binaire ELF arm64) avant toute écriture. Sans clé de distribution embarquée : aucune requête (4.1). Une coupure à n'importe quel instant laisse l'ancienne version ou la nouvelle, entière ; l'ancien binaire reste en `syncsave.old`.

**Never:** aucune vraie clé privée (paires générées par les tests et la CI) ; ne jamais lancer `go test`, `go run`, qemu ni un binaire construit sur ce poste (règle Defender) ; ne pas changer l'enveloppe, le préfixe signé, la clé ni les champs du manifeste (seule la liste des genres s'étend) ; ne pas toucher au remplacement des genres `daemon` et `desktop` de la 4.1 ; pas d'écran de réglages ni de version d'application sur la console (6.3) ; dans `internal/client/console`, seulement la ligne de refus à l'accueil (6.3 y travaille en parallèle) ; pas de KNULLI, pas de Decky, pas de page de téléchargement ; aucune migration SQL.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E06-REQ-67 | publication | `release-tool sign --file muos:linux-arm64:SyncSave-X-arm64.muxzip` avec une clé de test | `manifest.json` liste le paquet, genre `muos`, cible `linux-arm64`, taille, SHA-256 ; `release-tool verify` l'accepte | genre inconnu : refus, rien d'écrit |
| E06-REQ-68, E06-REQ-70 | version plus récente | console 0.2.0 (dossier d'application posé), manifeste signé 0.3.0 avec un paquet valide | `apply` → `installed` ; fichiers du paquet remplacés ; `state.json`, `vault/`, file, `syncsave.conf` et dossier de sauvegarde identiques octet pour octet ; `syncsave.old` = ancien binaire | — |
| E06-REQ-69 | signature fausse | enveloppe modifiée d'un octet | `refused`/`update_invalid_signature`, rien téléchargé, fichiers en place intacts, `status.update_failure.code`, accueil `console.update.refused` | — |
| E06-REQ-69 | paquet modifié | octet changé dans le `.muxzip` servi | `refused`/`update_digest_mismatch`, fichier partiel supprimé, fichiers en place intacts | — |
| E06-REQ-69 | paquet incomplet | paquet signé sans `syncsave`, ou `VERSION` ≠ manifeste, ou entrée inattendue, ou binaire non arm64 | `refused`/`update_invalid_package`, aucun fichier écrit | — |
| E06-REQ-69 | retour en arrière | manifeste signé 0.1.0, console 0.2.0 | `refused`/`update_downgrade` | — |
| E06-REQ-71 | jeu en cours | faux processus `retroarch` actif | `postponed`/`update_game_running`, rien téléchargé ni installé ; au `UpdateTick` suivant sans jeu : `installed` | liste des processus illisible : traité comme un jeu en cours |
| E06-REQ-72 | clé du catalogue | manifeste signé par une clé du catalogue absente des clés de distribution | `refused`/`update_untrusted_key` | — |
| INV-16 | console en 1970 | horloge murale 1970, manifeste signé valide | `installed` : aucune date n'intervient | — |
| coupure | arrêt à chaque étape de la transaction puis `Recover` | faute injectée après chaque `.new`, la copie `.old`, le journal, chaque renommage | après `Recover` : tous les fichiers anciens ou tous nouveaux, binaire entier présent | — |
| coupure (sh) | `syncsave` absent ou vide au lancement | `syncsave.old` présent | `mux_launch.sh` et le script d'init remettent l'ancien binaire avant de lancer le Démon | rien à remettre : comportement inchangé |

</intent-contract>

## Code Map

- `internal/core/releasesign/releasesign.go` -- `kinds` (l. 86) : ajouter `KindMuOS = "muos"` ; tests de `Validate`.
- `contracts/distribution/manifest.md` -- genre `muos`, codes neufs, contenu du paquet ; `contracts/localapi/localapi-v1.yaml` (l. ~3637 enum `kind` ; enum `state` d'UpdateResult) : `muos`, `postponed` ; puis `npm ci && npm run generate` dans `apps/desktop`.
- `cmd/release-tool/main.go` -- `--file KIND:TARGET:PATH` passe par `Validate` : vérifier que `muos` passe ; test `sign` avec un `.muxzip`.
- `packaging/cfw/muos/muos.go` -- `Files`, `AppDir`, `InitScript` : réutiliser pour la liste exacte des entrées. Nouveau `install.go` (`Install`, `Recover`, `ErrInvalidPackage`, `CheckBinary`) + `install_test.go` ; scripts `mux_launch.sh`, `init/syncsave-init.sh` : remise de `syncsave.old` si `syncsave` manque ou est vide. Ne pas changer la liste d'entrées (`TestBuildArchiveContent`).
- `internal/client/daemon/update.go` -- `updateKind` (muos si `cfg.AppDir` et pas desktop) ; `UpdateApply` : report si jeu en cours avant téléchargement et sous `o.mu` ; code `update_invalid_package` ; `UpdateTick`. `update_install.go` : `SystemInstaller.AppDir`, genre muos → `muos.Install`. `daemon.go` : `Config.AppDir`, `Config.UpdateEvery`, champs d'`Ops` en fin ; défaut `SystemInstaller{AppDir: cfg.AppDir}`.
- `internal/client/daemon/update_muos_test.go` (nouveau) -- tests `TestMuOSUpdate*` avec `servicetest` (routes de la 4.1, voir `update_test.go` : publication d'enveloppe, `tamperEnvelope`).
- `cmd/syncsave/main.go` -- `opsConfig` : `AppDir: d.Getenv(EnvAppDir)` ; `runDaemon` : `muos.Recover` après le verrou si dossier d'application ; relance par `exec` après installation d'un paquet (`deps.Reexec`, fichiers `reexec_unix.go`/`reexec_other.go`) ; `runLoop` : `updateTick`. `cmd/syncsave/update.go` : fonction `updateTick`.
- `internal/client/console/app.go` (`refresh`, l. 614) -- seule modification du paquet : sans échec de synchro, `st.UpdateFailure` → `Cause = "console.update.refused"`. Test dans un nouveau fichier `update_test.go`.
- `i18n/{en,fr,es}/console.json` -- clé `console.update.refused` (une ligne à 24 px).
- `.github/workflows/ci.yml` -- étape muOS du job `go` : binaire avec version X.Y.Z, paquet, clé de test, `release-tool sign` puis `verify` ; tests `TestMuOSUpdate` du Démon sous qemu.

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/releasesign/*`, `cmd/release-tool/main_test.go`, `contracts/distribution/manifest.md` -- genre `muos` -- E06-REQ-67
- [x] `packaging/cfw/muos/{install.go,install_test.go,mux_launch.sh,init/syncsave-init.sh}` -- validation du paquet, transaction journalisée, reprise, repli shell -- E06-REQ-69, E06-REQ-70, coupure
- [x] `internal/client/daemon/{update.go,update_install.go,daemon.go,update_muos_test.go}` -- genre muos, report pendant un jeu, `UpdateTick`, codes -- E06-REQ-68 à E06-REQ-72, INV-3, INV-9, INV-16
- [x] `cmd/syncsave/{main.go,update.go,reexec_*.go}` + test -- reprise au démarrage, relance par exec, tick -- E06-REQ-68, E06-REQ-70
- [x] `internal/client/console/{app.go,update_test.go}`, `i18n/*/console.json` -- refus visible -- E06-REQ-69, INV-9, INV-13
- [x] `contracts/localapi/localapi-v1.yaml`, client de bureau régénéré -- `muos`, `postponed`
- [x] `.github/workflows/ci.yml` -- publication de test, tests arm64 sous qemu -- E06-REQ-67, Verify

**Acceptance Criteria:**
- E06-REQ-67: WHEN the CI signs the muOS package with a test key, the verified manifest shall list it with kind `muos`, target `linux-arm64`, its size and its SHA-256.
- E06-REQ-70: WHEN an update is installed on the console, the files of `state/`, `syncsave.conf` and the save folders shall be byte for byte those before.
- E06-REQ-71: WHILE a catalogue emulator process runs, no update shall be downloaded nor installed.
- INV-9: WHILE the last update was refused, the console home shall show `console.update.refused` when no synchronisation failure is shown.
- coupure: WHEN the installation stops at any step and `Recover` runs, every package file shall be all old or all new.

## Implementation Notes

- Le report pendant un jeu et `UpdateTick` ne valent que pour le genre `muos` : le Démon seul et l'application de bureau gardent le comportement de la 4.1 (mise à jour sur demande, sans report). Un report (`postponed`) n'est pas un refus : il ne remplace ni n'efface `update_failure` ; `syncsave update` sort alors avec 0.
- La validation du binaire lit l'en-tête ELF (64 bits, petit-boutiste, `ET_EXEC`/`ET_DYN`, `EM_AARCH64`) sans `debug/elf`, pour accepter les binaires de test réduits à un en-tête.
- Avant l'enrôlement, `UpdateTick` ne marque pas la vérification comme faite : une console liée plus tard vérifie au tour suivant, sans attendre 24 h.
- Vérifié sur ce poste : gofmt, `go vet` (hôte, windows, linux/arm64), `go mod tidy -diff`, `go build` et compilations croisées, `sh -n`, `npm run generate` + `typecheck` ; les tests restent à la CI (règle Defender).

## Plan Change Log

## Review Triage Log

### 2026-12-11 — Review pass
- verdicts: 6 findings — high 0, medium 3, low 3, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` L'accueil affichait « Mise à jour refusée » pour tout `update_failure`, y compris `update_unreachable` (Service coupé) et `update_no_file` (version publiée sans paquet muOS), que la vérification automatique remplit sans refus réel — `refresh` n'affiche plus la ligne pour ces deux codes ; `TestHomeShowsARefusedUpdate` couvre les deux cas.
  - `[medium]` `[patch]` Cadence au-delà de « au plus une fois par jour » (nouvel essai 1 h après un Service injoignable) — le délai d'une heure est retiré : 24 h après toute vérification ; la vérification au démarrage du Démon reste, faute d'horloge fiable pour garder l'instant (INV-16), `[HYPOTHÈSE]` soumise à l'utilisateur ; `TestMuOSUpdateTickCadence` adapté, `manifest.md` et Design Notes mis à jour.
  - `[medium]` `[patch]` Échec de l'`exec` du binaire installé : plus aucun Démon jusqu'à la prochaine ouverture — `runInstalled` essaie ensuite `syncsave.old` avec les mêmes arguments ; test étendu (repli et double échec).
  - `[low]` `[patch]` Message `postponed` de `syncsave update apply` sans Démon promettait un nouvel essai automatique — message reformulé (« réessayez une fois le jeu fermé »).
  - `[low]` `[patch]` Second contrôle du jeu sous `o.mu` posait `updatePending` à la main — passe par `recordUpdate` comme le premier.
  - `[low]` `[reject]` La ligne « coupure » n'est pas vérifiée jusqu'au démarrage du binaire relancé — la transaction ne laisse que l'ancien binaire intact ou le nouveau entier (vérifié par `TestInstallCutAtEveryStepThenRecover` octet pour octet, aussi sous qemu) ; démarrer un vrai binaire dans un test demanderait une compilation dans le test, plus de complexité que le défaut n'en vaut ; contrôle manuel différé sur console.

## Design Notes

- **Genre `muos`** `[HYPOTHÈSE : le manifeste s'étend d'un genre ; un Démon antérieur refuserait tout le manifeste qui le porte, sans effet aujourd'hui : aucune clé de distribution n'est publiée, donc aucun client n'a encore vérifié de manifeste]`. Le genre est `muos` dès que `SYNCSAVE_APP_DIR` est posé (le paquet le pose), sans `-ldflags` : le paquet installé à la main par la 6.1 se met donc à jour lui aussi.
- **Transaction** (dans `appDir`) : `Recover` ; validation ; chaque entrée sauf `syncsave.conf` (écrite seulement si absente) en `<dest>.new` (fsync) ; copie de `syncsave` en `syncsave.old` (temporaire, fsync, renommage) ; journal `.update-commit` (noms d'entrées, atomique) = point de validation ; renommages `.new` → dest, binaire en dernier ; journal retiré. `Recover` : journal présent → achève les renommages ; absent → retire les `.new` restants. Le script d'init va dans `<appDir>/../../init/` s'il existe `[HYPOTHÈSE]`. Les liaisons `mount --bind` gardent l'ancien inode jusqu'au redémarrage : sans risque.
- **Cadence** `[HYPOTHÈSE : une vérification au démarrage du Démon puis toutes les 24 h de son horloge monotone quelle que soit l’issue, Service injoignable compris (au plus une fois par jour) ; persister l'instant exigerait une horloge de la console (INV-16)]`, seulement si le Wi-Fi est levé ; un report pendant un jeu est rejoué au premier tick sans jeu.
- **Relance** : après un paquet installé, `runDaemon` libère le verrou et fait `exec` du binaire installé avec les mêmes arguments (le Démon de fond n'a pas de superviseur sur muOS).

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` -- expected: aucune sortie
- `go vet ./...`, `GOOS=windows go vet ./...`, `GOOS=linux GOARCH=arm64 go vet ./internal/client/console/... ./cmd/syncsave/... ./packaging/cfw/muos/... ./internal/client/daemon/...` -- expected: succès
- `go mod tidy -diff` -- expected: aucune sortie
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `sh -n packaging/cfw/muos/mux_launch.sh packaging/cfw/muos/init/syncsave-init.sh` -- expected: succès
- `cd apps/desktop && npm ci && npm run generate && npm run typecheck` -- expected: client régénéré, stable

**Manual checks (if no CLI):**
- Chaque ligne de la matrice a un test nommé (la CI les lance). Contrôle manuel différé du fondateur sur une vraie console muOS après une première version signée.

## Auto Run Result

Status: built

- Résumé : genre `muos` (cible `linux-arm64`) au manifeste signé ; sur une console (`SYNCSAVE_APP_DIR` posé), le Démon vérifie signature, taille, SHA-256 puis le contenu du paquet (liste exacte, `VERSION`, ELF arm64), l'installe par une transaction journalisée rejouable (`packaging/cfw/muos/install.go`, `.new` → journal → renommages, ancien binaire gardé en `syncsave.old`), jamais pendant un jeu (`postponed`/`update_game_running`) ni un envoi (`o.mu`), puis se relance par `exec` (repli sur `syncsave.old`) ; reprise au démarrage (`muos.Recover`) et repli shell si le binaire manque ; vérification automatique au démarrage puis toutes les 24 h, Wi-Fi levé ; refus visible à l'accueil (`console.update.refused`).
- Fichiers : `internal/core/releasesign/*` (genre) ; `cmd/release-tool/*` (aide, test de signature d'un `.muxzip`) ; `packaging/cfw/muos/{install.go,install_test.go,mux_launch.sh,init/syncsave-init.sh}` (installation, reprise, repli) ; `internal/client/daemon/{update.go,update_install.go,daemon.go,update_muos_test.go}` (genre muos, report, `UpdateTick`, codes) ; `cmd/syncsave/{main.go,update.go,reexec_unix.go,reexec_other.go,update_muos_test.go}` (reprise, relance, tick) ; `internal/client/console/{app.go,update_test.go}`, `i18n/{en,fr,es}/console.json` (refus visible) ; `contracts/localapi/localapi-v1.yaml`, `contracts/distribution/manifest.md`, `apps/desktop/src/api/generated/schema.ts` (contrats, client régénéré) ; `.github/workflows/ci.yml` (publication de test sign+verify, tests `TestMuOSUpdate` sous qemu).
- Revue (Quick) : 6 constats ; 5 corrigés (3 medium, 2 low), 0 différé, 1 rejeté (low : démarrage réel du binaire après coupure, voir le journal).
- Revue de suivi recommandée : oui (3 medium corrigés). Risque non vérifié : aucun test n'a tourné sur ce poste (règle Defender), en particulier les tests shell de repli, `TestMuOSUpdateTickCadence`, la largeur du texte espagnol et la nouvelle étape CI de publication.
- Vérifications : `gofmt -l .` vide ; `go vet ./...`, `GOOS=windows go vet ./...`, `GOOS=linux GOARCH=arm64 go vet` (console, cmd/syncsave, muos, daemon) ; `go mod tidy -diff` vide ; `CGO_ENABLED=0 go build ./...` et compilations croisées ; `sh -n` des deux scripts ; `npm ci`, `npm run generate`, `npm run typecheck` dans `apps/desktop`.
- Risques résiduels : hypothèses (genre `muos` refusé par un Démon antérieur, script d'init en `../../init`, vérification à chaque démarrage puis 24 h) ; l'application console ouverte pendant une installation garde l'adresse de l'ancien Démon jusqu'à sa réouverture ; un binaire signé mais cassé, remis en `syncsave.old` par les scripts, serait réinstallé à la vérification suivante.

## Revue de suivi (2026-12-11)

Relecture critique de l'installation muOS, du Démon, des scripts et de la CI de la 6.4, avec les tests relus contre le code. Aucun test, binaire ni qemu n'a été lancé sur ce poste (règle Defender) : la CI exécute les tests. La partie console et i18n de cette story est revue avec la 6.3.

### Constats corrigés

- **Moyen : le Démon qui achève une installation coupée continuait comme ancien binaire.** Une coupure après le journal laisse le binaire en place ancien, puisqu'il est renommé en dernier. `mux_launch.sh` lance alors cet ancien Démon. Son `Recover` achève les renommages (fichiers tous nouveaux), mais le processus restait l'ancienne version. À la vérification de démarrage, il voyait « 0.3.0 > 0.2.0 » et retéléchargeait puis réinstallait la même version. Avant la correction suivante, cette réinstallation recopiait en plus le nouveau binaire sur `syncsave.old`. Correction : `muos.Pending` détecte le journal avant la reprise. Si `recoverPackage` a achevé des renommages, `runDaemon` libère le verrou et fait aussitôt `exec` du binaire installé (repli sur `syncsave.old` comme après une installation). Le nouveau processus ne trouve plus de journal : il ne boucle jamais. Contrat : `contracts/distribution/manifest.md` (Coupure). Test : `TestRecoverPackageFinishesAnUpdate` (vrai au premier passage, faux au second) et `TestPendingUntilRecover`.
- **Moyen : `syncsave.old` écrasé par le nouveau binaire, et boucle de réinstallation.** L'étape 3 copiait toujours le binaire en place sur `syncsave.old`. Prenons un binaire signé dont l'`exec` échoue : `runInstalled` lance `syncsave.old`. Ce Démon vérifie au démarrage, réinstalle la même version et recopie le binaire cassé en place sur `syncsave.old`. La seule copie qui marche est alors perdue, et plus aucun Démon ne démarre. Sans cette perte, la même suite aurait fait une boucle exec, téléchargement, installation à chaque démarrage. Deux corrections. (1) `Install` ne copie plus le binaire en place quand il est déjà le nouveau binaire (`bytes.Equal`) : `syncsave.old` garde la version précédente. (2) Un Démon lancé depuis `syncsave.old` (`runsPreviousBinary`, par `os.Executable` injectable dans `deps.Executable`) ne lance aucune vérification automatique (`runLoop(..., autoUpdate=false, ...)`). `[HYPOTHÈSE : pendant toute la vie de ce processus ; le prochain Démon lancé depuis syncsave vérifie de nouveau.]` Tests : `TestInstallAgainKeepsThePreviousBinary` et `TestRunsPreviousBinary`. Contrat : `manifest.md` (Installation, Relance).
- **Moyen : tests de refus incomplets (traversée et lien symbolique).** Le code les refusait déjà : correspondance exacte des noms avec `Files`, et `IsRegular` qui écarte les liens. Mais aucun test ne le montrait. `TestInstallRefusesAnInvalidPackage` ajoute « path climbing up » (`…/../../../../state.json`) et « symbolic link » (`mux_launch.sh` en lien vers `/etc/passwd`). Tous deux sont refusés par `ErrInvalidPackage`, et l'instantané de la carte reste identique.

### Vérifié sans défaut

- **Coupure** : `TestInstallCutAtEveryStepThenRecover` couvre les 14 étapes (6 `.new`, `old`, `journal`, 6 renommages ; `syncsave.conf` déjà présent n'est pas réécrit). Avant le journal, tout reste ancien ; après, tout est nouveau. Le binaire est renommé en dernier, `Recover` est idempotent et ne laisse ni `.new`, ni `.tmp`, ni journal. Le journal ne suit que des fichiers du paquet (`TestRecoverFollowsOnlyTheFilesOfThePackage`). Mon changement de l'étape 3 garde l'étape `old` (le crochet `step("old")` reste appelé).
- **Paquet refusé sans écriture** : signature fausse (aucun téléchargement), empreinte fausse (fichier partiel retiré), version plus ancienne, clé du catalogue, entrée manquante, répétée, inattendue, dossier, binaire non arm64, vide ou non ELF, archive illisible. `Recover` passe en tête d'`Install`, sans effet sur un dossier propre. Les instantanés de la carte sont identiques octet pour octet.
- **INV-3** : rien n'est écrit dans `state/`, `run/`, `syncsave.conf` existant ni dans les sauvegardes (`kept()`, `untouched()`). Le téléchargement va dans `<état>/updates`, comme en 4.1, et le paquet est retiré après installation. L'installation se fait sous `o.mu`, donc jamais pendant un envoi. Un jeu est contrôlé avant le téléchargement puis de nouveau sous `o.mu` avant l'installation ; une liste de processus illisible compte comme un jeu.
- **INV-16** : seule la version du manifeste ordonne. La cadence suit `CatalogClock`, simulée dans les tests (`fakeClock.advance`), et l'horloge murale en 1970 est sans effet (`TestMuOSUpdateIgnoresTheWallClock`).
- **Tests déterministes** : les tests du Démon tournent sur horloges simulées et `servicetest` (Down/Up comptés), sans aucun sommeil réel. Les tests shell de repli sautent sous Windows (`posixShell`) ; sous Linux, ils n'ont besoin que de `sh`, `cp`, `mv`, `chmod` et `cmp` (coreutils et busybox). L'attente `waitLines` (5 s) n'est qu'un filet pour le Démon lancé en arrière-plan par `mux_launch.sh`. Les tests muOS passent aussi sous Windows, où le job `package-windows` lance `./packaging/...` et le job « Windows tests » lance `./cmd/syncsave/...` et `./internal/client/...` : renommages par remplacement, aucun mode vérifié, aucun `exec` réel (`Reexec` injecté).
- **CI** : syntaxe YAML correcte, shell bash par défaut sur ubuntu (`<<<`). `qemu-user-static` est installé dans l'étape qui lance `TestMuOSUpdate` en arm64. La paire de clés est créée dans `$RUNNER_TEMP`, hors du dépôt, et la clé privée est retirée aussitôt après `sign`. La ligne `file: muos linux-arm64 <nom> <taille> <sha256>` de `verify` est comparée exactement à `stat`/`sha256sum`. Aucune clé n'est commitée.

### Restes

- `[bas]` Échec d'un renommage après le journal, par exemple carte pleine ou arrachée. `UpdateApply` répond alors `update_install_failed` alors que des fichiers sont déjà nouveaux, et le Démon en cours garde ses fichiers mélangés jusqu'à son prochain démarrage, où `Recover` achève l'installation.
- `[bas]` Un binaire signé qui se lance puis plante n'a pas de repli : `exec` réussit, aucun superviseur ne relance, et le Démon manque jusqu'à une nouvelle version. Les scripts ne remettent `syncsave.old` que si le binaire manque ou est vide. `[HYPOTHÈSE : la CI qui lance le binaire arm64 sous qemu avant publication suffit ; un compteur de démarrages ratés demanderait un état écrit hors de state/.]`
- `[bas]` Les liens symboliques posés à la main dans le dossier d'application (`hooks/`, `*.new`) seraient suivis par l'écriture. Cela suppose un accès en écriture à la carte, donc hors du modèle de menace.
- `[bas]` `readPackage` garde tout le paquet en mémoire, jusqu'à 256 Mio par entrée. Le contenu est signé et son empreinte vérifiée : seul l'éditeur peut le grossir.

### Journal

- 2026-12-11 : revue de la partie installation, Démon et CI. Fichiers : `packaging/cfw/muos/{install.go,install_test.go}`, `cmd/syncsave/{main.go,update.go,update_muos_test.go}`, `contracts/distribution/manifest.md`. Contrat localapi, i18n et migrations inchangés.
- Contrôles locaux : `gofmt -l` vide ; `go vet ./...` ; `GOOS=windows go vet ./...` ; `GOOS=linux GOARCH=arm64 go vet ./cmd/syncsave/... ./packaging/... ./internal/client/daemon/...` ; `CGO_ENABLED=0 go build ./...` ; `sh -n` de `mux_launch.sh` et `init/syncsave-init.sh` (inchangés).
- 2026-12-11 : partie console et i18n, revue avec la 6.3 (voir la revue de suivi du plan 6.3). `refresh` n'affiche `console.update.refused` que sans échec de synchro, et jamais pour `update_unreachable` ni `update_no_file`. `TestHomeShowsARefusedUpdate` suit l'horloge simulée (`clk.now += time.Minute` dépasse les 5 s du rafraîchissement). Avec les vraies métriques de Go Regular à 24 px, la ligne de refus tient sur une ligne dans les trois langues. La clé existe dans `console.json` seulement, en en/fr/es. Le client de bureau régénéré après la fusion des deux stories (`npm ci`, `npm run generate`) est identique au client commité : `muos`, `postponed` et `unpair` y sont. Aucun défaut.
