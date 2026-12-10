---
title: "7.4 Un acheteur paie sa licence ou l'option à l'année chez le marchand"
type: feature
ticket: '4'
created: '2026-12-09'
status: built
baseline_revision: '8adde6422f0fb9fd725740cf0e37fbd435f392ec'
route: full
route_source: auto
risk: high
review: thorough
review_source: auto
lenses_ran: [adversarial, edge-case-hunter]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - contracts/openapi/syncsave-v1.yaml
  - AGENTS.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E07-REQ-44, E07-REQ-45, E07-REQ-46, E07-REQ-47, E07-REQ-48, E07-REQ-49, E07-REQ-50, E07-REQ-51, E07-REQ-52, E07-REQ-53, E07-REQ-54, E07-REQ-55, E07-REQ-56, E07-REQ-57, E07-REQ-58, E07-REQ-59, E07-REQ-60 ; INV-13, INV-16 ; OKR-7

**Problem:** La licence de la 7.2 ne passe à « active » que par la commande d'administration : aucun acheteur ne peut payer, aucun webhook du marchand n'est reçu, et le fondateur ne peut pas compter ses ventes (OKR-7).

**Approach:** Un module `internal/server/billing` isole le fournisseur derrière une interface `Provider` (lien de paiement, vérification et normalisation des webhooks), avec un adaptateur Paddle et un adaptateur Polar choisis par configuration, et un faux fournisseur réservé aux tests. Le Service émet une référence d'achat opaque à usage unique pour un Appareil relié (`POST /v1/purchases`), sert une page d'achat trilingue `/{lang}/buy`, reçoit les webhooks signés sur `POST /webhooks/billing`, les applique de façon idempotente dans Postgres, et `syncsave-server admin stats` compte les ventes. Le Démon offre `syncsave licence buy`. Sans fournisseur configuré, ces routes disparaissent et rien d'autre ne change.

## Boundaries & Constraints

**Always:**
- INV-13 : chaque texte de la page d'achat passe par `i18n/{en,fr,es}` ; le contrôle du catalogue échoue si une clé manque.
- INV-16 : toute date (référence d'achat, licence, fin de l'option, événement reçu) vient de l'horloge du Service (`store.now`) ; jamais `occurred_at` du fournisseur, jamais une heure d'Appareil.
- INV-15 : un remboursement change l'état de la licence ou la fin de l'option, ne supprime aucune Sauvegarde ni Version ; le droit d'envoi suit `store.Entitlement` de la 7.2 sans modification (trois Appareils, suspension seulement).
- Le Service ne garde que l'empreinte SHA-256 de la référence d'achat et de la clé de licence reçue, clé normalisée sans espaces, tirets ni casse (E07-REQ-73 appliquée à l'enregistrement).
- La référence ne porte ni l'identifiant du Joueur ni aucune donnée personnelle : 32 octets aléatoires.
- Un achat confirmé n'est jamais perdu : sans référence, référence inconnue, déjà utilisée ou expirée, la licence est enregistrée non rattachée, avec l'empreinte de sa clé.
- Secrets du fournisseur (clé d'API, secret des webhooks) lus seulement depuis des fichiers (secrets Docker) ; jamais dans l'image, Git, une variable en clair ni un journal.
- Aucun numéro de carte ni moyen de paiement reçu ou stocké : aucune colonne, aucun champ d'API de ce genre.
- Tests : aucune attente réelle, horloge simulée, faux fournisseur et serveurs `httptest` à la place de Paddle et Polar ; aucun appel réseau sortant.

**Never:**
- Faux fournisseur dans le code de production ou choisissable par la configuration (seulement `paddle`, `polar` ou vide).
- Saisie de la clé par le joueur, récupération du compte, conversion de la précommande en compte (story 7.3) ; compteur des précommandes par formule et page de précommande (story 1.2) ; plafond et suppression de l'option hébergée (E09).
- Modifier les règles de `store.Entitlement`, du jeton de licence ou de `admin licence set`.
- Ouvrir un compte marchand, inventer l'identité de l'éditeur ou les conditions générales de vente (OQ-31) : un emplacement marqué « à fournir ».
- Régénérer le client de bureau (`apps/desktop/src/api/generated/*`) : laissé à l'utilisateur (`npm run generate`).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E07-REQ-44, E07-REQ-45 | conformité | même scénario (achat licence avec référence, achat sans référence, précommande, option, renouvellement, remboursement) signé pour le faux fournisseur, Paddle et Polar | mêmes `billing.Event` normalisés pour les trois | — |
| E07-REQ-45 | choix | `SYNCSAVE_BILLING_PROVIDER=paddle` ou `polar` | l'adaptateur nommé ; toute autre valeur non vide (`fake` compris) refusée par `config.Load` | erreur de configuration |
| E07-REQ-46 | aucun fournisseur | variable vide | `/{lang}/buy`, `/buy` et `/webhooks/billing` en 404 ; `POST /v1/purchases` → 503 `purchase_unavailable` ; synchro, compte, licence inchangés | — |
| E07-REQ-47, E07-REQ-59 | lien d'achat | `syncsave licence buy` sur un Appareil relié | lien `<serveur>/buy?ref=spr_…` affiché avec son expiration | Appareil non relié : code du Démon existant |
| E07-REQ-47 | second usage | référence déjà consommée par un achat confirmé, ou expirée (24 h) | page et paiement refusés en 410 avec un texte traduit ; aucun lien marchand | — |
| E07-REQ-48, E07-REQ-49, E07-REQ-60 | page d'achat | `/en/buy`, `/fr/buy`, `/es/buy`, deux visiteurs | licence 12 €, option 12 € par an, mêmes montants pour tous ; textes dans la langue | langue inconnue : 404 |
| E07-REQ-51 | signature fausse | webhook signé avec un mauvais secret, ou horodatage hors de 5 min (horloge du Service) | 400 `webhook_signature_invalid` ; aucune ligne écrite | — |
| E07-REQ-52 | rejeu | même événement valide deux fois | 200 les deux fois ; une seule licence ou option ; compteur +1 | — |
| E07-REQ-53 | achat rattaché | achat licence avec la référence d'un compte en essai | licence « active » ; jeton suivant avec droit d'envoi ; référence consommée | — |
| E07-REQ-54 | achat sans compte | achat licence sans référence (ou référence inutilisable) | achat enregistré non rattaché, état « active », empreinte de la clé | clé absente : achat gardé sans empreinte, journal d'avertissement |
| E07-REQ-55 | précommande | précommande payée | achat non rattaché, état « preordered », empreinte de la clé | idem |
| E07-REQ-56 | option | option payée avec référence, puis renouvellement (même abonnement, sans référence utilisable) | fin de l'option = now+1 an, puis +1 an depuis la fin en cours (ou depuis now si passée) | option sans compte retrouvable : achat gardé non rattaché |
| E07-REQ-57 | remboursement | remboursement complet de la commande de licence, puis de celle de l'option | licence « refunded », envoi refusé `licence_refunded` ; fin de l'option = now | commande inconnue : événement noté, rien d'autre ; remboursement partiel ignoré |
| E07-REQ-58, OKR-7 | compteurs | `syncsave-server admin stats` | licences payées, précommandes, options à l'année, remboursements | base injoignable : code 1 |
| E07-REQ-50 | contrat | colonnes Postgres et schémas OpenAPI | aucun nom du type carte, IBAN, moyen de paiement | — |

</intent-contract>

## Code Map

- `internal/server/store/licence.go` -- 7.2 : `Entitlement`, `SetLicence`, `Seats` ; à lire, ne pas modifier. `players.licence_state` (`trial|trial_ended|preordered|active|refunded`), `licence_changed_at`, `hosting_ends_at` (migration `0008_licences.sql`).
- `internal/server/store/store.go` -- `Store{pool, now}` ; horloge des tests par `store.SetClock` dans `export_test.go` (paquet interne) ; transactions par `pgx.BeginFunc` ; migrations embarquées dans `migrations/`, appliquées par `Migrate`, numéros contigus.
- `internal/server/api/api.go` -- table `routes`, `handlers`, `publicRoutes`, `Options`, `Store` ; `dispatch` exige `Blobs` (503 `sync_disabled`) puis le jeton ; `writeJSON`, `problem`. `api/licence.go` : modèle de handler. `api/contract_test.go` : chaque route est dans `contracts/openapi/syncsave-v1.yaml` et inversement (`internal/contracttest`).
- `internal/server/api/token.go` -- `NewDeviceToken`, `HashDeviceToken` : modèle pour générer et hacher la référence.
- `internal/server/web/server.go` -- `Options`, `New` (mux, `CrossOriginProtection`, `limitBody`), `handleRoot` (redirection par `Accept-Language`) ; `render.go` (`pageNames`, `view`, `errorPage`, `renderError`) ; `pricing.go` (`DefaultPricing.LicenceLaunch`=12, `HostedYearly`=12, `Price`) ; `lang.go`.
- `web/landing/templates/*.html`, `web/landing/static/styles.css` -- gabarits et styles de la page ; suivre `page.html` (cartes de prix) et `info.html` (mentions « à fournir »).
- `i18n/{en,fr,es}/*.json`, `i18n/i18n.go` -- catalogue embarqué par motif `*/*.json`, contrôle des clés manquantes ; voix : vouvoiement en français, tutoiement en espagnol (page de présentation).
- `internal/server/config/config.go` -- variables `SYNCSAVE_*`, `Load(getenv, readFile)` ; secrets par chemin (`EnvLicenceKeyFile`, `EnvStorageKeyFile`).
- `cmd/syncsave-server/main.go` -- `serve` (construction de `web.New`, `api.New`, `rootHandler`), `admin` (sous-commandes), `usage`, `adminUsage` ; `storageSealer` : modèle « secret illisible → fonction coupée, journal, le reste marche ». `cmd/syncsave-server/licence.go` : modèle d'une commande d'admin avec base.
- `internal/protocol/licence.go`, `protocol.go` -- codes stables et types partagés client-Service.
- `internal/client/service/licence.go` -- modèle d'appel du Service (`c.do`).
- `internal/client/daemon/daemon.go` (interface `Executor`), `daemon/export.go` (modèle d'opération : `state.Load`, `o.client(st)`, `serviceError`), `daemon/conflicts.go` (`serviceError`, `opErr`).
- `internal/client/localapi/localapi.go` (table des routes, `s.method`, `answer`, codes → statuts), `client.go` (méthodes du client) ; `storage.go`/`storage_client.go` : modèle de fichiers séparés.
- `cmd/syncsave/main.go` (aiguillage des commandes, `usage`), `cmd/syncsave/export.go` (modèle de commande via `executor`).
- `internal/client/servicetest/` -- faux Service en mémoire des tests du Démon (jobs sans Postgres).
- `internal/e2e/` -- Service réel (`startService`, Postgres embarqué) et Démons simulés ; `licence_test.go` : `licensedDaemon`, `heldClaims`.
- `contracts/localapi/localapi-v1.yaml`, `apps/desktop/src/api/client.test.ts` -- une fonction par opération ; ajouter le cas de la nouvelle opération (modèle : `sync`, POST sans corps).
- `deploy/roketlab/.env.example`, `compose.dev.yaml`, `compose_test.go` -- secrets en fichiers ; le contrôle Compose doit rester vert.

## Tasks & Acceptance

**Execution:**
- [x] `internal/server/store/migrations/0010_billing.sql` (renumérotée de 0012 à la fusion) -- tables `purchase_refs` (empreinte PK, joueur, créée, expire, consommée), `purchases` (fournisseur, commande, produit `licence|preorder|hosting`, joueur nullable, état, empreinte de clé nullable, abonnement nullable, dates du Service, remboursée), `billing_events` (fournisseur, id d'événement, PK composite, reçu à, sorte) ; additive seulement -- persistance idempotente.
- [x] `internal/server/billing/billing.go` -- `Product`, `Kind` (`paid`, `refund`, `ignored`), `Event{ID, Kind, OrderID, SubscriptionID, Products, Reference, LicenceKey}`, interface `Provider{Name; Checkout(ctx, Product, ref) (url, error); ParseWebhook(header, body, now) (Event, error)}`, `ErrInvalidSignature`, `NormalizeKey`, `NewReference`/`HashReference`, `Config` des identifiants de produits -- interface unique (E07-REQ-44).
- [x] `internal/server/billing/paddle.go`, `polar.go` -- adaptateurs : signatures `Paddle-Signature` (ts;h1 HMAC-SHA256 de `ts:corps`) et Standard Webhooks de Polar (`webhook-id`, `webhook-timestamp`, `webhook-signature v1,base64`), tolérance 5 min à l'horloge du Service, comparaison en temps constant ; lien de paiement par l'API (Paddle `POST /transactions`, Polar `POST /v1/checkouts/`) avec `http.Client` et URL de base injectables, mode bac à sable par configuration -- E07-REQ-45, E07-REQ-51.
- [x] `internal/server/billing/webhook.go` -- `http.Handler` de `POST /webhooks/billing` : corps borné à 256 Kio, 400 `webhook_signature_invalid` sans écriture, 200 sur traité ou rejoué, 500 sur erreur de base (le fournisseur réessaie) ; journal sans corps ni secret.
- [x] `internal/server/billing/billingtest/` -- faux fournisseur (signature HMAC de test, lien `https://checkout.fake.test/…`) et `RunConformance(t, Signer)` : même scénario signé par chaque adaptateur, mêmes événements ; tests des adaptateurs Paddle et Polar (signature valide, mauvais secret, horodatage périmé, événement inconnu ignoré, remboursement partiel ignoré, lien de paiement contre un `httptest.Server`).
- [x] `internal/server/store/billing.go` -- `CreatePurchaseRef`, `PurchaseRefUsable`, `ApplyBillingEvent(ctx, provider, Event) (replayed bool, err)` en une transaction (insertion de l'événement `ON CONFLICT DO NOTHING`, puis application), `SalesCounters` -- E07-REQ-52 à E07-REQ-58.
- [x] `internal/server/store/billing_test.go` -- Postgres embarqué, `SetClock` : chaque ligne de la matrice côté base, rejeu, référence expirée ou consommée, renouvellement à un an puis deux, remboursements, compteurs, aucune colonne de moyen de paiement (`information_schema`).
- [x] `internal/protocol/billing.go` -- `PurchaseResponse{Path, ExpiresAt}`, `CodePurchaseUnavailable`, `CodeWebhookSignatureInvalid`.
- [x] `internal/server/api/purchase.go`, `api.go` -- route `POST /v1/purchases` (jeton d'Appareil) ; `Options.Purchases` nil → 503 `purchase_unavailable` ; tests dans `api/purchase_test.go`.
- [x] `contracts/openapi/syncsave-v1.yaml` -- opération `POST /v1/purchases`, schéma `PurchaseResponse`, problème 503.
- [x] `internal/server/web/buy.go`, `render.go`, `server.go`, `web/landing/templates/buy.html`, `styles.css` -- `Options.Billing` (fournisseur + références) ; nil → routes absentes ; `GET /buy` redirige vers la langue en gardant la requête ; `GET /{lang}/buy` (deux cartes, prix de `Pricing`, emplacement « conditions de vente et éditeur : à fournir ») ; `POST /{lang}/buy/checkout` → 303 vers le lien marchand https ; référence inutilisable → 410 ; option sans référence → carte expliquant d'ouvrir le lien depuis un Appareil relié ; tests HTTP dans `web/buy_test.go`.
- [x] `i18n/{en,fr,es}/purchase.json` -- textes `buy.*` dans les trois langues.
- [x] `internal/server/config/config.go` (+ test) -- `SYNCSAVE_BILLING_PROVIDER`, `SYNCSAVE_BILLING_API_KEY_FILE`, `SYNCSAVE_BILLING_WEBHOOK_SECRET_FILE`, `SYNCSAVE_BILLING_PRICE_LICENCE`, `_PREORDER`, `_HOSTING`, `SYNCSAVE_BILLING_SANDBOX` ; valeur de fournisseur inconnue refusée.
- [x] `cmd/syncsave-server/main.go`, `billing.go` (+ test) -- construction du fournisseur à partir des fichiers secrets ; secret illisible ou configuration incomplète → achat coupé, journal sans contenu, le reste démarre ; montage de `/webhooks/billing` dans `rootHandler` ; commande `admin stats` ; aides `usage`.
- [x] `internal/client/service/purchase.go`, `daemon/purchase.go`, `daemon.go`, `localapi/purchase.go`, `localapi.go`, `client.go`, `servicetest/` -- `Purchase`, `Ops.PurchaseLink` (lien = adresse du Service + `path`), opération locale `POST /v1/purchases` (`purchaseLink`), code `purchase_unavailable` → 503 ; tests à chaque couche.
- [x] `cmd/syncsave/licence.go`, `main.go` (+ test) -- `syncsave licence buy [--state-dir]` affiche le lien et son expiration.
- [x] `contracts/localapi/localapi-v1.yaml`, `apps/desktop/src/api/client.test.ts` -- opération `purchaseLink` et son cas.
- [x] `internal/e2e/billing_test.go` -- bout en bout avec Service réel, faux fournisseur, webhooks signés de test : lien → achat confirmé → licence active → le Démon envoie ; signature fausse rejetée ; rejeu compté une fois ; remboursement → envoi suspendu.
- [x] `deploy/roketlab/.env.example`, `compose.dev.yaml` -- emplacements des secrets et identifiants, sans valeur ; fournisseur vide par défaut.

**Acceptance Criteria:**
- E07-REQ-46: WHEN le Service démarre sans fournisseur, the system shall servir la page, la synchro, les comptes et la licence comme avant la story.
- E07-REQ-50: WHEN on lit les migrations et le contrat OpenAPI, the system shall ne déclarer aucun champ de carte ni de moyen de paiement.
- E07-REQ-58 (OKR-7): WHEN le fondateur lance `syncsave-server admin stats` après les cas de la matrice, the system shall afficher les licences payées, les précommandes, les options à l'année et les remboursements, chacun compté une fois.
- INV-16: WHEN un webhook porte une date du fournisseur, the system shall l'ignorer et dater par l'horloge du Service.

## Implementation Notes

- Construction reprise après une interruption : la partie client (Démon, API locale, CLI `syncsave licence buy`, faux Service, contrat local) était écrite ; le reste (store, API, page, configuration, commande `admin stats`, bout en bout, déploiement) a été écrit à la reprise.
- Aucun test lancé localement (règle Defender du poste) : vérifié par `gofmt`, `go vet` (Linux et Windows), `go mod tidy -diff`, `go mod verify` et les compilations de la CI ; les tests tournent dans la CI.
- La page d'achat porte sa propre CSP (`form-action 'self' https:`) : la CSP de la page de présentation (`form-action 'self'`) bloquerait la redirection 303 vers la page de paiement du marchand. Elle envoie aussi `Referrer-Policy: no-referrer` pour que la référence n'atteigne pas le marchand par l'en-tête Referer.
- Les secrets du fournisseur sont des secrets Compose dont la valeur par défaut est un fichier vide du dépôt (`deploy/roketlab/billing-secret.none.txt`) : `docker compose up` marche sans fournisseur, et un secret vide coupe l'achat.
- Contrats changés : `contracts/openapi/syncsave-v1.yaml` (`POST /v1/purchases`, `PurchaseResponse`, codes) et `contracts/localapi/localapi-v1.yaml` (`purchaseLink`) ; le client de bureau (`npm run generate` dans `apps/desktop`) n'est pas régénéré ici.

## Plan Change Log

## Review Triage Log

- Passe 1 (lentilles adversariale et chasse aux cas limites, sous-agents en lecture seule) — verdicts : 16 constats (doublons regroupés), high 2, medium 5, low 4, rejetés ou différés 5.
  - patch (high) : commande payée dont aucun produit n'est connu de la configuration — l'événement était noté et 200 rendu, l'achat perdu ; désormais 500 sans écriture, le fournisseur réessaie (`webhook.go`, test `TestWebhookUnknownProductIsRetried`).
  - patch (high) : une référence consommée par un premier achat laissait non rattaché un second achat du même lien (deux onglets, licence puis option, renouvellement qui la reporte) ; une référence consommée mais non expirée rattache encore (`referencePlayer`, test `TestConsumedReferenceStillAttaches`) ; la page la refuse toujours en 410.
  - patch (medium) : le remboursement d'une année de l'option fermait toutes les années payées ; il retire désormais un an de la fin, sans aller avant maintenant.
  - patch (medium) : deux produits configurés avec le même identifiant étaient confondus ; refusé à la construction de l'adaptateur.
  - patch (low) : secret Polar `whsec_…` — essayé tel quel et décodé, la forme réelle se vérifie en mode test.
  - defer (medium, non vérifié) : remboursement reçu avant le paiement de la même commande — noté sans effet, le paiement suivant active la licence ; rare, à traiter si le mode test le montre.
  - defer (medium) : plusieurs remboursements partiels qui soldent la commande ne comptent pas comme un remboursement complet.
  - defer (medium) : un remboursement passe la licence à « remboursée » même si elle était active par la commande d'administration ; seules les autres licences payées la gardent active.
  - defer (low) : `GET /buy` redirige vers un chemin absolu, sans préfixe de mandataire inverse.
  - defer (question utilisateur) : ni Paddle ni Polar ne remplissent `licence_key` sans configuration : qui émet la clé reste la question ouverte du ticket ; avant l'ouverture de la vente, sans réponse, un achat sans référence est gardé sans empreinte de clé.

## Design Notes

- `[HYPOTHÈSE : la référence d'achat vaut 24 h et n'est consommée que par un achat confirmé ; un paiement abandonné puis repris avec le même lien marche ; la référence consommée ou expirée est refusée par la page en 410]`
- `[HYPOTHÈSE : le lien rendu par POST /v1/purchases est un chemin /buy?ref=… ; le Démon le joint à l'adresse du Service qu'il connaît, sans nouvelle variable SYNCSAVE_PUBLIC_URL obligatoire]`
- `[HYPOTHÈSE : les webhooks arrivent sur POST /webhooks/billing, hors de /v1, qui reste l'API des clients (AD-23)]`
- `[HYPOTHÈSE : clé de licence lue dans custom_data.licence_key (Paddle) et metadata.licence_key (Polar), sous réserve de la question ouverte « qui émet la clé » ; formats d'événement de leur documentation publique : Paddle transaction.completed, adjustment.created/updated (action refund, status approved, type full) ; Polar order.paid, order.refunded (status refunded)]`
- `[HYPOTHÈSE : un renouvellement de l'option se rattache par l'identifiant d'abonnement du fournisseur, connu depuis le premier achat rattaché ; la fin est repoussée d'un an depuis la fin en cours, ou depuis l'heure de réception si elle est passée (ticket)]`
- `[HYPOTHÈSE : une précommande payée reste toujours non rattachée (la conversion appartient à la 7.3) ; un remboursement d'option retire l'année remboursée (voir plus bas) ; seuls les remboursements complets comptent]`
- `[HYPOTHÈSE : l'option à l'année ne s'achète que depuis un lien d'Appareil (elle appartient à un compte) ; sans référence, la page l'explique]`
- `[HYPOTHÈSE : une valeur inconnue de SYNCSAVE_BILLING_PROVIDER empêche le démarrage (faute de frappe visible) ; un secret illisible coupe seulement l'achat, comme la clé du stockage]`
- `[HYPOTHÈSE : Paddle reste le marchand principal et Polar le secours, comme l'écrit le ticket ; le choix réel du marchand, l'ouverture du compte et les clés reviennent à l'utilisateur (porte 1) ; seule l'interface et un faux fournisseur de test sont livrés]`
- `[HYPOTHÈSE : une référence consommée mais non expirée rattache encore les achats suivants du même lien ; une référence expirée laisse l'achat non rattaché, comme le demande le ticket]`
- `[HYPOTHÈSE : le remboursement d'une année de l'option retire un an de sa fin, sans la ramener avant l'heure du Service]`
- `[HYPOTHÈSE : le secret de webhook de Polar est essayé tel quel et, s'il s'écrit whsec_<base64>, décodé ; le mode test dira la forme utilisée]`
- Les montants affichés viennent de `web.DefaultPricing` (licence 12 €, option 12 € par an) ; le prix facturé est configuré chez le marchand, hors du code.
- Le webhook applique dans la même transaction l'insertion de `billing_events` et ses effets : un échec annule tout et le fournisseur réessaie ; un doublon s'arrête à l'insertion.
- `store` importe `billing` pour le type `Event` ; `billing` n'importe ni `store` ni `api` (interface `EventStore` locale).

## Verification

**Commands:**
- `gofmt -l .` -- expected: vide
- `go vet ./...` et `GOOS=windows go vet ./...` -- expected: aucun message
- `go mod tidy -diff` et `go mod verify` -- expected: aucun écart
- `CGO_ENABLED=0 go build ./...` ; `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/syncsave-server` ; idem `./cmd/syncsave` en linux/amd64 et windows/amd64 -- expected: succès
- `docker compose --env-file deploy/roketlab/.env.example -f deploy/roketlab/compose.dev.yaml config -q` -- expected: succès (si Docker est présent)
- `go test -count=1 ./...` -- expected: vert, dans la CI seulement (règle Defender du poste : jamais en local)

**Manual checks (if no CLI):**
- Relire chaque test : horloge simulée, aucun `time.Sleep`, aucun appel réseau sortant, secrets de test seulement.

## Auto Run Result

Status: built

- Vérification locale : `gofmt` vide, `go vet ./...` (Linux et Windows), `go mod tidy -diff`, `go mod verify`, `CGO_ENABLED=0 go build ./...` et les compilations croisées des deux binaires : succès. `go test` n'est pas lancé sur ce poste (règle Defender) : la CI le lance.
- Contrats changés : `contracts/openapi/syncsave-v1.yaml`, `contracts/localapi/localapi-v1.yaml` ; le client de bureau reste à régénérer (`npm run generate` dans `apps/desktop`).
- Revue : deux lentilles, cinq correctifs appliqués, cinq points différés (voir Review Triage Log).

## Revue de suivi (2026-12-10)

Revue critique de suivi après la fusion sur `main`, sécurité d'abord, sous-agent Opus en lecture puis correction dans son worktree. Formats vérifiés contre la documentation publique de Paddle (signature des webhooks, lien de paiement par défaut, données personnalisées), en lecture seule ; Standard Webhooks et Polar d'après leur spécification et leurs SDK connus.

### Constats

Vérifiés sans défaut :

- Signature Paddle : en-tête `Paddle-Signature`, `ts=…;h1=…`, HMAC-SHA256 de `ts:corps brut` avec le secret de la destination, plusieurs `h1` acceptés pendant une rotation, comparaison en temps constant, vérifiée avant toute lecture du JSON. Conforme à la documentation.
- Signature Polar (Standard Webhooks) : `webhook-id.webhook-timestamp.corps`, `v1,<base64>` parmi plusieurs, `webhook-id` signé et pris comme identifiant d'événement. Conforme ; secret essayé brut et décodé (`whsec_`), sans affaiblir la vérification.
- Rejeu et idempotence : `billing_events` en clé primaire `(provider, event_id)` insérée en premier dans la même transaction que les effets ; deux webhooks concurrents identiques se sérialisent sur l'index unique, le second répond « rejoué ». Une même commande sous deux identifiants d'événement s'arrête à `purchases ON CONFLICT DO NOTHING`. Fin de l'option lue `FOR UPDATE` : deux années payées en même temps s'additionnent.
- Rattachement : le joueur ne vient que de l'empreinte de la référence (`purchase_refs … FOR UPDATE`) ou de l'abonnement déjà rattaché ; aucun identifiant de joueur n'est lu dans le corps. Référence : 32 octets de `crypto/rand`, seule l'empreinte SHA-256 est gardée, le journal d'accès ne note que le chemin (jamais la requête), la page envoie `Referrer-Policy: no-referrer`.
- Fuites : erreurs du webhook génériques ; `postJSON` ne cite ni la clé ni la réponse ; les secrets illisibles sont nommés par leur chemin, jamais par leur contenu.
- Taille : corps du webhook borné à 256 Kio (413), réponses de l'API du fournisseur à 1 Mio, formulaire de la page par `limitBody`.
- Page `/buy` : `html/template` partout, aucun texte du catalogue rendu en HTML brut, référence validée (forme stricte) avant d'être réécrite dans un champ caché, CSP sans script, `frame-ancestors 'none'`, protection contre les requêtes d'une autre origine, redirections vers des chemins fixes seulement.
- INV-15 : un remboursement change l'état ou la fin de l'option, ne supprime rien ; le refus ne touche que l'envoi d'une nouvelle Version. INV-6/16 : toutes les dates viennent de `store.now` ou de l'horloge du Service ; `occurred_at` et les dates du fournisseur ne sont jamais lues.
- Sans fournisseur : routes `/buy`, `/{lang}/buy`, `/webhooks/billing` absentes, `POST /v1/purchases` en 503 `purchase_unavailable`, le reste démarre ; un secret vide ou illisible coupe seulement l'achat.

Défauts trouvés :

1. medium — `POST /{lang}/buy/checkout` n'avait aucune limite : n'importe qui, sans compte ni référence, pouvait faire créer au Service autant de transactions Paddle (ou de sessions Polar) qu'il voulait, remplir le compte marchand de transactions abandonnées et épuiser le quota d'API, privant les vrais acheteurs de page de paiement. La protection d'origine croisée n'arrête pas un client hors navigateur.
2. low (défense en profondeur) — la tolérance de l'horodatage (`withinTolerance`) prenait la valeur absolue de `now.Sub(ts)` ; pour un horodatage très lointain dans le futur, `Sub` sature au minimum de `Duration`, dont l'opposé déborde et reste négatif : la borne laissait passer. Non exploitable sans le secret (la signature reste exigée), mais la vérification d'horodatage ne tenait pas sa promesse. Même défaut dans le faux fournisseur.

### Corrections

- (1) `internal/server/web/buy.go`, `server.go` : limite de `CheckoutLimitPerHour` (30) liens de paiement par adresse cliente et par heure, même mécanisme que la liste d'attente (`signupLimiter`, adresse en mémoire seulement, /64 en IPv6, mandataires de confiance) ; seule une requête qui irait jusqu'au fournisseur compte ; refus en 429 avec `Retry-After`, page traduite qui garde la référence ; `buy.limit_title` et `buy.limit_body` ajoutés dans `i18n/{en,fr,es}/purchase.json` ; `web/landing/templates/buy.html`. Test : `TestCheckoutIsRateLimited`. `[HYPOTHÈSE : 30 liens de paiement par heure et par connexion suffisent à un foyer qui réessaie ; valeur à revoir avec le trafic réel]`
- (2) `internal/server/billing/billing.go` : `WithinTolerance` exportée, compare des instants (`!ts.Before(now-5 min) && !ts.After(now+5 min)`) ; utilisée par Paddle, Polar et le faux fournisseur. Tests : `TestWithinTolerance` (bornes incluses, ±2^62 s) et deux cas « horodatage lointain » dans la suite de conformance commune aux trois adaptateurs.

### Les cinq points différés

- Remboursement reçu avant le paiement de la même commande : laissé. Le corriger demande soit de garder l'identifiant de commande des remboursements (nouvelle migration), soit de répondre 500 pour qu'il soit réessayé, au risque qu'un fournisseur désactive le point de réception après des échecs répétés. Le scénario réaliste : un paiement refusé en 500 (identifiants de produits faux) puis remboursé par le marchand avant la correction ; le paiement rejoué active alors la licence. À traiter avec le mode test.
- Remboursements partiels qui soldent la commande : laissé (il faut suivre les montants).
- Licence activée par `admin licence set` puis remboursement d'un achat : laissé ; le Service ne sait pas d'où vient l'état « active », et la 7.2 interdit de toucher `SetLicence`.
- `GET /buy` vers un chemin absolu sans préfixe de mandataire : laissé, cohérent avec le reste de la page (`/` fait de même).
- Qui émet la clé de licence : question de l'utilisateur, inchangée (voir les restes).

### Restes

- high, fonctionnel, à l'utilisateur — chez Paddle, `checkout.url` est le « lien de paiement par défaut » du compte suivi de `?_ptxn=<transaction>`, et la documentation exige que cette page soit sur un domaine approuvé et charge Paddle.js. La page `/buy` n'a aucun script et sa CSP l'interdit (E01-REQ-17 : rien d'une autre origine). Il faudra choisir où vit cette page (domaine du Service avec une page dédiée qui charge Paddle.js et une CSP propre, ou un domaine à part) avant l'essai en mode test ; Polar, lui, rend une page hébergée et n'est pas concerné. `[HYPOTHÈSE : rien n'est changé ici ; le choix du domaine et de la page de paiement Paddle revient à l'utilisateur, à la porte 1]`
- medium, question — `custom_data` de Paddle peut être posé par le navigateur quand une caisse s'ouvre par Paddle.js (`customData`) : `licence_key` et `purchase_ref` y sont donc à la main de l'acheteur. La référence reste sûre (secret de 256 bits, au pire un cadeau), mais une clé de licence ne doit pas venir de là : si le Service émet la clé, il faudra la produire côté Service et non la lire dans le webhook. Lié à la question ouverte « qui émet la clé ».
- medium, question — une option à l'année payée plus de 24 h après le lien (caisse Paddle reprise plus tard) reste non rattachée et n'a pas de clé : elle est enregistrée mais personne ne peut la réclamer sans le fondateur. Une référence vue dans un webhook signé a été vérifiée utilisable au moment de la caisse ; on pourrait la laisser rattacher même expirée, mais le ticket demande l'inverse. `[HYPOTHÈSE : comportement du ticket gardé ; à trancher par l'utilisateur]`
- low — rétrofacturation Paddle (`action: chargeback`) ignorée : la licence reste active. `[HYPOTHÈSE : traiter une rétrofacturation comme un remboursement est une décision produit laissée à l'utilisateur]`
- low — tolérance de 5 min quand Paddle recommande 5 s ; acceptable car le rejeu est idempotent et le décalage d'horloge du Service ne doit pas faire perdre de webhooks.
- low — course théorique : un remboursement de licence lancé pendant qu'une autre licence du même joueur se paie peut, sous `READ COMMITTED`, ne pas voir l'achat qui vient d'être validé (sous-requête évaluée avec l'instantané de départ) ; correction simple (verrouiller la ligne du joueur avant la mise à jour) mais impossible à tester sans attente réelle ; laissé noté.
- low — `POST /v1/purchases` n'a pas de limite par Appareil et les références expirées ne sont jamais purgées ; authentifié, croissance lente.

### Journal

- Contrats : aucun changé (la page 429 est du HTML, hors OpenAPI) ; pas de régénération du client de bureau nécessaire. Aucune migration.
- Vérification locale : `gofmt -l` vide, `go vet ./...` et `GOOS=windows go vet ./...` sans message, `go mod tidy -diff` sans écart, `CGO_ENABLED=0 go build ./...` et compilations croisées linux/amd64 des deux binaires : succès. Aucun test lancé sur ce poste (règle Defender) : `TestCheckoutIsRateLimited`, `TestWithinTolerance` et la conformance attendent la CI.
- Revue de suivi recommandée : non pour la sécurité ; l'essai Paddle en mode test reste la vraie vérification des formats.
