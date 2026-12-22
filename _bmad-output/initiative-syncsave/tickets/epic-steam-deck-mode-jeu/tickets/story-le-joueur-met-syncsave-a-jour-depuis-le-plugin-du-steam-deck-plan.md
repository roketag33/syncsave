---
title: "Story 5.4 — Le joueur met SyncSave à jour depuis le plugin du Steam Deck"
type: feature
ticket: '4'
created: '2026-12-22'
status: built
baseline_revision: '@@BASE@@'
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
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/distribution/manifest.md
  - contracts/localapi/localapi-v1.yaml
  - _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/tickets/story-le-joueur-met-syncsave-a-jour-depuis-le-plugin-du-steam-deck.md
warnings: []
deferred:
  - summary: >-
      L'unité systemd déjà installée n'est jamais remplacée par celle d'un plugin plus récent.
    evidence: |-
      setup.py garde toute unité présente (choix de la 5.1 : elle peut appartenir au joueur). Une future version qui aurait besoin d'une autre unité devra la faire accepter.
    location: >-
      apps/decky/py_modules/syncsave_decky/setup.py
    severity: low
  - summary: >-
      Un retour à l'ancien Démon ne défait pas une migration de l'état local faite par le nouveau.
    evidence: |-
      Si une version future migre state.json puis s'arrête, l'ancienne version peut refuser de le lire. Aucune migration de ce genre n'existe aujourd'hui.
    location: >-
      apps/decky/py_modules/syncsave_decky/setup.py (roll_back)
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E05-REQ-70, E05-REQ-71, E05-REQ-72, E05-REQ-73, E05-REQ-74, E05-REQ-75, E05-REQ-76, E05-REQ-77, E05-REQ-78, E05-REQ-79 ; INV-3, INV-9, INV-13, INV-16

**Problem:** Sur Steam Deck, rien dans l'interface ne met le Démon à jour, et réinstaller le plugin garde l'ancien binaire : un joueur reste sur la première version.

**Approach:** Le panneau relaie la mise à jour signée que le Démon sait déjà faire, et le backend Python vérifie que le nouveau Démon démarre. Au chargement, le plugin remplace un Démon plus ancien que le sien par la même mécanique : arrêt, renommage, relance, retour à l'ancien. Pour le plugin, le panneau donne une adresse.

## Boundaries & Constraints

**Always:** le Démon vérifie signature, taille et SHA-256 (AD-24). Le binaire en place est l'ancien ou le nouveau, entier. Toute version est comparée par son numéro (INV-16). Champs ajoutés au contrat, jamais retirés ni changés.

**Never:** installer sans geste du joueur une version publiée ; remplacer un Démon plus récent, de même version, de version illisible, celui de l'application de bureau, ou un lien ; mettre à jour le plugin depuis le plugin ; écrire dans l'état du Démon ou une sauvegarde.

</intent-contract>

## Code Map

- `internal/client/daemon/update.go` -- le Démon seul reporte une mise à jour pendant un jeu, comme la console ; `download_url` ; avancement du téléchargement.
- `internal/client/daemon/sync.go` -- `daemon_version` et `update_progress` dans `StatusResult`.
- `contracts/localapi/localapi-v1.yaml`, `apps/desktop/src/api/generated/schema.ts` -- trois champs optionnels, client de bureau régénéré.
- `apps/decky/py_modules/syncsave_decky/setup.py` -- remplacement d'un Démon plus ancien au chargement, attente du démarrage, retour à l'ancien.
- `apps/decky/py_modules/syncsave_decky/update.py` -- vérification et installation demandées par le panneau.
- `apps/decky/main.py` -- `update_check`, `update_apply` ; nouvel essai toutes les 60 s d'un remplacement reporté.
- `apps/decky/src/model/update.ts`, `model/panelstate.ts`, `ui/UpdateScreen.tsx` -- une ligne du panneau et un écran de niveau 1.
- `packaging/updatetest/steamdeck_test.go`, `.github/workflows/ci.yml` -- essai de N vers N+1 sous systemd, avec les binaires que le job `update-linux` construit déjà.

## Design Notes

- **Une ligne, puis un écran.** La ligne du panneau ouvre l'écran « Mise à jour », où se trouve « Mettre à jour ». La ligne apparaît après une réponse du Service ; le focus reste sur la ligne où il était, pour qu'un appui en cours ne tombe pas dessus.
- **Retour à l'ancien, deux fois.** Avant un remplacement, le binaire en place reçoit un second nom, `syncsave.previous`. Il disparaît quand le nouveau répond deux fois à 3 s d'écart ; sinon, après 45 s, il reprend sa place. Un remplacement coupé se termine au chargement suivant. La même règle vaut pour la mise à jour depuis le panneau.
- **Version refusée.** Une version qui n'a pas démarré est notée dans `~/.local/state/syncsave-decky-refused` : les chargements suivants n'arrêtent pas un Démon qui marche pour l'essayer de nouveau.
- **Une version pour tout.** Le numéro du plugin est celui de tous les paquets (`packaging/version.mjs`) : le comparer à la version du manifeste suffit.
- `[HYPOTHÈSE : le panneau demande au Service s'il existe une nouvelle version à son ouverture, au plus une fois par heure ; cette question n'installe rien.]`
- `[HYPOTHÈSE : hors ligne, cette question ne montre pas d'erreur ; elle est reposée à l'ouverture suivante.]`
- `[HYPOTHÈSE : installer un plugin plus récent dans Decky vaut geste du joueur pour le Démon qu'il apporte ; aucune autre confirmation n'est demandée.]`
- `[HYPOTHÈSE : Steam lance chaque jeu sous un processus dont les arguments contiennent « SteamLaunch » ; le backend s'en sert pour savoir qu'un jeu tourne, et le Démon vérifie de son côté les émulateurs du catalogue. À vérifier sur un vrai Deck.]`
- `[HYPOTHÈSE : le report pendant un jeu vaut pour tout Démon seul, donc aussi pour un Démon Linux ou Windows sans application ; l'application de bureau garde sa règle.]`

## Review Triage Log

### 2026-12-22 — Revue légère, faite par l'auteur
- `[high]` `[patch]` Un Démon mis à jour depuis le panneau qui ne redémarre pas laissait le joueur sans synchro et sans recours — retour à l'ancien ajouté aussi à ce chemin.
- `[medium]` `[patch]` La ligne de mise à jour, ajoutée après coup, décalait le focus — focus gardé sur sa ligne, test ajouté.
- `[medium]` `[patch]` L'échec du remplacement au chargement restait affiché après une mise à jour réussie — effacé par le backend, test ajouté.

## Verification

- `cd apps/decky && npm run typecheck && npm run lint && npm test && npm run build`
- `cd apps/decky && uv run --no-project python -m unittest discover -s tests -t .`
- `cd apps/desktop && npm run generate`, puis aucun écart ; `npm run typecheck` et `npm test`
- `gofmt -l .`, `go vet ./...` (hôte, windows, linux, et linux avec `-tags updatetest`), `CGO_ENABLED=0 go build ./...`, `go mod tidy -diff`, `go mod verify`
- Tests Go et essai systemd `TestSteamDeck` : CI seulement (règle Defender).

**Contrôle manuel différé, sur un Steam Deck physique :** mise à jour depuis le panneau en mode Jeu ; refus pendant un jeu ; plugin réinstallé par son fichier ZIP ; lisibilité de l'écran et du QR code.

## Auto Run Result

Status: built

- Livré : ligne et écran « Mise à jour » du panneau, avancement, échec avec sa cause, nouvelle version ; remplacement d'un Démon plus ancien au chargement du plugin, avec retour à l'ancien ; adresse de la page de téléchargement pour le plugin.
- Tests : `apps/decky` 178 tests TypeScript et 68 tests Python ; 3 tests Go du Démon ; un essai systemd de N vers N+1.
