---
title: "Un joueur télécharge SyncSave sur le site et l'installe"
type: feature
ticket: '7'
created: '2026-12-22'
status: built
baseline_revision: 'c6e2b6ed35b12aeff7923ff8d9f039d333351397'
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
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-un-joueur-telecharge-syncsave-sur-le-site-et-l-installe.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/distribution/manifest.md
  - contracts/openapi/syncsave-v1.yaml
  - deploy/roketlab/compose.yaml
warnings: [oversized]
deferred:
  - summary: >-
      Un Démon muOS de la première version refuse tout paquet futur dont la liste de fichiers change.
    evidence: |-
      muos.Install exige la liste exacte des entrées que construit packaging/cfw/muos (readPackage : « unexpected entry » et « is missing ») : un .muxzip qui ajoute ou retire un fichier donne update_invalid_package chez chaque console déjà installée. Contournement possible sans toucher à la liste : garder les sept entrées et embarquer tout nouveau fichier dans le binaire, qui l'écrit à son démarrage. Correction possible avant la première publication : ignorer une entrée inattendue, régulière et sous le dossier d'application. packaging/** appartient à la story 4.8 pendant cette construction.
    location: >-
      packaging/cfw/muos/install.go (readPackage)
    severity: high
  - summary: >-
      Sur Steam Deck, rien dans l'interface ne met le Démon à jour, et réinstaller le plugin ne le remplace pas.
    evidence: |-
      Le Démon du Deck est du genre daemon, sans vérification automatique (UpdateTick ne vaut que pour muos) ; le plugin n'appelle jamais /v1/update/* ; setup.py garde le binaire déjà présent dans ~/.local/bin. Seul syncsave update apply, dans un terminal, le met à jour, et seulement si la version publiée nomme aussi un fichier daemon linux-amd64. Hors de cette story, qui exclut la mise à jour du plugin. Fermé par la story 5.4.
    location: >-
      apps/decky/py_modules/syncsave_decky/setup.py ; internal/client/daemon/update.go (UpdateTick)
    severity: high
  - summary: >-
      Une rotation de clé laisse sur place un Démon qui a sauté la version de transition.
    evidence: |-
      L'enveloppe porte une seule signature. Après « signer avec la nouvelle clé », un Démon qui n'a pas installé la version portant les deux clés répond update_untrusted_key pour toujours. Embarquer dès la première version une seconde clé publique de secours, gardée hors ligne, évite ce cas ; décision du fondateur et de la 4.8.
    location: >-
      packaging/keys/distribution.json ; contracts/distribution/manifest.md (Clés de confiance)
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E04-REQ-108, E04-REQ-109, E04-REQ-110, E04-REQ-111, E04-REQ-112, E04-REQ-113, E04-REQ-114, E04-REQ-115, E04-REQ-116, E04-REQ-117, E04-REQ-118, E04-REQ-119, E04-REQ-120, E04-REQ-121, E04-REQ-122, E04-REQ-123, E04-REQ-124 ; INV-9, INV-13, INV-16

**Problem:** Aucun joueur ne peut obtenir SyncSave, et un Démon installé refuserait tout manifeste qui nomme un genre de fichier qu'il ne connaît pas : le premier fichier Android bloquerait toutes les mises à jour.

**Approach:** Une page `/{lang}/download` rendue par le Service, qui ne montre que ce qu'un manifeste à la signature valide nomme et que le dossier publié contient ; un lecteur de manifeste tolérant aux genres et cibles inconnus de forme valide, et un outil de signature qui reste strict.

## Boundaries & Constraints

**Always:** INV-9 : un genre inconnu n'est pas un refus, un refus reste signalé ; INV-13 : trois langues complètes ; INV-16 : aucune date affichée ni comparée. Signature vérifiée avant toute lecture du manifeste. Présence et taille des fichiers seulement, jamais de SHA-256 calculé par requête. Tests verts que la liste de clés embarquées soit vide ou non.

**Never:** changer l'enveloppe, son préfixe, l'ordre des contrôles ou les deux routes `/v1/releases` ; accepter un champ JSON inconnu ; nommer une marque Nintendo ou un émulateur Switch ; construire la chaîne de publication ou toucher aux clés (4.8) ; signer l'installateur Windows (OQ-24).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-108 | trois langues | `/en/download`, `/fr/download`, `/es/download` ; `/download` | 200, texte de la langue, aucun script ; `/download` mène à la langue du visiteur | langue inconnue : 404 |
| E04-REQ-109, 110, 111 | version publiée | manifeste signé par la clé de test, quatre plateformes | version, quatre liens qui rendent les octets annoncés, tailles lisibles, SHA-256, étapes | aucune |
| E04-REQ-112 | plateforme absente | aucun fichier `muos` | plateforme muOS non proposée, les autres restent | aucune |
| E04-REQ-113 | fichier absent ou tronqué | fichier nommé mais absent, puis plus court | plateforme non proposée, 200 | avertissement au journal |
| E04-REQ-114 | rien de valide | dossier vide, signature fausse, clé inconnue, aucune clé | « aucune version disponible », lien vers la liste d'attente, aucun lien de fichier | code du refus au journal |
| E04-REQ-115, 116 | première version | installateur Windows publié | conseil de copie, explication SmartScreen | aucune |
| E04-REQ-117, 118 | non annoncée | variable absente, vide ou `false` | `noindex` ; aucun lien dans les autres pages | autre valeur : le Service ne démarre pas |
| E04-REQ-119, 120 | annoncée | `SYNCSAVE_DOWNLOAD_PUBLIC=true` | lien dans l'accueil, pas de `noindex` | aucune |
| E04-REQ-121 | plugin Decky | `sign --file decky:linux-amd64:…` | signé, vérifié, servi | aucune |
| E04-REQ-122 | genre inconnu | manifeste signé plus récent, avec `android` / `android-arm64` | mise à jour installée ; seulement des genres inconnus : `update_no_file` | aucune |
| E04-REQ-123 | forme invalide | genre ou cible vide, en majuscules, de 33 caractères | `update_invalid_manifest` | rien n'est installé |
| E04-REQ-124 | outil strict | `sign` avec un genre ou une cible inconnus | code 1, rien d'écrit | message avec le genre |

</intent-contract>

## Code Map

- `internal/core/releasesign/releasesign.go` -- `Manifest.Validate` (lecteur), `Canonical`/`Sign` (signature), listes `kinds` et `targets`.
- `cmd/release-tool/main.go` -- `sign` valide avant de lire les binaires ; aide.
- `internal/server/releases/releases.go` -- `Dir`, `readManifest`, `openRegular` : à réutiliser pour lister sans lire les binaires.
- `internal/server/web/{server.go,render.go,buy.go}`, `web/landing/templates/{layout,page}.html` -- routes, `view`, gabarits ; `buy.go` : modèle de la redirection `/buy`.
- `internal/server/config/config.go`, `cmd/syncsave-server/main.go` -- variables et branchement.
- `internal/client/daemon/update*.go`, `internal/client/localapi/localapi.go` -- chemin de mise à jour du client, à relire.
- `contracts/distribution/manifest.md`, `contracts/openapi/syncsave-v1.yaml` -- contrats ; un changement du second demande `npm run generate` dans `apps/desktop`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/core/releasesign/*`, `cmd/release-tool/*` -- genre `decky`, lecteur tolérant, signature stricte, tests -- REQ-121 à 124
- [x] `internal/server/releases/*` -- `Dir.Published` : manifeste vérifié et fichiers présents à la bonne taille, tests -- REQ-109, 113, 114
- [x] `internal/server/web/*`, `web/landing/*`, `i18n/*` -- page, lien d'accueil, `noindex`, textes, tests -- REQ-108 à 120
- [x] `internal/server/config/*`, `cmd/syncsave-server/main.go`, `deploy/roketlab/{compose.yaml,compose.dev.yaml,.env.example,compose_test.go,README.md}` -- `SYNCSAVE_DOWNLOAD_PUBLIC` -- REQ-117
- [x] `internal/client/daemon/*_test.go`, `internal/e2e/*` -- Démon et genre inconnu ; page et liens de bout en bout -- REQ-110, 122
- [x] `contracts/*`, `apps/desktop/src/api/generated/*` -- contrats et client régénéré -- REQ-121, 122
- [x] relecture critique du chemin de mise à jour du client -- ce que la première version fige

**Acceptance Criteria:**
- E04-REQ-108: WHEN a visitor opens `/{lang}/download`, the page shall answer 200 in that language without any script.
- E04-REQ-110: WHEN a visitor follows a link of the page, the Service shall answer the bytes whose size and SHA-256 the page shows.
- E04-REQ-122: WHEN a signed manifest also names an unknown kind, the Daemon shall install the file of its own kind.

## Implementation Notes

- Consigne de l'orchestrateur : construction et revue faites sans sous-agent, dans la même session.
- `Manifest.Validate` juge la forme (lecteur) ; `ValidateKnown` ajoute les listes de genres et de cibles ; `Canonical`, `Sign` et les deux contrôles de `release-tool sign` passent par lui.
- `releases.Dir.Published` vérifie la signature puis fait un `Stat` par fichier : aucun octet d'un binaire n'est lu par visite.
- Sans dossier de blobs, `/v1` répond 503 : la page ne propose alors aucune version plutôt que des liens morts (`downloadPage`, `cmd/syncsave-server`).
- Une version signée dont aucun fichier n'est proposable montre sa version et `download.no_file`, avec le lien vers la liste d'attente `[HYPOTHÈSE]`.
- Le journal dit pourquoi rien n'est proposé : code du refus, ou noms des fichiers absents ou d'une autre taille (niveau avertissement, donc sans événement GlitchTip à chaque visite).
- Relecture du chemin de mise à jour : `POST /v1/update/apply` était annulé quand l'application raccroche, au bout de 10 minutes (`READ_TIMEOUT` de la coque), alors que le téléchargement a 30 minutes. Un joueur en débit lent n'aurait jamais quitté la première version. Corrigé dans `internal/client/localapi` (`context.WithoutCancel`), avec un test.
- `contracts/openapi/syncsave-v1.yaml` ne connaissait ni `muos` ni `decky` et annonçait 10 minutes de téléchargement au lieu de 30 : corrigé, client de bureau régénéré.
- `[HYPOTHÈSE]` textes : étapes muOS (dossier `ARCHIVE`, Archive Manager) et Decky (mode développeur, installation depuis un ZIP) non essayées sur du vrai matériel ; tailles en puissances de 1000.

## Plan Change Log

## Review Triage Log

### 2026-12-22 — Review pass
- verdicts: 10 findings — high 3, medium 2, low 3, false 2, maybe-false 0
- findings:
  - `[high]` `[patch]` Une mise à jour de plus de 10 minutes est annulée quand l'application raccroche — `updateApply` passait `r.Context()` ; corrigé par `context.WithoutCancel`, test `TestLocalAPIUpdateApplyOutlivesTheCaller`.
  - `[high]` `[defer]` Le Démon muOS refuse un paquet dont la liste de fichiers change — `readPackage` compare à la liste compilée ; antérieur à cette story, dans `packaging/**`, réservé à la 4.8.
  - `[high]` `[defer]` Aucun geste de l'interface du Deck ne met le Démon à jour — `UpdateTick` rend la main hors muOS, `setup.py` garde le binaire en place ; hors story.
  - `[medium]` `[defer]` Rotation de clé sans version de transition — une seule signature par enveloppe ; choix de la 4.1.
  - `[medium]` `[patch]` Le branchement de la page dans `serve` n'avait pas de test, et des liens morts étaient possibles sans dossier de blobs — fonction `downloadPage` et `TestDownloadPage` dans `cmd/syncsave-server`.
  - `[low]` `[patch]` Le contrat de l'API locale disait que `status` donne l'issue d'une mise à jour — il ne donne que le refus ; phrase corrigée, client régénéré.
  - `[low]` `[patch]` `font-size: inherit` hors de l'échelle typographique — remplacé par `var(--text-meta)`.
  - `[low]` `[reject]` Après un raccrochage, un second « Installer » peut réinstaller la même version — le second appel attend `updateMu` puis réinstalle un fichier vérifié : sans perte, rare, et l'éviter demanderait un état de plus.
  - `[false]` `[reject]` La page pourrait montrer un manifeste non signé — `Published` passe par `releasesign.Check` avant toute lecture ; `TestDownloadWithoutAVersion` couvre signature fausse, clé inconnue et aucune clé.
  - `[false]` `[reject]` L'ajout d'une clé au dépôt casserait un test — les tests injectent leurs clés, et `TestDownloadPage` compare à la liste du dépôt quelle que soit sa longueur.

### 2026-12-22 — Revue de suivi indépendante (branche `review-4.7`)
- Faite sans sous-agent, chaque point de vue joué dans la même session ; avis formé avant de lire la passe ci-dessus. La règle du paquet muOS, demandée avec cette revue, est corrigée dans la même branche.
- verdicts: 13 findings — high 4, medium 4, low 4, false 1, maybe-false 0
- findings:
  - `[high]` `[patch]` Une console installée refuse tout paquet dont la liste de fichiers change — `readPackage` n'exige plus que `syncsave` et `VERSION` ; entrée connue absente : fichier en place gardé ; entrée inconnue : ignorée, jamais écrite, mais bornée. Tests `TestInstallTakesAPackageOfTheFuture`, `TestInstallCutOnAPackageOfTheFuture`, `TestUnknownEntriesAreBounded`, `TestMuOSUpdateTakesAPackageOfTheFuture`. Ferme le premier report ci-dessus.
  - `[high]` `[patch]` Une console dont le pilote Wi-Fi rend `operstate` à `unknown` ne chercherait jamais de mise à jour — `UpdateTick` attend `netstate.WifiUp`, qui n'acceptait que `up` ; `unknown` compte maintenant comme levé.
  - `[high]` `[defer]` Rotation ou perte de la clé : l'enveloppe porte une seule signature et la liste publiée une seule clé — un appareil qui saute la version de transition est bloqué, et une clé perdue bloque tous les appareils. Remonté de `medium` à `high`. Une clé publique de secours, gardée hors ligne, doit entrer dans `distribution.json` avant la première publication : décision de l'utilisateur.
  - `[high]` `[defer]` Le Démon du Steam Deck ne se met à jour que par un terminal, et réinstaller le plugin garde l'ancien binaire — confirme le report ci-dessus ; hors de la story.
  - `[medium]` `[defer]` Un binaire muOS signé qui se lance puis s'arrête en erreur n'a pas de retour arrière : `syncsave.old` ne sert que si le binaire manque, est vide ou si `exec` échoue. À traiter dans les scripts de `packaging/cfw/muos` ; en attendant, essayer chaque paquet sur une vraie console avant de le publier.
  - `[medium]` `[patch]` Le nom des entrées `syncsave` et `VERSION` du paquet muOS est figé lui aussi — règle écrite au contrat (« Noms figés ») : un nouveau dossier de muOS demandera un nouveau genre.
  - `[medium]` `[defer]` Après un raccrochage de l'application, un « Vérifier » attend la fin du téléchargement en cours (`updateMu`), jusqu'à 30 minutes — effet du `WithoutCancel` de la 4.7, préférable à une mise à jour impossible ; dire « mise à jour en cours » demande un nouvel état public.
  - `[medium]` `[defer]` Une mise à jour muOS reportée sans fin (liste des processus illisible, émulateur resté ouvert) ne se voit que dans le journal — un report n'est pas un refus, par contrat.
  - `[low]` `[patch]` La page ne disait ni où trouver Decky Loader, ni que le navigateur peut retenir l'installateur — textes complétés dans les trois langues.
  - `[low]` `[defer]` « C'est la première version » restera affiché après la première version — texte à retirer à la main (E04-REQ-115), comme celui de SmartScreen.
  - `[low]` `[defer]` L'AppImage peut demander FUSE sur certaines distributions, et un double-clic n'y dit rien — à vérifier par l'essai manuel sous Linux avant d'écrire une étape.
  - `[low]` `[reject]` Une coupure entre les deux renommages de `ReplaceExecutable` laisse `<exe>.old` sans `<exe>` — fenêtre de quelques microsecondes, antérieure à la story ; sous Linux, un seul renommage l'éviterait.
  - `[false]` `[reject]` Le champ JSON inconnu refusé bloquerait les Démons en place — un nouveau format se sert à côté, la route et le format actuels restent, et un nouveau genre passe déjà par le lecteur tolérant.
- Sans constat : lecteur de manifeste (forme des genres et cibles, doublons, bornes, ordre des contrôles), comparaison des versions, échappement et liens de la page, `noindex`, variable stricte, tailles lisibles, structure des titres et intitulés de liens.

## Design Notes

- `Manifest.Validate` juge la forme seulement (lecteur) ; `ValidateKnown` y ajoute les genres et cibles connus, et `Canonical`, donc `Sign`, passe par lui. Un seul endroit décide de chaque règle.
- La page reçoit `web.Download{Source, Public}` ; `Source` est une interface que remplit `releases.Dir` avec ses clés, donc les tests injectent leur clé et la liste du dépôt peut être vide ou non.

## Verification

**Commands:**
- `gofmt -l .`, `go vet ./...` (linux, windows), `go build ./...`, `go mod tidy -diff` -- expected: aucun écart
- `gh workflow run ci --ref story-4.7` -- expected: tous les jobs verts (les tests ne tournent pas sur ce poste)

**Manual checks (if no CLI):**
- Différé : installer depuis la page sur un Windows, un Linux, un Steam Deck et une console muOS réels.

## Auto Run Result

Status: built

- Résumé : page `/{lang}/download` en trois langues, alimentée par un manifeste à la signature vérifiée et par les fichiers présents ; genre `decky` ; lecteur tolérant aux genres et cibles inconnus, signature stricte ; `SYNCSAVE_DOWNLOAD_PUBLIC`.
- Fichiers :
  - `internal/core/releasesign/*`, `cmd/release-tool/*` : genre `decky`, `Validate` tolérant, `ValidateKnown` strict.
  - `internal/server/releases/*` : `Published`.
  - `internal/server/web/{download.go,download_test.go,render.go,server.go}`, `web/landing/*`, `i18n/*/download.json` : la page, le lien d'accueil, `noindex`, les textes.
  - `internal/server/config/*`, `cmd/syncsave-server/{main.go,download_test.go}`, `deploy/roketlab/{compose.yaml,compose.dev.yaml,.env.example,compose_test.go,README.md}` : la variable et son branchement.
  - `internal/client/localapi/*` : une mise à jour survit à l'appelant qui raccroche ; `internal/client/daemon/update_test.go` : genres inconnus et malformés.
  - `internal/e2e/download_test.go` : chaque lien de la page rend les octets annoncés.
  - `contracts/*`, `apps/desktop/src/api/generated/schema.ts` : contrats et client régénéré.
- Revue : 4 correctifs (1 high, 1 medium, 2 low), 3 reports (2 high, 1 medium), 3 rejets (raisons dans le journal de triage).
- Follow-up review recommendation: true — un correctif high touche le chemin de mise à jour du client ; risque non vérifié : le raccrochage réel de l'application après 10 minutes sous Windows, où l'installateur la relance.
- Vérification : `gofmt`, `go vet` (linux, windows), `go build`, `go mod tidy -diff` sans écart sur ce poste ; tests dans GitHub Actions sur la branche `story-4.7`. Matrice : REQ-108 à 111, 115, 116 `TestDownloadPage` et `TestE2EDownloadPageLinksGiveTheAnnouncedFiles` ; REQ-112 `TestDownloadWithoutAPlatform` ; REQ-113 `TestDownloadWithoutAFile`, `TestPublished` ; REQ-114 `TestDownloadWithoutAVersion` ; REQ-117, 118 `TestDownloadPageIsNotAnnounced`, `TestLoadDownloadPublic` ; REQ-119, 120 `TestDownloadPageIsAnnounced` ; REQ-121 `TestDeckyKind`, `TestSignDeckyPlugin`, `TestPublished` ; REQ-122 `TestUnknownKindAndTarget`, `TestUpdateIgnoresUnknownKind` ; REQ-123 `TestMalformedKindOrTarget`, `TestUpdateUnknownKindsOnlyOrMalformed` ; REQ-124 `TestSignRefusesBadInput` (genre inconnu) et `TestUnknownKindAndTarget`.
- Risques restants : installation depuis la page non essayée sur de vrais appareils ; textes à relire (Sally) ; les mentions légales disent encore « Le logiciel n'est pas encore livré », à revoir avant `SYNCSAVE_DOWNLOAD_PUBLIC=true` (OQ-31) ; les trois reports ci-dessus.
