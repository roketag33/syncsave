---
title: "La page reflète les décisions du 2026-12-07"
type: feature
ticket: '4'
created: '2026-12-07'
status: built
baseline_revision: '5fd84bfd460cbcf8b3671c1cba0bd463a9c2cce2'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - AGENTS.md
warnings: [oversized]
deferred:
  - summary: >-
      Derrière Traefik sans SYNCSAVE_TRUSTED_PROXIES, toutes les inscriptions semblent venir du proxy et la limite par adresse devient une limite globale de 20 inscriptions par heure, ce qui fausse la mesure d'OKR-1.
    evidence: |-
      clientIP rend RemoteAddr quand le pair n'est pas un proxy de confiance ; la variable est vide par défaut (cmd/syncsave-server/main.go, deploy/roketlab/.env.example). Le compose de production et les labels Traefik relèvent de la story 1.3, hors périmètre ici. Note ajoutée au ticket de la story 1.3.
    location: >-
      cmd/syncsave-server/main.go ; deploy/roketlab/.env.example ; internal/server/web/ratelimit.go (clientIP)
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E01-REQ-33, E01-REQ-34, E01-REQ-35, E01-REQ-36, E01-REQ-37, E01-REQ-38, E01-REQ-39, E01-REQ-40, E01-REQ-41, E01-REQ-42, E01-REQ-43, E01-REQ-44, E01-REQ-45, E01-REQ-46, E01-REQ-47, E01-REQ-48, E01-REQ-49, E01-REQ-50, E01-REQ-51, E01-REQ-52, E01-REQ-53, E01-REQ-54, E01-REQ-55, E01-REQ-56, E01-REQ-57, E01-REQ-58, E01-REQ-59, E01-REQ-60, E01-REQ-61, E01-REQ-62, E01-REQ-63 ; INV-1, INV-2, INV-13 ; OKR-1

**Problem:** La page de la story 1.1 affiche « Prix en attente », un sondage avec DuckStation, une FAQ et une confidentialité antérieures aux décisions déléguées du 2026-12-07, une typographie hors DESIGN.md, et une inscription sans preuve du consentement ni protection contre les robots.

**Approach:** Réécrire les textes du catalogue (EN, FR, ES) et les gabarits de la page selon EXPERIENCE.md v1.2.0 ; afficher deux formules à montants fixes du Service ; garder la version du texte de consentement (migration 0003) ; ajouter un champ piège et une limite par adresse IP en mémoire ; restructurer Confidentialité et Mentions légales (emplacements « à fournir » remplis par la configuration) ; aligner la feuille de style sur DESIGN.md.

## Boundaries & Constraints

**Always:** INV-1 et INV-2 : le bloc « Ce que nous ne synchronisons jamais » reste une section à part, hors FAQ, dans les trois langues. INV-13 : chaque texte présenté au visiteur vit dans `i18n/{en,fr,es}/*.json`, mêmes clés et mêmes arguments partout ; français au vouvoiement, espagnol neutre au tutoiement sans « vosotros ». Aucun émulateur Switch nommé (Eden, Lichii, Ryujinx, yuzu, suyu, Sudachi, Citron, Torzu) dans un texte ou un gabarit de la page. Code, identifiants et commentaires en anglais. Configuration par variables `SYNCSAVE_*`. Migrations additives. L'adresse IP n'est jamais écrite en base ni dans les journaux. Les emplacements « à fournir » n'inventent jamais un nom, une adresse ni un contact. Même prix pour chaque visiteur, quels que soient sa variante de titre et sa communauté.

**Never:** aucun bouton ni lien « Précommander », aucun marchand, aucun formulaire de paiement, aucune variable d'environnement de prix (story 1.2, E01-REQ-18) ; aucun `compose.yaml` de production, label Traefik ni compteur (story 1.3) ; aucun changement à `/v1` (`internal/server/api`, `contracts/`), au Démon (`cmd/syncsave`, `internal/client`) ni au Cœur (`internal/core`, `catalog/`) ; aucun JavaScript, CAPTCHA, ressource ni cookie tiers ; aucun e-mail envoyé ; aucune route d'administration HTTP. Ne pas modifier PRD, architecture, UX ni fichiers de tickets. Ne pas lancer `go test` ni aucun binaire construit localement, ni contourner leur blocage (règle Defender, voir Verification). Ne pas commiter ni pousser : la session parente commite.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E01-REQ-33, E01-REQ-35 | compatibilité | section `devices` de `/en`, `/fr`, `/es` | RetroArch, Dolphin, PCSX2, PPSSPP puis le texte « d'autres émulateurs et portages » (et traductions), dans cet ordre ; muOS avant KNULLI ; plus de ROCKNIX | — |
| E01-REQ-34 | aucun émulateur Switch | chaque page rendue (page, 422, 429, sondage, confirmation, legal, privacy, contact, 404) en 3 langues ; fichiers `i18n/*/common.json` et `landing.json` ; gabarits et feuille de style | aucun des 8 noms, en mot entier, casse ignorée | — |
| E01-REQ-36 | sondage | sondage en 3 langues ; puis réponse `emulators=duckstation` (seule, ou avec `dolphin`) | exactement 5 cases `retroarch, dolphin, pcsx2, ppsspp, other`, la dernière libellée « D'autres émulateurs ou portages » | `duckstation` ignoré : seul `dolphin` gardé ; seul, rien n'est écrit |
| E01-REQ-37, E01-REQ-38, E01-REQ-39, E01-REQ-41 | prix | section `pricing` de `/fr` | carte Licence : 9 € en précommande, puis 12 € au lancement ; carte Licence avec un an d'hébergement : 21 €, puis 24 € au lancement, puis 12 € par an ; sous les cartes : essai gratuit de 14 jours, précommande remboursable jusqu'à la livraison ; aucune offre « à vie » | — |
| E01-REQ-40 | même prix pour tous | `/fr` avec cookie de titre `a` puis `b`, avec et sans `?c=test` | section `pricing` identique octet pour octet dans les 4 cas | — |
| E01-REQ-42, E01-REQ-43 | poids égal | section `pricing` | 2 éléments `class="price-card"` exactement, aucun badge ni mot « recommandé » ; la carte hébergée dit le remboursement de la part hébergement si l'option n'ouvre pas | — |
| Hors story (1.2) | pas de précommande | héros et section `pricing` | `pricing` sans `<a`, `<button`, `<form` ; le héros n'a qu'un formulaire (liste d'attente) ; ni « Précommander », ni Paddle, ni Polar sur la page | — |
| E01-REQ-44, E01-REQ-45, E01-REQ-46 | stockage | carte Licence et FAQ « Où sont mes sauvegardes ? » | Nextcloud et WebDAV au lancement ; Google Drive et Dropbox « plus tard » ; la synchro passe par le Service et l'export marche toujours | — |
| E01-REQ-47, E01-REQ-48 | consentement | `GET /{lang}?c=test` | case sans `checked` ; libellé qui dit l'usage (vous écrire au lancement) et contient un lien vers `/{lang}/privacy?c=test` | — |
| E01-REQ-49 | preuve | inscription valide | ligne avec `consent_at` posé par l'horloge du Service et `consent_version` = version du texte de la case | un autre texte de consentement (autre version) ne modifie aucune ligne existante, doublon compris |
| E01-REQ-50, E01-REQ-09 | doublon discret | même adresse deux fois, casse différente | même statut et corps identique à la première réponse ; aucun « déjà inscrit » ; une seule ligne | — |
| E01-REQ-51 | champ piège | formulaire rendu | champ `website` dans un conteneur `aria-hidden="true"` masqué hors écran, `tabindex="-1"`, `autocomplete="off"`, jamais pré-rempli | — |
| E01-REQ-52, E01-REQ-53 | piège rempli | inscription valide + `website` non vide | 200 et écran de sondage comme un succès (jeton leurre au même format) ; aucune ligne ; le sondage envoyé ensuite n'écrit rien | entrée invalide : mêmes erreurs 422 qu'un humain |
| E01-REQ-54, E01-REQ-55 | limite par IP | limite configurée N ; N+1 inscriptions valides d'une même IP, la dernière sur `/es` | la dernière : 429, `Retry-After` en secondes, message de limite en espagnol, formulaire réaffiché, aucune ligne ; une autre IP s'inscrit (200) | entrées invalides et pièges non comptés ; doublons comptés |
| E01-REQ-54 | IP du client | `RemoteAddr` hors proxys de confiance ; ou dans `SYNCSAVE_TRUSTED_PROXIES` avec `X-Forwarded-For` | sans proxy de confiance : `RemoteAddr`, en-tête ignoré ; sinon première adresse non fiable lue de droite à gauche ; IPv6 compté par /64 | entrée mal formée ou en-tête absent : `RemoteAddr` |
| E01-REQ-56, E01-REQ-17 | aucun CAPTCHA | chaque page rendue | aucun `<script`, `<iframe`, ni « captcha », « turnstile » ; ressources de même origine ; CSP `default-src 'self'` | — |
| E01-REQ-57 | confirmation | après inscription, 3 langues | FR : « Nous vous écrirons au lancement. Aucun e-mail de confirmation à attendre : votre inscription est enregistrée. » et traductions | — |
| E01-REQ-58 | confidentialité | `/{lang}/privacy` | rubriques : données gardées, finalité, base légale (consentement), lieu (roketlab, aucun tiers, sauf le relais d'e-mail du lancement nommé avant le premier envoi), durée (12 mois au plus après le lancement), suppression sur demande (lien Contact), option hébergée (90 jours), rapports anonymes désactivés par défaut, paiement chez le marchand | — |
| E01-REQ-59 | mentions légales | `/{lang}/legal` sans `SYNCSAVE_PUBLISHER_NAME`, `SYNCSAVE_CONTACT_EMAIL`, `SYNCSAVE_HOSTING_PROVIDER` ; puis avec | 3 emplacements `class="to-provide"` (publisher, contact, host) au texte « À fournir : … » ; une fois fournies, les valeurs les remplacent (contact en `mailto:`) | une seule valeur fournie : les deux autres restent « à fournir » |
| E01-REQ-60, E01-REQ-61 | typographie | `web/landing/static/styles.css` | chaque `font-size` vaut `var(--text-display|title|body|meta|input)` ; ces variables valent 32, 20, 14, 12 px et `--text-input` ≥ 16 px, utilisée seulement pour les champs ; les champs e-mail et texte l'appliquent ; aucun `style=` dans les gabarits | — |
| E01-REQ-62, E01-REQ-63 | registre | `i18n/fr`, `i18n/es` | aucun mot « tu, toi, ton, ta, tes » en français ; aucun « usted(es), vosotros/as, vuestro/a/os/as » en espagnol | — |
| INV-13, E01-REQ-31 | catalogue | toutes les clés | présentes en EN, FR, ES avec les mêmes arguments | contrôle i18n existant |
| INV-1, INV-2, E01-REQ-15 | jamais synchronisé | `/en`, `/fr`, `/es` | section `never-synced` présente, avant et hors de la FAQ | — |

</intent-contract>

## Code Map

État au commit `5fd84bf` (story 1.1 construite, story 2.1 a ajouté `/v1` et `0002_sync.sql`).

- `internal/server/web/handlers.go` -- `handleSignup` : validation (422) puis `store.CreateSignup` ; y insérer piège puis limite, et passer `ConsentVersion`.
- `internal/server/web/forms.go` -- `emulatorCodes` (retirer `duckstation`), `filterCodes`, `validSurveyToken` ; y mettre le nom du champ piège, le jeton leurre et `ConsentTextVersion`.
- `internal/server/web/render.go` -- `view`, `formState`, `infoPage`, `infoPages`, `faqItems`, méthodes de gabarit (`T`, `Link`, options) ; à étendre.
- `internal/server/web/server.go` -- `Options`, `server`, `New` (construit la vue, le mux, les middlewares) ; ajouter les options et calculer une fois la version du consentement.
- `internal/server/web/middleware.go` -- CSP `default-src 'self'`, journal d'accès sans corps ni requête ; ne pas journaliser l'IP.
- `web/landing/templates/page.html` -- héros + formulaire, sections `devices`, `pricing`, `faq` ; `info.html` -- pages legal, privacy, contact ; `survey.html`, `confirmation.html` inchangés.
- `web/landing/static/styles.css` -- variables `--text-*` (body 16 px et meta 14 px aujourd'hui), tailles hors échelle à retirer : `.hero-subtitle` 18 px, `.lead` 18 px, `.page h1` 28 px, `.hero-title` 40 px au-delà de 768 px ; champs en `font: inherit`.
- `i18n/{en,fr,es}/{common,landing}.json` -- textes ; `i18n/i18n_test.go` -- tests du catalogue (le pas CI « i18n completeness » lance `-run 'TestEmbeddedCatalog'`).
- `internal/server/store/store.go` -- `NewSignup`, `insertSignupSQL` ; `migrations/0001_waitlist.sql` (colonne `consent_at` existante) ; `0002_sync.sql` (story 2.1) ; prochain numéro libre : `0003`.
- `internal/server/store/store_test.go` -- `readSignups`, tests de 1.1 ; `TestMigrateConcurrentlyFromScratch` est cassé depuis `0002` (il ne supprime que `waitlist_signups` et `schema_migrations`, puis attend 1 migration).
- `internal/server/config/config.go` (+ test) -- `Load`, constantes `Env*`.
- `cmd/syncsave-server/main.go` -- `usage`, `serve` construit `web.Options`.
- `deploy/roketlab/compose.dev.yaml`, `.env.example` -- variables du service `server`.
- `internal/server/web/helpers_test.go` (`fakeStore`, `newTestServer(t, configure...)`, `signupForm`, `text`), `web_test.go` (`renderAll`, `html2text`, `forbiddenBrandWords`), `integration_test.go` (`newDBServer`, `rows`) -- à réutiliser.

## Tasks & Acceptance

**Execution:**
- [x] `internal/server/store/migrations/0003_waitlist_consent.sql`, `internal/server/store/store.go` -- colonne `consent_version` et champ `NewSignup.ConsentVersion` écrit à l'insertion -- E01-REQ-49.
- [x] `internal/server/store/store_test.go` -- ajouter `ConsentVersion` valide aux `NewSignup` existants ; tests : version gardée, doublon avec autre version sans effet, version vide ou mal formée refusée par la base, insertion SQL sans version acceptée avec `unversioned` (amendé par la revue, F1) ; réparer `TestMigrateConcurrentlyFromScratch` -- E01-REQ-49.
- [x] `internal/server/config/config.go`, `config_test.go` -- `SYNCSAVE_PUBLISHER_NAME`, `SYNCSAVE_HOSTING_PROVIDER`, `SYNCSAVE_SIGNUP_LIMIT_PER_HOUR` (défaut 20), `SYNCSAVE_TRUSTED_PROXIES` -- E01-REQ-54, E01-REQ-59.
- [x] `internal/server/web/ratelimit.go` (nouveau) -- limiteur en mémoire, clé d'adresse, IP du client -- E01-REQ-54.
- [x] `internal/server/web/pricing.go` (nouveau), `server.go`, `forms.go`, `handlers.go`, `render.go` -- options, prix, piège, limite, version du consentement, pages info, FAQ -- toute la matrice.
- [x] `web/landing/templates/page.html`, `info.html`, `web/landing/static/styles.css` -- sections Appareils, Prix, formulaire, FAQ, pages legal et privacy, typographie -- E01-REQ-33 à E01-REQ-61.
- [x] `i18n/en/*.json`, `i18n/fr/*.json`, `i18n/es/*.json` -- textes de Design Notes ; retirer `pricing.pending`, `pricing.trial`, `survey.emulator.duckstation`, `privacy.body_1..4`, `legal.body_1..4` -- INV-13.
- [x] `i18n/i18n_test.go` -- `TestEmbeddedCatalogNamesNoSwitchEmulator`, `TestEmbeddedCatalogFrenchUsesVous`, `TestEmbeddedCatalogSpanishUsesTu` -- E01-REQ-34, E01-REQ-62, E01-REQ-63.
- [x] `internal/server/web/decisions_test.go` (nouveau), `web_test.go`, `integration_test.go` -- un test par ligne de la matrice ; tests unitaires du limiteur (horloge simulée) et de l'IP du client ; intégration Postgres pour E01-REQ-49, 50, 52-53, 54-55 -- toute la matrice.
- [x] `cmd/syncsave-server/main.go`, `deploy/roketlab/compose.dev.yaml`, `deploy/roketlab/.env.example` -- passer et documenter les nouvelles variables -- E01-REQ-54, E01-REQ-59.

**Acceptance Criteria:**
- E01-REQ-49: WHEN `compose.dev.yaml` démarre sur une base de la story 1.1, the system shall appliquer `0003` au démarrage et donner `consent_version = 'unversioned'` aux lignes déjà présentes.
- E01-REQ-54: The Service shall garder le compteur de la limite en mémoire seulement, sans écrire l'adresse IP en base ni dans un journal.
- Non-régression: WHEN la CI lance `go test ./...`, the system shall passer les tests de la story 1.1, aux seules adaptations nommées dans Design Notes.

## Implementation Notes

- Implémentation par un sous-agent (route full), puis commit `c3c3b1d` ; correctifs de revue appliqués par la session elle-même (voir Review Triage Log).
- Choix pris à la place de l'utilisateur, en plus des hypothèses de Design Notes :
  - `[HYPOTHÈSE : quand la table du limiteur est pleine (100 000 adresses suivies), les nouvelles adresses sont refusées (fail closed) jusqu'à la fin de la plus vieille fenêtre. Un attaquant qui tourne sur de nombreux /64 IPv6 peut donc fermer la liste aux nouveaux visiteurs pendant au plus une heure ; l'autre choix, laisser passer (fail open), ouvre la porte aux robots. Lequel préférez-vous ?]`
  - `[HYPOTHÈSE : le piège se déclenche si une seule des valeurs `website` envoyées n'est pas vide (espaces retirés)]`.
  - `[HYPOTHÈSE : une entrée IPv4 mappée en IPv6 dans SYNCSAVE_TRUSTED_PROXIES est ramenée à l'IPv4, comme les adresses des clients]`.
  - `[HYPOTHÈSE : formulation de `legal.host_body` et traductions EN et ES des nouveaux textes, faites à partir du français de Design Notes ; à relire par un locuteur]`.
  - `Options.Pricing` est un pointeur (nul : prix par défaut) ; la constante 20 existe deux fois (`config.DefaultSignupLimitPerHour` et `web.DefaultSignupLimitPerHour`), comme les autres défauts partagés entre `config` et `web`.
  - `[HYPOTHÈSE : nouveau texte `waitlist.error_busy` pour la table pleine (« La liste d'attente reçoit trop d'inscriptions en ce moment. Réessayez plus tard. »)]`.
- `TestMigrateConcurrentlyFromScratch`, cassé depuis `0002` (story 2.1), est réparé ici comme prévu.
- Aucun test n'a tourné sur ce poste (règle Defender) ; seuls la compilation, `go vet` (qui type aussi les tests) et les contrôles de modules ont été faits.

## Plan Change Log

- 2026-12-07, revue F1 : Design Notes « Migration » et la tâche `store_test.go` amendées. Le `DROP DEFAULT` de `0003` est retiré, car il empêchait l'image précédente d'inscrire après un retour arrière (arch-spine, migrations additives et retour arrière). État écarté : colonne `NOT NULL` sans défaut. À garder : la colonne `consent_version`, son `CHECK`, `'unversioned'` pour les lignes de la story 1.1 et la version toujours envoyée par le Service. Strictement un `bad_plan` (racine dans Design Notes) ; traité en correctif ciblé, sans revert ni nouvelle dérivation, faute de budget.
- 2026-12-07, revue F2 : Design Notes « Limiteur » amendées. `allow` rend aussi `full`. Quand la table est pleine, `Retry-After` va jusqu'à la fin de la plus vieille fenêtre, et le refus a son propre journal et son propre message.
- 2026-12-07, revue F3 : texte `privacy.kept_ip` de Design Notes amendé. La promesse porte désormais sur la liste d'attente, pas sur toute la chaîne : Traefik et CrowdSec, devant la page, voient aussi l'adresse.

## Review Triage Log

### 2026-12-07 — Review pass
- verdicts: 5 findings — high 0, medium 3, low 2, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` `0003_waitlist_consent.sql` : le `DROP DEFAULT` empêche le retour à l'image précédente, dont l'insertion ne nomme pas `consent_version` — correctif : défaut `'unversioned'` gardé ; `TestDatabaseRejectsBadConsentVersion` et `TestMigrationMarksExistingSignupsUnversioned` attendent maintenant qu'une insertion sans version réussisse avec `'unversioned'`. Strictement un `bad_plan`, routé en correctif faute de budget (voir Plan Change Log).
  - `[medium]` `[patch]` `ratelimit.go` : quand la table est pleine, le `Retry-After` (60 s) est faux, le message accuse la connexion et le refus se confond avec la limite ordinaire dans les journaux — correctif : `allow` rend `full`. `Retry-After` va jusqu'à la fin de la plus vieille fenêtre, mise en cache, avec un balayage dès qu'elle est passée. Le refus a son journal Warn « waitlist signup limiter full, new client refused » et son message `waitlist.error_busy` (3 langues). `TestLimiterFailsClosedWhenFull` a été réécrit et `TestSignupLimiterFullIsLogged` ajouté. Le risque d'une fermeture exprès de la liste est soumis à l'utilisateur (Implementation Notes).
  - `[low]` `[patch]` `privacy.kept_ip` promet plus que ce que le code garantit, car Traefik et CrowdSec traitent aussi l'adresse IP — correctif : la promesse est restreinte à la liste d'attente, dans les 3 langues ; le littéral de `TestPrivacyPage` est mis à jour (decisions_test.go).
  - `[low]` `[reject]` La version enregistrée est celle du binaire qui reçoit l'envoi, pas celle du texte lu, si un déploiement change le texte entre l'affichage et l'envoi — rejeté : la fenêtre se limite à un déploiement qui change ce texte. Le corriger demande un champ caché, sa validation et un refus à expliquer au visiteur, pour un gain faible.
  - `[medium]` `[defer]` Derrière Traefik sans `SYNCSAVE_TRUSTED_PROXIES`, la limite par adresse devient globale — reporté à la story 1.3, qui règle le compose de production et Traefik ; note ajoutée à son ticket et entrée dans `deferred`.

## Design Notes

**Attentes de la story 1.1 remplacées** (tests adaptés seulement là) : « Prix en attente » ; `duckstation` du sondage ; réponses FAQ stockage, émulateurs, remboursement ; texte de confirmation ; libellé du consentement (le lien Confidentialité entre dans le `<label>`, le paragraphe `.form-note` disparaît) ; corps des pages legal et privacy ; `devices.handhelds` sans ROCKNIX `[HYPOTHÈSE : OQ-12 ne retient que muOS puis KNULLI]` ; tailles de texte (l'hypothèse typographique de 1.1 est annulée par la décision déléguée). `TestSignupRecordsContextAndShowsSurvey` attend aussi `ConsentVersion`. Les tests de `store_test.go` passent une version (désormais obligatoire). `TestMigrateConcurrentlyFromScratch` : remplacer la suppression par `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`, puis vérifier `count(*) = max(version)` et `max(version) >= 3` (cassé depuis `0002`, story 2.1).

**Migration** `0003_waitlist_consent.sql` (sans DROP TABLE/COLUMN ni RENAME, `TestEmbeddedMigrations`) :
```sql
ALTER TABLE waitlist_signups
    ADD COLUMN consent_version text NOT NULL DEFAULT 'unversioned'
        CHECK (consent_version ~ '^[a-z0-9-]{1,64}$');
```
Le défaut `'unversioned'` reste (amendé par la revue, F1) : l'image précédente du Service, qui ne nomme pas la colonne, peut encore inscrire après un retour arrière ; le Service actuel envoie toujours une version.
**Version du consentement** `web.ConsentTextVersion(cat) string` : 16 premiers hex de SHA-256 sur, pour chaque langue de `i18n.Languages` puis chaque clé de `waitlist.consent`, `waitlist.privacy_link` : `lang \x00 key \x00 cat.T(lang,key) \x00`. Calculée une fois dans `New`. `[HYPOTHÈSE : version dérivée du texte, sans numéro tenu à la main ; « unversioned » pour les lignes antérieures]`.

**Ordre de `handleSignup`** : validation (422 inchangé) → piège (`strings.TrimSpace(PostForm["website"]) != ""` : rendu du sondage en 200 avec un jeton leurre de 32 hex aléatoires, journal Info sans adresse, aucun appel au store ni au limiteur) → limite (429) → `CreateSignup`. `[HYPOTHÈSE : ni les entrées invalides ni les pièges ne comptent ; les doublons comptent]`.

**Limiteur** (`ratelimit.go`) : fenêtre fixe d'une heure ouverte à la première tentative, par clé ; `allow(key) (ok bool, retryAfter time.Duration, full bool)` (amendé par la revue, F2) ; horloge `now` injectable ; balayage des entrées expirées au plus une fois par minute pendant un appel ; au-delà de 100 000 clés suivies (après balayage), refus (fail closed) jusqu'à la fin de la plus vieille fenêtre, qui donne le `Retry-After`, avec un journal Warn distinct (« limiter full ») et le message `waitlist.error_busy` au lieu de `waitlist.error_limit`. Clé : IPv4 en /32, IPv6 en /64 (adresses IPv4 mappées démappées) `[HYPOTHÈSE : un abonné IPv6 tient un /64]` ; `RemoteAddr` illisible → clé nulle partagée. `Options.SignupLimitPerHour` ≤ 0 → 20. 429 : en-tête `Retry-After` (secondes arrondies au-dessus, au moins 1), page réaffichée avec l'adresse, la case cochée et la variante postée, `formState.LimitError`, message `waitlist.error_limit` dans un `<p class="field-error" role="alert">` juste avant le bouton ; journal Warn sans IP ni adresse.

**IP du client** : `RemoteAddr` ; s'il est dans `Options.TrustedProxies` (`[]netip.Prefix`), lire toutes les valeurs `X-Forwarded-For` jointes, de droite à gauche, en sautant les adresses de confiance ; la première adresse valide non fiable est le client ; une entrée mal formée arrête la lecture et rend `RemoteAddr`. Config : `SYNCSAVE_TRUSTED_PROXIES` liste d'IP ou de CIDR séparés par des virgules, une IP seule devient /32 ou /128, toute entrée invalide est une erreur ; `SYNCSAVE_SIGNUP_LIMIT_PER_HOUR` entier de 1 à 1 000 000, sinon erreur. `[HYPOTHÈSE : noms des variables ; la story 1.3 règle les proxys en production]`.

**Prix** (`pricing.go`) : `type Pricing struct{ LicencePreorder, LicenceLaunch, HostedPreorder, HostedLaunch, HostedYearly int }` en euros entiers, `var DefaultPricing = Pricing{9, 12, 21, 24, 12}` ; `Options.Pricing` nul → défaut, montant ≤ 0 → erreur de `New`. Méthode de vue `Price(n int) string` = `T("pricing.amount","amount",strconv.Itoa(n))`. `[HYPOTHÈSE : montants en valeur par défaut du Service ; la story 1.2 les rend réglables]`. Gabarit (même composant pour les deux cartes) :
```html
<div class="price-card" data-plan="licence"><h3>{{.T "pricing.licence_title"}}</h3>
  <p class="price"><span class="price-amount">{{.Price .Pricing.LicencePreorder}}</span> {{.T "pricing.preorder"}}</p>
  <p>{{.T "pricing.launch" "amount" (.Price .Pricing.LicenceLaunch)}}</p>
  <p class="item-body">{{.T "pricing.licence_body"}}</p></div>
```
La carte `hosted` ajoute `pricing.renewal` (montant annuel), `pricing.hosted_body`, `pricing.hosted_refund`. Sous les cartes : `<p class="note">{{.T "pricing.terms"}}</p>`.

**Formulaire** : `<label for="consent">{{.T "waitlist.consent"}} <a href="{{.Link "/privacy"}}">{{.T "waitlist.privacy_link"}}</a></label>` ; champ piège avant le bouton : `<div class="hp-field" aria-hidden="true"><label for="website">{{.T "waitlist.honeypot_label"}}</label><input id="website" name="website" type="text" tabindex="-1" autocomplete="off" value=""></div>`. Section Appareils : `<p>{{.T "devices.emulators"}}</p>` après la liste. FAQ : `faqItem` gagne `LinkPath`, `LinkKey` ; nouvel item `faq.address_q/a` avec lien `/privacy` (`faq.address_link`), en dernier (EXPERIENCE §8).

**Pages info** : `infoPage` gagne `IntroKeys`, `Sections []infoSection{TitleKey; BodyKeys; LinkPath; LinkKey}`, `Legal bool` ; chaque section rendue `<section class="info-section"><h2>…`. Privacy : intro `privacy.intro` ; sections kept (`kept_body`, `kept_ip`), purpose, basis, where, duration, rights (lien `/contact`, `privacy.rights_link`), hosted, reports, payment, cookie — clés `privacy.<id>_title` / `privacy.<id>_body`. Legal : méthode `LegalEntries()` → publisher (`PublisherName`), contact (`ContactEmail`, `Href` `mailto:`), host (corps `legal.host_body` puis `HostingProvider`) ; valeur vide → `<p class="to-provide" data-to-provide="{field}">{{T "legal.to_provide_{field}"}}</p>` ; puis `legal.project`, `legal.no_affiliation`. La page Contact ne change pas. « Ce texte n'est pas un avis juridique » reste une note pour l'utilisateur, pas un texte public.

**Feuille de style** : `--text-body: 14px`, `--text-meta: 12px`, ajouter `--text-input: 16px` ; champs e-mail/texte : `font-size: var(--text-input)` après `font: inherit` ; `.hero-subtitle` et `.lead` en `--text-title` (graisse 400) ; `.page h1` en `--text-display` ; `h3` en `--text-title` ; supprimer la règle 40 px ; `.price-amount` en `--text-display` gras ; `.hp-field { position: absolute; left: -10000px; width: 1px; height: 1px; overflow: hidden; }` ; `.to-provide` marqué (filet et texte `--status-attention`) ; `.info-section` espacée. Aucune autre taille.

**Textes** (FR exact ; EN et ES fidèles, ES au tutoiement, U+00A0 entre montant et €) — `devices.handhelds` « Consoles portables Linux à firmware alternatif : muOS d'abord, puis KNULLI » ; `devices.emulators` « Émulateurs : RetroArch, Dolphin, PCSX2 et PPSSPP, puis d'autres émulateurs et portages. » ; `pricing.intro` « Achat unique, sans abonnement mensuel. Le même prix pour tout le monde. » ; `pricing.hosted_title` « Licence avec un an d'hébergement » ; `pricing.amount` FR/ES `{amount} €`, EN `€{amount}` ; `pricing.preorder` « en précommande » (EN « when you preorder », ES « en preventa ») ; `pricing.launch` « puis {amount} au lancement » ; `pricing.renewal` « Ensuite, {amount} par an pour garder l'hébergement. » ; `pricing.licence_body` « Avec votre stockage : Nextcloud ou WebDAV au lancement. Google Drive et Dropbox plus tard. » ; `pricing.hosted_body` « La licence, plus l'option hébergée : nous gardons vos sauvegardes pour vous, sans stockage à connecter. » ; `pricing.hosted_refund` « Si l'option hébergée n'ouvre pas, la part hébergement de votre précommande vous est remboursée. » ; `pricing.terms` « Essai gratuit de 14 jours au lancement. Précommande remboursable jusqu'à la livraison. » ; `faq.storage_a` « Chez vous, dans votre Nextcloud ou votre serveur WebDAV, ou chez nous avec l'option hébergée. Google Drive et Dropbox viendront plus tard. Avec votre stockage, la synchro passe par notre service, mais vos sauvegardes restent chez vous et l'export marche toujours. » ; `faq.emulators_a` = liste d'Appareils ; `faq.refund_a` « Oui : la précommande est remboursable jusqu'à la livraison. » ; `faq.address_q` « Que faites-vous de mon adresse ? » (ES « ¿Qué pasa con mi dirección de correo? ») ; `waitlist.consent` « J'accepte que {product} garde mon adresse pour m'écrire au lancement. » ; `waitlist.error_limit` « Trop d'inscriptions depuis cette connexion. Réessayez plus tard. » ; `waitlist.honeypot_label` « Laissez ce champ vide » ; `survey.emulator.other` « D'autres émulateurs ou portages » (ES « Otros emuladores o ports ») ; `confirmation.next` (texte d'ECR-05) ; privacy et legal : rubriques d'EXPERIENCE « Confidentialité et mentions légales », plus `privacy.kept_ip` « La liste d'attente n'enregistre jamais votre adresse IP : la page s'en sert seulement en mémoire, pour limiter les inscriptions répétées depuis une même connexion, et ne la relie jamais à votre adresse e-mail. » (amendé par la revue, F3) et la version du texte de consentement dans `kept_body` `[HYPOTHÈSE : ajouts de transparence au-delà de la liste d'EXPERIENCE]` ; `legal.to_provide_*` « À fournir : nom ou raison sociale de l'éditeur » / « … adresse de contact de l'éditeur » / « … coordonnées de l'hébergeur » (EN « To be provided: … », ES « Por completar: … »).

**Tests des noms interdits** : mots entiers par découpage sur les lettres et chiffres Unicode, casse ignorée. Côté catalogue, seuls `*/common.json` et `*/landing.json`, rendus par la page `[HYPOTHÈSE : un futur catalogue du bureau pourra nommer Eden et Lichii, l'application montrant le support Switch (UXQ-2)]`. Garder la liste dupliquée dans les deux paquets de test, comme `forbiddenBrandWords`.

## Verification

Ce PC n'a ni Docker ni Postgres local, et une règle ASR de Microsoft Defender gérée par l'informatique bloque tout exécutable fraîchement compilé, binaires de `go test` compris. Ne pas les lancer et ne jamais contourner la règle (pas de WASM, de copie, d'autre interpréteur) : les tests tournent dans la CI GitHub.

**Commands:**
- `gofmt -l .` -- expected: aucune sortie.
- `go vet ./...` et `GOOS=windows go vet ./...` -- expected: code 0 (vérifie aussi le typage des tests).
- `go build ./...` et `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...` -- expected: code 0.
- `go mod tidy -diff` -- expected: aucune sortie ; `go mod verify` -- expected: all modules verified.
- `go test -count=1 ./...` -- expected en CI : tout passe, dont les nouveaux tests ; non lancé localement (règle Defender).

**Manual checks (if no CLI):**
- Relire les gabarits rendus mentalement contre la matrice ; vérifier que chaque nouvelle clé existe dans les trois langues avec les mêmes arguments.

## Auto Run Result

Status: built
Blocking condition (levée le 2026-12-07) : tests écrits mais non lancés sur ce poste (règle ASR Defender) ; l'audit des tests de la matrice attendait la CI GitHub (go test ./...).

**Preuve CI (2026-12-07).** La branche a été fusionnée dans `main` au commit `1d1ed5fa3258d252da2017388da9c3d5d82e45a2`, avec la revue de suivi de la story 2.1. Le seul conflit, dans `TestMigrateConcurrentlyFromScratch`, a été résolu en gardant les deux contrôles : une ligne par migration embarquée, et la dernière version égale à leur nombre. Le workflow `ci` est vert sur ce commit, avec ses trois jobs : « Go checks, tests and build » (`go test -count=1 ./...`, Postgres embarqué), « Windows tests (Core, Daemon, CLI) » et « Compose config and image build ». Le statut passe de `blocked` à `built` avec `tickets.py mark`. La relecture ciblée de F1 et F2 reste recommandée (`followup_review_recommended`).

**Résumé.** La page suit les décisions du 2026-12-07 dans les trois langues :
- Appareils : RetroArch, Dolphin, PCSX2, PPSSPP, puis d'autres émulateurs et portages ; muOS puis KNULLI ; aucun émulateur Switch nommé.
- Sondage : cinq émulateurs, sans DuckStation.
- Prix : deux cartes de même poids (9 € puis 12 € ; 21 € puis 24 €, puis 12 € par an), essai de 14 jours, précommande remboursable, aucun bouton de précommande.
- Consentement : case non cochée, libellé qui dit l'usage et lien vers Confidentialité ; version du texte gardée en base (migration 0003).
- Protection : champ piège qui fait semblant de réussir, et limite par adresse IP en mémoire (429 avec `Retry-After`), réglée par `SYNCSAVE_SIGNUP_LIMIT_PER_HOUR` et `SYNCSAVE_TRUSTED_PROXIES`.
- Confidentialité : page en dix rubriques.
- Mentions légales : emplacements « à fournir » remplis par `SYNCSAVE_PUBLISHER_NAME`, `SYNCSAVE_CONTACT_EMAIL` et `SYNCSAVE_HOSTING_PROVIDER`.
- Feuille de style : typographie DESIGN.md (32/20/14/12 px, champs à 16 px).

**Fichiers.**
- `internal/server/store/migrations/0003_waitlist_consent.sql` : colonne `consent_version`, avec défaut `'unversioned'` et `CHECK`.
- `internal/server/store/store.go` et `store_test.go` : version écrite à l'insertion ; tests de la version et de la migration ; `TestMigrateConcurrentlyFromScratch` réparé.
- `internal/server/config/config.go` et `config_test.go` : quatre variables `SYNCSAVE_*`.
- `internal/server/web/ratelimit.go` : limiteur à fenêtre fixe, clé /32 ou /64, IP du client derrière des proxys de confiance.
- `internal/server/web/pricing.go` : montants par défaut et cartes de prix.
- `internal/server/web/server.go`, `forms.go`, `handlers.go`, `render.go` : options, piège, limite, version du consentement, pages info, FAQ.
- `web/landing/templates/page.html`, `info.html` et `web/landing/static/styles.css` : sections, formulaire, pages legal et privacy, typographie.
- `i18n/{en,fr,es}/{common,landing}.json` : textes ; `i18n/i18n_test.go` : noms Switch interdits, vouvoiement et tutoiement.
- `internal/server/web/decisions_test.go` (nouveau), `web_test.go`, `helpers_test.go`, `integration_test.go` : un test par ligne de la matrice, plus les tests unitaires du limiteur et de l'IP du client.
- `cmd/syncsave-server/main.go`, `deploy/roketlab/compose.dev.yaml`, `deploy/roketlab/.env.example` : nouvelles variables.
- Ticket de la story 1.3 : note sur `SYNCSAVE_TRUSTED_PROXIES`.

**Revue.**
- Lentille lancée : quick (une passe).
- 5 constats : 3 corrigés (F1 medium : migration réversible ; F2 medium : limiteur plein ; F3 low : promesse IP restreinte), 1 reporté (proxys de confiance, story 1.3) et 1 rejeté (version du binaire au lieu du texte lu : fenêtre limitée à un déploiement, correctif coûteux).
- Correctifs par verdict : medium 2, low 1.
- Relecture recommandée (`followup_review_recommended: true`) : les correctifs F1 et F2 (défaut gardé dans 0003 ; table pleine, `Retry-After` et cache `fullUntil`) n'ont été vérifiés que par compilation et `go vet`, aucun test n'a tourné.

**Vérification** (après les correctifs) :
- `gofmt -l .` : aucune sortie.
- `go vet ./...` et `GOOS=windows go vet ./...` : code 0.
- `go build ./...` et `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./...` : code 0.
- `go mod tidy -diff` : aucune sortie ; `go mod verify` : all modules verified.
- `go test` n'a pas été lancé (règle Defender). La CI doit montrer les nouveaux tests verts, ainsi que ceux de la story 1.1 (adaptés seulement là où Design Notes le dit) et de la story 2.1.

**Risques résiduels.**
- Aucun test exécuté.
- La pile Compose n'a pas été démarrée : l'application de 0003 sur une base de la story 1.1 n'est vérifiée que par `TestMigrationMarksExistingSignupsUnversioned`, en CI.
- Traductions EN et ES à relire.
- `SYNCSAVE_TRUSTED_PROXIES` est à régler en story 1.3.
- Le choix fail closed du limiteur est soumis à l'utilisateur.
