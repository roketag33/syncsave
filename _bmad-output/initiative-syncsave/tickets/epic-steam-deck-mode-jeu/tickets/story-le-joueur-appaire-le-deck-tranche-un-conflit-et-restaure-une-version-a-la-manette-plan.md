---
title: "Story 5.2 — Le joueur appaire le Deck, tranche un conflit et restaure une version à la manette"
type: feature
ticket: '2'
created: '2026-12-10'
status: built
baseline_revision: 'eee77776c995c5f86fde70d7d61853b5e7dd4731'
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
  - _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/tickets/story-le-joueur-appaire-le-deck-tranche-un-conflit-et-restaure-une-version-a-la-manette.md
  - _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/tickets/story-un-jeu-lance-en-mode-jeu-demarre-sur-la-derniere-version-et-l-envoie-apres-la-sortie-plan.md
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E05-REQ-33, E05-REQ-34, E05-REQ-35, E05-REQ-36, E05-REQ-37, E05-REQ-38, E05-REQ-39, E05-REQ-40, E05-REQ-41, E05-REQ-42, E05-REQ-43, E05-REQ-44, E05-REQ-45, E05-REQ-46, E05-REQ-47, E05-REQ-48, E05-REQ-49, E05-REQ-50, E05-REQ-51, E05-REQ-52, E05-REQ-53, E05-REQ-54, E05-REQ-55, E05-REQ-56, E05-REQ-57, E05-REQ-58, E05-REQ-59, E05-REQ-60, E05-REQ-61 ; INV-5, INV-7, INV-9, INV-13, INV-16, INV-18, INV-20 ; OKR-5

**Problem:** Le plugin Decky de la 5.1 n'a ni panneau, ni appairage, ni modale de conflit, ni historique : en mode Jeu, le joueur ne voit pas l'état de ses jeux, ne peut pas relier le Deck sans clavier, et un Conflit trouvé à la porte part toujours sur la version du Deck sans lui laisser le choix.

**Approach:** Tout passe par les opérations existantes de l'API locale (aucun contrat ni Démon à changer) : le backend Python ajoute des mandataires (`status`, `conflicts`, `resolve`, `later`, `history`, `restore`, `account`, `join`, `pair`, `setup/launch`) ; le frontend ajoute des modèles TypeScript purs et testables (panneau, navigation à deux niveaux, appairage, cartes de conflit, maintien de A, historique) et de minces composants React `@decky/ui` ; la porte de la 5.1 ouvre la modale de conflit avant le jeu.

## Boundaries & Constraints

**Always:** INV-5 (deux cartes de même poids, aucune présélection, aucun badge « recommandée »/« plus récente ») ; INV-7 (choix et restauration uniquement par `resolve`/`later`/`restore` de l'API locale, qui archivent avant d'écrire ; le plugin n'écrit rien) ; INV-9 (une Sauvegarde `failed` montre sa cause dans le panneau ; tout échec d'opération donne un message) ; INV-13 (chaque texte en en/fr/es, vous en fr, tú en es, clés alignées) ; INV-16 (aucun tri par la date de l'appareil ; historique et Conflits dans l'ordre rendu par l'API, donc celui du Service ; durées en horloge monotone) ; INV-18 (B dans la modale lance le jeu sur la version du Deck et le Conflit reste ouvert, `later` ne le ferme pas) ; INV-20 (appairage par code, aucune saisie de mot de passe). Le jeton de l'API locale ne quitte jamais le backend Python ; aucune réponse au frontend ne le contient. Tout se fait à la manette (D-pad, A, B, X, Y), le tactile n'est jamais requis ; aucun texte sous 16 px. Au plus deux niveaux d'écran sous le panneau ; B remonte d'un niveau. Données synthétiques seulement. Code et commentaires en anglais.

**Never:** changer `contracts/`, le Démon, l'état local ou une migration (aucune n'est nécessaire) ; changer la porte, la sortie ou le rattrapage de la 5.1 au-delà de l'ouverture de la modale de conflit (le plafond de 10 s et l'interdiction de `prepare` après le démarrage restent) ; une action groupée sur les Conflits ; un bouton par défaut dans une modale de conflit ou de restauration ; une modale par-dessus une modale ; l'écran de licence, l'achat, l'espace compte (5.3) ; saisir une clé de licence ; renommer ou retirer un appareil ; lancer localement `go test`, `go run` ou un binaire compilé.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E05-REQ-33, E05-REQ-34, E05-REQ-35, E05-REQ-38, INV-9 | panneau | faux backend : 7 Sauvegardes dont une `failed` (`cause: write_error`) | état global icône + mot ; 5 récents ; « Tous les jeux » liste les 7 ; la ligne `failed` montre le texte de sa cause | `status` injoignable → message `decky.toast.daemon_unreachable` dans le panneau, aucun crash |
| E05-REQ-36 | synchroniser | X dans le panneau, ou A sur « Synchroniser maintenant » | un seul appel `sync` (pas de second pendant qu'il tourne) | échec → message d'échec |
| E05-REQ-37 | à trancher | 2 Conflits, puis 0 | entrée « À trancher (2) », puis absente | — |
| E05-REQ-39, E05-REQ-40 | navigation | panneau → Tous les jeux → Historique, puis B, B | profondeur ≤ 2 ; retour au panneau ; une troisième poussée est refusée | B au panneau : rien |
| E05-REQ-41, E05-REQ-42 | manette seule, taille | parcours complet par événements de manette seuls ; table des tailles de police | chaque action atteinte ; toutes les tailles ≥ 16 px | — |
| E05-REQ-43, E05-REQ-44, E05-REQ-45 | sans compte | `status.enrolled` faux | deux choix seulement, focus sur « rejoindre » ; rejoindre → `startJoin` (`device_type: steam_deck`) et code `XXXX-XXXX`, sondage `joinStatus` toutes les 1 s, nouveau code affiché s'il change ; commencer → `createAccount` sans saisie | `too_many_accounts` ou injoignable → message, retour aux deux choix ; B pendant le code → `cancelJoin` |
| E05-REQ-46 | code d'un autre appareil | Deck relié, code saisi au clavier Steam (« ab cd-2345 ») | `pair` reçoit le texte tel quel ; succès → nom de l'appareil affiché | `pairing_code_invalid/expired/used`, `too_many_code_attempts`, `too_many_pairings` → texte propre à chacun |
| E05-REQ-47 | déjà relié | `status.enrolled` vrai | aucun écran d'appairage ; « Appareil et compte » propose seulement « ajouter un appareil » | — |
| E05-REQ-48 à E05-REQ-52, INV-5 | conflit à la porte | `prepare` rend un item `conflict`, `conflicts` rend l'entrée, une version `clock_doubtful` | modale avant `run` ; deux cartes, aucune sélectionnée ; six lignes (origine, émulateur, dernière session, envoi, date de l'appareil, taille) ; `conflict.clock_warning` à côté de la date ; `conflict.reassure` | `conflicts` en échec → pas de modale, jeu lancé sur la version du Deck, Conflit ouvert |
| E05-REQ-53, E05-REQ-56, INV-7 | maintien de A | A tenu 800 ms sur la carte de l'autre appareil | `resolve({version})` de cette version ; toast `conflict.done` avec son appareil ; puis jeu lancé | `resolve` en échec → message, jeu lancé sur la version du Deck, Conflit ouvert |
| E05-REQ-54 | relâché tôt | A relâché à 500 ms (horloge simulée) | aucun `resolve` ; jauge remise à zéro | — |
| E05-REQ-55, INV-18 | plus tard | B dans la modale | `later({ref})` puis jeu lancé ; aucun `resolve` | `later` en échec → jeu lancé quand même |
| E05-REQ-57 | plusieurs | 3 Conflits pour le jeu (porte) ou dans « À trancher » | un Conflit par écran, le suivant après choix/B ; aucune action « tout » | — |
| E05-REQ-58 | appui simple | réglage activé, appui bref sur A | version choisie au premier appui | réglage persisté côté plugin |
| E05-REQ-59, INV-16 | historique | 3 Versions dont `device_saved_at` est dans le désordre | ordre de la réponse `history` conservé, jamais trié par date | `history` en échec → message |
| E05-REQ-60, INV-7 | restauration | A tenu 800 ms sur une Version non Tête | `restore({adapter,title_id,version})` ; liste relue | `conflict_open`, `version_gone` → message ; Tête : rien à restaurer |
| E05-REQ-61, OKR-5 | première ouverture | plugin chargé, `enrolled` faux | `POST /v1/setup/launch` une fois par chargement ; le Démon mesure la première synchro (déjà construit, E04) | échec ignoré en silence |
| E05-REQ-20 | mode de repli | faux Steam sans `CancelGameAction` ; `finish` ou `prepare` rend un conflit | modale de conflit à la sortie (B = fermer, Conflit ouvert) au lieu du seul toast | — |

</intent-contract>

## Code Map

- `apps/decky/src/controller.ts` -- porte 5.1 : `gate()` (l.~205), `run` : après `prepare`, `hasState(prepared,'conflict')` ne fait que noter `session.conflict` ; c'est là qu'il faut ouvrir la modale avant `startGame()`. `end()`/`toastFinish()` : sortie, toast de conflit (mode de repli → modale). `Screen` est le port d'affichage (à étendre d'un `showConflicts`). Ne pas toucher au plafond ni à la règle « pas de prepare après le démarrage ».
- `apps/decky/src/backend.ts` -- port `Backend`, `createBackend(callable)`, `guarded`, `Outcome` : ajouter les nouvelles opérations sur le même modèle.
- `apps/decky/src/testing.ts` -- `FakeBackend`, `FakeSteam`, `FakeScreen`, `deferred`, `globalTimers` : à étendre.
- `apps/decky/src/i18n.ts` -- catalogue : n'importe que `product.name`, `gate.*` de `console.json` et `decky.json`. Ajouter, par le même filtrage, les clés réutilisées : `state.*`, `conflict.*` (`clock_warning`, `continue`, `later`, `done`) et `restore.confirm` de `desktop.json` ; `conflict.title/body/reassure/this_device/from_device/session` de `landing.json` ; `account.join`, `account.start`, `pairing.show` de `console.json` ; `account.no_password` d'`account.json`. Une clé ne vit que dans un fichier par langue (`i18n/i18n.go` `Check`) : ne jamais les recopier dans `decky.json`.
- `apps/decky/src/index.tsx` -- `definePlugin` : `content` est aujourd'hui un simple `<div>` ; y monter le panneau.
- `apps/decky/main.py`, `apps/decky/py_modules/syncsave_decky/localapi.py` (`request`, délais, `{ok,result}|{ok,code}`), `apps/decky/tests/support.py` (faux Démon HTTP), `tests/test_localapi.py`, `tests/test_main.py` -- mandataires à ajouter, même forme.
- `contracts/localapi/localapi-v1.yaml` (lecture seule) -- `GET /v1/status` `StatusResult` (`enrolled`, `saves[].bindings[] {adapter, display_name?, state, cause?}`, `saves[].key {system,title_id,format_family,slot}`, `saves[].conflict?`, `sessions`, `offline?`) ; `GET /v1/conflicts` `{conflicts, offline}`, `ConflictEntry {key, conflict_id, postponed, known_here, versions[]}`, `ConflictVersions {version_id, this_device, adapter, device_name, session_duration_ms, received_at, size_bytes, device_saved_at?, clock_doubtful?}` ; `POST /v1/resolutions {version}` ; `POST /v1/postponements {ref?}` ; `GET /v1/history?adapter=&title_id=` (le plus récent reçu d'abord, `head`, `in_open_conflict`) ; `POST /v1/restorations {adapter,title_id,version}` ; `POST /v1/account`, `POST|GET|DELETE /v1/join` (`JoinStatus {state none|waiting|linked, pairing_code, expires_in_ms}`) ; `POST /v1/approvals {pairing_code}` → `{device_name, device_type}` ; `POST /v1/setup/launch`. `SyncItem` porte `key`, `adapter`, `conflict_id`.
- `apps/desktop/src/model/conflicts.ts` (`buildCards`, `orderCards` : cet appareil d'abord puis ordre API ; `laterRef`), `model/games.ts` (`pills`, priorité des états), `model/history.ts` (ordre API, `restoreBlocked`), `components/ConflictDialog.tsx`, `components/Onboarding.tsx` (sondage `joinStatus` 1 s), `components/DevicesView.tsx` (`pair`), `App.tsx` l.296-349 (`conflict.done`, `chosenDevice`) -- comportement de référence ; ne pas importer de code du bureau, s'en inspirer.
- `internal/client/console/app.go`, `buttons.go` -- exemple de parcours sans clavier (barre d'aide bouton + action).
- `internal/client/daemon/firstsync.go`, `setup.go:166` `RecordFirstLaunch`, `setup_test.go:48` `TestSetupMeasuresTheFirstSync` -- OKR-5 déjà mesuré en horloge monotone, enregistré une seule fois et seulement sans compte ; rapport seulement avec consentement (INV-19).
- `node_modules/@decky/ui` -- `Focusable`/`DialogButton` acceptent `onButtonDown`/`onButtonUp`/`onOKButton`/`onCancelButton`/`onSecondaryButton`/`onOptionsButton` (`GamepadButton.OK = 1`, `CANCEL = 2`, `SECONDARY = 3` = X, `OPTIONS = 4` = Y) ; `ModalRoot`, `showModal`, `TextField`, `ToggleField`, `PanelSection`, `PanelSectionRow`.

## Tasks & Acceptance

**Execution:**
- [x] `apps/decky/py_modules/syncsave_decky/localapi.py`, `apps/decky/main.py` -- fonctions et appelables `status`, `conflicts`, `resolve(version)`, `later(ref)`, `history(adapter, title_id)` (paramètres encodés en requête), `restore(adapter, title_id, version)`, `create_account()` et `start_join()` (corps `{"device_type": "steam_deck"}`), `join_status()`, `cancel_join()`, `pair(code)`, `mark_first_launch()` ; délais : lectures 5 s, `resolve`/`restore` 120 s, compte/appairage 30 s ; arguments contrôlés (chaînes non vides, sinon `{ok:false, code:"invalid_request"}` sans requête) -- mandataire, le jeton reste en Python.
- [x] `apps/decky/src/backend.ts` -- types (sous-ensemble du contrat) et méthodes correspondantes du port `Backend` et de `createBackend`.
- [x] `apps/decky/src/model/states.ts` -- sept états → clé `state.*` + icône (glyphe texte) ; priorité des états (celle du bureau) ; état global (`failed` > `conflict` > en cours/à envoyer > hors ligne > à jour) avec icône + mot ; texte de cause : clé `decky.cause.<cause>` si connue, sinon `decky.cause.other`.
- [x] `apps/decky/src/model/panel.ts` -- vue du panneau depuis `status` + nombre de Conflits : jeux (une ligne par Sauvegarde : nom = `display_name` sinon `title_id`, état prioritaire, cause), récents ≤ 5, entrée « À trancher (n) » si n > 0.
- [x] `apps/decky/src/model/navigation.ts` -- pile d'écrans : `push` refusé au-delà de 2 niveaux, `back` (B) remonte, ne fait rien au panneau.
- [x] `apps/decky/src/model/hold.ts` -- maintien de A : `press()`, `release()`, progression 0→1 sur 800 ms (horloge injectée), confirmation à 800 ms, relâcher annule ; `simplePress` confirme au premier appui ; touche répétée (`is_repeat`) ignorée.
- [x] `apps/decky/src/model/conflicts.ts` -- cartes : cet appareil d'abord puis ordre API, aucune sélection ; six lignes (origine `conflict.this_device`/`conflict.from_device`, émulateur, `conflict.session` ou `decky.card.session_unknown`, `decky.card.sent` {date}/`decky.card.not_sent`, `decky.card.saved_on` {date} + `conflict.clock_warning` si `clock_doubtful`, ou `decky.card.date_unknown`, taille) ; formats de durée/taille/date localisés par `Intl` ; `laterRef` comme le bureau ; appariement des items `conflict` de `prepare` aux entrées de `conflicts` (par `conflict_id` non vide, sinon par `key` égale champ à champ).
- [x] `apps/decky/src/model/pairing.ts` -- automate : `choices` (focus `join`) → `joining` (code, échéance, sondage 1 s, `none` → choix, `linked` → fini) | `starting` → fini ; `pair(code)` pour un Deck relié ; texte d'erreur par code.
- [x] `apps/decky/src/model/history.ts` -- lignes dans l'ordre de l'API ; Tête marquée `decky.history.current` et non restaurable ; restauration bloquée si une Version est `in_open_conflict` (`decky.history.conflict_first`).
- [x] `apps/decky/src/settings.ts` -- réglage « appui simple » dans un stockage injecté (`localStorage` en vrai, clé `syncsave.decky.simple_press`) ; défaut : maintien.
- [x] `apps/decky/src/styles.ts` -- tailles de police (toutes ≥ 16 px ; code d'appairage 28 px), anneau de focus (`focus-ring-controller` : 4 px #ECEEF2 sur fond #22324F), jauge (`hold-to-confirm` : #8AB4FF sur #2C313A), couleurs d'état (jamais seules : icône + mot).
- [x] `apps/decky/src/controller.ts` -- après un `prepare` qui rend `conflict` avant le plafond : lire `conflicts`, garder ceux du jeu, et si non vide suspendre le plafond, appeler `screen.showConflicts(entries, mode:'gate')` et attendre sa fin avant `startGame()` ; chaque Conflit : choix → `resolve` puis toast `conflict.done` ; B → `later` ; mode de repli et conflit à la sortie : `showConflicts(..., mode:'exit')` au lieu du toast quand des entrées sont trouvées (sinon le toast 5.1) ; l'ouverture de la modale ne passe jamais par-dessus une autre modale (la modale `gate.fetching` est fermée d'abord).
- [x] `apps/decky/src/ui/` (`Panel.tsx`, `ConflictModal.tsx`, `HistoryScreen.tsx`, `AllGames.tsx`, `Pairing.tsx`, `DeviceScreen.tsx`, `HoldGauge.tsx`), `apps/decky/src/index.tsx` -- composants minces sur les modèles ; panneau monté dans `content` ; X = synchroniser ; Y = détails dans la modale `[HYPOTHÈSE : Y bascule l'affichage complet des versions, sans autre action]` ; barre d'aide bouton + action ; « Appareil et compte » : réglage appui simple, saisie du code d'un autre appareil (`TextField`, clavier Steam) ; `markFirstLaunch` au chargement quand `enrolled` est faux.
- [x] `i18n/{en,fr,es}/decky.json` -- nouvelles clés `decky.*` (panneau, global, causes, cartes, historique, appairage, réglage, aide, erreurs), mêmes variables dans les trois langues, vous en fr, tú en es, aucun mot interdit.
- [x] `apps/decky/src/*.test.ts`, `apps/decky/src/model/*.test.ts`, `apps/decky/tests/test_localapi.py`, `tests/test_main.py` -- une épreuve par ligne de la matrice (faux backend, faux Steam, horloge simulée ; faux Démon HTTP pour chaque mandataire, jeton jamais dans une réponse) ; test d'alignement des clés `decky.*` en/fr/es et de présence de chaque clé utilisée par le code.
- [x] `internal/client/daemon/setup_test.go` -- `TestE05REQ61FirstSyncNinetySecondsAfterThePlugin` : même schéma que `TestSetupMeasuresTheFirstSync`, première ouverture puis compte puis synchro 90 s plus tard sur l'horloge simulée → 90 000 ms ; aucun appel au relais sans accord (non exécuté localement, CI).

**Acceptance Criteria:**
- E05-REQ-41: WHEN le parcours appairage → conflit → historique est joué dans les tests par des événements de manette seuls, the system shall atteindre chaque action sans événement tactile.
- E05-REQ-42: The plugin shall ne déclarer aucune taille de police sous 16 px.
- INV-13: WHEN `i18n` est contrôlé, the system shall trouver chaque clé `decky.*` en en, fr et es avec les mêmes variables.
- Story: The plugin shall n'exposer le jeton de l'API locale dans aucune réponse du backend au frontend.
- Story: The plugin shall afficher chaque état par son libellé traduit et son icône, pour les sept codes d'état.

## Implementation Notes

- Port d'affichage : `Screen.showConflicts(flow)` reçoit un `ConflictFlow` (`model/conflicts.ts`) qui porte les entrées, le mode (`gate`, `exit`, `panel`), le maintien de A, `resolve`/`later` et le toast `conflict.done` ; le contrôleur attend `flow.finished`. Toutes les modales de conflit (porte, sortie en mode de repli, « À trancher ») passent par `Controller.decide()`, qui refuse d'en ouvrir une seconde.
- Le panneau entier est un automate pur (`model/panelstate.ts`) piloté par `button({button, down, repeat})` ; les `.tsx` ne font que dessiner `view()` et relayer les événements `@decky/ui`. Le test E05-REQ-41 joue appairage → conflit → historique par ces seuls événements.
- `Timers` déplacé dans `src/timers.ts` (réexporté par `controller.ts`) pour que les modèles n'importent pas le contrôleur.
- Lecture des Conflits à la porte : sous le plafond de 10 s ; si le plafond démarre le jeu pendant la lecture, pas de modale (Conflit ouvert, toast 5.1 à la sortie). Une réponse `conflicts` avec `offline: true`, ou un Conflit sans `conflict_id` (pas encore envoyé, donc non tranchable), n'ouvre pas de modale.
- `resolve` refusé : toast du motif (`decky.error.*`), passage au Conflit suivant, jeu lancé sur la version du Deck. `later` n'est envoyé qu'avec un `ref` non vide (jamais de report groupé) ; sans `ref` (Conflit inconnu ici), B passe simplement au suivant.
- Garde ajoutée : B n'est pas pris pendant 300 ms après l'apparition d'un Conflit, ni en répétition de touche, pour qu'un B tenu ou doublé ne saute pas un Conflit non vu (E05-REQ-57). A répété (`is_repeat`) n'ouvre pas d'écran après un autre dans le panneau.
- Nom d'une ligne de jeu : `display_name` de l'émulateur sinon `title_id`, comme le plan ; le `title_id` est montré en détail quand le nom vient du catalogue, sinon deux jeux d'un même émulateur seraient indiscernables.
- Durées et tailles par `Intl.NumberFormat` (`style: 'unit'`) ; seule « moins d'une minute » a sa clé. L'adresse de `pairing.show` est `server_url` + `/pair` (comme la console), sinon `decky.pairing.show_elsewhere`.
- Clés réutilisées filtrées dans `i18n.ts` depuis `common`, `console`, `desktop`, `landing`, `account` ; 89 nouvelles clés `decky.*` dans les trois langues.
- `[HYPOTHÈSE : B dans la modale passe par `onCancel` de `ModalRoot` ; si Steam ferme la modale de lui-même pendant qu'il reste des Conflits, `index.tsx` la rouvre sur le suivant (borné).]`
- `[HYPOTHÈSE : à l'ouverture de la modale, le focus est posé hors des cartes (sur la phrase de réassurance) ; A ne choisit rien tant qu'aucune carte n'a le focus (INV-5).]`
- `[HYPOTHÈSE : glyphes texte pour les icônes d'état (✓ ↑ ↓ ⧉ ⊘ ◷ ⚠) ; à vérifier dans la police de Steam sur un vrai Deck.]`
- `[HYPOTHÈSE : la mesure OKR-5 démarre au premier `status` lu après le chargement du plugin (au chargement, ou à l'ouverture du panneau si le Démon démarrait encore).]`
- Test Go `TestE05REQ61FirstSyncNinetySecondsAfterThePlugin` écrit, compilé par `go vet`, non exécuté sur ce poste (règle Defender) : CI.

## Plan Change Log

## Review Triage Log

### 2026-12-10 — Revue rapide (12 constats, tous patch, tous intégrés)

1. Fermeture du panneau pendant un `resolve` : la requête finit (toast, compte), puis le flux se ferme ; boutons ignorés pendant la fermeture ; la modale est rouverte sans consommer son budget tant que le flux est occupé.
2. Résultat d'une restauration : « gardée en Conflit » si la tête diffère ou si la synchro signale un Conflit, « restaurée à la fermeture de l'émulateur » si l'émulateur tourne (clés `decky.history.kept_in_conflict` et `restore_on_close`, en/fr/es).
3. Note d'attente de l'appairage affichée (démarrage, jonction avant code, lié).
4. Le focus passe à la ligne avant l'appui sur A.
5. Aide « appuyer sur A » quand l'appui simple est réglé.
6. Conflits hors ligne : message `service_unreachable`, pas de modale.
7. Un Conflit qui ne correspond à aucune entrée affichée garde le toast de Conflit à la sortie.
8. Reprise d'une jonction en attente à la réouverture du panneau (`PairingFlow.resume`).
9. Pas de décision depuis le panneau pendant une porte de lancement.
10. Un seul appairage en vol.
11. Titre du panneau rendu dans une ligne stylée.
12. Noms d'émulateurs lus par un `status()` borné quand ils manquent. Reste connu : à la porte, cette lecture (5 s au plus) s'ajoute après l'annulation du plafond de 10 s.

## Design Notes

- **Aucun changement de contrat ni de Démon.** Toutes les opérations existent (2.3, 4.2, 7.1, E04) ; la seule pièce Go est un test d'OKR-5. Le client de bureau n'est pas régénéré.
- **Modèles purs, composants minces.** Vitest tourne en `environment: node`, sans DOM : la logique vit dans `src/model/*` et le contrôleur ; les `.tsx` ne font que relier les événements `@decky/ui` (`onButtonDown`/`onButtonUp` avec `GamepadButton.OK`, `onCancelButton`, `onSecondaryButton`) aux modèles. Test de manette = appels successifs aux gestionnaires du modèle.
- **Plafond et modale.** Le plafond de 10 s borne l'attente du Démon ; une fois `prepare` réglé, plus rien n'écrit, et le choix du joueur n'est pas borné. `[HYPOTHÈSE : la modale de conflit suspend le plafond de 10 s ; elle reste ouverte jusqu'au choix ou à B]`. `resolve` écrit : le jeu ne part qu'après sa réponse (au plus 120 s, puis échec signalé, jeu lancé sur la version du Deck).
- **Récents.** `StatusResult` n'a pas de date de jeu. `[HYPOTHÈSE : récents = Sauvegardes des Adaptateurs des sessions de `status.sessions`, la plus récente d'abord, complétées dans l'ordre de `status` ; jamais par une date d'appareil]`.
- **Réglage appui simple.** Le Démon n'a pas de réglages ; le bureau garde les siens en `localStorage`. `[HYPOTHÈSE : le réglage vit dans le `localStorage` du CEF de Steam, dans « Appareil et compte »]`.
- **API Steam non vérifiées.** `[HYPOTHÈSE : `onButtonDown`/`onButtonUp` reçoivent l'appui et le relâchement de A sur un `Focusable` ; `onCancelButton` sur le contenu du panneau intercepte B avant la fermeture du menu ; `TextField` ouvre le clavier Steam en mode Jeu]` ; contrôle différé sur un vrai Deck.
- **Commencer.** `[HYPOTHÈSE : « commencer » crée le compte et ne touche pas aux étapes de configuration du bureau (`setup_pending` reste vrai), le choix du stockage restant au Service par défaut]`.
- **Bout en bout.** Comme la 5.1 : `[HYPOTHÈSE : la ligne Verify se répartit en tests Go existants du Démon (résolution, restauration, appairage de 2.3/4.2/7.1), tests TypeScript face à un faux backend, tests Python face à un faux Démon HTTP ; aucun harnais ne pilote le plugin face à un Démon compilé]`.

## Verification

**Commands:**
- `cd apps/decky && npm run typecheck && npm run lint && npm test` -- expected: succès
- `cd apps/decky && uv run --no-project python -m unittest discover -s tests -t .` -- expected: succès
- `gofmt -l $(git ls-files '*.go')` -- expected: vide
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun message
- `go mod tidy -diff` -- expected: aucun diff
- `CGO_ENABLED=0 go build ./...` -- expected: succès

**Manual checks (if no CLI):**
- Contrôle d'alignement i18n (`Check()` de `i18n/i18n.go`) : tests Go en CI seulement ; le test TypeScript d'alignement le double localement.

## Auto Run Result

Status: built

- Livré : appairage du Deck à la manette (commencer, rejoindre par code, appairer un autre appareil), Conflit tranché à la manette (maintien de A, appui simple en réglage), historique et restauration, récents ; test Go d'OKR-5.
- Vérifications après correctifs (2026-12-11) : typecheck, lint, vitest (123 tests), unittest Python (42 tests, 3 sautés), gofmt, go vet (linux et windows), go mod tidy -diff, CGO_ENABLED=0 go build. Test Go en CI seulement (règle Defender).
- followup_review_recommended: true

## Revue de suivi (2026-12-11)

Revue critique commune des stories 5.2 et 5.3 (porte, modale de Conflit, panneau, appairage, historique, licence, backend Python, i18n). Aucun constat de gravité haute. Aucun contrat, aucun code Go touché ; client de bureau non régénéré.

**Constats corrigés (moyens) :**

1. *Plafond de 10 s dépassé à la porte (reste connu de la revue rapide, constat 12).* Les noms d'émulateurs étaient lus par `status()` (5 s au plus) dans `decide()`, après l'annulation du plafond : le jeu pouvait attendre jusqu'à 15 s avant la modale. Correction (`controller.ts`) : `loadNames()` est appelé par la porte juste après la lecture des Conflits, plafond encore armé ; si le plafond démarre le jeu pendant cette lecture, aucune modale ne s'ouvre (Conflit ouvert, toast 5.1 à la sortie) ; `decide()` ne relit plus les noms en mode `gate`. Tests : `conflictgate.test.ts` « the read of the emulator names stays under the 10 s cap » et « names that cannot be read are not asked again ».
2. *Fermeture du menu pendant une requête : doublon et faux message.* `PanelState` était recréé à chaque ouverture du menu Decky, perdant ses gardes en vol (`pairingInFlight`, `syncing`, `restoring`, étape `starting` de l'appairage). Rouvrir le menu permettait de renvoyer le code d'un autre appareil (réponse `pairing_code_used` par-dessus un succès) ou de recréer le compte (`already_linked` affiché comme échec alors que le compte venait d'être créé). Correction : l'état du panneau vit autant que le plugin (`createPanelState` dans `index.tsx`), `attach()`/`detach()` à chaque ouverture/fermeture : la fermeture oublie l'écran, le maintien, le lien et le message et met le sondage de jonction en pause (`PairingFlow.pause/unpause`) sans oublier une réponse en vol ; le résultat arrivé menu fermé s'affiche à l'ouverture suivante ; un Deck relié entre-temps remet l'appairage à zéro (`PairingFlow.reset`). En outre, `already_linked` du Démon termine l'appairage comme relié, jamais comme un échec. `[HYPOTHÈSE : à la réouverture du menu, le panneau repart du niveau 0 et montre le résultat d'une requête finie menu fermé ; un code de jonction encore valable s'affiche de nouveau et son sondage reprend]`. Tests : `panelstate.test.ts` (bloc « followup review »).
3. *QR code infidèle hors Latin-1 (partagé avec la 5.3, voir son plan).*

**Restes (bas, non corrigés) :**

- Depuis le panneau, « Synchroniser », une restauration ou un choix d'historique restent possibles pendant la porte d'un autre lancement ; le Démon sérialise les opérations (`o.mu`) et diffère toute écriture tant que l'émulateur tourne (`PendingWrite`, `emulator_running`), et la restauration archive avant d'écrire (INV-7) : pas d'écrasement, seulement une attente possible du `prepare`.
- `Controller.stop()` (déchargement du plugin) démarre un jeu retenu même si un `resolve` est encore en vol.
- « À trancher » pendant une porte : `decide()` rend `null` sans message ; l'entrée reste et marche une fois la porte passée.
- Comportements `@decky/ui` (montage/démontage du contenu à chaque ouverture du menu, `onCancel` de `ModalRoot`) à contrôler sur un vrai Deck ; la persistance de l'état est correcte dans les deux cas.

**Vérifications :** `npm run typecheck`, `npm run lint`, `npx vitest run` (159 tests), unittest Python (46 tests, 3 sautés). Aucun fichier Go modifié.
