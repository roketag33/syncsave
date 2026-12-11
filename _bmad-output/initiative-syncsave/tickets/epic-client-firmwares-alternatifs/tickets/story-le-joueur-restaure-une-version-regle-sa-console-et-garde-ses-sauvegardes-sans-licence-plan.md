---
title: "Story 6.3 — Le joueur restaure une version, règle sa console et garde ses sauvegardes sans licence"
type: feature
ticket: '3'
created: '2026-12-11'
status: built
baseline_revision: 'c73368ef94377e1dcb0ad47dec2ee4618ff204c7'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/tickets/story-le-joueur-restaure-une-version-regle-sa-console-et-garde-ses-sauvegardes-sans-licence.md
  - _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/tickets/story-la-console-joue-hors-reseau-envoie-a-l-extinction-et-rattrape-au-retour-du-wi-fi-plan.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
  - contracts/openapi/syncsave-v1.yaml
  - contracts/licence/licence-token.md
  - i18n/i18n.go
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E06-REQ-54, E06-REQ-55, E06-REQ-56, E06-REQ-57, E06-REQ-58, E06-REQ-59, E06-REQ-60, E06-REQ-61, E06-REQ-62, E06-REQ-63, E06-REQ-64, E06-REQ-65, E06-REQ-66 ; INV-7, INV-13, INV-15, INV-16

**Problem:** La console n'a ni détail de jeu (historique, restauration), ni réglages (langue, disposition, appui simple, désappairage, version du catalogue, QR de l'espace compte, aide save state), ni écran de licence suspendue ; le Service refuse qu'un Appareil se retire lui-même, et le Démon n'expose pas les jours d'essai restants.

**Approach:** Réutiliser ce que le Démon et l'API locale font déjà (`History`, `Restore`, `Export`, `AccountLink`, `PurchaseLink`, `Status.Catalog`, `Status.Licence`) et ajouter : une route Service de retrait de l'Appareil courant + `Ops.Unpair` + route locale ; `trial_days_left` dans `LicenceStatus`, calculé sur l'heure du Service ; dans `internal/client/console`, les écrans ECR-44 (historique, restauration par maintien), ECR-46 (réglages, QR compte, aide, désappairage par maintien) et la variante console d'ECR-27 (QR d'achat, « Récupérer mes sauvegardes »), avec des réglages gardés dans un fichier de l'état local.

## Boundaries & Constraints

**Always:** INV-7 (restauration par `Restore` du Démon : la locale part au coffre avant écriture), INV-13 (toute clé neuve en en/fr/es, mêmes variables, vouvoiement en fr, tutoiement en es), INV-15 (licence suspendue : porte, restauration, export et appareils restent ; seule la synchro de nouvelles versions s'arrête, règle 7.2 inchangée ; la console affiche, ne décide pas), INV-16 (ordre de l'historique = ordre du Service ; jours d'essai = `upload_until` − dernière heure du Service, jamais l'horloge de la console). Aussi INV-3 (aucune écriture pendant que l'émulateur tourne : chemin `Restore`/`fsx` inchangé), INV-4/5 (aucun tri ni recommandation). Désappairage et restauration : maintien de A 800 ms, ou un appui si l'appui simple est choisi ; jamais un appui unique par défaut (CONF-6). Chaque écran tient dans 640 × 480 avec les vraies métriques (Go Regular/Bold), aucun texte sous 20 px, barre d'aide en bas. Tests déterministes (horloges simulées, aucun temps réel, aucun ordre de goroutines). Code et commentaires en anglais ; texte avec `\` par Edit/Write ; données synthétiques.

**Never:** Ne jamais lancer `go test`, `go run`, qemu ni un binaire construit (règle Defender). Aucune saisie de clé de licence ni achat à la manette. Aucun réglage de muOS ni de RetroArch modifié (l'aide explique seulement). Ne pas changer la porte, le rattrapage, l'extinction ni ECR-43 de 6.1/6.2 (sauf l'appui simple sur ECR-43, exigé par E06-REQ-58). Ne pas changer les règles de licence de 7.2 ni le format du jeton. Hors périmètre : mise à jour signée (6.4), KNULLI, stockage du joueur (E08), affichage de `hosting.ended` sur la console. Pas de migration SQL (si inévitable : 0015).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E06-REQ-54, INV-16 | ouvrir un jeu | A sur un jeu de l'accueil ; `History` rend 12 Versions, `device_saved_at` en désordre | ECR-44 : versions dans l'ordre rendu par le Démon (Service), chacune origine (« Sur cette console » / nom), session, « envoyée » + date `received_at` ; « Version actuelle » sur `head` ; défilement, au plus N lignes visibles sans déborder | `service_unreachable` : `desktop.history.offline` ; vide : `desktop.history.empty` |
| E06-REQ-55 | maintien de A | A tenu 799 ms puis 800 ms sur une ancienne Version | 799 ms : rien ; 800 ms : `Restore(adapter, title, version)` ; message `desktop.restore.done` (ou `on_close` si item `emulator_running`, `kept_in_conflict` si `head != version_id`) ; historique relu | refus : `desktop.restore.error.<code>` connu sinon `generic`, écran gardé ; A sur `head` : `decky.history.nothing_to_restore`, aucun appel |
| E06-REQ-58 | appui simple | réglage `simple_press` vrai | un appui A restaure (ECR-44) ou choisit (ECR-43, porte comprise) ; aide « {button} : reprendre » | — |
| E06-REQ-56, E06-REQ-57 | langue et disposition | choisir `es` puis `xbox` dans ECR-46 ; relancer l'application (nouvel `App` sur le même dossier d'état) | tous les écrans en espagnol, glyphes Xbox (A en bas) ; réglages relus du fichier | fichier illisible : réglages de `syncsave.conf` ; écriture refusée : message, réglage appliqué pour la session |
| E06-REQ-59 | désappairer | maintien de A sur « Désappairer » puis confirmation par maintien | `Unpair` : Service `DELETE /v1/devices/current` ; jeton, `device_id`, jeton de licence, accès au stockage oubliés ; dossiers RetroArch intacts ; retour ECR-40 | Service injoignable : refus `service_unreachable`, console toujours reliée ; Service `401 invalid_device_token` : oublié quand même |
| E06-REQ-60, E06-REQ-62 | ouvrir ECR-46 | `Status.Catalog.Version` = 7 | « Catalogue : version 7 » ; entrée Aide → texte sur le save state automatique ; fichiers de l'arborescence muOS simulée identiques avant/après | — |
| E06-REQ-61 | espace compte | « Espace compte » | `AccountLink` ; QR dont les modules égalent `qr.Encode(link.URL)` ; texte d'usage (10 min, usage unique) | `service_unreachable` : message Wi-Fi, aucun QR |
| E06-REQ-63, E06-REQ-64, INV-15 | essai terminé | `Status.Licence.cause = licence_trial_ended` (horloge du Service simulée) | à l'ouverture : écran ECR-27 console (`licence.paused`, adresse `<server>/buy`, QR du lien `PurchaseLink`, sinon de `<server>/buy`) ; A : « Récupérer mes sauvegardes » → `Export(<export_dir>/<n>)`, résultat affiché ; B : accueil ; `prepare`, porte et `Restore` réussissent ; aucune Sauvegarde supprimée | `PurchaseLink` en échec : QR de l'adresse publique ; export en échec : cause affichée |
| E06-REQ-63 (variantes) | autres causes | `licence_refunded`, `licence_expired`, `licence_device_limit`, autre | clé propre (remboursée, reconnecter, sièges) ou générique ; jamais de saisie de clé | — |
| E06-REQ-65 | jeton valide hors ligne | `Status.Offline`, `Licence.checked`, sans `cause`, jeton émis il y a 20 jours | aucun texte de licence sur aucun écran | — |
| E06-REQ-66, INV-16 | essai | jeton `trial`, `upload_until` = heure du Service + 8 j 3 h, heure système 1970 | `LicenceStatus.trial_days_left` = 9 ; ECR-46 « 9 jours d'essai restants » | sans `upload_until` (sans siège) : champ absent, rien affiché |

</intent-contract>

## Code Map

- `internal/server/api/accounts.go` (`handleRemoveDevice` l. 238), `api.go` (table de routes l. 170, mux l. 312) -- nouvelle route `DELETE /v1/devices/current` : `s.store.RemoveDevice(ctx, dev.PlayerID, dev.ID, "")` (un `currentDeviceID` vide saute le refus `ErrCurrentDevice` et ferme toutes les sessions web émises par l'Appareil ; aucune modification du magasin) ; répond `200` + `deviceRecord`. Le motif littéral `/v1/devices/current` prime sur `{device_id}` (mux Go). Ajouter la route aux listes de routes et tests (`internal/server/api/*_test.go`, chercher `handleRemoveDevice` et la liste qui doit égaler le contrat ; `internal/contracttest`).
- `contracts/openapi/syncsave-v1.yaml` (l. 1750) -- décrire `/v1/devices/current` `delete` (`operationId: removeCurrentDevice`, 200 `DeviceRecord`, 401) ; mettre à jour la phrase d'en-tête l. 27.
- `internal/client/service/account.go` (`RemoveDevice` l. 102) -- `RemoveCurrentDevice(ctx) (protocol.DeviceRecord, error)`.
- `internal/client/daemon/account.go` (`RemoveDevice` l. 625) -- `Ops.Unpair(ctx) (UnpairResult, error)` sous le verrou d'état habituel : `o.client(st)` (sinon `not_enrolled`) ; appel Service ; succès ou erreur `invalid_device_token`/`device_removed` → `forgetDevice(st)` : `DeviceToken`, `DeviceID`, `LicenceToken`, `LicenceRefusal`, `Storage` vidés ; `ServerURL`, `PlayerID`, liaisons, file, coffre gardés (un retour sur le même compte garde la file, `adopt` ne vide qu'au changement de Joueur) ; `o.save`. Ne touche aucun fichier hors `state.json`. Erreur réseau : `service_unreachable`, rien oublié. `UnpairResult{Unpaired bool \`json:"unpaired"\`; QueueLength int \`json:"queue_length"\`}`. Vérifier que la boucle du Démon (`Tick`) tolère un état non enrôlé.
- `internal/client/daemon/daemon.go` (`Executor` l. 92) -- ajouter `Unpair` à l'interface si elle liste les opérations ; `internal/client/localapi/localapi.go` (routes l. 63-111, mux l. 235-292, `statusOf` l. 648) + `client.go` -- `POST /v1/devices/unpair` (sans corps) → `Client.Unpair`. `contracts/localapi/localapi-v1.yaml` : chemin `operationId: unpair`, schéma `UnpairResult`.
- `internal/client/daemon/licence.go` (`LicenceStatus` l. 29, `licenceStatus` l. 174) -- `TrialDaysLeft *int \`json:"trial_days_left,omitempty"\`` : seulement si le jeton vérifié est `trial` et `upload_until` non nul ; `now` = max(`issued_at` du jeton, `st.LastServiceTime`) ; jours = arrondi supérieur de (`upload_until` − now) en jours de 24 h, plancher 0 (même règle que `trialDaysLeft` de `internal/server/web/account.go:787` : la déplacer dans `internal/core/licence` et la partager). Pendant l'essai, `upload_until` = fin d'essai (contrat du jeton : min(fin d'essai, `expires_at`), et l'essai de 14 j finit avant `expires_at` = émission + 30 j). Contrat `localapi-v1.yaml` `LicenceStatus` : champ facultatif.
- `internal/client/console/api.go` -- ajouter à `API` : `History`, `Restore`, `Export`, `AccountLink`, `PurchaseLink`, `Unpair` (signatures de `*localapi.Client`) ; `cmd/syncsave/console.go` l. 22 garde la vérification de type. Mettre à jour les faux `API` des tests (`fakeAPI` dans `app_test.go`, `conflict_test.go`, `home_test.go`).
- `internal/client/console/buttons.go` -- `ActionLeft`, `ActionRight` (croix), `ActionOther` (bouton du haut, alias de `ActionNewCode` : même position, libellé X/Y) ; sur l'accueil, le bouton du haut ouvre les réglages.
- `internal/client/console/config.go` -- `Config.SimplePress bool`, `ExportDir string` (clé `export_dir`, défaut `<SYNCSAVE_APP_DIR>/exports` posé par `cmd`), `BuyURL` (clé `buy_url`, défaut `Server + "/buy"`) ; nouveau `settings.go` : `Settings{Lang, ButtonLayout string; SimplePress bool}` lus/écrits en JSON dans `<state>/console-settings.json` par `state.WriteFileAtomic` ; `Apply(cfg)` superpose aux valeurs de `syncsave.conf`. L'`App` reçoit un `SettingsStore` (interface `Load/Save`, faux en mémoire dans les tests).
- `internal/client/console/app.go` -- états neufs : `ScreenGame` (ECR-44), `ScreenSettings` (ECR-46), `ScreenAccountQR`, `ScreenHelp`, `ScreenUnpair` (confirmation par maintien), `ScreenLicence` (ECR-27 console), `ScreenNotice` (résultat d'une restauration ou d'un export, retour par A/B). Accueil : A sur un jeu → `History(adapter, title)` (adapter = Binding de la Sauvegarde dans `Status.Saves`, clé de `Games`) ; le bouton du haut → réglages. Maintien : généraliser `holding/holdStart/m.Hold` à ECR-44 et à ECR-46 (Désappairer) ; `SimplePress` : l'appui agit tout de suite (ECR-43 compris). Au `Start`, si `Status.Licence.Cause != ""` : ECR-27 une fois par session d'application (B → accueil) ; `refresh` garde la cause pour l'accueil (état global `console.global.paused` après « Échec », avant « Hors ligne »). `GameLine` gagne `Key *protocol.SaveKey`, `Adapter string`.
- `internal/client/console/render.go` -- un rendu par écran neuf, ajouté à `allScreens` et à `sampleModel` (tests de rendu existants) ; réutiliser `title`, `row`, `option`, `help`, `paragraph`, `drawQR`, `displayURL`, `formatSession`, `versionLines`, la jauge `hold-to-confirm` d'ECR-43. ECR-44 : lignes de deux textes (origine ; session · état), nombre visible calculé pour finir au-dessus du filet d'aide. ECR-27 : texte de cause (paragraphe), adresse, QR à droite ou dessous, aide « A : Récupérer mes sauvegardes   B : retour ».
- `i18n/{en,fr,es}/common.json` -- `licence.paused` et `hosting.ended` (textes du tableau Voix et ton d'EXPERIENCE.md ; variable `{date}` dans les trois langues). `i18n/{en,fr,es}/console.json` -- clés `console.*` neuves seulement : réglages (titre, langue, disposition, appui simple oui/non, désappairer, confirmation, catalogue `{version}`, espace compte, aide, essai `_one`/`_other` `{n}`, licence), aide save state, ECR-27 console (remboursée, reconnecter, sièges, générique, adresse, récupérer, export réussi `{path}` / échec), aides de boutons (« reprendre », « réglages », « changer »). Réutiliser `desktop.history.*`, `desktop.restore.*`, `decky.history.nothing_to_restore`, `language.en/fr/es`, `console.conflict.sent`, `conflict.this_device`, `conflict.from_device`, `conflict.session`.
- `cmd/syncsave/console.go` (`runConsoleApp`, `runGate`) -- charger les réglages du dossier d'état et les appliquer (application et porte : appui simple sur ECR-43) ; `ExportDir` par défaut sous l'application ; l'export choisit `<export_dir>/<n>`, premier `n ≥ 1` absent (jamais d'horloge).
- `packaging/cfw/muos/syncsave.conf.tmpl` (+ liste exacte de `muos_test.go` si le contenu y est vérifié) -- `buy_url=`, `export_dir=` commentés ou vides (défauts calculés).
- Réutiliser dans les tests : `fakeAPI`, `fakeClock`/`gateClock`, `TestHomeKeepsSixGames`/`TestConflictScreenFitsAboveTheGauge` (modèle de contrôle de place : dernier texte au-dessus du filet d'aide, trois langues, pire cas), `servicetest`, `newDevice`/`fakeExec` de `cmd/syncsave/main_test.go`, arborescence muOS de `internal/client/daemon/muos_test.go`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/server/api/{api.go,accounts.go}` + tests, `contracts/openapi/syncsave-v1.yaml`, `internal/client/service/account.go` -- retrait de l'Appareil courant -- E06-REQ-59
- [x] `internal/core/licence` + `internal/server/web/account.go`, `internal/client/daemon/licence.go` + test -- `trial_days_left` sur l'heure du Service -- E06-REQ-66, INV-16
- [x] `internal/client/daemon/account.go` + test (vrai `state.json`, `servicetest`, dossier RetroArch intact), `internal/client/localapi/*` + test, `contracts/localapi/localapi-v1.yaml` -- `Unpair`, route locale, `trial_days_left` au contrat -- E06-REQ-59
- [x] `apps/desktop` -- `npm ci` puis `npm run generate` ; commiter `src/api/generated/schema.ts` -- contrat changé
- [x] `internal/client/console/{api.go,buttons.go,config.go,settings.go,app.go,render.go}` -- écrans ECR-44, ECR-46, QR compte, aide, désappairage, ECR-27 console, réglages persistés, appui simple -- E06-REQ-54 à E06-REQ-65
- [x] `internal/client/console/*_test.go` -- un test nommé par ligne de la matrice ; tests de place (chaque écran neuf, trois langues, pire cas : 12 versions, cause la plus longue, QR) ; QR = `qr.Encode(url)` -- INV-13, E06-REQ-28
- [x] `i18n/{en,fr,es}/{common,console}.json` -- clés neuves alignées -- INV-13
- [x] `cmd/syncsave/console.go` + test, `packaging/cfw/muos/syncsave.conf.tmpl` -- réglages chargés par l'application et la porte, dossier d'export -- E06-REQ-56 à E06-REQ-58, E06-REQ-64

**Acceptance Criteria:**
- E06-REQ-64, INV-15: WHILE `Status.Licence.cause` is set, `syncsave console gate retroarch` shall still run `prepare` and exit 0, and the console restoration and export shall still call the Daemon.
- E06-REQ-59: WHEN unpairing succeeds, `state.json` shall hold no device token and every file of the simulated RetroArch save folder shall be byte-identical.
- E06-REQ-62: WHEN ECR-46 and its help are rendered, no file of the simulated muOS tree shall change.
- E06-REQ-58: WHERE simple press is off, a single press of A shall never call `Restore`, `Resolve` or `Unpair`.
- INV-13: WHEN the i18n catalogue is checked, every new key shall exist in en, fr and es with the same placeholders.

## Implementation Notes

- Service : `DELETE /v1/devices/current` (`handleRemoveCurrentDevice`, `store.RemoveDevice` avec `currentDeviceID` vide, aucune modification du magasin) ; `servicetest` la sert aussi. `licence.TrialDaysLeft` déplacé dans `internal/core/licence`, partagé avec la page web.
- Démon : `Ops.Unpair` (oublie jeton, `device_id`, jeton et refus de licence, accès au stockage ; garde `ServerURL`, `PlayerID`, file, coffre ; `invalid_device_token` oublie quand même) ; `LicenceStatus.trial_days_left` sur max(`issued_at`, `last_service_time`, heure du Service vue). Route locale `POST /v1/devices/unpair`.
- Console : `menu.go` (logique ECR-44, ECR-46, QR compte, aide, désappairage en deux maintiens, ECR-27, avis), `render_menu.go` (rendus), `settings.go` (`console-settings.json`, `NextExportDir`) ; maintien généralisé (`confirm`/`holdDone`) ; ECR-44 : 3 versions visibles `[HYPOTHÈSE]` ; « Synchro en pause » est un état de l'accueil, non focalisable `[HYPOTHÈSE]`.
- Contrats : `syncsave-v1.yaml` (route neuve), `localapi-v1.yaml` (`unpair`, `UnpairResult`, `trial_days_left`) ; client de bureau régénéré (`schema.ts`, `operations.ts`, `local-api-routes.json`). i18n : `licence.paused`, `hosting.ended` (common) et 46 clés `console.*` en en/fr/es. Aucune migration.
- Vérifié sur ce poste : gofmt, go vet (hôte, windows, linux/arm64), go mod tidy -diff, CGO_ENABLED=0 go build, `npm run generate` stable, `npm run typecheck`. Aucun test lancé (règle Defender).

## Plan Change Log

## Review Triage Log

### 2026-12-11 — Review pass
- verdicts: 11 findings — high 0, medium 6, low 5, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` critère E06-REQ-64/INV-15 sans test (porte et restauration sous cause de licence) — intégré : test de la porte avec cause, test console B depuis ECR-27 puis restauration par maintien.
  - `[medium]` `[patch]` critère E06-REQ-62 sans comparaison de l'arborescence muOS — intégré : instantané avant/après ECR-46 et aide.
  - `[medium]` `[patch]` lignes de matrice sans test (historique hors ligne et vide, essai sans `upload_until`, dossier d'export par défaut) — intégré.
  - `[medium]` `[patch]` test de place sans le pire cas (causes les plus longues, export partiel avec chemin long) — intégré.
  - `[medium]` `[patch]` ECR-27 invite à acheter pour `licence_expired` et `licence_device_limit` — intégré : texte d'achat et QR seulement quand l'achat est le remède.
  - `[low]` `[patch]` « 0 jours d'essai restants » une fois l'essai fini — intégré : ligne masquée à 0 ou avec une cause.
  - `[medium]` `[patch]` l'écran d'extinction ECR-45 ignore la langue choisie (E06-REQ-56) — intégré : réglages appliqués à l'affichage seul, aucune borne ni logique changée.
  - `[low]` `[patch]` `export_dir` relatif : tout export échoue (`invalid_path`) — intégré : chemin relatif joint au dossier de l'application.
  - `[low]` `[reject]` ECR-27 non joignable depuis l'accueil hors ouverture automatique — joignable en deux appuis par Réglages > Licence ; rendre l'état global focalisable ajoute une entrée et menace les six jeux visibles.
  - `[low]` `[patch]` `SetExportDir` jamais appelé — intégré : supprimé.
  - `[low]` `[reject]` cases et notes du plan non remplies — remarque sur le plan sans défaut de code ; complétées à la finalisation.

## Design Notes

- **Retrait de soi** `[HYPOTHÈSE : route neuve DELETE /v1/devices/current ; la route de 7.1 refuse current_device pour la liste des appareils du bureau et du web, la note de la story supposait l'inverse]`. Après retrait, `PlayerID` et la file restent : un nouvel appairage au même compte reprend l'envoi en attente ; un autre compte vide tout (`adopt`). `[HYPOTHÈSE : désappairage permis même avec des versions en attente ; l'écran de confirmation le dit et les fichiers restent dans les dossiers]`.
- **Jours d'essai** : aucun champ neuf au jeton ni au Service ; `upload_until` d'un jeton `trial` est la fin d'essai. `[HYPOTHÈSE]`.
- **ECR-27 console** : montré automatiquement une fois à l'ouverture de l'application, puis par l'entrée « Licence » des réglages et l'état global « Synchro en pause » de l'accueil (aucune ligne de plus : six jeux visibles). Texte d'adresse = `buy_url` ; QR = lien d'achat à usage unique du Démon (achat rattaché au compte, PARC-10), sinon `buy_url`. `hosting.ended` : clé créée, non affichée sur la console tant que le Démon n'expose pas la date de suppression posée par le Service `[HYPOTHÈSE]`.
- **Export** dans `<export_dir>/<n>` `[HYPOTHÈSE : défaut <dossier de l'application>/exports]`.
- **Réglages** dans `<état>/console-settings.json` `[HYPOTHÈSE]` ; langue par défaut : `lang` de `syncsave.conf` (posé à l'empaquetage), sinon `en` ; lecture de la langue de muOS reportée `[HYPOTHÈSE]`. Navigation : ↑/↓ entre entrées, ←/→ ou A change une valeur ; bouton du haut de l'accueil = réglages `[HYPOTHÈSE]`.
- **Aide save state** `[HYPOTHÈSE : texte générique RetroArch (Menu rapide > Options/Réglages > Sauvegarde > chargement automatique de la sauvegarde instantanée) ; à relire sur muOS]`.
- **Code répété** : le maintien est généralisé dans `App` (un seul mécanisme pour ECR-43, ECR-44, désappairage) plutôt que copié.

## Verification

Ne lancer aucun test ni binaire sur ce poste (règle Defender) ; la CI exécute les tests.

**Commands:**
- `gofmt -l $(git ls-files '*.go')` -- expected: aucune sortie
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: succès
- `GOOS=linux GOARCH=arm64 go vet ./internal/client/console/... ./cmd/syncsave/...` -- expected: succès
- `go mod tidy -diff` -- expected: aucune sortie
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `cd apps/desktop && npm run generate && git diff --exit-code src/api/generated` (après commit du généré) -- expected: aucun écart

**Manual checks (if no CLI):**
- Chaque ligne de la matrice a un test nommé ; contrôle manuel différé par le fondateur sur muOS : restaurer, changer la langue, scanner le QR de l'espace compte.

## Auto Run Result

Status: built

- Livré : retrait de l'Appareil courant (`DELETE /v1/devices/current`), `Ops.Unpair` et route locale, `trial_days_left` sur l'heure du Service, écrans console ECR-44 (historique et restauration par maintien), ECR-46 (réglages, QR de l'espace compte, aide, désappairage en deux maintiens), variante console d'ECR-27 avec « Récupérer mes sauvegardes » (export), réglages persistés appliqués à la porte et à l'extinction.
- Revue rapide : 11 constats, 9 correctifs intégrés (tests des critères, achat seulement quand il aide, ligne d'essai masquée, langue de l'écran d'extinction, export_dir relatif, code mort), 2 rejetés.
- Vérifications après correctifs (2026-12-11) : gofmt, go vet (hôte, windows, linux/arm64), go mod tidy -diff, CGO_ENABLED=0 go build. Tests en CI seulement (règle Defender) ; les tests de place n'ont jamais tourné.
- followup_review_recommended: true

## Revue de suivi (2026-12-11)

Revue critique des stories 6.3 et 6.4 ensemble, après leur fusion sur `main` (e12d72e). Aucun test ni binaire n'a été lancé sur ce poste (règle Defender) : chaque test de la 6.3 a été relu contre le code, pas à pas, et les tests de place ont été recalculés hors de Go. La partie installation de la 6.4 est dans le plan 6.4.

### Méthode des tests de place

Un script Python (fontTools) rejoue la mise en page de `render_menu.go` avec les fichiers `Go-Regular.ttf` et `Go-Bold.ttf` du module `golang.org/x/image` v0.49.0. Il reprend les règles de `opentype` en `HintingFull` : avances arrondies au pixel, ascendante et descendante arrondies au pixel supérieur. Les polices Go n'ont ni table `kern` ni `GPOS`. Le script retrouve les interlignes des revues précédentes (33 px à 24 px, 40 px à 30 px, 30 px à 22 px), puis reprend `wrap` et `fit` et les textes réels de `i18n/{en,fr,es}`. Il calcule la limite des tests : haut de la barre d'aide (430 px), moins 34, soit 396 px.

### Constats corrigés

- `[moyen]` Fermeture des sessions web au retrait de soi : aucun test. `DELETE /v1/devices/current` appelle `store.RemoveDevice` sans Appareil courant, pour que toutes les sessions web ouvertes par la console se ferment. Ni le test d'API ni celui du magasin ne le vérifiaient, et l'effet sur un autre Joueur n'était pas vérifié non plus. `TestRemovingADeviceClosesItsWebSessions` (`internal/server/store/accountweb_test.go`) couvre maintenant le retrait de soi : les deux sessions de la console sont fermées et celles des autres Appareils restent. Retirer l'Appareil d'un autre Joueur répond `ErrDeviceNotFound` sans fermer sa session. Le code ne change pas.

### Vérifié sans défaut

- **Tests de place, 640 × 480, en/fr/es, pire cas.** Aucun texte ne passe sous 396 px :
  - ECR-44 : titre, refus de 3 lignes et 3 versions de 2 lignes, fin à 352 px.
  - ECR-46 : 7 entrées et `save_failed` sur 2 lignes, 377 px.
  - Désappairage en français (2 en attente, hors ligne) : 360 px.
  - ECR-27 (cinq causes, colonne de 383 px à côté du QR, ligne d'achat, erreur) : 371 px.
  - Aide sur le save state : 315 px.
  - Espace compte : 237 px, à côté d'un QR de 180 px.
  - Avis d'export : le chemin `/mnt/mmc/MUOS/application/SyncSave/exports/12.` tient sur une ligne en gras, donc l'assertion « exports/12 » tient.

  Aucune entrée d'ECR-46 n'est abrégée. Aucune aide n'est coupée, y compris « Mantén A: retomar esta » sur la moitié de barre et « A : récupérer mes sauvegardes » à la suite. `TestRenderEveryScreen` (clés connues, aucun `{}`, rien sous 20 px) est tenu par les modèles d'échantillon. Aucune mise en page n'a eu besoin d'être réduite.
- **Logique des tests relue contre le code** : `TestHistoryKeepsTheOrderOfTheDaemon`, `TestRestoreHold799And800`, `TestUnpairNeedsTwoHolds`, `TestSinglePressNeverActsByDefault`, `TestSettingsPersistAcrossStarts`, `TestRecoverMySaves`, `TestLicenceScreenAtStart` et les autres de `menu_test.go`. Chaque appui, maintien, `Tick` et `Release` mène à l'état attendu. Seule l'horloge simulée (`fakeClock`) compte, et aucun test n'a de goroutine. Côté `cmd` : `TestConsoleExportFolder`, `TestGateWithALicenceCause`, `TestGateAppliesTheConsoleSettings`, `TestShutdownSpeaksTheChosenLanguage`. Côté Démon : `TestUnpairForgetsTokenKeepsSaves`, `TestUnpairOfflineKeepsTokenRemovedForgets`, `TestTrialDaysLeftFromServiceTime` (heure du Service, horloge murale en 1970).
- **`TestSettingsAndHelpLeaveTheMuOSTreeAlone`** : la racine remonte de 7 niveaux depuis `jeu.srm`. L'instantané couvre tout le rootfs simulé, `HOME` (`<rootfs>/root`) et `retroarch.cfg` compris. L'état du Démon et `console-settings.json` sont hors du rootfs. Le parcours (accueil, X, quatre fois ↓, A, B) ne fait que des lectures. L'horloge système ne sert à rien sur ces écrans.
- **Un seul appui ne fait rien par défaut (CONF-6)** :
  - restauration et désappairage passent par `confirm`, c'est-à-dire un maintien de 800 ms ;
  - le désappairage demande deux maintiens, ou deux appuis avec l'appui simple ;
  - les répétitions de touche (evdev 2) ne sont pas des appuis, donc un maintien continu ne saute pas la confirmation ;
  - ←/→/A ne changent rien pendant un maintien.
- **Restauration (INV-3, INV-7)** : par `Ops.Restore` du Démon (coffre avant écriture, `fsx` refuse d'écrire si l'émulateur tourne, avis `on_close`). Rien n'est restauré sur la Version actuelle. L'ordre est celui du Démon, sans tri (INV-4, INV-5, INV-16).
- **Désappairage (E06-REQ-59, INV-3)** : `Ops.Unpair` sous `o.mu`. Le Démon oublie jeton, `device_id`, jeton de licence et accès au stockage. Il garde la file, le coffre, `ServerURL` et `PlayerID` (un retour sur le même compte renvoie les versions en attente). Hors ligne, il n'oublie rien ; sur un `401`, il oublie quand même. Aucun fichier hors de `state.json` n'est touché. Le client du Service est reconstruit depuis l'état à chaque appel : aucun jeton ne reste en mémoire.
- **Route `DELETE /v1/devices/current`** : jeton d'Appareil exigé (`dispatch`, puis `authenticate`). Un jeton de session web est refusé (`DeviceByToken`). Le chemin littéral a son propre `dispatch`, donc PATCH répond 405 avec `Allow: DELETE` comme le test l'attend. Le retrait est borné au Joueur du jeton.
- **Export (E06-REQ-64)** : `NextExportDir` prend le premier `<n>` absent, sans horloge, et le Démon refuse un dossier non vide (`export_target_not_empty`). Un export précédent n'est jamais écrasé.
- **INV-15** : la porte (`TestGateWithALicenceCause`), la restauration (`TestRestoreWithALicenceCause`) et l'export restent possibles sous une cause de licence. La console affiche, elle ne décide rien. Aucun écran ne propose de saisir une clé ni d'acheter.
- **i18n (INV-13)** : en, fr et es ont le même ensemble de clés. Chaque clé ne figure que dans un seul fichier par langue, le même dans les trois, avec les mêmes variables. Chaque clé citée par `internal/client/console` et `cmd/syncsave` existe. Vouvoiement en fr, tutoiement en es.
- **Contrats** : `npm ci` puis `npm run generate` dans `apps/desktop` redonnent exactement le client commité après la fusion 6.3 + 6.4.

### Restes

- `[bas]` Après un désappairage depuis la console, le mot de passe d'application du stockage du joueur reste valable chez Nextcloud. Il est oublié sur la console, mais la console n'affiche pas l'avis `RemovedDeviceStorageNotice` que donne un retrait depuis un autre appareil. `[HYPOTHÈSE : acceptable tant que E08 n'est pas livré ; à afficher sur l'écran de confirmation si l'utilisateur le souhaite.]`
- `[bas]` Une `simple_press` mal écrite dans `syncsave.conf` fait refuser tout le fichier : l'application s'arrête, la porte prend la configuration par défaut. C'est le même comportement que pour les codes de touches.
- `[bas]` L'ouverture automatique d'ECR-27 et la restauration appellent le Démon sans borne propre à l'écran : un Service qui pend fige l'écran jusqu'à la limite du client de l'API locale.
- `[bas]` B depuis ECR-27 ouvert par Réglages > Licence ramène à l'accueil, pas aux réglages.

### Journal

- 2026-12-11 : `_bmad/custom/config.user.toml` recréé. Lecture d'AGENTS.md, des stories 6.3 et 6.4, de leurs plans et des revues de suivi 6.1, 6.2 et 4.1. Partie installation de la 6.4 confiée à un sous-agent, dans le même worktree, sur des fichiers disjoints.
- Fichier modifié pour la 6.3 : `internal/server/store/accountweb_test.go`. Contrats, i18n, client de bureau et migrations inchangés.
- Contrôles locaux : `gofmt -l` vide ; `go vet ./...` ; `GOOS=windows go vet ./...` ; `GOOS=linux GOARCH=arm64 go vet` de console, cmd/syncsave, packaging et daemon ; `go mod tidy -diff` vide ; `CGO_ENABLED=0 go build ./...` ; `sh -n` des scripts muOS ; `npm ci` et `npm run generate` stables.
