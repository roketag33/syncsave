---
title: "Le joueur règle l'application, saisit sa clé et garde ses sauvegardes quand la licence s'arrête"
type: feature
ticket: '6'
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
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-le-joueur-regle-l-application-saisit-sa-cle-et-garde-ses-sau.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/localapi/localapi-v1.yaml
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E04-REQ-84, E04-REQ-85, E04-REQ-86, E04-REQ-87, E04-REQ-88, E04-REQ-89, E04-REQ-90, E04-REQ-91, E04-REQ-92, E04-REQ-93, E04-REQ-94, E04-REQ-95 ; INV-13, INV-15, INV-19, INV-20

**Problem:** L'application de bureau n'a ni onglet Réglages (ECR-26), ni troisième choix `account.key` à l'accueil (ECR-10), ni écran ECR-27 quand la licence suspend l'envoi, ni notification système (ECR-23) ; les opérations locales `enterLicenceKey`, `accountLink`, `purchaseLink`, `export` existent mais aucun écran ne les appelle, et le statut ne donne pas les jours d'essai restants.

**Approach:** Ajouter `trial_days_left` au `LicenceStatus` du Démon (calculé sur deux heures du Service), puis construire dans `apps/desktop` l'onglet Réglages, la saisie de clé (accueil et Réglages), ECR-27, une règle pure de notifications, et trois commandes natives (ouvrir un lien, notifier, démarrage avec la session) adossées à `tauri-plugin-opener`, `tauri-plugin-notification` et à l'entrée de la story 4.1.

## Boundaries & Constraints

**Always:** INV-13 : chaque nouvelle clé de texte existe en en/fr/es (vouvoiement en français), placeholders identiques. INV-15 : pendant une suspension, « Récupérer mes sauvegardes », la restauration et l'export restent ouverts ; aucune Sauvegarde touchée pour une raison de licence. INV-19 : décocher les rapports appelle `setReportsConsent({consent:false})` ; aucun envoi ensuite. INV-20 : la clé de licence vit seulement dans l'état React du champ (input `type="password"`, `autoComplete="off"`, `spellCheck={false}`), part seulement dans le corps JSON de `enterLicenceKey`, est effacée après l'envoi, jamais dans un journal, une URL, `localStorage`, une erreur affichée ni un toast. INV-16 : jours restants et dates viennent du Service ; durées de l'application sur l'horloge monotone injectable (`now` de `useDaemon`), jamais `Date.now`. INV-3, INV-4/5 : « Récupérer » passe par `sync` (qui ne remplace jamais une Version locale non envoyée et garde les Conflits) ou par `export` vers un dossier vide. Normalisation de la clé laissée au Service. Code et commentaires en anglais. Ajouts localisés en fin de bloc dans les fichiers partagés.

**Never:** aucun achat dans l'application (seulement ouvrir la page) ; ne pas changer la règle de suspension (7.2) ni `Decide` ; pas de nouvelle opération « récupérer sous suspension » (hypothèse de la 7.2, reste au fondateur) ; pas de variante `hosting.ended` (E09), pas de connexion du stockage du joueur dans les réglages (E08), pas de « Relier cet appareil à un autre compte » ; pas de permission de plugin donnée à la vue web (les plugins ne sont appelés que depuis nos commandes Rust) ; pas de migration SQL (aucune n'est nécessaire) ; ne lancer aucun binaire compilé (go test, cargo, tauri, Playwright).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-84 | clé collée à l'accueil | choix `account.key`, clé « ab12-cd34 ef » | `enterLicenceKey({licence_key})` avec la chaîne telle que collée (trim seulement) ; `created`/`joined` → étape suivante de la mise en route | champ vide : bouton désactivé |
| E04-REQ-85 | clé inconnue | 404 `licence_key_invalid` | `licence.key_invalid` affiché, champ vidé | 429 → `account.key_limit` ; autre → erreur générique |
| E04-REQ-86/87 | Réglages, langue fr puis es | onglet Réglages | rubriques langue, démarrage, rapports, compte, licence, stockage, à propos ; textes changés sans rechargement | — |
| E04-REQ-88 | rapports décochés | accord donné puis retiré | `setReportsConsent({consent:false})` ; Démon : 0 requête `/v1/telemetry` ensuite, même après redémarrage | échec de l'appel : case remise, erreur affichée |
| E04-REQ-89 | essai entamé il y a 3 jours | jeton `issued_at` = début+3 j, `upload_until` = début+14 j | `trial_days_left` = 11 ; Réglages affiche `account.trial_days_left` « 11 » | sans jeton vérifié : `trial_days_left` absent/null, état inconnu affiché |
| E04-REQ-90 | ouvrir l'espace compte | clic | `accountLink()` puis commande native `open_url(url)` | URL non http(s) refusée par Rust ; erreur affichée |
| E04-REQ-91 | suspension | `licence.upload_suspended`, cause `licence_trial_ended` | ECR-27 avec `licence.paused`, une fois par cause ; rouvrable depuis Réglages > Licence | refunded → variante Remboursée ; expired/invalid → Non vérifiable ; device_limit/no_upload → variante générique |
| E04-REQ-92, INV-15 | récupérer pendant la suspension | ECR-27 ouvert | « Récupérer mes sauvegardes » → `sync` ; « En archive » → `pick_folder` puis `export({out})` ; restauration de l'historique toujours ouverte | erreur de l'appel affichée, rien d'autre bloqué |
| E04-REQ-93 | acheter | « Acheter la licence » | `purchaseLink()` puis `open_url(url)` | 503 `purchase_unavailable` → message dédié |
| E04-REQ-94/95 | notifications | Conflit nouveau ; problèmes continus 16 min ; stockage déconnecté ; essai ≤ 3 j ; envoi réussi | une notification par événement listé ; aucune pour un envoi réussi | une seule par épisode ; essai : une par valeur de `upload_until` |
| INV-20 | journal et persistance | toute saisie de clé | clé absente de `localStorage`, des appels natifs autres que `local_api`, des toasts | — |

</intent-contract>

## Code Map

- `internal/client/daemon/licence.go` -- `LicenceStatus` (l.30), `licenceStatus` (l.171) : ajouter `TrialDaysLeft *int json:"trial_days_left,omitempty"`, rempli seulement si `claims.LicenceState == "trial"` et `UploadUntil` lisible : `ceil((upload_until − ref)/24 h)`, ≥ 0, où `ref` = la plus tardive de `st.LastServiceTime` et `o.serviceTime()` (jamais l'horloge système ni `BoundedNow`). Copier la règle de `trialDaysLeft` (`internal/server/web/account.go` l.787).
- `internal/client/daemon/licence_test.go` (ou le fichier de tests licence existant) -- modèle de jeton de test en mémoire (story 7.2).
- `internal/client/daemon/setup_test.go` -- `TestNoReportWithoutTheAgreement` (l.342), `TestFirstSyncReportKeptWhenTheRelayRefuses` (l.290) : modèle pour le test de retrait.
- `internal/client/daemon/telemetry.go` -- `reportFirstSync` relit l'accord sous verrou : ne pas modifier.
- `contracts/localapi/localapi-v1.yaml` -- `LicenceStatus` (l.3282) : ajouter `trial_days_left` (`type: [integer, 'null']`, minimum 0), hors `required`.
- `apps/desktop/src/App.tsx` -- `Screen` (l.32), onglets (l.371–390), `content` (l.216–289), `App` détient `lang`/`chooseLang` (l.420, 489) et le setup ; `tab` typé `'games'|'devices'` (l.429, 561) à élargir.
- `apps/desktop/src/hooks/useDaemon.ts` -- `followConflicts` (l.306–338, toast `desktop.toast.conflict_new`), `now` injectable (l.78), `notify` (l.603).
- `apps/desktop/src/components/Onboarding.tsx` -- `WelcomeStep` (l.234–453), `beforeAccount`/`onLinked` (l.169–174), `setConsent` (l.363), `setupErrorKey`.
- `apps/desktop/src/api/transport.ts` -- interface `Transport` (l.54–74), `tauriTransport`, `browserTransport`, `LocalApiError`.
- `apps/desktop/src/test/fixtures.ts` -- `FakeTransport` (l.151–411), switch des routes (l.278–354) sans cas pour `/v1/purchases`, `/v1/account/link`, `/v1/licence/key`, `/v1/exports`, `/v1/storage`.
- `apps/desktop/src/i18n/index.ts` -- `sharedSetupKeys` (l.51–70) ; `i18n.test.ts` l.140–177 (liste des préfixes scannés et liste manuelle).
- `i18n/{en,fr,es}/account.json` -- clés réutilisables : `licence.key_invalid`, `account.key_label`, `account.key_limit`, `account.key_other_account`, `account.done_key_attached`, `account.done_key_already`, `account.trial_days_left`, `account.trial_day_left`, `account.licence_*`. Aucune clé n'est définie deux fois dans une langue (vérifié par `i18n/i18n.go`).
- `apps/desktop/src-tauri/src/lib.rs` -- `generate_handler!` (l.321–330), plugins (l.316), `CommandError` (l.42).
- `apps/desktop/src-tauri/src/autostart.rs` -- entrée XDG, `turned_off` (l.105), `write_entry` ; hypothèse l.12–15 qui renvoie le réglage à 4.6.
- `packaging/windows/installer-hooks.nsh` -- valeur `Run` « SyncSave » écrite à chaque installation (l.24–25, 248), supprimée à la désinstallation (256).
- `apps/desktop/src-tauri/Cargo.toml`, `capabilities/default.json` -- pas de nouvelle permission pour la vue web.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/client/daemon/licence.go`, `contracts/localapi/localapi-v1.yaml` -- `trial_days_left` comme décrit au Code Map -- E04-REQ-89, INV-16.
- [ ] `internal/client/daemon/*_test.go` -- test « essai entamé il y a 3 jours → 11 » (heure du Service simulée par le jeton), test « sans jeton vérifié → absent », test `TestE04REQ88WithdrawnAgreementStopsTheReport` (accord, relais qui refuse, retrait, nouvelle synchro et redémarrage → aucune requête de plus) -- E04-REQ-88/89.
- [ ] `apps/desktop` -- `npm run generate`, commiter `src/api/generated/` et `src-tauri/local-api-routes.json` -- contrat changé.
- [ ] `apps/desktop/src-tauri/Cargo.toml`, `src/lib.rs`, nouveau `src/links.rs`, `src/notify.rs` -- `tauri-plugin-opener = "=2.7.3"`, `tauri-plugin-notification = "=2.8.1"` (côté Rust seulement) ; commandes `open_url(url)` (valide : `http`/`https`, longueur ≤ 2048, aucun caractère de contrôle ni espace, pas d'identifiants `user@`, sinon `CommandError invalid_url`), `notify(title, body)` (textes déjà traduits, ≤ 256 caractères), `app_info()` → `{version}` ; tests Rust de la validation d'URL.
- [ ] `apps/desktop/src-tauri/src/autostart.rs`, `Cargo.toml` (`[target.'cfg(windows)'.dependencies] winreg = "0.56"`), `packaging/windows/installer-hooks.nsh` -- commandes `autostart_state()` → `{supported, enabled}` et `set_autostart(enabled)` : Linux = entrée XDG (désactiver écrit `Hidden=true`, que `turned_off` respecte déjà ; activer réécrit l'entrée) ; Windows = valeur `Run` « SyncSave » plus marqueur `HKCU\Software\SyncSave\AutostartDisabled` (DWORD 1) que le hook NSIS lit pour ne pas réécrire `Run` après une mise à jour, supprimé à la désinstallation ; autre système : `supported:false` ; tests Rust Linux en dossier temporaire.
- [ ] `apps/desktop/src/api/transport.ts`, `src/test/fixtures.ts` -- méthodes `openUrl`, `notify`, `autostart`, `setAutostart`, `appInfo` dans `Transport`, `tauriTransport`, `browserTransport` (navigateur : `window.open` pour `openUrl`, no-op ou `supported:false` ailleurs) et `FakeTransport` (enregistre les appels) ; cas `FakeTransport` pour les routes listées au Code Map.
- [ ] `apps/desktop/src/model/notifications.ts` (+ test) -- règle pure `nextNotifications(prev, input, now)` : Conflit nouveau, problèmes continus > 15 min (monotone, une fois par épisode), stockage déconnecté (Binding `failed` de cause `storage_error` ou `storage_not_connected`, une fois par apparition), essai bientôt terminé (`trial_days_left` ≤ 3 et > 0, une fois par `upload_until`, mémorisé dans `localStorage`) ; jamais pour un envoi réussi -- E04-REQ-94/95.
- [ ] `apps/desktop/src/hooks/useDaemon.ts` -- appliquer la règle à chaque statut et appeler `transport.notify` avec les textes traduits -- E04-REQ-94.
- [ ] `apps/desktop/src/components/LicenceKeyForm.tsx` -- champ masqué unique, collage accepté, envoi `enterLicenceKey`, mapping des erreurs, effacement après envoi ; utilisé par l'accueil et les Réglages -- E04-REQ-84/85, INV-20.
- [ ] `apps/desktop/src/components/Onboarding.tsx` -- troisième choix `account.key` dans `WelcomeStep`, via `beforeAccount()` puis `onLinked` -- E04-REQ-84.
- [ ] `apps/desktop/src/components/SettingsView.tsx` -- rubriques langue (`onLang`), démarrage avec la session (masqué si non pris en charge), rapports anonymes (setup), compte (« Ouvrir l'espace compte »), licence (état, jours restants, saisie de clé, « Acheter la licence », « Voir l'écran licence » pendant une suspension), stockage (`storageStatus`, lecture seule), à propos (version de l'application, `updateCheck`/`updateApply`) -- E04-REQ-86/87/88/89/90/93.
- [ ] `apps/desktop/src/components/LicencePaused.tsx`, `App.tsx` -- ECR-27 en modale, une fois par cause (cause vue mémorisée dans `localStorage`), variantes par cause, actions Acheter / Saisir une clé (ouvre Réglages > Licence) / Récupérer (`sync`) / En archive (`pick_folder` + `export`) / Fermer ; onglet Réglages ; passage de `onLang`, du setup et de `onSetup` à `MainWindow` -- E04-REQ-91/92/93.
- [ ] `i18n/{en,fr,es}/desktop.json`, `src/i18n/index.ts`, `src/i18n/i18n.test.ts` -- nouvelles clés `desktop.settings.*`, `desktop.licence.*`, `desktop.notify.*`, `desktop.tab.settings`, `account.key` (texte de l'UX) ; partager depuis `account.json` les clés réutilisées ; ajouter les nouveaux préfixes au test « every key the interface uses » -- INV-13.
- [ ] `apps/desktop/src/settings.test.tsx`, `licence.test.tsx`, `onboarding.test.tsx` -- tests de composant de la matrice (clé collée, clé refusée, langue fr→es sans rechargement, rapports décochés, 11 jours, espace compte et achat ouverts avec l'URL rendue, ECR-27 une fois par cause, récupération/export pendant la suspension, clé absente de `localStorage` et des appels natifs).
- [ ] `apps/desktop/e2e/*.spec.ts` -- si le harnais le permet sans nouveau mécanisme, un cas ECR-27 et un cas clé ; ne pas l'exécuter localement.

**Acceptance Criteria:**
- E04-REQ-86: WHEN le joueur ouvre l'onglet Réglages, the system shall montrer les rubriques langue, démarrage avec la session, rapports anonymes, compte, licence, stockage et à propos.
- E04-REQ-91: WHILE `licence.upload_suspended` est vrai, the system shall afficher ECR-27 une fois pour chaque nouvelle cause, puis le garder accessible depuis Réglages > Licence.
- INV-20: WHEN une clé a été saisie, the system shall n'avoir la clé dans aucun `localStorage`, toast, message d'erreur ni appel natif autre que le corps de `POST /v1/licence/key`.
- E04-REQ-95: WHEN un envoi réussit, the system shall n'émettre aucune notification système.

## Implementation Notes

- Démon : `trial_days_left` dans `LicenceStatus` (`internal/client/daemon/licence.go`), calculé de la plus tardive des heures du Service connues (`LastServiceTime`, heure vue dans le processus, émission du jeton) jusqu'à `upload_until`, arrondi au jour supérieur ; tests `licence_test.go` (11 jours, absent sans jeton vérifié) et `setup_test.go` (`TestE04REQ88WithdrawnAgreementStopsTheReport`). Aucune migration.
- Revue : `recoverByKey` (`internal/client/daemon/accountweb.go`) pose maintenant `SetupPending` (et `StorageChosen` pour `joined`), comme `createAccount` et la jonction : sans cela, une clé saisie à l'accueil sautait le stockage, la détection et la première synchro.
- Contrat : `trial_days_left` facultatif dans `LicenceStatus` ; `npm run generate` ne change que `src/api/generated/schema.ts` (routes inchangées, aucune opération nouvelle).
- Natif : `tauri-plugin-opener =2.7.3`, `tauri-plugin-notification =2.8.1` (versions vérifiées sur crates.io, tauri ^2.12), `winreg 0.56` sous Windows ; commandes `open_url`, `show_notification` (renommée depuis `notify` pour ne pas partager le nom du module), `app_info`, `autostart_state`, `set_autostart`. Capacités de la vue web inchangées. Jamais compilé sur ce poste : CI seule (cargo fmt, clippy, test) ; `Cargo.lock` non commité, comme avant.
- Installateur Windows : `installer-hooks.nsh` n'écrit plus la valeur `Run` quand `HKCU\Software\SyncSave\AutostartDisabled` vaut 1.
- Application : `SettingsView.tsx`, `LicenceKeyForm.tsx`, `LicencePaused.tsx` (ECR-27, cause vue dans `localStorage` `syncsave.licence_seen`), `model/notifications.ts` (essai notifié mémorisé dans `syncsave.notified_trial`), branchements dans `App.tsx`, `Onboarding.tsx`, `useDaemon.ts`, `transport.ts`, `fixtures.ts` ; clés `desktop.settings.*`, `desktop.licence.*`, `desktop.notify.*`, `desktop.tab.settings`, `account.key`, `licence.paused` en en/fr/es.
- e2e : `onboarding.spec.ts` vérifie une clé refusée (`licence.key_invalid`, champ vidé) ; non exécuté ici.

## Plan Change Log

## Review Triage Log

### 2026-12-11 — Review pass
- verdicts: 6 findings — high 1, medium 3, low 1, false 0, maybe-false 1
- findings:
  - `[high]` `[patch]` Une clé saisie à l'accueil saute le reste de la mise en route : `recoverByKey` ne pose jamais `SetupPending`, la fausse transport le posait seule — vérifié (`account.go:353`, `:485` contre `accountweb.go`) ; correctif : `recoverByKey` pose `SetupPending=true` et `StorageChosen` selon `joined`, test Go étendu.
  - `[medium]` `[patch]` Un résultat `joined` est traité comme un compte neuf (`onLinked(false)` toujours) — vérifié dans `Onboarding.tsx` ; correctif : `onLinked(result.outcome === 'joined')`, test ajouté.
  - `[medium]` `[patch]` La clé et « Commencer »/« Rejoindre » peuvent partir ensemble (drapeaux `busy` séparés, bouton de clé seulement `aria-disabled`) — vérifié ; correctif : l'accueil connaît la requête de clé en cours et refuse les autres choix pendant ce temps.
  - `[maybe-false]` `[defer]` La désinstallation que lancerait une mise à jour Tauri effacerait le marqueur `AutostartDisabled` avant que `POSTINSTALL` le lise — dépend du modèle NSIS de Tauri (mode mise à jour, `/UPDATE`) non vérifiable sans construire l'installateur ; à trancher en lisant `installer.nsi` de tauri-bundler 2.x ou par un essai de mise à jour.
  - `[medium]` `[patch]` La notification « stockage déconnecté » revient à chaque lancement (`storageAway` initial faux) — vérifié dans `initialNotifyState` ; correctif : le premier statut enregistre l'état du stockage sans notifier.
  - `[low]` `[patch]` « Acheter la licence » s'affiche aussi pour `preordered` et un état inconnu — vérifié dans `SettingsView.tsx` ; correctif direct : bouton seulement pour `trial`, `trial_ended`, `refunded` ou pendant une suspension.

## Design Notes

- Jours restants : les deux bornes viennent du Service (`upload_until` du jeton, émission du jeton ou dernière heure du Service vue), donc le compte suit l'horloge du Service ; un jeton ancien surestime au pire, sans jamais lire l'horloge de l'Appareil. Sans clé de confiance embarquée, `checked` est faux et le champ manque : les Réglages disent alors seulement que la licence est vérifiée par le Service.
- « Récupérer mes sauvegardes » = `sync` (la récupération continue sous suspension, 7.2), « En archive » = `export` : l'UX dit « téléchargement de toutes les dernières versions sur cet appareil ou en archive ».
- Plugins appelés depuis nos commandes Rust (`app.opener().open_url(...)`, `app.notification().builder()...show()`) : la vue web n'a toujours que les trois permissions de base.
- Hypothèses à soumettre : `[HYPOTHÈSE : « Récupérer mes sauvegardes » = synchro (récupération) + export en archive, sans nouvelle opération]`, `[HYPOTHÈSE : jours restants calculés par le Démon sur deux heures du Service]`, `[HYPOTHÈSE : seuil « essai bientôt terminé » = 3 jours]`, `[HYPOTHÈSE : « stockage déconnecté » = Binding en échec de cause storage_error ou storage_not_connected]`, `[HYPOTHÈSE : « échec » = au moins un problème actif sans interruption]`, `[HYPOTHÈSE : notifications émises fenêtre visible ou non]`, `[HYPOTHÈSE : variantes ECR-27 Remboursée et Non vérifiable avec des textes provisoires de la 4.6, faute de run ux-epic E07]`, `[HYPOTHÈSE : désactiver le démarrage sous Windows pose un marqueur que l'installateur respecte]`.

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` -- expected: vide
- `go vet ./...` et `GOOS=windows go vet ./...` -- expected: aucun message
- `go mod tidy -diff` -- expected: aucune différence
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `cd apps/desktop && npm run generate && git diff --exit-code src/api/generated src-tauri/local-api-routes.json` -- expected: aucune différence après commit
- `cd apps/desktop && npx tsc --noEmit -p . && npx eslint . && npx vitest run` -- expected: succès
- Tests Go, cargo et Playwright : dans la CI seulement (règle Defender du poste).

## Auto Run Result

Status: built

- Livré : onglet Réglages, clé de licence à l'accueil et dans les Réglages, ECR-27 par cause avec récupération (synchro) et export, notifications système limitées, `trial_days_left` du Démon, commandes natives (lien, notification, démarrage avec la session).
- Revue rapide : 6 constats. Les cinq correctifs `patch` sont intégrés (recoverByKey pose SetupPending, issue `joined`, clé et « Commencer » exclusifs, notification de stockage seulement sur un changement après le premier statut, bouton « Acheter » limité à trial, trial_ended, refunded ou à une suspension). Un report : le marqueur NSIS en mode mise à jour, non vérifié.
- Vérification locale après correctifs (2026-12-11) : tsc, eslint, vitest (346 tests), go mod tidy -diff, gofmt, go vet (linux et windows), go build ; la génération du client reste stable. Rust, tests Go et Playwright : CI seulement.
- Risques : le code Rust n'a jamais été compilé ici (plugins opener et notification, winreg) ; l'installateur NSIS n'a pas été construit.
- followup_review_recommended: true

## Revue de suivi (2026-12-11)

Relecture critique après fusion (345ee93), sans rien compiler ni lancer (règle Defender) : Rust relu contre la documentation des versions épinglées, modèle NSIS de tauri-bundler lu sur le dépôt de Tauri (`installer.nsi`, `includes/pages/reinstall.nsh`), application de bureau relue contre la matrice.

**Constats corrigés**

- `[haute]` Démarrage réactivé contre l'avis du joueur après une réinstallation sous Windows (le report de la revue, tranché). `reinstall.nsh` lance l'ancien désinstalleur avant d'installer une autre version quand le joueur garde le premier choix de la page « déjà installé » (par défaut) ou en mode passif, et sans `/UPDATE` (en mode `/UPDATE`, il ne désinstalle pas du tout). Le `NSIS_HOOK_POSTUNINSTALL` effaçait alors `AutostartDisabled`, puis le `POSTINSTALL` de la nouvelle version réécrivait `Run`. Le hook ne peut pas distinguer cette désinstallation de celle du joueur : il garde désormais le marqueur et n'efface plus que la valeur `Run` (`packaging/windows/installer-hooks.nsh`). `[HYPOTHÈSE : le marqueur AutostartDisabled survit à la désinstallation, comme le dossier d'état ; une réinstallation après désinstallation garde le démarrage coupé, le joueur le rallume dans les Réglages]`. Une installation silencieuse (`/S`) ne passe pas par la page et écrase sur place : le marqueur était déjà respecté.
- `[moyenne]` Aucun test du marqueur. `packaging/windows/test-install.ps1` (job `package-windows`) : étape 3b, marqueur posé et `Run` retirée, réinstallation silencieuse sans `Run`, puis marqueur retiré et réinstallation qui la réécrit ; étape 5, le marqueur survit à la désinstallation, puis le test nettoie `HKCU\Software\SyncSave`.
- Documentation alignée : en-tête du hook, commentaire de `src-tauri/src/autostart.rs`, ligne 4.6 du registre `decisions-deleguees-2026-12-07.md`.

**Vérifié sans défaut**

- Rust : `tauri_plugin_opener::OpenerExt::opener().open_url(url, None::<&str>)` (signature 2.7.3 : `open_url(&self, impl Into<String>, Option<impl Into<String>>)`), `NotificationExt::notification().builder().title().body().show()` (2.8.1, `show` du bloc bureau), `app.package_info().version` ; `winreg` 0.56.0 existe (mars 2026) avec `predef`, `open_subkey_with_flags`, `create_subkey -> (RegKey, RegDisposition)`, `get_value`, `set_value(&T)`, `delete_value`, et `enums::{HKEY_CURRENT_USER, KEY_READ}` ; `cfg(windows)` et `cfg(target_os = "linux")` couvrent chaque plateforme, rien de mort sous Linux pour `clippy --all-targets -D warnings`. Plugins enregistrés côté Rust ; `capabilities/default.json` inchangé (trois permissions de base) : la vue web ne gagne aucune permission.
- `Cargo.lock` : non commité, la CI le résout et le publie en artefact (job `desktop`, `upload Cargo.lock`), sans `--locked` : rien à faire.
- `open_url` : `http(s)` seulement, sans `user@` ni `\` dans l'autorité, sans contrôle ni espace, ≤ 2048 octets ; l'URL vient de `accountLink`/`purchaseLink` du Démon, jamais journalisée. INV-20 : la clé ne vit que dans l'état du champ (`type="password"`, `maxLength` 256 comme `MaxLicenceKeyLength`), part dans le corps de `POST /v1/licence/key`, est vidée à l'envoi ; `localStorage` ne garde que la cause ECR-27 vue et l'`upload_until` notifié.
- INV-15 : ECR-27 est une modale fermable, aucun bouton (restauration, export, appareils, synchro) ne dépend de `upload_suspended`. INV-16 : jours d'essai du Démon sur l'heure du Service, durées des notifications sur l'horloge monotone injectée.
- Tests : vitest (346) déterministes (`localStorage` vidé par `src/test/setup.ts`, horloge injectée) ; e2e `onboarding.spec.ts` cohérent avec le bouton bascule `setup-key` ; clés i18n en/fr/es alignées (778 chacune) et sans doublon entre fichiers.

**Restes (basse gravité, non corrigés)**

- Sous Windows, `autostart_state` ne lit que `Run` : un démarrage coupé depuis le Gestionnaire des tâches (`StartupApproved\Run`) s'affiche « activé ». Jamais réactivé contre l'avis du joueur, seulement mal affiché.
- ECR-27 peut s'ouvrir avant la lecture des Conflits et retarder jusqu'à sa fermeture la modale d'un jeu qui attend un choix (une seule modale à la fois).
- Le plugin opener injecte son script de clic sur les liens externes ; sans permission il échoue, et l'application ne rend aucun lien `<a href>` : sans effet.
- Rust, NSIS et Playwright restent à confirmer par la CI (cargo fmt, clippy, test, build ; `test-install.ps1`).

**Vérification locale** : `npx tsc --noEmit -p .`, `npx eslint .`, `npx vitest run` (346 tests) ; aucun fichier Go ni contrat touché, client généré inchangé.
