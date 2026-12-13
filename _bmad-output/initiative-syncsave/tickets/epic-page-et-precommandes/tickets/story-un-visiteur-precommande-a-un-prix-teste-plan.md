---
title: 'Un visiteur précommande une des deux formules'
type: feature
ticket: 2
created: '2026-12-12'
status: built
baseline_revision: '14dbf47429790f49498e934983d18cc50f77cde5'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
warnings: [oversized]
deferred:
  - summary: >-
      Le prix vu enregistré (SYNCSAVE_PRICE_*) n'est jamais comparé au montant réellement payé chez Polar.
    evidence: |-
      Si un prix affiché diffère du prix du produit Polar, price_cents s'enregistre sans journal ni alerte ; lire total_amount et currency dans order.paid et journaliser l'écart réglerait le point.
    location: >-
      internal/server/billing/billing.go (PreorderPriceCents), internal/server/web/preorder.go (preorderRequest)
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E01-REQ-18, E01-REQ-19, E01-REQ-20, E01-REQ-21, E01-REQ-22, E01-REQ-23, E01-REQ-24, E01-REQ-26, E01-REQ-64, E01-REQ-65 ; INV-13 ; OKR-2

**Problem:** La page montre les deux formules (story 4) sans aucune action de paiement ; le Service ne sait ni vendre une précommande de la formule avec hébergement, ni garder la formule et le prix vus, ni les compter dans `admin counters`. Les prix affichés sont codés en dur.

**Approach:** Réutiliser `internal/server/billing` (story 7.4) : « Précommander » mène à ECR-04 (`/{lang}/preorder` : choix de la formule, puis résumé), le bouton « Payer » crée côté Service une session de paiement chez le fournisseur (Polar par défaut, décision du 2026-12-12) portant formule et prix en métadonnées, ouverte dans le checkout intégré de Polar (surcouche) avec repli sans JavaScript par redirection ; le webhook signé enregistre la précommande (formule, prix) dans `purchases` ; `admin counters` compte les précommandes payées par formule.

## Boundaries & Constraints

**Always:** INV-13 : chaque texte nouveau (choix, résumé, remboursement, confirmation, erreurs) existe en fr, en et es, une clé dans un seul fichier par langue ; décisions sur le contenu signé, dates posées par l'horloge du Service (INV-16) ; aucun numéro de carte ni moyen de paiement reçu ni stocké (E01-REQ-20) ; secrets en fichiers Docker, jamais de valeur dans Git ; même prix pour tous (E01-REQ-40) ; l'inscription à la liste d'attente n'est jamais touchée par un paiement.

**Never:** pas de second module de paiement ni d'adaptateur dupliqué (étendre `billing`) ; pas de conversion de la précommande ni d'année d'hébergement attachée à un compte (E07, stories 7.3/7.4) ; pas de script tiers sur la page d'accueil (E01-REQ-17) : le script de Polar ne se charge que sur le résumé ECR-04 et seulement si le fournisseur est `polar` ; aucune route d'administration HTTP (E01-REQ-27) ; ne pas lancer `go test`, binaire, docker ni navigateur sur ce poste (règle Defender).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E01-REQ-18 | prix configurés | `SYNCSAVE_PRICE_HOSTED_PREORDER=25` etc. au démarrage | section Prix, choix et résumé ECR-04 affichent 25 € ; métadonnée de prix 25 | valeur non entière ou ≤ 0 : `config.Load` échoue |
| E01-REQ-64 | sans formule | GET `/{lang}/preorder` ; POST checkout sans `formula` ou valeur inconnue | écran de choix des deux formules ; POST : 422 + message « choisissez une formule », aucun appel au fournisseur | — |
| E01-REQ-65 | résumé | GET `/{lang}/preorder?formula=hosted` | formule, prix (21 €), livraison prévue, remboursable jusqu'à la livraison, dans la langue de la page | formule inconnue : écran de choix |
| E01-REQ-19 | paiement lancé | POST `/{lang}/preorder/checkout` formula=licence | 303 vers le lien https du fournisseur ; avec `Accept: application/json` : 200 `{"checkout_url":…}` ; le fournisseur reçoit produit préco, métadonnées formule/prix, `embed_origin`, `success_url` | fournisseur injoignable : 502 résumé + message ; limite : 429 |
| E01-REQ-20 | aucun champ de carte | toute page ECR-04/ECR-05 | aucun `<input>` de carte, aucune donnée de paiement en base | — |
| E01-REQ-21 | webhook payé signé | formule avec hébergement, métadonnées prix 21 | ligne `purchases` product=preorder, state=preordered, formula=hosted, price_cents=2100 | produit inconnu : 500 sans écriture (existant) |
| E01-REQ-22 | signature fausse | webhook signé d'un autre secret | 400 `webhook_signature_invalid`, aucune ligne créée ni modifiée | — |
| E01-REQ-22 | rejeu | même webhook payé deux fois | une seule précommande | — |
| E01-REQ-23 | remboursement signé | order de la précommande | state=refunded | — |
| E01-REQ-24 | paiement refusé | carte refusée dans la surcouche | message du marchand dans sa surcouche, au-dessus d'ECR-04 ; fermer la surcouche laisse ECR-04 ; inscription intacte | — |
| E01-REQ-26 | compteurs | 1 précommande payée par formule + 1 remboursée | `admin counters` : `preorders_paid: 2` et `preorders_paid_by_formula:` `hosted: 1`, `licence: 1` | formule inconnue comptée sous `(unknown)` |

</intent-contract>

## Code Map

- `internal/server/billing/billing.go` -- `Provider`, `Product`, `Prices`, `Event`, `Config.check` (dans paddle.go). Ajouter `ProductPreorderHosted`, `Prices.PreorderHosted`, type `Formula` (`licence`, `hosted`), `Event.Formula`/`Event.PriceCents`, `CheckoutRequest`.
- `internal/server/billing/polar.go` -- `Checkout` (POST /v1/checkouts/, metadata.purchase_ref), `ParseWebhook` (order.paid, order.refunded, Standard Webhooks : la double clé brute/base64 colle à la doc Polar, ne pas changer).
- `internal/server/billing/paddle.go` -- même extension (custom_data) ; secours sans surcouche.
- `internal/server/billing/billingtest/billingtest.go`, `conformance.go` -- faux fournisseur et signeurs ; `Webhook` gagne `Formula`/`PriceEUR`.
- `internal/server/store/billing.go` -- `ApplyBillingEvent`/`applyPaid` : la précommande reste non rattachée, state `preordered` ; ajouter formula/price_cents à l'INSERT.
- `internal/server/store/store.go` -- `SignupCounters`, `readCounts`, `readOnlySnapshot` ; y ajouter les précommandes.
- `internal/server/store/migrations/` -- dernière 0013 ; créer `0014_preorder_formula.sql`.
- `internal/server/web/buy.go` -- modèle à suivre (limiteur `checkoutLimiter`, `buyCSP`, 303) ; `pricing.go` (`Pricing`, `PriceCards`) ; `server.go` (`Options`, routes) ; `render.go` (`pageNames`, `view`) ; `middleware.go` (CSP par défaut) ; `web/landing/templates/page.html` (héros l.2-34, section Prix l.117-138) ; `web/landing/static/`.
- `internal/server/config/config.go` -- `loadBilling`, variables `SYNCSAVE_BILLING_*` ; ajouter les prix affichés.
- `cmd/syncsave-server/billing.go` (`billingProvider`), `main.go` l.199-240 (câblage `web.Options`), `counters.go` (`writeCounters`).
- `i18n/{fr,en,es}/landing.json` -- clés `pricing.*` existantes ; ajouter `preorder.*`.
- `deploy/roketlab/compose.yaml` (l.26-33 commentaire, l.92-98 env), `compose.dev.yaml`, `.env.example`, `compose_test.go`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/server/billing/*.go` -- `CheckoutRequest{Product, Reference, Metadata map[string]string, SuccessURL, EmbedOrigin, Locale}` remplace les arguments de `Checkout` ; Polar envoie `metadata`, `success_url`, `embed_origin`, `locale` ; Paddle met les métadonnées dans `custom_data` et ignore le reste ; `Prices.PreorderHosted` (vérifié distinct) ; à la lecture d'un webhook payé, l'id PreorderHosted donne `Products=[preorder]`, `Formula=hosted`, l'id Preorder `Formula=licence`, et `PriceCents` vient de la métadonnée `preorder_price_eur` (entier 1..10000) seulement si `preorder_formula` égale la formule du produit -- une seule interface, deux adaptateurs.
- [x] `internal/server/billing/billingtest/*` + `billing_test.go` -- faux fournisseur et signeurs à jour ; tests : métadonnées envoyées à Polar (serveur httptest), formule/prix lus, prix ignoré si formule discordante.
- [x] `internal/server/store/migrations/0014_preorder_formula.sql` -- `purchases` + `formula text NULL` (CHECK licence/hosted, et seulement pour product='preorder'), `price_cents integer NULL CHECK (> 0)` ; additive.
- [x] `internal/server/store/billing.go`, `store.go` -- INSERT de la précommande avec formule et prix ; `SignupCounters.PreordersPaid int64` et `PreordersByFormula []Count` (product='preorder' AND state<>'refunded', clé `coalesce(formula,'')`), dans le même instantané ; tests d'intégration (pgtest) : payé hébergement 21 €, rejeu, signature fausse sans écriture, remboursement, compteurs.
- [x] `internal/server/config/config.go` (+ test) -- `SYNCSAVE_PRICE_LICENCE_PREORDER`, `_LICENCE_LAUNCH`, `_HOSTED_PREORDER`, `_HOSTED_LAUNCH`, `_HOSTED_YEARLY` (euros entiers, facultatifs) et `SYNCSAVE_BILLING_PRICE_PREORDER_HOSTED`.
- [x] `cmd/syncsave-server/{main,billing,counters}.go` (+ tests) -- prix vers `web.Options.Pricing` ; `web.Billing.Preorders` vrai si les deux ids de précommande sont posés ; `admin counters` imprime `preorders_paid` puis `preorders_paid_by_formula:` (`(unknown)` pour la clé vide) ; usage mis à jour.
- [x] `internal/server/web/preorder.go` (+ `preorder_test.go`) -- routes seulement si `Billing.Preorders` : GET `/{lang}/preorder` (choix ; `?formula=` → résumé), POST `/{lang}/preorder/checkout`, GET `/{lang}/preorder/checkout` → 303 vers la page, GET `/{lang}/preorder/confirmed` (ECR-05) ; limiteur et journal comme `buy.go` ; `success_url` = PublicURL + `/{lang}/preorder/confirmed?checkout_id={CHECKOUT_ID}`, `embed_origin` = origine de PublicURL ; CSP propre au résumé quand le fournisseur est `polar`.
- [x] `web/landing/templates/preorder.html`, `page.html`, `render.go`, `web/landing/static/preorder.js`, `styles.css` -- « Précommander » dans le héros (vers le choix) et sur chaque formule (vers son résumé) seulement si les précommandes sont ouvertes ; résumé ; script local qui intercepte « Payer », appelle le checkout en JSON et ouvre `window.Polar.EmbedCheckout.create(url, {theme: "dark"})`, retombe sur l'envoi normal du formulaire en cas d'échec ; confirmation.
- [x] `i18n/{fr,en,es}/landing.json` -- clés `preorder.*` (vouvoiement fr, tutoiement es).
- [x] `deploy/roketlab/compose.yaml`, `compose.dev.yaml`, `.env.example`, `README.md` -- nouvelles variables (passage `${VAR:-}`), commentaire d'en-tête ; aucun nouveau secret ; diff minimal (fusion avec la story 2.4).

**Acceptance Criteria:**
- E01-REQ-19 : WHEN le fournisseur est `polar`, the system shall servir le résumé ECR-04 avec le script d'intégration de Polar épinglé et une CSP qui l'autorise, et la page d'accueil sans aucun script tiers.
- E01-REQ-20 : the system shall ne servir aucun champ de carte et n'avoir aucune colonne de moyen de paiement.
- INV-13 : WHEN le test de catalogue tourne, the system shall trouver chaque clé `preorder.*` dans les trois langues.
- OKR-2 : WHEN le fondateur lance `syncsave-server admin counters`, the system shall afficher les précommandes payées par formule.

## Implementation Notes

- 2026-12-12 : construit dans le worktree ; vérifié sur ce poste par `gofmt -l .`, `go vet ./...` (et `GOOS=windows`), `CGO_ENABLED=0 go build ./...`, `go mod tidy -diff`, `go mod verify`. Tests, Compose et navigateur laissés à la CI (règle Defender ; pas de Docker sur ce poste).
- `ProductPreorderHosted` n'existe que pour le checkout : un webhook le ramène à `preorder` + `Formula=hosted`, la table `purchases` ne voit jamais d'autre produit.
- Le prix vu vient du Service (`SYNCSAVE_PRICE_*`, à défaut les montants décidés), jamais du formulaire ; il n'est enregistré que si la formule des métadonnées égale celle du produit payé.
- Les précommandes ne s'ouvrent qu'avec les deux ids de précommande : un seul vendrait une formule et pas l'autre.
- [HYPOTHÈSE : le script de Polar est chargé depuis jsDelivr, version épinglée `@polar-sh/checkout@0.6.1`, sans attribut `integrity` (Polar ne publie pas d'empreinte) ; à confirmer par l'utilisateur.]
- [HYPOTHÈSE : la livraison est annoncée « au lancement », sans date, faute de date décidée.]
- [HYPOTHÈSE : la page ECR-05 s'affiche sur la seule adresse de succès, sans vérifier le paiement ; le webhook signé reste la seule source de vérité.]
- Sans `SYNCSAVE_PUBLIC_URL`, ni `success_url` ni `embed_origin` ne partent : Polar garde ses défauts.
- Les montants affichés doivent rester égaux, à la main, aux prix des produits chez Polar.
- Revue : [HYPOTHÈSE : E01-REQ-24 n'est tenue que dans la surcouche Polar (le refus s'affiche dans la surcouche, ECR-04 dessous). Sur le repli par redirection (sans JavaScript, ou Paddle en secours), l'acheteur reste sur la page du marchand, qui affiche le refus ; aucune adresse de retour n'est envoyée.]
- Revue : `legal.project` ne dit plus « rien n'est en vente », et `privacy.payment_body` nomme jsDelivr (adresse IP reçue au paiement d'une précommande) ; `Event.AddPaid` déplacée de `paddle.go` vers `billing.go`.

## Plan Change Log

## Review Triage Log

### 2026-12-12 — Review pass
- verdicts: 7 findings — high 0, medium 3, low 4, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` `legal.project` dit « rien n'est en vente » alors que la page vend des précommandes — texte réécrit dans les trois langues (logiciel pas encore livré, précommande remboursable jusqu'à la livraison).
  - `[medium]` `[patch]` la confidentialité ne nomme pas jsDelivr, qui reçoit l'adresse IP au chargement du script de Polar — `privacy.payment_body` complété dans les trois langues.
  - `[low]` `[reject]` `preorder.js` retombe sur `form.submit()` après un 429/502 et rappelle le fournisseur et le limiteur — appel doublé seulement en cas d'échec, borné par le limiteur ; corriger ajoute une branche d'affichage d'erreur côté script.
  - `[low]` `[patch]` E01-REQ-24 non tenue sur le repli par redirection — marqué `[HYPOTHÈSE]` dans les Implementation Notes, à soumettre à l'utilisateur.
  - `[medium]` `[defer]` le prix vu (affiché) n'est jamais comparé au montant de la commande chez Polar — choix du plan ; un écart de configuration passerait sans signal (voir `deferred`).
  - `[low]` `[patch]` `Event.AddPaid` définie dans `paddle.go` — déplacée dans `billing.go`.
  - `[low]` `[reject]` pas de test de parité Compose pour les nouvelles variables — `compose_test.go` ne teste aucune variable de facturation existante ; ajouter un test dépasse une correction directe.

### 2026-12-13 — Revue de suivi (indépendante, headless)
- verdicts: 7 constats — high 0, medium 3, low 2, false 2
- findings:
  - `[medium]` `[patch]` script de Polar chargé depuis jsDelivr sans SRI (CDN tiers sur la page de paiement) — `dist/embed.global.js` de `@polar-sh/checkout@0.6.1` (Apache-2.0, 9,9 Ko, autonome ; seuls `polar.sh` et `sandbox.polar.sh` y figurent) copié octet pour octet dans `web/landing/static/vendor/` avec un `NOTICE.txt`, servi par le Service avec empreinte de contenu, SHA-384 épinglée par un test, `-text` dans `.gitattributes` ; CSP du résumé ramenée à `script-src 'self'` ; `privacy.payment_body` ne nomme plus jsDelivr (fr/en/es). [HYPOTHÈSE : l'auto-hébergement du script de Polar remplace l'hypothèse jsDelivr de la build ; une montée de version de Polar = nouveau fichier et nouvelle empreinte, à faire à la main.]
  - `[medium]` `[patch]` prix vu jamais comparé au prix chez le marchand — Polar (`subtotal_amount`, `currency`) et Paddle (`details.totals.subtotal`, `currency_code`) lus dans `Event.ListCents/Currency` ; le webhook journalise un avertissement si le prix catalogue diffère du prix vu ou n'est pas en euros, et enregistre quand même la commande ; migration `0016_preorder_list_price.sql` (`list_cents`, `currency`) ; `admin counters` imprime `preorders_price_mismatch`. [HYPOTHÈSE : on compare le prix catalogue avant remise et taxe (`subtotal_amount`), pas le total payé : la page affiche le prix du produit, une remise ou la TVA se décident chez le marchand ; un écart n'est jamais refusé, le fondateur rembourse ou réaligne.]
  - `[medium]` `[defer]` remboursement reçu avant le paiement (livraison hors d'ordre, ex. `order.paid` d'abord refusé en 500 puis rejoué) — le remboursement ne trouve rien, puis la précommande s'enregistre active ; hérité de la 7.4 (toutes les commandes), demande de garder l'order_id dans `billing_events` : hors correction directe.
  - `[low]` `[patch]` liste de signatures Standard Webhooks peu testée — test ajouté : une v1 valide parmi plusieurs suffit, une signature `v2`, un `webhook-id` absent ou autre sont refusés.
  - `[low]` `[patch]` commentaire de `NewPolar` présentait la forme du secret comme une hypothèse — doc Polar lue le 2026-12-12 : clé = octets UTF-8 du secret entier pour un endpoint créé avant le 2026-09-08, décodage base64 après `whsec_` ensuite ; les deux sont déjà essayées et testées.
  - `[false]` idempotence du rejeu — `billing_events (provider, event_id)` puis `purchases ON CONFLICT (provider, order_id, product)` : une seule précommande par commande, même rejouée sous un autre id (testé dans `store/preorder_test.go`).
  - `[false]` corps et adresse du checkout Polar — `POST /v1/checkouts/` avec `products`, `metadata` (recopiée sur la commande), `success_url` avec `{CHECKOUT_ID}`, `embed_origin`, `locale` ; `api.polar.sh` / `sandbox-api.polar.sh` : conformes à la doc. Signature : HMAC comparé en temps constant, tolérance de 5 min dans les deux sens, aucune écriture sur signature invalide ; paiement refusé = aucun `order.paid`, rien n'est enregistré comme précommande ; parité i18n fr/en/es vérifiée, aucune clé en double entre fichiers d'une langue.

## Design Notes

- Formule « avec hébergement » = un produit Polar à 21 € (hypothèse UX v1.2.0) → une ligne `purchases` product=preorder, formula=hosted ; aucune ligne `hosting` (l'année est rattachée à la conversion, E07).
- Prix vu = prix affiché à la création de la session, posé par le Service dans les métadonnées (Polar les recopie sur la commande ; le navigateur ne peut pas les modifier). Lien de paiement créé ailleurs : prix NULL.
- Polar, doc lue le 2026-12-12 : script `https://cdn.jsdelivr.net/npm/@polar-sh/checkout@0.6.1/dist/embed.global.js` (expose `window.Polar.EmbedCheckout`) ; événements `success` (detail.successURL, redirect), `close`, `confirmed` ; session : `products`, `metadata` (recopiées sur la commande), `success_url` avec `{CHECKOUT_ID}`, `embed_origin`, `locale`. CSP du résumé : `default-src 'self'; script-src 'self' https://cdn.jsdelivr.net; frame-src https://polar.sh https://*.polar.sh; connect-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'self' https:; frame-ancestors 'none'; object-src 'none'`.
- Hypothèses `[HYPOTHÈSE]` : script de Polar chargé depuis jsDelivr, version épinglée, sans SRI (empreinte à poser au Verify en bac à sable) ; refus de carte = message de Polar dans sa surcouche, ECR-04 dessous (E01-REQ-24) ; Paddle en secours sans surcouche (redirection) ; prix affichés par variables d'environnement, à garder alignés à la main sur les prix des produits Polar.
- Répétition : `preorder.go` suit `buy.go` (limiteur, validation https du lien) ; factoriser seulement la vérification du lien https en une aide partagée.

## Verification

**Commands:**
- `gofmt -l .` -- expected: vide
- `go vet ./...` et `GOOS=windows go vet ./...` -- expected: aucun message (compile aussi les tests)
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `go mod tidy -diff` -- expected: vide
- `go test -count=1 ./internal/server/billing/... ./internal/server/store/ ./internal/server/web/ ./internal/server/config/ ./cmd/syncsave-server/ ./i18n/ ./deploy/roketlab/` -- expected: vert, dans la CI seulement (règle Defender de ce poste)

**Manual checks (if no CLI):**
- Verify de la story en bac à sable Polar (compte et clés du fondateur) : carte acceptée → ECR-05 et ligne en base ; carte refusée → retour à ECR-04.

## Auto Run Result

Status: built

- Résumé : « Précommander » (héros et chaque formule) mène à ECR-04 (choix, puis résumé avec prix, livraison et remboursement) ; « Payer » crée une session chez le fournisseur avec formule et prix vus en métadonnées et l'ouvre dans le checkout intégré de Polar (repli par redirection) ; le webhook signé enregistre la précommande avec formule et prix ; `admin counters` compte les précommandes payées par formule ; prix affichés configurables par l'environnement.
- Fichiers : `internal/server/billing/*` (CheckoutRequest, Formula, PreorderHosted, métadonnées) ; migration `0014_preorder_formula.sql` ; `store/billing.go`, `store/store.go` (formule, prix, compteurs) ; `config/config.go` (prix affichés, id de la précommande hébergée) ; `cmd/syncsave-server/{main,billing,counters}.go` ; `web/preorder.go`, `buy.go`, `render.go`, `server.go` ; gabarits `preorder.html`, `page.html`, `static/preorder.js`, `styles.css` ; `i18n/*/landing.json`, `i18n/*/common.json` ; `deploy/roketlab/{compose.yaml,compose.dev.yaml,.env.example,README.md}` ; tests associés.
- Revue (quick) : 7 constats ; 4 corrigés (2 medium, 2 low), 1 différé (medium, prix vu non comparé au montant payé), 2 rejetés (repli JS doublé en cas d'échec seulement, borné ; pas de test de parité Compose, hors correction directe).
- Revue de suivi recommandée : false (aucun high corrigé, deux medium de texte seulement).
- Vérification : `gofmt -l .` vide, `go vet ./...` et `GOOS=windows go vet ./...` propres, `CGO_ENABLED=0 go build ./...` et compilations croisées OK, `go mod tidy -diff` vide. `go test`, Compose et navigateur non lancés (règle Defender, pas de Docker) : à la CI.
- Risques résiduels : aucun test n'a tourné ; script de Polar sans SRI ; Verify réel en bac à sable Polar à faire par l'utilisateur (compte, clés en secrets Docker, ids de produits, hôte d'intégration dans Settings → Embedding).
