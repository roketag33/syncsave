---
title: "Le joueur tranche ses conflits et restaure une version au bureau"
type: feature
ticket: '2'
created: '2026-12-09'
status: in-review
baseline_revision: '2077e3d7d16c0422d71a80c079d363ce6a0dd6bd'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-le-joueur-tranche-ses-conflits-et-restaure-une-version-au-bu.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/localapi/localapi-v1.yaml
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-l-application-de-bureau-montre-l-etat-de-chaque-jeu-en-pilot-plan.md
warnings: [oversized]
deferred:
  - summary: >-
      La date de l'Appareil, l'indicateur d'horloge douteuse et les fichiers modifiés de la carte de version ne sont remplis ni par le Service ni par le Démon : la carte les dit « inconnus » et conflict.clock_warning ne peut pas encore s'afficher sur un vrai Conflit.
    evidence: |-
      Le contrat local porte device_saved_at, clock_doubtful, files_changed et files_total (facultatifs), mais protocol.VersionInfo (internal/protocol/protocol.go) et la struct ConflictVersions du Démon (internal/client/daemon/conflicts.go) ne les ont pas. Les remplir demande que le Démon les joigne au commit, que le Service les stocke (migration Postgres) et les rende dans GET /v1/saves et l'historique : un changement du protocole et du Service, hors des ajouts localisés permis à cette story.
    location: >-
      internal/client/daemon/conflicts.go:42 ; internal/protocol/protocol.go:146
    severity: medium
  - summary: >-
      E04-REQ-53 n'a qu'un test de composant : aucun test de bout en bout ne lance une restauration pendant qu'un émulateur simulé tourne, ni ne vérifie l'absence d'écriture pendant ce temps.
    evidence: |-
      La table de vérification de la story demande un e2e. Le Démon tient déjà l'écriture à la fermeture (internal/client/daemon/sync.go, cause emulator_running et pending_write, l. ~1015 et ~1614), mais simuler en CI un processus d'émulateur que le Démon reconnaît n'a pas été tenté : il faudrait connaître la détection des processus (noms du catalogue) et lancer un faux processus de ce nom dans le job desktop.
    location: >-
      apps/desktop/e2e/conflicts.spec.ts
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E04-REQ-38, E04-REQ-39, E04-REQ-40, E04-REQ-41, E04-REQ-42, E04-REQ-43, E04-REQ-44, E04-REQ-45, E04-REQ-46, E04-REQ-47, E04-REQ-48, E04-REQ-49, E04-REQ-50, E04-REQ-51, E04-REQ-52, E04-REQ-53 ; INV-4, INV-5, INV-7, INV-8, INV-16, INV-18

**Problem:** L'application de bureau (4.4) compte les Conflits mais ne permet ni de les ouvrir, ni de les trancher, ni de consulter l'historique d'un jeu, ni de restaurer une Version ; le Démon (2.3) offre déjà `conflicts`, `resolve`, `later`, `history` et `restore`.

**Approach:** Dans `apps/desktop/src` : liste « À trancher » (ECR-19), modale de Conflit à deux cartes égales (ECR-18), détail d'un jeu avec historique (ECR-17), modale de restauration (ECR-20), toasts ; une seule modale à la fois. Le contrat local gagne, par ajout seulement, quatre champs facultatifs de la carte (date de l'Appareil, horloge douteuse, fichiers modifiés et total) ; le Démon et le moteur ne changent pas.

## Boundaries & Constraints

**Always:** INV-4 et INV-5 : deux cartes ou plus de même poids, aucune présélection, aucun badge « recommandée »/« plus récente », aucun bouton par défaut (le focus initial va au conteneur de la modale, jamais à un bouton) ; « Reprendre cette version » inactif sans carte sélectionnée. INV-7 : l'écriture et la copie en coffre restent au Démon (`POST /v1/resolutions`, `POST /v1/restorations`) ; l'application n'écrit aucune Sauvegarde (AD-03). INV-8 : l'historique montre ce que rend `GET /v1/history`, sans filtre. INV-16 : aucun tri ni conseil par une date d'Appareil ; ordre des Versions = ordre rendu par l'API locale (réception au Service) ; la date de l'Appareil n'est qu'une ligne d'information ; les heures « envoyée » viennent de `received_at` (Service). INV-18 : « Plus tard » et Échap laissent le Conflit ouvert. Une Sauvegarde logique = un Conflit (CONF-9). Tout texte vient du catalogue `i18n/`, présent en en, fr, es, mêmes arguments (FR vouvoiement, ES tutoiement, aucun mot interdit par `i18n_test.go`). Code, identifiants, commentaires en anglais ; données de test synthétiques. Contrat local modifié par ajout seulement, client régénéré.

**Never:** aucune action groupée sur les Conflits (E04-REQ-39) ; aucun changement du moteur, du Démon, du Service, des migrations ni des opérations 2.3 ; aucune présentation par fichier ; aucune modale sur une modale ; aucune route hors contrat. Hors story : premier rapprochement de la mise en route (4.5), Conflit avant `syncsave run` (4.3), notification système (4.6), réglages d'accessibilité. Pas de `go test`, `go run`, `cargo`, `tauri build` ni binaire construit lancé sur ce poste ; e2e Playwright en CI seulement. Ne rien pousser.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E04-REQ-38, E04-REQ-39 | trois Conflits ouverts | `GET /v1/conflicts` rend 3 entrées | bandeau « 3 sauvegardes à trancher » + « Voir » ; liste de 3 entrées, chacune avec sa seule action « Trancher » ; aucun bouton qui agit sur plusieurs | `/v1/conflicts` en erreur : compte tiré du statut, liste avec message d'erreur et « Réessayer » |
| E04-REQ-40, E04-REQ-44 | ouverture d'un Conflit | entrée à deux Versions | modale, deux cartes radio non cochées, carte `this_device` à gauche puis ordre de l'API ; « Reprendre cette version » `disabled` ; Entrée sur la modale ne tranche rien (aucun `POST /v1/resolutions`) ; flèches ou clic sélectionnent | `offline: true` : bouton inactif + `desktop.conflict.offline` |
| E04-REQ-41, E04-REQ-42 | deux Versions de sessions et tailles différentes | `session_duration_ms` 3 900 000 / 9 600 000, `size_bytes` différents | lignes Origine, Émulateur, Dernière session, État d'envoi, Partie enregistrée, Taille, Fichiers modifiés sur chaque carte ; repère écrit `desktop.card.differs` sur Session et Taille seulement | champ absent ou null : valeur « inconnue/inconnu » |
| E04-REQ-43 | horloge douteuse | `clock_doubtful: true`, `saved_at` posé | `conflict.clock_warning` à côté de la date de cette carte, pas de l'autre | — |
| E04-REQ-45, E04-REQ-50 | choix de la carte distante | sélection « Depuis E2E Deck » puis « Reprendre cette version » | un `POST /v1/resolutions {version}` ; modale fermée ; toast `conflict.done` ({device}) ; dans l'historique du jeu, l'autre Version en tête avec « Non reprise » | 409/503/502 : message dans la modale (`role="alert"`), modale ouverte, Conflit gardé |
| E04-REQ-46, INV-18 | Plus tard puis Échap | Conflit `known_here` | chaque fois un `POST /v1/postponements {ref}` ; modale fermée ; Conflit toujours listé | `known_here: false` : fermeture sans appel ; échec : toast + entrée Problèmes |
| E04-REQ-47 | tout écran de conflit | liste et modale | `conflict.reassure` affiché sur la liste et dans la modale | — |
| E04-REQ-48 | Conflit né d'un envoi | statut suivant avec une Sauvegarde nouvellement en conflit (après le premier statut) | toast `desktop.toast.conflict_new` ({game}) + bandeau ; aucune modale ouverte | — |
| E04-REQ-49, INV-16 | historique ordonné | Versions rendues dans l'ordre de réception, `saved_at` inversés | même ordre à l'écran | `service_unreachable` : `desktop.history.offline` ; `unknown_save` : `desktop.history.empty` |
| E04-REQ-51, E04-REQ-52 | restauration | « Reprendre cette version » sur une Version non Tête | modale `restore.confirm` ({date} = `received_at`), carte de la Version, « Reprendre cette version » et « Annuler », focus sur la modale ; confirmer → un `POST /v1/restorations {adapter, title_id, version}` ; historique relu, la Version porte « Version actuelle » | 409 `conflict_open`, 410 `version_gone`, 503 : message dans la modale ; Échap ou Annuler : aucun appel |
| E04-REQ-53 | émulateur ouvert | `RestoreResult.sync.items` avec `cause: emulator_running` | toast `desktop.restore.on_close` ({emulator}) au lieu de `desktop.restore.done` | `head` ≠ `version_id` : toast `desktop.restore.kept_in_conflict` |

</intent-contract>

## Code Map

- `contracts/localapi/localapi-v1.yaml` -- `ConflictVersions` (l. ~1776, partagé par `HistoryEntry` via `allOf`) : ajouter en fin de `properties`, hors `required`, `device_saved_at` (`[string,'null']`, date-time, date de l'Appareil, information seulement), `clock_doubtful` (boolean), `files_changed` et `files_total` (`[integer,'null']`, minimum 0), chacun décrit « Added after story 2.3 for the version card (E04-REQ-41/43); absent until the Service carries it: a client shows it as unknown ». Ne rien renommer, rien d'autre (constructions parallèles sur ce fichier). Aucun test Go ne compare les schémas (`internal/contracttest` ne lit que les routes).
- `apps/desktop/scripts/generate-localapi.mjs` -- `npm run generate` régénère `src/api/generated/{schema.ts,operations.ts}` et `src-tauri/local-api-routes.json` (inchangé : aucune route ajoutée). Opérations déjà générées : `conflicts()`, `resolve({version})`, `later({ref})`, `history({adapter,title_id})` (query), `restore({adapter,title_id,version})`.
- `apps/desktop/src/api/client.ts` -- exporter les types `ConflictsResult`, `ConflictEntry`, `ConflictVersions`, `HistoryResult`, `HistoryEntry`, `ResolveResult`, `RestoreResult`.
- `apps/desktop/src/test/fixtures.ts` -- `FakeTransport.call` : ajouter `GET /v1/conflicts`, `POST /v1/resolutions`, `POST /v1/postponements`, `GET /v1/history`, `POST /v1/restorations` (champs `conflicts`, `onResolve`, `onLater`, `history`/`onHistory`, `onRestore`, comme `onSync`) ; fabriques `conflictVersion()`, `conflictEntry()`, `historyEntry()`.
- `apps/desktop/src/hooks/useDaemon.ts` -- garder le sondage du statut tel quel. Ajouter : chargement de `GET /v1/conflicts` (après le premier statut, à chaque changement de la signature « clés en conflit » du statut, à l'ouverture de la liste, après résolution/report) — jamais à chaque sondage (le Démon lit alors le Service) ; détection d'une Sauvegarde nouvellement en conflit entre deux statuts → toast ; actions `resolve`, `later`, `history`, `restore`. `Toast` devient `{ id, messageKey, args?, problemId? }` (le problème reste obligatoire pour un échec, E04-REQ-14).
- `apps/desktop/src/model/games.ts` -- `GameRow` : ajouter `saves: { key: SaveKey; adapter: string }[]` (une entrée par `StatusSave` à clé, adaptateur de sa première Liaison) pour l'historique ; `rowSignature` inchangé.
- `apps/desktop/src/i18n/index.ts` -- importer aussi `i18n/{en,fr,es}/landing.json` et n'en garder que les clés `conflict.*` (déjà définies là : `conflict.title|body|reassure|this_device|from_device|session`) ; ne pas les redéfinir dans `desktop.json` (le catalogue Go refuse une clé définie deux fois, `i18n.go` l. ~159).
- `apps/desktop/src/components/{Banners,GameList,Toast}.tsx`, `src/App.tsx` -- bandeau « À trancher » avec « Voir » ; nom du jeu en `<button>` qui ouvre le détail (pas pour la ligne sans clé) ; écrans `games | problems | conflicts | game` ; un seul état `modal` (`conflict` | `restore` | null) ; l'action `conflicts` du menu ouvre la liste.
- `apps/desktop/src/styles.css` -- jetons existants (`--surface-raised`, `--border-strong`, `--accent`, `--accent-dim`, `--attention-dim`, `--rounded-lg`, `--space-*`, `--focus-ring`) ; classes `.button`, `.button--primary|secondary|ghost` existantes.
- `apps/desktop/e2e/harness.ts`, `e2e/desktop.spec.ts` -- `Harness` (Service, passerelle, Démon A « E2E PC », Vite) ; `admin enroll` imprime `player_id: <uuid>` et accepte `--player <uuid>` pour un second Appareil du même joueur ; `syncsave sync` sans Démon tourne dans le processus (verrou pris). Fenêtre de stabilité Eden : 10 s.
- `internal/client/daemon/conflicts.go`, `sync.go` -- lecture seule : `Resolve` refuse `unsent_version` si une Version locale attend ; `Restore` refuse `conflict_open` ; une écriture pendant que l'émulateur tourne rend `state: behind`, `cause: emulator_running`, `pending_write` et s'écrit à la fermeture (l. ~1015, ~1614) : E04-REQ-53 ne demande aucun changement du Démon.

## Tasks & Acceptance

**Execution:**
- [x] `contracts/localapi/localapi-v1.yaml` -- quatre champs facultatifs de `ConflictVersions` -- REQ-41, REQ-43.
- [x] `apps/desktop/src/api/generated/*` (`npm run generate`), `src/api/client.ts`, `src/api/client.test.ts` -- régénérer ; exporter les types ; cas `conflicts`, `resolve`, `later`, `history` (query encodée), `restore` (méthode, chemin, corps) -- REQ-21 tenu.
- [x] `i18n/{en,fr,es}/desktop.json`, `src/i18n/index.ts` (+ `i18n.test.ts`) -- clés de Design Notes ; reprise des `conflict.*` de `landing.json` -- INV-13.
- [x] `src/model/conflicts.ts` (+ `conflicts.test.ts`) -- ordre des cartes, lignes de carte, repères « diffère », formats (durée, taille, dates), origine -- REQ-40 à 43.
- [x] `src/model/history.ts` (+ `history.test.ts`) -- ordre de l'API conservé, « Non reprise » en tête, mémoire des Versions non reprises -- REQ-49, REQ-50.
- [x] `src/components/{VersionCard,Modal,ConflictList,ConflictDialog,GameDetail,RestoreDialog}.tsx`, modifications de `Banners`, `GameList`, `Toast`, `App.tsx`, `hooks/useDaemon.ts`, `test/fixtures.ts`, `styles.css` -- écrans et flux -- REQ-38 à 53.
- [x] `src/conflicts.test.tsx` -- tests de composants : chaque ligne de la matrice sauf l'e2e, dont un parcours au clavier (Tab, flèches, Entrée, Échap) et REQ-53.
- [x] `e2e/harness.ts`, `e2e/conflicts.spec.ts` -- second Appareil, Conflit né d'un envoi, Plus tard, Échap, choix, « Non reprise », restauration -- REQ-45, 46, 48, 50, 51, 52. Écrit et relu ligne à ligne, listé par `playwright test --list` ; jamais lancé sur ce poste (CI seulement).

**Acceptance Criteria:**
- E04-REQ-39: WHILE several Conflicts are open, the application shall offer no control that decides or postpones more than one Conflict.
- E04-REQ-44: WHEN a conflict or restore dialog opens, the application shall focus the dialog itself, and no button shall be focused or activated by Enter.
- E04-REQ-48: WHEN a Conflict appears while the window is open, the application shall show a toast and the banner without opening any dialog.
- Story: WHEN a dialog is open, the application shall open no second dialog, and Escape shall close the open one (worth « Plus tard » for a Conflict, « Annuler » for a restoration).
- Story: WHEN `npm run generate` runs on the committed contract, the generated files shall be byte-identical to the committed ones.

## Implementation Notes

- **Contrat et client.** Quatre champs facultatifs en fin de `ConflictVersions` (`saved_at`, `clock_doubtful`, `files_changed`, `files_total`), rien d'autre ; `npm run generate` ne change que `schema.ts` (+28 lignes) et une seconde génération ne change plus rien ; `operations.ts` et `local-api-routes.json` sont inchangés (aucune route). `client.ts` exporte les types de Conflit, d'historique, de résolution et de restauration ; `client.test.ts` couvre `restore` avec son corps complet, `later({ref})` et, par le transport navigateur, les corps et la query encodée de l'historique.
- **Catalogue.** Les clés de Design Notes sont dans les trois `desktop.json`, mêmes arguments ; `src/i18n/index.ts` reprend les `conflict.*` de `landing.json` (`pageConflictMessages`) sans les redéfinir. Vérifié hors Go par un script qui rejoue les règles de `i18n_test.go` (une clé par fichier, mêmes clés et arguments, mots de marque, vouvoiement FR, tutoiement ES) : aucun écart. `i18n.test.ts` lit désormais aussi les clés `conflict.*` et `restore.*` du code et les clés construites à l'exécution (codes d'erreur, libellés de ligne).
- **Modèles.** `model/conflicts.ts` : `orderCards` (cet Appareil d'abord, puis l'ordre de l'API, jamais une date), `buildCards` (origine, six lignes, valeurs inconnues écrites, avertissement d'horloge, repère « diffère »), formats (durée, taille base 1024, dates absolues `Intl.DateTimeFormat`), `laterRef`, `statusConflictKeys`, `newConflictKeys`, clés d'erreur. `model/history.ts` : `historyItems` (ordre de l'API, Versions non reprises remontées), mémoire `syncsave.not_taken` à lecture tolérante, `restoreBlocked`, `restoreToast`. `GameRow.saves` porte les Sauvegardes à clé et l'adaptateur de leur première Liaison.
- **Démon (hook).** `useDaemon` garde le sondage du statut tel quel et lit `GET /v1/conflicts` seulement au premier statut, quand l'ensemble des clés en conflit du statut change, à l'ouverture de la liste et après un choix ou un report (une requête à la fois, une relance si on la redemande entre-temps). Une clé qui entre en conflit après le premier statut donne le toast `desktop.toast.conflict_new`, sans modale. Nouvelles actions `later`, `resolve`, `history`, `restore`, `notify`, `loadConflicts`. Le toast devient `{ id, messageKey, args?, problemId?, tone? }` : un échec garde son entrée de Problèmes (`problemId`), une information n'en a pas et n'est pas rouge.
- **Écrans.** Bandeau « À trancher » avec « Voir » ; liste ECR-19 (une entrée, une seule action « Trancher ») ; modale ECR-18 (cartes `<label>` autour d'un radio non coché, flèches gérées à la main, Entrée ne tranche rien, « Reprendre cette version » inactif sans sélection ou hors ligne, erreurs en `role="alert"`) ; détail ECR-17 (nom du jeu en bouton, sauf la ligne sans clé ; un `GET /v1/history` par Sauvegarde, relu après une restauration) ; modale ECR-20. `Modal` focalise le conteneur, boucle Tab (un arrêt par groupe radio), Échap appelle `onEscape`, rend le focus à l'origine. `App` tient un seul état `modal` et n'en ouvre un que si aucun n'est ouvert ; l'action `conflicts` du menu ouvre la liste.
- **Tests.** `conflicts.test.tsx` (37 cas) couvre chaque ligne de la matrice hors e2e, dont le parcours clavier et REQ-53 ; `conflicts.test.ts` et `history.test.ts` couvrent les modèles. `FakeTransport` répond aux cinq routes ; quand `conflicts` est nul, il dérive une entrée par Sauvegarde en conflit du statut, pour que les tests 4.4 gardent leur compte. Vitest : 209 tests verts.
- **E2E.** `harness.ts` garde `player_id`, ajoute `addDevice` (second Appareil du même joueur, état et dossier Eden à part, même contenu que A), `editDeviceSave`, `syncDevice`, et lit les `conflict.*` de `landing.json` ; `conflicts.spec.ts` suit le scénario de Design Notes. Le test 4.4 ne contrôle plus que les toasts porteurs d'un problème.
- **[HYPOTHÈSE : une valeur inconnue ne compte jamais comme une différence ; le repère « diffère » ne se pose que si deux cartes montrent des valeurs connues différentes.]** À confirmer par l'utilisateur.
- **[HYPOTHÈSE : textes des clés absentes d'EXPERIENCE rédigés ici (libellés de ligne, valeurs inconnues, erreurs, historique, toasts), dont la durée FR « {hours} h {minutes} » avec minutes sur deux chiffres et « l'autre appareil » / « another device » / « otro dispositivo » pour un Appareil sans nom.]** À relire par l'utilisateur.
- **[HYPOTHÈSE : pas d'attribut `inert` sur le fond pendant une modale ; `aria-modal`, le fond assombri qui prend les clics et la boucle de Tab suffisent, et `inert` aurait pu empêcher le retour du focus à la fermeture.]**
- Risques : l'e2e et les tests Rust n'ont pas tourné ici (Defender) ; les quatre nouveaux champs ne sont remplis ni par le Service ni par le Démon (la carte affiche « inconnu » jusque-là) ; la mémoire « Non reprise » est locale à la fenêtre (hypothèse du plan) ; l'e2e suppose, comme le test 4.4, que l'état « À envoyer » reste visible avant « Synchroniser maintenant ».

## Plan Change Log

- Clés de valeur renommées : `desktop.card.saved_on` ({date}) et `desktop.card.files_changed` ({changed}, {total}) au lieu de `desktop.card.saved` et `desktop.card.files`, qui restent les libellés de ligne (une clé ne peut pas porter deux textes).
- `src/api/boundary.test.ts` : l'exception du nom de produit admet aussi la clé de stockage `syncsave.not_taken` (comme `syncsave.lang`), imposée par Design Notes.
- `e2e/desktop.spec.ts` : la boucle « un toast a son entrée de Problèmes » ne lit que les toasts `[data-problem]`, puisqu'un toast d'information n'a plus d'entrée.
- `restoreToast` ne retient l'item `emulator_running` que pour la clé restaurée (ou un item sans clé).

### 2026-12-09 — Revue (passe 1, correctifs appliqués par le parent)
- Déclencheurs : constats de la revue Quick (convention `device_` de l'arch-spine, report en échec rangé comme une synchro en échec, modales fermables pendant leur requête, deux comptes de Conflits, « Pas encore envoyée » traité comme inconnu).
- Amendé (hors `<intent-contract>`) : le champ `saved_at` du Code Map devient `device_saved_at` (arch-spine, « Dates dans l'API ») ; un report en échec ne crée plus d'entrée de Problèmes (le Conflit reste dans « À trancher », trace durable) et un 404 du report est silencieux ; l'état global prend le compte du bandeau.
- État connu mauvais évité : faux échec de synchro après un report, Échap qui reporte un Conflit en cours de résolution, Annuler qui n'annule pas une restauration déjà partie, en-tête « Tout est à jour » sous un bandeau « 1 sauvegarde à trancher ».
- KEEP : tout le reste du code, des tests et de l'e2e de l'implémentation ; correctifs appliqués en delta, sans réécriture.

### 2026-12-09 — Fusion avec la revue de suivi de la story 4.4
- Déclencheur : fusion de la 4.2 dans `main` après la revue de suivi de la 4.4 (sondage adaptatif, noms des jeux, `isSettled` et `errorSeq`, `withActiveProblem`, `daemon_timeout` sans toast, état `loading`, focus clavier) ; conflits dans `App.tsx`, `hooks/useDaemon.ts`, `model/games.ts`, `model/global.ts` et `test/fixtures.ts`.
- Résolu en gardant les deux côtés : en-tête de `useDaemon.ts` « 2 s visible, 30 s cachée, plus lent quand le Démon répond lentement » ; `DaemonView` porte `names` et l'état des Conflits ; `buildRows(status, t, lang, names)` remplit aussi `saves` ; `globalState` garde l'état `loading` avant le premier statut puis prend le compte du bandeau ; l'onglet Jeux garde `ref={gamesTab}` et vaut `page` sur la liste comme sur le détail d'un jeu.
- Une seule signature de `pushToast`, la forme objet de la 4.2 ; l'échec de `POST /v1/sync` ne pousse aucun toast pour `daemon_timeout`. `withActiveProblem` ne filtre plus que les toasts qui portent un `problemId` : un toast d'information (nouveau Conflit, choix fait, restauration, report en échec) reste son temps.
- Jamais deux requêtes en vol : après un statut, le sondage lit `GET /v1/games` (si l'ensemble des jeux a changé) puis `GET /v1/conflicts` (si les Sauvegardes en conflit ont changé), l'un après l'autre, sous le même verrou que le statut. Une lecture des Conflits demandée par une décision pendant un sondage est faite par ce sondage à sa fin ; un sondage attend la lecture des Conflits déjà partie.
- Le nom connu du jeu (`view.names`) remplace « Jeu {title_id} » dans le toast « nouveau Conflit », les lignes, le détail d'un jeu, la liste « À trancher » et le titre de la modale (`gameLabel`) ; « Jeu {title_id} » reste quand le Démon ne connaît pas le nom.
- Tests ajoutés : nom connu dans le toast, la liste et la modale ; ordre statut → jeux → Conflits sans requête simultanée ; toast d'information gardé par `withActiveProblem`. Aucun test existant modifié.
- KEEP : INV-4 et INV-5 (aucune carte présélectionnée ni recommandée), INV-16 (historique dans l'ordre de l'API), une seule modale à la fois.

## Review Triage Log

### 2026-12-09 — Review pass
- verdicts: 10 findings — high 0, medium 7, low 3, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` Modales de Conflit et de restauration fermables pendant leur requête : Échap après « Reprendre cette version » envoyait un report concurrent (faux toast d'échec), Annuler n'arrêtait pas une restauration déjà partie (E04-REQ-51, INV-18) — `ConflictDialog` et `RestoreDialog` : « Plus tard », « Annuler » et Échap inactifs tant que `busy`.
  - `[medium]` `[patch]` Un report en échec écrivait `requestError` : entrée « La synchro n'a pas pu se faire » dont « Réessayer » lançait `POST /v1/sync`, état global en échec jusqu'à la synchro suivante — `useDaemon.later` : plus d'entrée de Problèmes ; toast d'information `desktop.toast.later_failed` reformulé (« La sauvegarde reste dans les sauvegardes à trancher ») ; test remplacé.
  - `[low]` `[patch]` Après un refus `conflict_closed`, la modale ne se fermait qu'en reportant un Conflit disparu (404 → faux échec) — un 404 du report n'affiche plus rien ; test « says nothing when the Conflict was closed before its postponement ».
  - `[medium]` `[patch]` Deux comptes de Conflits sur le même écran (bandeau par `/v1/conflicts`, ligne d'état et menu par les lignes du statut) — `GlobalInput.conflicts` facultatif, `App` passe le compte du bandeau ; test dans `global.test.ts`.
  - `[medium]` `[patch]` `saved_at` enfreignait la convention « Dates dans l'API » de l'arch-spine (date d'Appareil préfixée `device_`) — renommé `device_saved_at` dans le contrat, le client régénéré, le modèle et les tests.
  - `[medium]` `[patch]` + `[defer]` E04-REQ-41/43 pas tenus de bout en bout : le Démon n'émet pas les quatre champs et la description du contrat ne citait que le Service — description corrigée (« until the Service and the Daemon carry it ») ; chemin des données reporté (liste `deferred`, `[HYPOTHÈSE]` soumise à l'utilisateur).
  - `[medium]` `[patch]` « Pas encore envoyée » (`received_at: null`) rangé comme valeur inconnue, jamais marqué « diffère » face à une Version envoyée (E04-REQ-42) — ligne `upload` connue ; test « marks "not sent yet" against a sent Version as a difference ».
  - `[medium]` `[defer]` E04-REQ-53 sans e2e d'émulateur simulé — reporté (liste `deferred`) ; le Démon tient déjà l'écriture à la fermeture, un test de composant couvre l'annonce.
  - `[low]` `[reject]` Pluriels « 1 fichiers sur 25 » et « 1 octets » — `files_changed` n'est encore rempli par personne et une archive d'un octet n'existe pas en pratique ; le correctif demande des clés `_one/_other` et un argument `n` dans trois langues.
  - `[low]` `[patch]` Même `conflict_id` pour tous les Conflits de test (clés React en double, report vers le mauvais Conflit indétectable) — `conflictIdOf(titleId)` dans `fixtures.ts`.

## Design Notes

**Contraintes d'exécution.** Defender : ne lancer ni `go test`, ni `go run`, ni `cargo`, ni binaire construit. Permis : `npm ci`, `npm run generate|typecheck|lint|test|build`, `gofmt`, `go vet`, `go build`. L'e2e ne tourne qu'en CI : l'écrire complet et le relire ligne à ligne. Toute écriture contenant des `\` passe par Edit/Write. Ne pas commiter, ne rien pousser. Ne toucher `src-tauri` et `ci.yml` que si indispensable (construction 4.1 en parallèle) : rien n'y est attendu, le job `desktop` lance déjà `npm run e2e` sur tout `e2e/`. Budget : environ 35 minutes ; ordre si le temps manque : contrat + client → modèles + tests → composants + tests → e2e.

**Données.** `GET /v1/conflicts` lit le Service : le recharger seulement (1) après le premier statut, (2) quand l'ensemble des clés de Sauvegarde en conflit du statut change (`save.conflict` ou une Liaison `conflict`), (3) à l'ouverture de la liste, (4) après `resolve`/`later`. Bandeau : `n` = nombre d'entrées de la dernière réponse de `/v1/conflicts` si elle existe, sinon `conflictCount(rows)` ; ligne masquée à 0. Toast REQ-48 : quand une clé passe en conflit entre deux statuts (pas au premier statut), `desktop.toast.conflict_new` avec le nom du jeu de la ligne ; jamais d'ouverture de modale automatique.

**Cartes (`model/conflicts.ts`).** `orderCards(versions)` : Versions `this_device` d'abord, puis les autres, chaque groupe dans l'ordre de l'API (tri stable, jamais par date ni taille). Origine : `this_device` → `conflict.this_device`, ou `desktop.card.emulator_here` ({emulator}) si toutes les cartes sont `this_device` (même PC, deux émulateurs) ; sinon `conflict.from_device` ({device} = `device_name`) ou `desktop.card.other_device`. Lignes, dans cet ordre (EXPERIENCE, carte de version) : `emulator` (nom d'affichage pris des Liaisons du statut pour `adapter`, sinon l'identifiant, sinon `desktop.card.emulator_unknown`) ; `session` (`conflict.session` avec `desktop.duration.hours_minutes` {hours}{minutes} / `desktop.duration.minutes` {minutes} / `desktop.duration.under_minute`, ou `desktop.card.session_unknown`) ; `upload` (`desktop.card.sent` {date} de `received_at`, ou `desktop.card.not_sent`) ; `saved` (`desktop.card.saved` {date} de `device_saved_at`, ou `desktop.card.saved_unknown`, + `conflict.clock_warning` si `clock_doubtful`) ; `size` (`desktop.size.bytes|kb|mb` {value}, base 1024, une décimale au-delà du Ko, ou `desktop.card.size_unknown`) ; `files` (`desktop.card.files` {changed}{total} ou `desktop.card.files_unknown`). Dates : `Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short' })`, absolues (pas de « hier » calculé avec l'horloge de l'Appareil). `differs(row)` = valeurs affichées non toutes égales entre les cartes du Conflit ; repère texte `desktop.card.differs` (pas seulement une couleur). Historique : mêmes lignes en carte compacte (origine, session, envoi, taille).

**Modale (`Modal.tsx`).** `role="dialog"`, `aria-modal="true"`, `aria-labelledby`, `tabIndex={-1}` et focus sur le conteneur à l'ouverture, Tab bouclé dans la modale, Échap → `onEscape`, fond assombri, focus rendu à l'élément d'origine à la fermeture. `App` tient un seul état `modal`, ce qui interdit une seconde modale.

**Conflit (`ConflictDialog.tsx`).** Titre `conflict.title` ({game}), `conflict.body`, cartes = `<label class="version-card">` contenant un `<input type="radio" name="conflict-version">` non coché au départ (Tab atteint le groupe sans rien cocher ; flèches et clic cochent), `conflict.reassure`, boutons « Plus tard » (`conflict.later`, secondaire) et « Reprendre cette version » (`conflict.continue`, primaire, `disabled` tant que rien n'est coché ou si `offline`). Carte cochée : bordure `--accent`, fond `--accent-dim` ; focus visible sur la carte (`:has(input:focus-visible)`). Plus tard/Échap : `later({ ref: conflict_id })` si `known_here` et `conflict_id`, sinon `later({ ref: version_id })` de la carte `this_device` si `known_here`, sinon aucun appel ; puis fermeture et rechargement de `/v1/conflicts`. Reprendre : `resolve({ version: version_id })` ; succès → fermeture, toast `conflict.done` ({device} = `device_name` de la carte choisie, ou `desktop.card.this_device_name` pour une carte `this_device` sans nom), mémoire « Non reprise » = les autres `version_id` du Conflit pour sa clé, rechargements ; échec → `desktop.conflict.error.<code>` (`unsent_version`, `conflict_closed`, `service_unreachable`, sinon `desktop.conflict.error.generic`) en `role="alert"` dans la modale.

**Liste (`ConflictList.tsx`, ECR-19).** Titre `desktop.conflicts.title`, `conflict.reassure`, une entrée par Conflit : nom du jeu (`desktop.games.unnamed` {title_id} de sa clé), `desktop.conflicts.postponed` si `postponed`, bouton « Trancher » (`desktop.action.decide`). Bouton Retour. Vide : `desktop.conflicts.empty`. Erreur de chargement : `desktop.conflicts.error` + « Réessayer ».

**Historique (`model/history.ts`, `GameDetail.tsx`, ECR-17).** Clic sur le nom d'un jeu → écran détail : nom, émulateurs, pastille d'état, puis par `saves[i]` de la ligne un appel `history({ adapter, title_id })` et la liste. Ordre : ordre de l'API ; les Versions de la mémoire « Non reprise » de cette clé, non Tête, remontées en tête (ordre de l'API entre elles) avec l'étiquette `desktop.history.not_taken`. Tête : étiquette `desktop.history.current`, sans bouton. `in_open_conflict` sur une Version : boutons de restauration inactifs et `desktop.history.conflict_first`. Autres : bouton « Reprendre cette version » (`conflict.continue`) → modale de restauration. Mémoire « Non reprise » : `localStorage['syncsave.not_taken']` = `{ "<system>/<TITLE>/<format_family>/<slot>": [version_id…] }`, remplacée à chaque choix pour la clé, lecture tolérante (JSON invalide = vide) `[HYPOTHÈSE : le Service ne garde pas le perdant d'un Conflit tranché ; l'application le retient en stockage local de la vue, un Conflit tranché par la ligne de commande ou sur un autre appareil n'a pas l'étiquette]`.

**Restauration (`RestoreDialog.tsx`, ECR-20).** `restore.confirm` ({date} de `received_at`, sinon `desktop.card.date_unknown`), carte de la Version, « Reprendre cette version » (primaire) et « Annuler » (secondaire), aucun bouton focalisé. Confirmer → `restore({ adapter, title_id, version })` ; succès → fermeture, historique relu, toast : `desktop.restore.on_close` ({emulator}) si un item de `sync.items` a `cause: emulator_running`, sinon `desktop.restore.kept_in_conflict` si `head` ≠ `version_id`, sinon `desktop.restore.done` ({date}) ; échec → `desktop.restore.error.<code>` (`conflict_open`, `version_gone`, `service_unreachable`, sinon `generic`) dans la modale.

**Clés** (EXPERIENCE quand le texte y est ; arguments en anglais dans les trois langues) : `conflict.clock_warning`, `conflict.continue`, `conflict.later`, `conflict.done` ({device}), `restore.confirm` ({date}) ; `desktop.action.decide|cancel` ; `desktop.conflicts.title|empty|error|postponed` ; `desktop.conflict.offline`, `desktop.conflict.error.unsent_version|conflict_closed|service_unreachable|generic` ; `desktop.card.emulator|session|upload|saved|size|files` (libellés de ligne), `desktop.card.differs`, `desktop.card.this_device_name`, `desktop.card.other_device`, `desktop.card.emulator_here` ({emulator}), `desktop.card.emulator_unknown|session_unknown|saved_unknown|size_unknown|files_unknown|date_unknown`, `desktop.card.not_sent`, `desktop.card.sent` ({date}), `desktop.card.saved` ({date}), `desktop.card.files` ({changed}, {total}) ; `desktop.duration.hours_minutes` ({hours}, {minutes}), `desktop.duration.minutes` ({minutes}), `desktop.duration.under_minute` ; `desktop.size.bytes|kb|mb` ({value}) ; `desktop.history.title|loading|empty|offline|error|current|not_taken|conflict_first` ; `desktop.restore.done` ({date}), `desktop.restore.on_close` ({emulator}), `desktop.restore.kept_in_conflict`, `desktop.restore.error.conflict_open|version_gone|service_unreachable|generic` ; `desktop.toast.conflict_new` ({game}), `desktop.toast.later_failed`. Textes : `desktop.toast.conflict_new` FR « Deux versions de {game}. Les deux sont à l'abri : choisissez quand vous voulez dans « À trancher ». » ; `desktop.restore.on_close` FR « La version sera reprise à la fermeture de {emulator}. » (PARC-08).

**E2E (`e2e/conflicts.spec.ts`, `test.describe.serial`, mêmes prérequis et `skip` que `desktop.spec.ts`, délai 300 s).** Harnais : `start()` garde `player_id` ; nouvelle méthode `addDevice('E2E Deck')` (`admin enroll --device-name … --player <id>`, dossier d'état et dossier Eden à part, même titre et même contenu que la sauvegarde courante de A, `link`, `enroll`) ; `editDeviceSave()` ; `syncDevice()` = `syncsave sync` avec l'état de B (sans Démon). Scénario : attendre « À jour » sur A ; `addDevice` puis `syncDevice` (contenu identique → À jour, base commune) ; B modifie, attendre 11 s (stabilité), `syncDevice` (B envoie) ; A modifie, attendre « À envoyer », « Synchroniser maintenant » → toast `desktop.toast.conflict_new`, bandeau, `page.locator('[role=dialog]')` à 0 ; « Voir » → liste (1 entrée, aucune autre action que « Trancher ») ; « Trancher » → 2 radios non cochés, bouton inactif, `Enter` → aucune requête `/localapi/v1/resolutions` ; « Plus tard » → `waitForRequest` POST `/localapi/v1/postponements`, modale fermée, entrée toujours listée ; rouvrir, `Escape` → idem ; rouvrir, cocher la carte « Depuis E2E Deck », « Reprendre cette version » → `waitForRequest` POST `/localapi/v1/resolutions`, toast `conflict.done` ; ouvrir le jeu → première carte de l'historique porte « Non reprise » ; « Reprendre cette version » sur la dernière carte (la plus ancienne) → modale `restore.confirm`, le bouton de confirmation n'a pas le focus ; confirmer → POST `/localapi/v1/restorations`, la carte de cette Version porte « Version actuelle ». REQ-53 (émulateur simulé) reste en test de composant `[HYPOTHÈSE : simuler un processus d'émulateur reconnu par le Démon en CI n'est pas fiable ; le Démon tient déjà l'écriture à la fermeture (2.3)]`.

## Verification

**Commands:**
- `cd apps/desktop && npm ci` -- expected: sans erreur, `package-lock.json` inchangé
- `cd apps/desktop && npm run generate && git status --porcelain -- src/api/generated src-tauri/local-api-routes.json` -- expected: seuls les fichiers générés attendus changent (schéma), une seconde génération ne change plus rien
- `cd apps/desktop && npm run typecheck && npm run lint && npm test` -- expected: aucun diagnostic, Vitest vert
- `cd apps/desktop && npx vite build` -- expected: `dist/` produit
- `cd apps/desktop && npx playwright test --list` -- expected: les tests de `conflicts.spec.ts` sont listés (chargement du harnais)
- `gofmt -l $(git ls-files '*.go')`, `go vet ./...`, `GOOS=windows go vet ./...`, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...` -- expected: aucune sortie, aucun diagnostic (aucun `.go` touché)

**Manual checks (if no CLI):**
- Relecture ligne à ligne de `e2e/**` (ne tourne qu'en CI).

## Auto Run Result

Status: in-review

- Résumé : l'application de bureau ouvre, tranche et reporte les Conflits un par un (liste « À trancher », modale à deux cartes égales sans présélection ni bouton par défaut, repère « diffère », avertissement d'horloge), montre l'historique d'un jeu dans l'ordre du Service avec « Non reprise » en tête après un choix, et restaure une Version après confirmation, avec l'annonce de la reprise à la fermeture de l'émulateur. Le contrat local gagne quatre champs facultatifs de la carte ; le Démon, le Service et le moteur ne changent pas. Statut laissé `in-review` à la demande du coordinateur, qui posera `built` après une CI verte.
- Fichiers :
  - `contracts/localapi/localapi-v1.yaml` : `device_saved_at`, `clock_doubtful`, `files_changed`, `files_total` ajoutés à `ConflictVersions` (ajout seul) ;
  - `apps/desktop/src/api/{generated/schema.ts,client.ts,client.test.ts}` : client régénéré, types exportés, cas des cinq opérations ;
  - `apps/desktop/src/model/{conflicts,history}.ts` (+ tests), `games.ts` (`GameRow.saves`), `global.ts` (compte partagé) ;
  - `apps/desktop/src/components/{Modal,VersionCard,ConflictList,ConflictDialog,GameDetail,RestoreDialog}.tsx` (nouveaux), `Banners`, `GameList`, `Toast`, `App.tsx`, `hooks/useDaemon.ts`, `styles.css` ;
  - `apps/desktop/src/{conflicts.test.tsx,test/fixtures.ts,i18n/index.ts,i18n/i18n.test.ts,api/boundary.test.ts}` ;
  - `apps/desktop/e2e/{harness.ts,conflicts.spec.ts,desktop.spec.ts}` : second Appareil du même joueur, scénario du Conflit au bureau ;
  - `i18n/{en,fr,es}/desktop.json` : nouvelles clés, trois langues, mêmes arguments.
- Revue : 10 constats (Quick) ; 8 traités par correctif (6 medium, 2 low ; l'un est aussi reporté pour sa part hors story), 2 reportés (données de la carte côté Service et Démon ; e2e de E04-REQ-53), 1 rejeté (pluriels « 1 fichiers », « 1 octets » : champs encore jamais remplis, archive d'un octet irréaliste).
- Revue de suivi recommandée : oui. Correctifs appliqués, par entrée : 0 high, 6 medium, 2 low. Risque non vérifié : l'e2e `conflicts.spec.ts` (second Appareil, Conflit né d'un envoi, report, choix, « Non reprise », restauration) n'a jamais tourné ; la première CI `desktop` est sa vraie vérification, avec les correctifs des modales (`busy`).
- Vérifications : `npm ci` sans changement du lock ; `npm run generate` puis seconde génération identique (seul `schema.ts` diffère de la base) ; `npm run typecheck` et `npm run lint` sans diagnostic ; Vitest 12 fichiers, 212 tests verts ; `vite build` ; `playwright test --list` liste `conflicts.spec.ts` ; `gofmt -l cmd internal i18n contracts` vide ; `go vet ./...` et `GOOS=windows go vet ./...` sans diagnostic ; `go mod tidy -diff` vide ; `CGO_ENABLED=0 go build ./...`. Aucun `.go` touché. Non lancés ici (Defender) : `go test` (dont le test `i18n` des trois langues, rejoué par un script node), `cargo test`, e2e Chromium.
- Risques résiduels : les quatre champs de la carte restent « inconnus » tant que le Service et le Démon ne les portent pas ; « Non reprise » est retenu par la fenêtre seule (stockage local), pas pour un Conflit tranché en ligne de commande ou ailleurs ; l'e2e suppose que l'état « À envoyer » reste visible avant « Synchroniser maintenant » et que le Service garde la Version perdante dans l'historique ; les textes absents d'EXPERIENCE sont à relire.
