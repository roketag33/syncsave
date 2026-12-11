---
title: "Story 5.3 — Sans licence valable, le joueur récupère ses sauvegardes à la manette"
type: feature
ticket: '3'
created: '2026-12-11'
status: built
baseline_revision: '2a6fd3b8e410315853f0b62891cd803dee93e2ce'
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
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/localapi/localapi-v1.yaml
  - _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/tickets/story-sans-licence-valable-le-joueur-recupere-ses-sauvegardes-a-la-manette.md
  - _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/tickets/story-le-joueur-appaire-le-deck-tranche-un-conflit-et-restaure-une-version-a-la-manette-plan.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E05-REQ-62, E05-REQ-63, E05-REQ-64, E05-REQ-65, E05-REQ-66, E05-REQ-67, E05-REQ-68, E05-REQ-69 ; INV-13, INV-15, INV-16 (et INV-3, INV-4/5 hérités)

**Problem:** Le plugin Decky de la 5.2 ignore la licence : quand le Démon suspend l'envoi (essai terminé, remboursée, non vérifiable…), le joueur ne voit ni pourquoi, ni comment récupérer ses sauvegardes, ni où acheter ; il ne voit pas non plus ses jours d'essai ni l'accès à l'espace compte, et un Démon de la 7.2 ne rend ni jours d'essai ni fin d'option hébergée sans l'horloge de l'appareil.

**Approach:** Le Démon ajoute à `LicenceStatus` trois champs calculés sur l'horloge du Service seulement (`trial_days_left`, `hosting_ended`, `hosting_kept_until`) ; le backend Python relaie `POST /v1/purchases`, `POST /v1/account/link` et une récupération (`POST /v1/sync` compté par `written`) ; un modèle TypeScript pur traduit la licence du `status` en écran de licence (ECR-27) dans le panneau, avec « Récupérer mes sauvegardes », « Acheter la licence » (adresse + QR code) et, dans « Appareil et compte », les jours d'essai et « Espace compte » (lien + QR code).

## Boundaries & Constraints

**Always:** INV-15 : pendant la suspension, la porte, la sortie, le rattrapage, l'historique, la restauration et les Conflits de 5.1/5.2 restent tels quels ; le plugin n'arrête rien lui-même, seul le Démon suspend l'envoi. INV-16 : le plugin ne calcule aucune date ni aucun nombre de jours avec `Date.now()` ou l'horloge du Deck ; il affiche `trial_days_left` et `hosting_kept_until` du Démon, que le Démon calcule sur la dernière heure du Service vue (`st.LastServiceTime`, `o.serviceTime()`, `issued_at` du jeton), jamais sur `WallClock`. INV-3 : « Récupérer mes sauvegardes » passe par `POST /v1/sync`, qui n'écrit jamais sur une version locale non envoyée (archivée avant toute écriture, INV-7). INV-4/5 : un Conflit reste au joueur (modale 5.2). INV-13 : chaque texte en en/fr/es, vous en fr, tú en es, mêmes variables, aucun mot interdit (`i18n/i18n_test.go`). Les liens d'achat et d'accès (référence à usage unique) n'apparaissent dans aucun journal Python ni `console.*` TypeScript, ni dans un message d'erreur ; le jeton de l'API locale reste dans le backend. Aucune clé de licence nulle part. Aucun paiement ni champ de moyen de paiement dans le plugin : seule une adresse et son QR code. Données de test synthétiques (`https://sync.example/...`). Code en anglais.

**Never:** saisie d'une clé de licence à la manette (non-goal de l'epic) ; achat, webhooks, espace compte eux-mêmes (E07) ; changer la porte, la sortie ou le rattrapage de 5.1 au-delà du garde du toast « synchronisée » (voir Design Notes) ; changer le panneau, les Conflits, l'historique de 5.2 au-delà de l'ajout des lignes de licence ; un troisième niveau d'écran ; une migration SQL ; un changement du contrat du Service (`contracts/openapi/`) ou du jeton de licence ; lancer `go test`, `go run` ou un binaire compilé.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E05-REQ-62 | essai terminé puis remboursée | `status.licence {upload_suspended:true, cause:'licence_trial_ended'}` puis `cause:'licence_refunded'` | écran de licence en tête du panneau avec `licence.paused`, puis `account.licence_refunded` | cause inconnue → texte générique `decky.licence.paused_other` |
| E05-REQ-62 | autres causes | `licence_expired`, `licence_invalid` → texte « Reconnectez cet appareil à Internet » ; `licence_device_limit` ; `licence_no_upload` | chaque cause a son texte `decky.licence.*` | — |
| E05-REQ-62 | option hébergée terminée | `licence {hosting_ended:true, hosting_kept_until:'2027-03-01T00:00:00Z'}`, envoi non suspendu | écran de licence variante `hosting.ended` avec la date formatée (Intl, UTC) | `hosting_kept_until` absent → pas de date inventée : texte `decky.licence.hosting_ended_nodate` |
| E05-REQ-63 | valide hors ligne | `licence {checked:true, upload_suspended:false, licence_state:'active', expires_at: +10 j}`, `offline:true` | aucun écran ni toast de licence, à la porte comme à la sortie | `licence` absent du status → rien |
| E05-REQ-64, E05-REQ-65 | acheter | A sur « Acheter la licence » | écran niveau 1 : adresse du `purchaseLink` et QR code qui l'encode (décodé par `jsqr` dans le test) ; aucune ligne de paiement | `purchase_unavailable`, `service_unreachable`, `not_enrolled` → message propre ; l'URL n'est jamais journalisée |
| E05-REQ-66, INV-3 | récupérer | A sur « Récupérer mes sauvegardes » ; sync rend 1 item `written:true, action:'fetch'`, 1 item `local_changes` (cause licence) | `recover` appelé une fois (pas de second en vol) ; message « 1 sauvegarde récupérée » ; la version locale non envoyée est gardée (message dédié) | échec → `decky.licence.recover_failed`, rien d'écrit ; injoignable → `decky.toast.daemon_unreachable` |
| E05-REQ-67, INV-15 | jeux jouables | licence suspendue, faux lancement d'un raccourci relié | `prepare` appelé, jeu lancé ; historique et restauration du panneau accessibles ; aucun toast « synchronisée » à la sortie quand un item porte une cause de licence | — |
| E05-REQ-68, INV-16 | jours d'essai | `licence {licence_state:'trial', trial_days_left:4}`, horloge simulée du Deck décalée d'un an | « Appareil et compte » affiche « 4 jours d'essai restants » (`account.trial_days_left`, `account.trial_day_left` pour 1) | `trial_days_left` absent ou null → aucune ligne |
| E05-REQ-68 (Démon) | calcul côté Démon | essai commencé il y a 10 jours à l'heure du Service ; `WallClock` +1 an | `trial_days_left = 4` (arrondi supérieur, jamais négatif, sur la dernière heure du Service) | sans heure du Service ni jeton vérifié → champ null |
| E05-REQ-69 | espace compte | A sur « Espace compte » dans « Appareil et compte » | écran niveau 2 : lien `accountLink` et QR code qui l'encode | `invalid_device_token`, injoignable → message ; lien jamais journalisé ; B oublie le lien affiché |

</intent-contract>

## Code Map

- `internal/client/daemon/licence.go` -- `LicenceStatus` (l.29) et `licenceStatus()` (l.170) : ajouter `TrialDaysLeft *int json:"trial_days_left"`, `HostingEnded bool json:"hosting_ended"`, `HostingKeptUntil *string json:"hosting_kept_until"`. Heure du Service : max de `licence.ParseTime(st.LastServiceTime)`, `o.serviceTime()` et `claims.IssuedAt` ; jamais `o.cfg.WallClock`. Jours : même arrondi que `trialDaysLeft` de `internal/server/web/account.go:792` (copier la fonction, ne pas importer `server/web` dans le client). Conservation : `hosting_until + 90 jours` (OQ-15). Seulement si `claims != nil`.
- `internal/client/daemon/licence_test.go` -- schéma des tests existants (`TestLicenceRenewedOnOnlineSync`, clés de test, `servicetest`) pour `TestE05REQ68TrialDaysByServiceClock` (WallClock +1 an → 4) et `TestHostingEndedByServiceClock` ; non exécutés ici (CI).
- `contracts/localapi/localapi-v1.yaml` -- schéma `LicenceStatus` (l.~3283) : trois propriétés optionnelles ; `apps/desktop` : `npm ci` puis `npm run generate`, commiter `apps/desktop/src/api/` régénéré. Vérifier aussi `internal/client/localapi` (tests de contrat qui valident les réponses contre le schéma, ex. `exports_test.go`).
- `apps/decky/py_modules/syncsave_decky/localapi.py`, `apps/decky/main.py` -- ajouter `purchase_link` (`POST /v1/purchases`, 30 s), `account_link` (`POST /v1/account/link`, 30 s), `recover` (`POST /v1/sync`, 300 s, compte `written` vrai, `local_changes`/`upload_pending` gardés, `conflict`, `failed`) ; même forme `{ok,result}|{ok,code}` ; aucun `log.*` avec l'URL. Tests : `apps/decky/tests/support.py` (faux Démon HTTP), `test_localapi.py`, `test_main.py`.
- `apps/decky/src/backend.ts` -- étendre `StatusResult` d'un `licence?: LicenceStatus` (sous-ensemble du contrat + 3 champs), types `LinkResult {url, expires_at}`, `RecoverCounts`, méthodes `purchaseLink()`, `accountLink()`, `recover()` sur le modèle de `createBackend`.
- `apps/decky/src/model/panelstate.ts` -- automate du panneau : ajouter les lignes `recover`, `buy`, `account_space`, les écrans `{kind:'purchase'}` (niveau 1) et `{kind:'account_link'}` (niveau 2, sous `device`), un champ `licence?: {text, tone}` dans `ScreenView` et `trial?: string` pour « Appareil et compte » ; le lien affiché est oublié par `back()`/`dispose()`.
- `apps/decky/src/model/licence.ts` (nouveau, pur) -- `licenceNotice(licence, t, lang)` → `{key, text}` ou `undefined` ; `trialLine(licence, t)` ; table cause → clé ; `hasLicenceCause(items)` pour le contrôleur.
- `apps/decky/src/model/qr.ts` (nouveau, pur) -- `qrModules(text): boolean[][]` via `qrcode-generator` (niveau M, type auto) ; `apps/decky/src/ui/QrCode.tsx` le dessine en SVG (modules noirs sur blanc, zone calme de 4 modules, ~200 px).
- `apps/decky/src/model/states.ts` -- `causeKey` : les codes de licence (`licence_*`) donnent leur texte `decky.licence.*` court, pas `decky.cause.other`.
- `apps/decky/src/controller.ts` `toastFinish` (l.537) -- seul changement 5.1 permis : pas de `decky.toast.uploaded` quand un item porte une cause `licence_*`.
- `apps/decky/src/i18n.ts` -- `reused.account` : ajouter `licence.paused`, `hosting.ended`, `account.licence_refunded`, `account.trial_days_left`, `account.trial_day_left` (ne jamais les recopier dans `decky.json`) ; `licence.paused` et `hosting.ended` sont ajoutés à `i18n/{en,fr,es}/account.json` avec les textes exacts d'EXPERIENCE.md l.139-140 (`{date}` dans les trois langues : l'espagnol de l'UX dit `{fecha}`, à aligner sur `{date}` car les variables ne se traduisent pas).
- `apps/decky/src/ui/Panel.tsx`, `DeviceScreen.tsx`, `RowItem.tsx` -- composants minces ; nouveau `ui/LinkScreen.tsx` (adresse en texte ≥ 16 px + `QrCode`).
- `apps/decky/src/testing.ts` -- `FakeBackend` : nouvelles méthodes.
- `apps/decky/package.json` -- `qrcode-generator` 2.0.4 (MIT) en dépendance, `jsqr` 1.4.0 (Apache-2.0) en devDependency, versions exactes ; `package-lock.json` mis à jour par `npm install`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/client/daemon/licence.go`, `licence_test.go`, `contracts/localapi/localapi-v1.yaml`, `apps/desktop/src/api/*` (régénéré) -- trois champs de `LicenceStatus` sur l'heure du Service ; tests Go (CI) -- E05-REQ-68, INV-16.
- [x] `i18n/{en,fr,es}/account.json`, `i18n/{en,fr,es}/decky.json` -- `licence.paused`, `hosting.ended` (UX) ; `decky.licence.*` : titre, causes (device_limit, no_upload, unverifiable, paused_other, hosting_ended_nodate), actions (`recover`, `buy`, `account_space`), résultats de récupération (`recovered_one/_other`, `recover_nothing`, `recover_kept`, `recover_failed`), écrans (`buy_title`, `buy_body` « Ouvrez cette adresse sur votre téléphone ou votre PC », `account_title`, `link_expires`), erreurs (`purchase_unavailable`, `link_failed`) -- INV-13.
- [x] `apps/decky/py_modules/syncsave_decky/localapi.py`, `apps/decky/main.py`, `apps/decky/tests/*` -- trois mandataires et leurs tests (faux Démon : chemins, corps vide, délais, compte `written`, URL absente des journaux capturés, jeton jamais dans une réponse).
- [x] `apps/decky/package.json`, `package-lock.json` -- dépendances QR.
- [x] `apps/decky/src/backend.ts`, `testing.ts`, `model/licence.ts`, `model/qr.ts`, `model/states.ts`, `model/panelstate.ts`, `controller.ts`, `i18n.ts` -- modèles et automate.
- [x] `apps/decky/src/ui/Panel.tsx`, `DeviceScreen.tsx`, `RowItem.tsx`, `LinkScreen.tsx`, `QrCode.tsx` -- vues minces, tailles ≥ 16 px (`styles.ts`).
- [x] `apps/decky/src/licence.test.ts` (nouveau), `model/licence.test.ts`, `model/qr.test.ts`, compléments `controller.test.ts`, `i18n.test.ts`, `styles.test.ts` -- une épreuve par ligne de la matrice, dont le QR décodé par `jsqr` égal à l'URL, l'absence de toute ligne de paiement, le décalage d'un an de l'horloge simulée sans effet sur « 4 jours », et le bout en bout porte + récupération face au faux backend.

**Acceptance Criteria:**
- E05-REQ-65: The plugin shall n'afficher aucune ligne, aucun champ ni aucune action de paiement ; « Acheter la licence » n'affiche qu'une adresse et son QR code.
- INV-16: The plugin shall n'appeler `Date.now()` ni `new Date()` sans argument dans `model/licence.ts`, `model/qr.ts` et les nouvelles parties de `panelstate.ts` (contrôlé par un test qui lit les sources).
- Story: WHEN un lien d'achat ou d'accès est obtenu, the plugin shall ne l'écrire dans aucun journal du backend Python (test qui capture le logger).
- INV-13: WHEN le catalogue est contrôlé, the system shall trouver chaque clé nouvelle en en, fr et es avec les mêmes variables.

## Implementation Notes

- Démon : `trial_days_left` = arrondi supérieur de `upload_until − heure du Service` pour un jeton `trial` (c'est la fin de l'essai : le Service y met `min(fin d'essai, expires_at)`, toujours la fin d'essai pour 14 jours) ; null hors essai, sans `upload_until` (appareil sans place) ou sans jeton vérifié. Heure du Service = max(`st.LastServiceTime`, `o.serviceTime()`, `issued_at`). `hosting_kept_until` n'est posé que si `hosting_ended`. Les trois champs sont émis à chaque status (pas de `omitempty`), optionnels dans le contrat.
- Tests Go `TestE05REQ68TrialDaysByServiceClock` (WallClock +1 an puis 1970 → 4, demi-journée plus tard → 4, licence active → null) et `TestHostingEndedByServiceClock` (jeton re-signé avec `hosting_until` posé, horloge système en 1970 ou +1 an) : compilés par `go vet`, non exécutés sur ce poste (règle Defender), CI.
- Backend Python : `purchase_link` et `account_link` réduisent la réponse à `{url, expires_at}` (sans `url` → `unreachable`) ; `recover` rend `{written, kept, conflict, failed}` (`kept` = items `local_changes`/`upload_pending`). Aucun `log.*` ajouté ; le test capture aussi le journal racine et un crash dont le message contient l'URL.
- Panneau : lignes `recover`, `buy` (ou « Renouveler l'option hébergée », clé `decky.licence.renew`, pour la variante hébergée) au-dessus de « Synchroniser maintenant » ; « Récupérer » et « Synchroniser » s'excluent (un seul `POST /v1/sync` en vol). Le lien est oublié par `back()` et `dispose()` (et une réponse arrivée après B est ignorée, numéro de requête) ; une réponse qui n'est pas une adresse `http(s)://` est refusée (`decky.licence.link_failed`).
- `causeKey` : tout code `licence_*` donne une seule clé courte `decky.licence.cause_paused` (le détail par cause est dans l'en-tête du panneau). Le panneau de 5.2 n'affiche toujours la cause que d'une ligne `failed`.
- `[HYPOTHÈSE : pour `licence_expired` et `licence_invalid` (« Reconnectez cet appareil à Internet »), « Acheter la licence » n'est pas proposé : un achat ne lève pas un jeton invérifiable, la reconnexion si.]`
- `[HYPOTHÈSE : texte `decky.licence.hosting_ended_nodate` sans date (« elles seront supprimées après un délai »), et clé ajoutée `decky.licence.account_body` (« Elle ne sert qu'une fois ») pour l'écran Espace compte.]`
- L'anglais existant de `account.trial_days_left` dit « {days} trial days left » ; repris tel quel.
- `RowItem.tsx` inchangé : les nouvelles lignes sont des lignes ordinaires.
- `[HYPOTHÈSE : « Acheter la licence » reste proposé pour licence_device_limit et licence_no_upload ; à confirmer par l'utilisateur]`

## Plan Change Log

## Review Triage Log

### 2026-12-11 — Review pass
- verdicts: 5 findings — high 0, medium 1, low 4, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` `recover()` ignorait le compte `conflict` : un Conflit affichait « déjà les plus récentes », et `kept>0` sans écriture donnait un message contradictoire — corrigé : `recover_nothing` seulement si tout vaut 0, nouvelle clé `decky.licence.recover_conflict` (en/fr/es), test ajouté.
  - `[low]` `[patch]` Variante hébergée : la ligne dit « Renouveler l'option hébergée » mais l'écran s'intitulait « Acheter la licence » — corrigé : titre pris du `buyKey` de la notice, test ajouté.
  - `[low]` `[patch]` Une récupération finie après l'ouverture d'un autre écran y écrivait son message et coupait l'attente du lien — corrigé : message posé seulement si l'écran n'a pas changé, test ajouté.
  - `[low]` `[patch]` « Acheter la licence » proposé pour `licence_device_limit` et `licence_no_upload` sans marque d'hypothèse (AGENTS.md) — corrigé : commentaire `[HYPOTHÈSE]` dans `licenceNotice` et ligne aux Implementation Notes.
  - `[low]` `[reject]` Le garde du toast de sortie omet « synchronisée » dès qu'un item porte une cause de licence, même si d'autres items sont partis — sorties mêlées rares (refus du Service en cours de file), et le garde évite seulement d'annoncer un envoi incomplet ; aucun message faux n'est produit.

## Design Notes

- **Pourquoi toucher le Démon.** E05-REQ-68 et `hosting.ended` demandent un nombre de jours et une fin d'option que le plugin n'a pas le droit de calculer (INV-16). Le Démon tient déjà la dernière heure du Service ; il calcule sur elle seule, comme le Service le fait pour l'espace compte (`trialDaysLeft`). `[HYPOTHÈSE : « comptés par le Service » = calculés sur l'heure du Service la plus récente vue par le Démon ; hors ligne, le nombre peut surestimer les jours restants, jamais les sous-estimer à cause de l'horloge du Deck.]`
- **Option hébergée.** `[HYPOTHÈSE : `hosting_ended` = `hosting_until` ≤ heure du Service ; date de suppression = `hosting_until` + 90 jours (OQ-15, décision déléguée) ; la variante s'affiche même si l'envoi n'est pas suspendu ; « Renouveler l'option » = le même lien d'achat (`POST /v1/purchases`), sans choix de produit dans le plugin.]`
- **Récupérer mes sauvegardes.** `[HYPOTHÈSE : `POST /v1/sync` suffit : pendant la suspension il récupère et écrit les Têtes (INV-15, 7.2), archive avant d'écrire, et n'écrit jamais sur une version locale non envoyée (INV-3) ; aucun export en archive sur le Deck.]`
- **Où vit l'écran de licence.** En tête du panneau (niveau 0), au-dessus de « Synchroniser maintenant » : texte de la cause, puis « Récupérer mes sauvegardes » et « Acheter la licence » (niveau 1, adresse + QR). « Espace compte » est dans « Appareil et compte » (niveau 2). `[HYPOTHÈSE : pas de modale ni de toast de licence en mode Jeu : le jeu n'est jamais interrompu ; l'écran se voit à l'ouverture du menu Decky.]`
- **Textes Remboursée et Non vérifiable.** L'UX les laisse au run `ux-epic` de E07 ; on reprend `account.licence_refunded` (posé par la 7.3) et on écrit `decky.licence.unverifiable` d'après EXPERIENCE.md l.275 (« Reconnectez cet appareil à Internet »). `[HYPOTHÈSE : textes provisoires jusqu'au run ux-epic E07.]`
- **QR code.** `[HYPOTHÈSE : dépendances npm `qrcode-generator` (encodage, MIT, sans dépendance) et `jsqr` (décodage en test seulement) ; rendu SVG lisible par un téléphone à ~200 px, à vérifier sur un vrai Deck.]`
- **Toast de sortie.** Un `finish` pendant la suspension rend des items `local_changes` avec une cause de licence ; sans garde, un envoi de plus de 30 s produirait `decky.toast.uploaded`, faux. Seul ajout à la sortie de 5.1 : ce toast est omis ; aucun toast de licence n'est ajouté (E05-REQ-63).
- **Aucune API Steam nouvelle.** Tout passe par `@decky/ui` déjà utilisé en 5.2.

## Verification

**Commands:**
- `cd apps/decky && npm ci && npm run typecheck && npm run lint && npx vitest run` -- expected: succès
- `cd apps/decky && uv run --no-project python -m unittest discover -s tests -t .` -- expected: succès
- `cd apps/desktop && npm ci && npm run generate && git diff --exit-code -- src` après commit -- expected: client à jour ; `npm run typecheck` et `npx vitest run` dans `apps/desktop` -- expected: succès
- `gofmt -l $(git ls-files '*.go')` -- expected: vide
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun message
- `go mod tidy -diff` -- expected: aucun diff
- `CGO_ENABLED=0 go build ./...` -- expected: succès

**Manual checks (if no CLI):**
- Tests Go (`licence_test.go`, alignement i18n `Check`) : CI seulement (règle Defender) ; le test TypeScript d'alignement le double localement.

## Auto Run Result

Status: built

- Livré : écran de licence (ECR-27) en tête du panneau Decky avec la cause de suspension, « Récupérer mes sauvegardes » (`POST /v1/sync`, comptes écrites/gardées/Conflits/échecs), « Acheter la licence » ou « Renouveler l'option hébergée » (adresse + QR code, niveau 1) ; jours d'essai et « Espace compte » (lien à usage unique + QR code, niveau 2) dans « Appareil et compte » ; trois champs de `LicenceStatus` calculés par le Démon sur l'heure du Service (`trial_days_left`, `hosting_ended`, `hosting_kept_until`).
- Fichiers : `internal/client/daemon/licence.go` et `licence_test.go` (champs et tests Go, CI) ; `contracts/localapi/localapi-v1.yaml` et `apps/desktop/src/api/generated/schema.ts` (contrat, client régénéré) ; `apps/decky/py_modules/syncsave_decky/localapi.py`, `main.py`, `tests/*` (mandataires `purchase_link`, `account_link`, `recover`) ; `apps/decky/src/model/licence.ts`, `qr.ts`, `panelstate.ts`, `states.ts`, `backend.ts`, `controller.ts`, `i18n.ts`, `testing.ts`, `ui/*` (modèles, automate, vues) ; `i18n/*/account.json` (`licence.paused`, `hosting.ended`), `i18n/*/decky.json` (`decky.licence.*`) ; `apps/decky/package.json`, `package-lock.json` (`qrcode-generator`, `jsqr`).
- Revue : 4 correctifs intégrés (1 medium, 3 low), 0 différé, 1 rejeté (garde du toast de sortie, voir le Review Triage Log).
- followup_review_recommended: false (un seul medium corrigé, aucun high).
- Vérifications après correctifs : `apps/decky` typecheck, lint, vitest (149 tests), unittest Python (46 tests, 3 sautés) ; `apps/desktop` `npm run generate` sans écart ; `gofmt` vide, `go vet` linux et windows, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...`. Tests Go en CI seulement (règle Defender).
- Restes : tests Go à confirmer en CI ; lisibilité du QR code et comportement de `@decky/ui` à contrôler sur un vrai Deck ; textes « Remboursée » et « Non vérifiable » provisoires jusqu'au run `ux-epic` de E07.

## Revue de suivi (2026-12-11)

Revue critique commune des stories 5.2 et 5.3 (voir aussi la section du même nom dans le plan de la 5.2). Aucun constat de gravité haute. Aucun contrat ni code Go touché ; client de bureau non régénéré.

**Constats corrigés (moyens) :**

1. *Récupération pendant que l'émulateur tourne : faux « déjà les plus récentes ».* Le Démon n'écrit rien quand l'émulateur est ouvert (item `fetch`, `written: false`, cause `emulator_running`, écriture différée) ; `recover` ne comptait ni cet item ni un item resté `behind`/`unverified` sans écriture (`fetch_unavailable`, `fetch_failed`), et le panneau affichait `decky.licence.recover_nothing`. Correction : `localapi.recover` classe chaque item dans une seule catégorie et ajoute `waiting` (émulateur ouvert) et `missed` (encore en retard) ; le panneau ne dit « déjà les plus récentes » que si tout vaut 0, sinon `decky.licence.recover_on_close` ou `decky.licence.recover_later` (nouvelles clés en/fr/es, vous/tú). Tests : `test_localapi.py`, `test_main.py`, `licence.test.ts`.
2. *Récupération ou synchro renvoyée après fermeture du menu.* L'état du panneau était recréé à chaque ouverture : un second `POST /v1/sync` pouvait partir pendant le premier et son résultat se perdait. Corrigé par l'état du panneau à la durée du plugin (`attach`/`detach`, voir le plan 5.2) ; le résultat arrivé menu fermé s'affiche à l'ouverture suivante. Test : `licence.test.ts` « a recovery still running when the menu closes… ».
3. *QR code infidèle.* Le mode octet de `qrcode-generator` ne garde que l'octet bas de chaque caractère : une adresse avec un caractère hors Latin-1 donnait un QR code qui ne décode pas l'adresse affichée. Correction (`model/qr.ts`) : l'adresse est encodée en octets UTF-8. Une adresse trop longue pour un QR code ne laisse plus l'écran attendre sans fin : `decky.licence.link_failed`. Tests : `qr.test.ts` (décodé par `jsqr`), `licence.test.ts`.

**Vérifié sans écart :** liens d'achat et d'espace compte absents des journaux Python (seul le type d'exception est journalisé) et de tout `console.*` ; demandés une fois par ouverture d'écran, oubliés au retour et à la fermeture, réponse tardive ignorée ; aucune date ni nombre de jours calculé avec l'horloge du Deck (INV-16) ; INV-15 respecté (porte, historique, restauration, Conflits et appairage indépendants de la licence) ; délais Python bornés (30 s liens, 300 s récupération) ; `i18n/*/decky.json` alignés (126 clés, mêmes variables), aucune clé en double entre fichiers d'une même langue.

**Restes (bas, non corrigés) :**

- `[HYPOTHÈSE : un item `behind` sans écriture hors émulateur ouvert est annoncé « un nouvel essai aura lieu » ; le Démon le retente à la synchro suivante]`.
- Le garde du toast « synchronisée » à la sortie (rejet de la revue rapide) reste tel quel.

**Vérifications :** `npm run typecheck`, `npm run lint`, `npx vitest run` (159 tests), unittest Python (46 tests, 3 sautés).
