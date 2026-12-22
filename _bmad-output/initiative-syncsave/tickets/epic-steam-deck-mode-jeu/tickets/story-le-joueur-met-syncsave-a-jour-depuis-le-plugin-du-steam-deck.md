---
id: 4
type: story
title: "Le joueur met SyncSave à jour depuis le plugin du Steam Deck"
parent: epic-steam-deck-mode-jeu
covers: [E05-REQ-70, E05-REQ-71, E05-REQ-72, E05-REQ-73, E05-REQ-74, E05-REQ-75, E05-REQ-76, E05-REQ-77, E05-REQ-78, E05-REQ-79]
okrs: []
invariants: [INV-3, INV-9, INV-13, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/distribution/manifest.md
  - contracts/localapi/localapi-v1.yaml
after: [2, "4.7"]
refined: true
hitl: false
risk: high
---

# Le joueur met SyncSave à jour depuis le plugin du Steam Deck

## Description

Quand une version plus récente est publiée, le panneau le dit et propose « Mettre à jour » : le Démon vérifie la signature, installe et redémarre. Un plugin plus récent installé par-dessus l'ancien remplace le Démon plus ancien, et l'ancien revient si le nouveau ne démarre pas. Pour le plugin lui-même, le panneau donne l'adresse courte de la page de téléchargement.

Sans cette story, le Démon du Deck, du genre `daemon`, ne se mettait à jour que par un terminal, et réinstaller le plugin gardait l'ancien binaire : un joueur restait bloqué sur la première version.

## Requirements

- **E05-REQ-70 — Nouvelle version annoncée :** WHEN le joueur ouvre le panneau et qu'une version plus récente est publiée, le plugin doit afficher cette version et proposer la mise à jour.
- **E05-REQ-71 — Mise à jour depuis le panneau :** WHEN le joueur choisit « Mettre à jour », le plugin doit faire installer la version par le Démon, en afficher l'avancement, puis afficher la nouvelle version une fois le Démon relancé.
- **E05-REQ-72 — Sur demande seulement :** Le plugin ne doit installer la version publiée d'un Démon que sur un geste du joueur.
- **E05-REQ-73 — Jamais pendant un jeu ni une écriture :** WHILE un jeu tourne ou qu'une sauvegarde s'écrit, ni le plugin ni le Démon ne doivent remplacer le Démon du Deck.
- **E05-REQ-74 — Échec de mise à jour visible :** IF une mise à jour est refusée ou échoue, THEN le plugin doit en afficher la cause et garder la version en place (INV-9).
- **E05-REQ-75 — Démon du plugin plus récent :** WHEN le plugin démarre avec un Démon plus récent que celui installé, le plugin doit remplacer le Démon installé d'un seul renommage, puis le relancer.
- **E05-REQ-76 — Jamais vers une version plus ancienne :** Le plugin ne doit jamais remplacer un Démon plus récent, de même version, de version illisible ou d'une autre installation.
- **E05-REQ-77 — Retour à l'ancien Démon :** IF le nouveau Démon ne démarre pas, THEN le plugin doit remettre l'ancien, le relancer et le dire dans le panneau.
- **E05-REQ-78 — Plugin plus ancien que la version publiée :** WHEN la version publiée est plus récente que celle du plugin, le panneau doit le dire et afficher l'adresse courte de la page de téléchargement.
- **E05-REQ-79 — Versions voisines :** IF le plugin et le Démon sont de versions différentes, THEN le plugin doit garder ses fonctions et dire simplement ce qui manque.

Critères propres à la story :

- Le geste passe par `POST /v1/update/check` et `POST /v1/update/apply` : le Démon vérifie la signature, la taille et le SHA-256, le plugin n'installe jamais un fichier téléchargé.
- Le binaire en place est toujours l'ancien ou le nouveau, entier, même après une coupure.
- Aucun journal ne contient un chemin personnel ni le jeton de l'API locale.
- Textes en anglais, en français (vous) et en espagnol (tú) dans `i18n/{en,fr,es}/decky.json`.

## Invariants & Boundaries

- Binding invariants : `INV-3` (rien pendant une écriture), `INV-9` (échec et cause visibles), `INV-13` (trois langues), `INV-16` (seule la version ordonne, jamais une date).
- Must not change : la porte, la sortie et le rattrapage de 5.1 ; le panneau de 5.2 et de 5.3 au-delà d'une ligne ; la mise à jour de la console muOS et de l'application de bureau.
- Hors de cette story : mise à jour automatique du plugin ou du Démon du Deck ; boutique Decky ; remplacement de l'unité systemd déjà installée.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E05-REQ-70 | version 0.2.0 publiée, 0.1.0 installée | ligne « La version 0.2.0 est disponible » ; rien si à jour, hors ligne ou sans compte | test TypeScript |
| E05-REQ-71 | « Mettre à jour » | pourcentage, redémarrage, puis nouvelle version | tests TypeScript, Python et Go ; essai systemd |
| E05-REQ-72 | panneau ouvert, aucun appui | aucun appel d'installation | test TypeScript |
| E05-REQ-73 | jeu lancé avant ou pendant le téléchargement | rien d'installé, « Un jeu est ouvert » | tests Go et Python |
| E05-REQ-74 | signature falsifiée | cause affichée, binaire identique | test TypeScript ; essai systemd |
| E05-REQ-75, E05-REQ-76 | Démon du plugin plus récent, plus ancien, identique, illisible | remplacé dans le premier cas seulement | test Python ; essai systemd |
| E05-REQ-77 | nouveau Démon qui ne démarre pas | ancien Démon relancé, message au panneau | test Python ; essai systemd |
| E05-REQ-78 | plugin 0.1.0, version publiée 0.2.0 | adresse courte et QR code | test TypeScript |
| E05-REQ-79 | Démon sans les opérations ou les champs neufs, Démon avec des états inconnus | aucune erreur, ce qui manque est dit | tests TypeScript et Python |

Verify: Dans GitHub Actions : tests de l'interface et du backend Python du plugin, tests du Démon, et un essai de N vers N+1 sous un vrai systemd utilisateur avec le backend du plugin et un Service de test ; contrôle manuel différé par le fondateur sur un Steam Deck physique.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-steam-deck-mode-jeu/epic-steam-deck-mode-jeu.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-03, AD-24)
- contract — contracts/distribution/manifest.md
- contract — contracts/localapi/localapi-v1.yaml
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#decky-e05

## Notes

- Decision: 2026-12-22 — Story neuve : deux revues de la 4.7 ont constaté que rien ne mettait à jour le Démon du Steam Deck.
- Les hypothèses prises pendant la construction sont dans le plan, section Design Notes.
