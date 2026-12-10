---
title: "7.3 Le joueur gère son compte sur le web et le retrouve sur un appareil neuf"
type: feature
ticket: '3'
created: '2026-12-10'
status: in-review
baseline_revision: '856d0059a3828d1d0a172200e4f8e18f4563d1c0'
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
  - _bmad-output/initiative-syncsave/tickets/epic-comptes-appareils-licences/tickets/story-le-joueur-gere-son-compte-sur-le-web-et-le-retrouve-sur-un-appareil-neuf.md
  - _bmad-output/initiative-syncsave/tickets/epic-comptes-appareils-licences/tickets/story-un-acheteur-paie-sa-licence-ou-l-option-a-l-annee-chez-le-marchand-plan.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
warnings: [oversized]
deferred:
  - summary: >-
      Le client de bureau généré n'est pas régénéré après l'ajout de accountLink et enterLicenceKey au contrat local.
    evidence: |-
      apps/desktop/src/api/generated/* et src-tauri/local-api-routes.json inchangés ; le job desktop de la CI échoue tant que npm run generate n'a pas tourné. L'orchestrateur a demandé de seulement signaler le changement de contrat : il régénère lui-même.
    location: >-
      apps/desktop/src/api/generated
    severity: medium
  - summary: >-
      (Résolu par la revue de suivi du 2026-12-10.) Les lignes de session web n'étaient jamais purgées, et la connexion avec une clé valide n'était pas limitée.
    evidence: |-
      insertWebSession supprime désormais les sessions fermées ou expirées du Joueur que nul code d'appairage ne nomme, et ferme les plus anciennes au-delà de 10 sessions ouvertes (store.MaxWebSessions).
    location: >-
      internal/server/store/accountweb.go
    severity: low
---

<intent-contract>

## Intent

**Traces:** E07-REQ-61, E07-REQ-62, E07-REQ-63, E07-REQ-64, E07-REQ-65, E07-REQ-66, E07-REQ-67, E07-REQ-68, E07-REQ-69, E07-REQ-70, E07-REQ-71, E07-REQ-72, E07-REQ-73, E07-REQ-74, E07-REQ-75, E07-REQ-76, E07-REQ-77, E07-REQ-78 ; INV-13, INV-15, INV-20 ; OKR-2 ; E07-REQ-79

**Problem:** Aucun espace compte web n'existe (ECR-06) : le joueur ne voit sa licence et ne gère ses Appareils que depuis un Démon, ne peut pas exporter depuis un navigateur, et une clé de licence (achat sans compte, précommande) ne retrouve ni ne crée aucun compte.

**Approach:** Session web rangée comme un Appareil de type `web` (AD-14 : hors des trois places), ouverte par un lien d'accès à usage unique de 10 min émis pour un Appareil relié (`POST /v1/account-links`) ou par la clé d'une licence rattachée ; pages serveur trilingues `/{lang}/account` (licence, Appareils, code d'appairage, clé, export zip) avec cookie `HttpOnly`/`SameSite=Strict`/`Secure`, jeton anti-falsification et CSP sans script ; saisie de la clé par le Démon (`POST /v1/licence/key` relié, `POST /v1/accounts/recovery` sans compte) qui rattache, retrouve ou convertit ; compteur des conversions dans `admin stats`.

## Boundaries & Constraints

**Always:**
- INV-13 : chaque texte de l'espace compte passe par `i18n/{en,fr,es}/account.json` (nouveau fichier), clé `licence.key_invalid` pour une clé inconnue ; le contrôle du catalogue échoue si une clé manque.
- INV-15 : l'espace compte, la connexion par la clé et l'export restent ouverts quelle que soit la licence (essai terminé, remboursée) ; une clé rattachée retrouve son compte même remboursée ; rien n'est supprimé.
- INV-20 : ni mot de passe ni e-mail ; aucun envoi d'e-mail, aucun service tiers.
- INV-6/INV-16 : expiration du lien, de la session et jours d'essai comptés par `store.now` seulement.
- Le Service ne garde que l'empreinte SHA-256 du lien d'accès, du jeton de session et de la clé (normalisée, `billing.HashKey`) ; le lien ne porte ni l'identifiant du Joueur ni donnée personnelle (32 octets aléatoires).
- Aucun jeton de session dans une URL ; le jeton du lien d'accès n'apparaît que dans la requête (`?t=`), jamais dans le chemin ni un journal (journal d'accès = chemin seul), `Referrer-Policy: no-referrer`, `Cache-Control: no-store`.
- Saisies de clé fausses limitées à 10 par heure et par adresse cliente, compteur partagé entre `/v1` et le web, en mémoire seulement.
- Tests : horloge simulée, aucune attente réelle, aucun appel réseau sortant ; aucune clé ni compte réels.

**Never:**
- Lancer `go test`, `go run` ou tout binaire construit sur ce poste (règle Defender) ; contourner la règle.
- Toucher aux règles de l'appairage, de `store.Entitlement`, du jeton de licence, de `ApplyBillingEvent` ou de la page `/buy` (7.1, 7.2, 7.4) au-delà de ce qui est listé.
- Connexion du stockage du joueur dans l'espace compte (E08) ; écrans de clé du bureau, de Decky, des consoles (E04 à E06) ; achat (7.4).
- Script dans les pages, ressource d'une autre origine, régénération de `apps/desktop/src/api/generated/*`.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E07-REQ-61, E07-REQ-79 | lien d'accès | `syncsave account web` (ou opération locale `accountLink`) sur un Appareil relié | lien `<serveur>/account/open?t=sal_…` et son expiration (now+10 min) | Appareil non relié : code existant du Démon |
| E07-REQ-62 | ouverture | GET du lien puis POST du formulaire de confirmation | session sur le compte de l'Appareil émetteur, cookie posé, 303 vers `/{lang}/account` ; le GET seul ne consomme rien | — |
| E07-REQ-62 | réemploi, expiration | second POST du même lien ; POST après 10 min ; Appareil émetteur retiré | 410, page traduite, aucune session | — |
| E07-REQ-63 | connexion par clé | clé d'une licence rattachée (même remboursée) | session sur le compte de la licence | clé inconnue : 404 avec `licence.key_invalid` ; clé non rattachée : page traduite qui renvoie vers un Appareil |
| E07-REQ-64 | durée | requête avec une session de 24 h 1 min | session fermée (Appareil web retiré), page d'entrée, cookie effacé | — |
| E07-REQ-65 | licence affichée | compte en essai depuis 3 jours, option jusqu'à une date | « 11 jours d'essai restants » et date de fin de l'option, dans la langue | essai terminé, remboursée : état affiché, export toujours offert |
| E07-REQ-66 | Appareils | renommer puis retirer un Appareil | nouveau nom affiché ; jeton refusé ensuite ; Sauvegardes et Versions intactes ; sessions web absentes de la liste (et de `GET /v1/devices`) | nom invalide : 400 page traduite |
| E07-REQ-67 | code sur le web | Code d'appairage d'un Démon neuf | le Démon rejoint le compte de la session | code faux, usé, expiré : page traduite, compté comme code faux (limite de 10/h) |
| E07-REQ-68 | export | export lancé, licence remboursée | zip `<system>/<format_family>/<title_id>[--<slot>]/<fichiers>` de chaque Tête hébergée | Tête dans le stockage du joueur : listée dans un fichier texte du zip ; synchro non configurée : page traduite 503 |
| E07-REQ-69 | récupération | Démon neuf, `syncsave account key`, clé rattachée | nouvel Appareil sur ce compte (jeton remis une fois), outcome `joined`, compte dans les trois places | — |
| E07-REQ-70, OKR-2 | conversion | Démon neuf, clé d'une précommande non rattachée | compte créé, licence `active`, aucun essai (`trial_started_at` nul), précommande marquée convertie | — |
| E07-REQ-71 | rattachement | Appareil relié ou session web, clé non rattachée (licence ou précommande) | licence du compte `active` ; achat rattaché | clé déjà de ce compte : succès `already_attached` |
| E07-REQ-72 | autre compte | Appareil relié ou session web, clé rattachée à un autre compte | 409 `licence_key_other_account` ; aucun compte changé | — |
| E07-REQ-73, E07-REQ-74 | normalisation | clé en minuscules avec espaces et tirets ; clé inventée ; achat non rattaché remboursé | première acceptée ; les deux autres 404 `licence_key_invalid` | — |
| E07-REQ-75 | limite | 11 clés fausses d'une même adresse en une heure, web et `/v1` mêlés | 11e refusée (429 `too_many_key_attempts`, `Retry-After`), acceptée après une heure | — |
| E07-REQ-76 | anti-falsification | formulaire de retrait sans jeton, ou jeton d'une autre session | 403 page traduite ; Appareil toujours actif | — |
| E07-REQ-77, INV-13 | langues | `/en/account`, `/fr/account`, `/es/account` | chaque texte dans la langue | langue inconnue : 404 |
| E07-REQ-78, OKR-2 | compteur | `syncsave-server admin stats` après deux conversions | ligne `preorders_converted: 2` | base injoignable : code 1 |

</intent-contract>

## Code Map

- `internal/server/store/accounts.go` -- `CreateAccount`, `ApprovePairing(ctx, codeSHA256, approver Device, minLeft)` (l'approbateur peut être l'Appareil web : FK `approved_by_device_id` vers `devices`), `Devices`, `RenameDevice`, `RemoveDevice(ctx, player, device, current)`. Seul changement admis : `Devices` exclut `type = 'web'` (le contrat `DeviceRecord.type` n'a pas `web`).
- `internal/server/store/licence.go` -- `Entitlement(ctx, player, device)` donne état, `TrialEndsAt`, `HostingEndsAt`, `Now` ; les places excluent déjà `type <> 'web'`. Ne pas modifier.
- `internal/server/store/billing.go` -- `purchases` (`licence_key_sha256`, `product licence|preorder|hosting`, `player_id` nullable, `state active|preordered|refunded`), `SalesCounters` (à étendre d'un champ `Conversions`). `billing.HashKey`/`NormalizeKey` dans `internal/server/billing/billing.go`.
- `internal/server/store/sync.go` -- `DeviceByToken` (n'accepte que les jetons `ssd_` via `api.wellFormedToken` : un jeton de session au préfixe distinct n'ouvre jamais `/v1`), `Saves`, `Blob` (`Location` service|player). `store/export_test.go` : `SetClock`.
- `internal/server/store/migrations/` -- contigus jusqu'à `0010_billing.sql` ; la nouvelle est `0011_account_web.sql`.
- `internal/server/api/api.go` -- tables `routes`, `handlers`, `publicRoutes`, `Store`, `Options` ; `api/accounts.go` (modèle de handler, `deviceIdentity`, `NewDeviceToken`) ; `api/ratelimit.go` (`clientKey`, `tooMany`, limiteur à fenêtre glissante avec blocage d'une heure : sémantique à reproduire) ; `api/contract_test.go` (routes = contrat).
- `internal/server/web/server.go` -- `Options`, `New` (mux, `CrossOriginProtection`, `limitBody`, `securityHeaders`), `secureCookie` ; `buy.go` (modèle : `Options.Billing` nil → routes absentes, redirection `/buy` vers la langue en gardant la requête, CSP propre, `Referrer-Policy`) ; `render.go` (`pageNames`, `view`, `newView`, `render`, `renderError`) ; `ratelimit.go` (`clientKey`, `clientIP`, `retryAfterSeconds`) ; `forms.go`.
- `web/landing/templates/buy.html`, `layout.html`, `static/styles.css` -- gabarits et classes existantes (`container narrow page`, `notice notice-error`, `card-grid`, `price-card`, `button button-primary`, `to-provide`).
- `i18n/i18n.go` -- catalogue embarqué `*/*.json`, contrôle des clés manquantes ; voix : vouvoiement en français, tutoiement en espagnol (comme `purchase.json`).
- `internal/core/version/version.go` -- `verify(r, id, max, open)` non exporté ; `Extract` en est le modèle ; `BlobKey(player, id)`.
- `internal/client/daemon/account.go` (`CreateAccount` et `JoinStatus` : modèle d'enregistrement de l'état après remise d'un jeton, `checkUnlinked`, `anonymous`, `accountError`), `daemon/purchase.go` (`PurchaseLink`, `purchaseURL` : modèle exact du lien d'accès), `daemon/daemon.go` (interface `Executor`).
- `internal/client/service/account.go`, `purchase.go` -- modèles d'appel (`postJSON`, `NewAnonymous`).
- `internal/client/localapi/purchase.go`, `localapi.go` (routes, codes → statuts), `client.go` ; `internal/client/servicetest/` (faux Service : `accounts.go`, `purchase.go`).
- `cmd/syncsave/account.go`, `licence.go`, `main.go` -- sous-commandes `account …` ; `cmd/syncsave-server/main.go` (`serve` : construire `blobs` avant `web.New`), `billing.go` (`adminStats`, test d'égalité exacte de la sortie dans `billing_test.go`).
- `internal/e2e/accounts_test.go`, `billing_test.go`, `licence_test.go` -- Service réel, Démons simulés, faux fournisseur, webhooks signés.
- `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml`, `apps/desktop/src/api/client.test.ts` -- une opération par route ; un cas de test par opération locale.

## Tasks & Acceptance

**Execution:**
- [x] `internal/protocol/accountweb.go` -- codes `licence_key_invalid`, `licence_key_other_account`, `too_many_key_attempts` ; outcomes `joined|created|attached|already_attached` ; `LicenceKeyRequest{licence_key}`, `LicenceKeyResponse{outcome, licence_state}`, `KeyRecoveryRequest{licence_key, device_name, device_type}`, `KeyRecoveryResponse{outcome, player_id, device_id, device_name, device_type, device_token, licence_state}`, `AccountLinkResponse{path, expires_at}` -- types partagés.
- [x] `internal/server/store/migrations/0011_account_web.sql` -- table `account_links` (empreinte PK, joueur, Appareil émetteur, créé, expire, utilisé) ; `purchases.attached_at`, `purchases.converted_at` nullables ; additive seulement.
- [x] `internal/server/store/accountweb.go` (+ `accountweb_test.go`, Postgres embarqué, `SetClock`) -- `CreateAccountLink`, `OpenAccountLink` (consomme en une transaction et crée l'Appareil `web` ; inconnu, utilisé, expiré, émetteur retiré → `ErrAccountLinkInvalid`), `WebSession` (type `web`, non retiré, moins de 24 h ; sinon retire et `ErrUnknownToken`), `WebSessionByKey`, `CloseWebSession`, `RedeemLicenceKey(player)`, `RecoverByKey(NewAccount)` avec les règles des Design Notes ; `Devices` sans les sessions ; `SalesCounters.Conversions`.
- [x] `internal/server/api/accountweb.go`, `api.go` (+ test) -- `POST /v1/account-links` (jeton), `POST /v1/licence/key` (jeton), `POST /v1/accounts/recovery` (public, compté aussi par la limite de créations de compte quand il crée) ; `Options.KeyAttempts *web.AttemptLimiter` partagé (nil → propre limiteur).
- [x] `internal/server/web/attempts.go` -- `AttemptLimiter` exporté : 10 échecs dans une fenêtre glissante d'une heure → refus une heure, horloge injectable, adresses en mémoire seulement, table bornée.
- [x] `internal/server/web/account.go`, `server.go`, `render.go`, `web/landing/templates/account.html`, `styles.css` (+ `account_test.go`) -- `Options.Account` (store, blobs, limiteurs ; nil → routes absentes) ; routes des Design Notes ; cookie, CSRF, CSP, export zip.
- [x] `internal/core/version/version.go` -- `Walk(r, id, maxSize, open)` exporté, même vérification que `Extract` -- export zip sans disque.
- [x] `i18n/{en,fr,es}/account.json` -- textes `account.*` et `licence.key_invalid`.
- [x] `cmd/syncsave-server/main.go`, `billing.go` (+ tests) -- `Options.Account` câblé (même `AttemptLimiter` pour web et `/v1`) ; `admin stats` ajoute `preorders_converted: N` en dernière ligne ; mettre à jour les deux égalités exactes de `billing_test.go`.
- [x] `contracts/openapi/syncsave-v1.yaml` -- trois opérations, schémas, problèmes 404/409/429.
- [x] `internal/client/service/accountweb.go`, `daemon/accountweb.go`, `daemon.go`, `localapi/accountweb.go`, `localapi.go`, `client.go`, `servicetest/` (+ tests à chaque couche) -- `AccountLink` (lien = adresse du Service + `path`, comme `purchaseURL`), `EnterLicenceKey(key)` : relié → `/v1/licence/key` ; non relié → `/v1/accounts/recovery`, puis état local enregistré comme après `CreateAccount` ; opérations locales `POST /v1/account/link` (`accountLink`) et `POST /v1/licence/key` (`enterLicenceKey`), codes → 404/409/429.
- [x] `cmd/syncsave/account.go`, `main.go` (+ test) -- `syncsave account web [--state-dir]` (lien et expiration) ; `syncsave account key [--state-dir]` lit la clé sur l'entrée standard (jamais en argument), affiche l'outcome.
- [x] `contracts/localapi/localapi-v1.yaml`, `apps/desktop/src/api/client.test.ts` -- les deux opérations et leurs cas.
- [x] `internal/e2e/accountweb_test.go` -- Service réel, faux fournisseur et webhooks signés de test : Démon neuf + clé rattachée → rejoint et récupère les Sauvegardes ; Démon neuf + clé de précommande → compte `active` sans essai ; lien d'accès → session web → renommer, retirer un Appareil (Versions intactes), code d'appairage saisi sur le web, en `/en`, `/fr`, `/es` ; `admin stats` (store) compte les conversions.

**Acceptance Criteria:**
- E07-REQ-62, E07-REQ-64: WHEN un lien est ouvert puis la session dépasse 24 h à l'horloge du Service, the system shall refuser la session et montrer l'entrée.
- E07-REQ-76: WHEN un formulaire POST de l'espace compte arrive sans jeton anti-falsification valide, the system shall répondre 403 sans rien changer.
- INV-15: WHEN la licence est terminée ou remboursée, the system shall ouvrir l'espace compte et rendre l'export.
- INV-20: WHEN on lit les routes, formulaires et migrations, the system shall ne demander ni mot de passe ni e-mail.

## Implementation Notes

- Implémentation par un sous-agent ; la partie client (service, Démon, API locale, faux Service, CLI, contrat local, `client.test.ts`) confiée par lui à un sous-agent borné puis intégrée.
- Migration ajoutée : `0011_account_web.sql` (table `account_links`, `purchases.attached_at`, `purchases.converted_at`).
- `main.go` du Service construit désormais `blobs` avant `web.New` ; un seul `web.AttemptLimiter` des clés est partagé entre le web et `/v1`.
- Les tests web et de bout en bout reculent les dates dans la base (comme les autres tests de bout en bout) faute d'horloge exportée hors du paquet `store` ; les limiteurs ont une horloge simulée.
- Aucun test lancé sur ce poste (règle Defender) : la CI les lance.

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Review pass
- verdicts: 7 findings — high 0, medium 3, low 4, false 0, maybe-false 0
- findings:
  - `[medium]` `[defer]` Client de bureau généré non régénéré, job `desktop` de la CI en échec — réel ; l'orchestrateur a demandé de seulement signaler le changement de contrat et régénère lui-même ; noté dans `deferred`.
  - `[medium]` `[patch]` Le remboursement d'une précommande convertie laissait la licence active, et la garde ignorait les précommandes rattachées actives — `applyRefund` traite `preorder` rattachée comme `licence`, garde `product IN ('licence','preorder')` ; test `TestRefundOfAConvertedPreorder`.
  - `[medium]` `[patch]` La récupération qui rejoint un compte existant était refusée par la limite de créations — `RecoverByKeyLimited(allowCreate)` : seule une création est refusée ou comptée ; test `TestRecoveryJoinsAtTheCreationLimit`.
  - `[low]` `[patch]` Quatre boutons principaux sur le tableau de bord contre DESIGN.md — clé et export passés en `button-secondary`.
  - `[low]` `[patch]` Date d'hébergement codée en dur (2031) dans `TestAccountShowsTheLicence` — `now() + 400 days`, date attendue calculée.
  - `[low]` `[patch]` Lignes de matrice sans test (E07-REQ-78 par la commande, export 503) — `billing_test.go` vérifie `preorders_converted: 2` ; `TestAccountExportWithoutBlobs`, `TestAccountExportBusy`.
  - `[low]` `[defer]` Sessions web jamais purgées, connexion par clé valide non limitée — croissance lente réservée au détenteur d'une clé ; correction (purge, limite) ajoute de la logique ; noté dans `deferred`.

## Auto Run Result

Status: in-review

- Construction terminée et revue appliquée ; le statut final `built` n'est pas posé ici, à la demande de l'orchestrateur, qui marque lui-même la story.
- Livré : session web rangée comme Appareil `web` (lien d'accès de 10 min à usage unique, ou clé rattachée ; 24 h), espace compte trilingue `/{lang}/account` (licence, essai, option, Appareils, code d'appairage, clé, export zip, déconnexion), saisie de la clé par le Démon (`syncsave account key`, `syncsave account web`, opérations locales `enterLicenceKey`, `accountLink`), conversion des précommandes et compteur `preorders_converted` d'`admin stats`.
- Contrats changés : `contracts/openapi/syncsave-v1.yaml` (`POST /v1/account-links`, `POST /v1/licence/key`, `POST /v1/accounts/recovery`) et `contracts/localapi/localapi-v1.yaml` (`accountLink`, `enterLicenceKey`) ; client de bureau à régénérer.
- Revue (quick) : 5 correctifs (2 medium, 3 low), 2 différés (1 medium, 1 low), aucun rejet. Revue de suivi recommandée : oui (deux medium corrigés) — risque nommé : la règle de remboursement d'une précommande convertie et la limite de créations de la récupération ont changé après la revue, sans test exécuté localement.
- Vérification : `gofmt -l .` vide, `go vet ./...` et `GOOS=windows go vet ./...` sans message, `go mod tidy -diff` sans écart, `CGO_ENABLED=0 go build ./...` succès. `go test` : CI seulement.
- Risques résiduels : aucun test exécuté localement ; contrôle Compose non lancé (Docker absent) ; huit hypothèses des Design Notes à soumettre à l'utilisateur.

## Design Notes

- Jetons : lien `sal_` + 32 octets base64url (10 min), session `sws_` + 32 octets (24 h), comme `NewDeviceToken` ; seule l'empreinte SHA-256 est gardée. La session est une ligne `devices` (`type='web'`, nom `web`, `token_sha256`), son âge lu depuis `created_at`.
- Routes web (enregistrées seulement si `Options.Account` non nil) : `GET /account` et `GET /account/open` → 302 vers la langue négociée en gardant la requête ; `GET /{lang}/account` (tableau de bord avec session, sinon entrée : formulaire de clé et explication du lien) ; `GET /{lang}/account/open?t=` (page de confirmation, ne consomme pas) ; `POST /{lang}/account/open`, `/login` (clé), `/key`, `/pair`, `/devices/{id}/rename`, `/devices/{id}/remove`, `/export`, `/logout`. Chaque POST réussi répond 303 vers `/{lang}/account` (avec un paramètre `done=<action>` affiché en notice traduite, jamais de donnée).
- Cookie `ss_session` : `HttpOnly`, `SameSite=Strict`, `Path=/`, `Max-Age` 24 h, `Secure` quand `PublicURL` est https (comme `secureCookie`). La redirection 303 qui suit le POST d'ouverture est de même site : le cookie strict part.
- Anti-falsification (en plus de `CrossOriginProtection`) : avec session, champ `csrf` = base64url(HMAC-SHA256(clé = jeton de session, « syncsave-csrf-v1 »)) ; sans session (ouverture, connexion par clé), cookie `ss_csrf` aléatoire (`HttpOnly`, `SameSite=Strict`) recopié dans le champ ; comparaison `hmac.Equal`.
- CSP de l'espace compte : celle de la page (`form-action 'self'`, aucun script) ; `Referrer-Policy: no-referrer` ; `Cache-Control: no-store`.
- Règles de la clé (store, une transaction, lignes `purchases` de produit `licence|preorder` dont l'empreinte de clé correspond, `FOR UPDATE`) : une ligne rattachée → son Joueur (récupération `joined`, même remboursée ; pour un Joueur appelant : `already_attached` si c'est le sien, sinon `ErrLicenceKeyOtherAccount`) ; sinon la première ligne non remboursée → rattachée (`attached_at`, `state='active'`, `converted_at` si `preorder`) et licence du Joueur `active` (`licence_changed_at`) ; sans compte, création d'un Joueur `licence_state='active'`, `trial_started_at` nul (`created`) ; aucune ligne utilisable → `ErrLicenceKeyUnknown`. Clé vide après normalisation ou de plus de 256 caractères → inconnue sans requête.
- Limite des clés : seules les clés inconnues comptent comme fausses ; une adresse bloquée est refusée avant toute lecture. Le code d'appairage saisi sur le web a son propre `AttemptLimiter` (10/h) ; celui de `/v1` reste celui de la 7.1.
- Jours d'essai restants : plafond de `(TrialEndsAt − Now) / 24 h`, jamais négatif ; dates affichées au format `2 January 2006` UTC traduit par le catalogue, posées par le Service.
- Export : `Saves(player)` puis, pour chaque Tête, `Blob` ; `Location` service → `blobs.Get(version.BlobKey)` puis `version.Walk` vers une entrée zip ; player → ligne dans `export-missing.txt` (texte traduit). Deux exports à la fois au plus (sémaphore ; sinon 503 page traduite) ; échéance d'écriture repoussée par `http.ResponseController` comme `api/handlers.go`. Une erreur en cours de flux coupe la réponse (journal sans chemin).
- Décisions à soumettre à l'utilisateur :
  - `[HYPOTHÈSE : une clé non rattachée saisie sur un Appareil sans compte crée un compte à licence active, comme une précommande ; dans le navigateur sans session, elle est refusée avec un texte qui renvoie vers un Appareil (E07-REQ-63 ne vise que la licence rattachée)]`
  - `[HYPOTHÈSE : une clé rattachée retrouve son compte même si la licence est remboursée (INV-15 : récupération gardée) ; un achat non rattaché remboursé est une clé inconnue]`
  - `[HYPOTHÈSE : une précommande rattachée par la clé passe la licence à « active » (E07-REQ-70) et compte comme conversion, que le compte soit neuf ou existant]`
  - `[HYPOTHÈSE : seules les clés inconnues comptent dans la limite de 10 par heure ; le compteur est commun à /v1 et au web]`
  - `[HYPOTHÈSE : le lien d'accès passe par une page de confirmation (GET sans effet, POST qui consomme), pour qu'un aperçu de lien d'une messagerie ne le brûle pas]`
  - `[HYPOTHÈSE : la clé se lit sur l'entrée standard de syncsave account key, jamais en argument, pour qu'elle n'apparaisse ni dans l'historique du shell ni dans la liste des processus]`
  - `[HYPOTHÈSE : l'export web rend un zip des fichiers de chaque Tête hébergée ; une Tête gardée dans le stockage du joueur est listée dans le zip et s'exporte depuis un Appareil (E08)]`
  - `[HYPOTHÈSE : les sessions web n'apparaissent pas dans la liste des Appareils (web ni /v1) ; une session se ferme par « Se déconnecter » ou à 24 h]`

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go')` (plus les nouveaux fichiers) -- expected: vide
- `go vet ./...` et `GOOS=windows go vet ./...` -- expected: aucun message
- `go mod tidy -diff` -- expected: aucun écart
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `go test -count=1 ./...` -- expected: vert, dans la CI seulement (règle Defender : jamais sur ce poste)

**Manual checks (if no CLI):**
- Relire chaque test : horloge simulée, aucun `time.Sleep`, aucun appel réseau sortant, clés et secrets de test seulement ; chaque ligne de la matrice a au moins un test.
- Relire chaque gabarit : aucun `<script>`, aucun texte en dur hors catalogue, aucun jeton dans un `href`.

## Revue de suivi (2026-12-10)

Revue critique de la 7.3 après fusion (66fa74f), sécurité d'abord, par lecture du code et des tests ; aucun test lancé sur ce poste (règle Defender), la CI les lance.

### Constats vérifiés sans défaut

- Session : jeton `sws_` neuf à chaque ouverture (pas de fixation), cookie `HttpOnly`, `SameSite=Strict`, `Path=/`, `Max-Age` 24 h ; `Secure` déduit de `SYNCSAVE_PUBLIC_URL` en https, jamais de `X-Forwarded-Proto` : fiable derrière Traefik. Expiration 10 min et 24 h par `store.now` seulement. La déconnexion ferme la ligne côté Service.
- Anti-falsification : jeton de session = HMAC du jeton de session (lié à la session), jeton d'entrée en double cookie ; comparaison `hmac.Equal` ; `http.CrossOriginProtection` vérifie l'origine (`Sec-Fetch-Site`, `Origin`) avant tout formulaire.
- Lien d'accès à usage unique : `SELECT … FOR UPDATE` puis `used_at` dans la même transaction ; deux clics simultanés : le second relit la ligne verrouillée et reçoit 410. Le GET de confirmation ne consomme rien.
- Aucune redirection ouverte : pas de paramètre `next=`, `Location` toujours construit depuis la langue validée et un chemin fixe ; `done=` passe par une liste fermée.
- En-têtes : CSP `default-src 'self'; form-action 'self'; frame-ancestors 'none'`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer` et `Cache-Control: no-store` sur l'espace compte ; journal d'accès au chemin seul (jamais `?t=`).
- Limite des clés : adresse cliente par `X-Forwarded-For` lu seulement depuis un mandataire de `SYNCSAVE_TRUSTED_PROXIES`, de droite à gauche ; IPv6 regroupé par /64 ; compteur commun au web et à `/v1` ; table bornée à 100 000 adresses avec éviction LRU ; place réservée pendant la requête (pas de dépassement concurrent).
- Clé de licence : jamais dans une URL, un journal, un détail d'erreur ni la ligne de commande (lue sur l'entrée standard) ; jamais réaffichée dans le formulaire ; seule l'empreinte de la clé normalisée est gardée et cherchée (index `purchases_licence_key`).
- INV-15 : aucune vérification de licence sur l'espace compte, la connexion par la clé, la récupération ni l'export ; une clé rattachée retrouve son compte même remboursé (test existant).
- Règle de remboursement d'une précommande convertie (changée après la revue) : juste ; l'ordre remboursement/rattachement est sérialisé par les verrous de ligne (`UPDATE` du remboursement contre `FOR UPDATE` de la clé) ; `TestRefundOfAConvertedPreorder` est correct.
- Limite de créations de la récupération (changée après la revue) : juste ; seule une création est refusée et comptée, une place admise est toujours soldée ; `TestRecoveryJoinsAtTheCreationLimit` attend `Retry-After: 3600` sur une horloge figée, ce qui correspond au blocage d'une heure posé par la cinquième création.
- Export : chemins du manifeste validés par `version.ValidPath` (ni `..`, ni absolu, ni `\`), dossier tiré d'une `SaveKey` validée : pas de zip slip ; seules les Têtes du Joueur (`Saves`, `Blob`, `BlobKey` par Joueur) ; chaque Version bornée à 512 Mio et vérifiée en flux ; une erreur coupe la réponse.
- Migration 0011 : additive (une table, deux colonnes nulles), compatible avec les données existantes et avec un retour à l'image précédente ; numéro contigu après 0010. Le projet n'a pas de migration descendante : la réversibilité tient au caractère additif.

### Corrections

- `[medium]` Une session web ouverte par le lien d'un Appareil survivait 24 h au retrait de cet Appareil : un Appareil perdu ou volé, retiré par le joueur, gardait par sa session web l'export et le retrait des autres Appareils. Nouvelle migration `0012_web_session_issuer.sql` (`devices.issuer_device_id`, additive) ; `OpenAccountLink` range l'Appareil émetteur ; `RemoveDevice` ferme les sessions web ouvertes par les liens de l'Appareil retiré, sauf la session qui le retire. Tests : `TestRemovingADeviceClosesItsWebSessions` (store) ; `TestE2EWebAccountSpace` vérifie que les autres sessions ouvertes par le PC retiré sont fermées.
- `[low → fait, différé de la construction]` Sessions web jamais purgées, connexion par clé valide sans borne : l'ouverture d'une session supprime les sessions fermées ou expirées du Joueur qu'aucun code d'appairage ne nomme (dans un point de sauvegarde : une ligne encore nommée reste sans refuser la connexion) et ferme les plus anciennes au-delà de `store.MaxWebSessions` (10). Test : `TestWebSessionsArePurgedAndBounded`.
- `[low]` Défense en profondeur : `DeviceByToken` exclut `type = 'web'` ; une session ne s'authentifie jamais sur `/v1`, même si le préfixe `ssd_` cessait d'être vérifié. Test : `TestWebSessionTokenIsNoDeviceToken`.
- `[test]` Usage unique sous concurrence : `TestAccountLinkSingleUseUnderConcurrency` (huit ouvertures simultanées, une seule session).
- `[doc]` `deploy/roketlab/.env.example` : `SYNCSAVE_TRUSTED_PROXIES` sert aussi aux clés de licence et à l'espace compte ; sans lui, derrière Traefik, dix clés fausses d'un seul client bloquent les clés de tous pendant une heure.

Aucun contrat (`contracts/`) ni texte i18n changé : le client de bureau n'a pas à être régénéré pour cette revue.

### Hypothèses à soumettre

- `[HYPOTHÈSE : retirer un Appareil ferme les sessions web ouvertes par ses liens d'accès, sauf la session qui fait le retrait ; une session ouverte par la clé de licence n'est liée à aucun Appareil et reste ouverte]`
- `[HYPOTHÈSE : dix sessions web ouvertes au plus par compte ; en ouvrir une onzième ferme la plus ancienne]`

### Restes (non corrigés)

- `[low]` Le code d'appairage saisi sur le web a son propre limiteur (10 faux par heure) distinct de celui de `/v1` : une adresse a 20 essais par heure au lieu de 10 (E07-REQ-11). Sans portée pratique (8 signes sur 32, 10 min de vie) ; partager le limiteur demande d'unifier les types de limiteur de `api` et `web`.
- `[low]` Les deux places d'export sont globales : un compte qui lit lentement deux exports volumineux les tient jusqu'à 30 min pour tous. Piste : une place par Joueur en plus de la borne globale.
- `[low]` Dossier d'export `<title_id>--<slot>` ambigu si un `title_id` contient `--` (permis par le motif) : deux Sauvegardes pourraient partager un dossier. Piste : `<title_id>/<slot>/`, à décider (format présenté au joueur).
- `[low]` Connexion par « don de lien » : un lien d'accès envoyé par un tiers ouvre son compte dans le navigateur de la victime, qui pourrait y saisir sa clé ou un Code d'appairage. La page de confirmation et la liste des Appareils limitent le risque ; sans identité de compte (ni e-mail, ni mot de passe), pas de parade complète.
- `[low]` Différences de temps de réponse entre clé inconnue (aucune ligne) et clé connue : mesurables en théorie, sans portée vu l'entropie des clés du fournisseur et la limite de 10 par heure.
- `[info]` Numéro de migration `0012` : à renuméroter si une autre branche en cours ajoute aussi une `0012`.
- `[info]` Le journal d'accès de Traefik, s'il est activé, garde la requête `?t=` du lien d'accès : à usage unique et 10 min, risque faible ; à vérifier dans la pile roketlab (story 1.3).
