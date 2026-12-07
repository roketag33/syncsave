---
type: epic
title: "Catalogue d'adaptateurs et identité des jeux"
parent: initiative-syncsave
covers: [E03, CAP-4]
okrs: [OKR-5, OKR-6]
invariants: [INV-1, INV-2, INV-6, INV-14, INV-16]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
after: [epic-synchro-switch-sur-pc]
refined: false
risk: high
---

# Catalogue d'adaptateurs et identité des jeux

## Description

Le catalogue signé, mis à jour à distance, et les adaptateurs de la liste de départ : famille Eden, Lichii, forks de Ryujinx, Switch 2 dès qu'un émulateur la gère, RetroArch, Dolphin, PCSX2, PPSSPP et trois portages ([PRD, E03](../../prd-syncsave/prd-syncsave.md#e03-catalogue-dadaptateurs-et-identité-des-jeux)). E03 devient propriétaire du format d'Adaptateur v0 créé par E02 (AD-09).

## Outcome

Sur un appareil neuf, le joueur voit ses émulateurs installés trouvés et reliés au bon jeu, sans chemin saisi, pour au moins 85 % des émulateurs du catalogue (OKR-6).

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-6 | émulateurs du catalogue trouvés sans chemin saisi | — | 85 % | 95 % | 99 % | rapports anonymes ; chaque mois | à affiner |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone mesurée par le client | à affiner (avec E04) |

## Invariants

Hérités de l'initiative : INV-1 (sauvegardes seulement), INV-2 (aucun contenu protégé), INV-6 (jamais l'horloge), INV-14 (aucun chemin à saisir), INV-16 (aucune horloge d'appareil).

## Done when

- Sur un appareil neuf, chaque émulateur installé de la liste de départ est trouvé et relié au bon jeu sans chemin saisi (INV-14).
- Un catalogue publié et signé atteint un Démon déjà installé sans nouvelle version de l'application (AD-09).
- Un catalogue à la signature invalide est refusé par le Démon.

## Boundaries

- Non-goal : conversion entre formats ou entre émulateurs (AD-10) ; profils Switch multiples par Appareil.
- Non-goal : écran de liaison manuelle (E04 le porte ; E03 fournit la logique de jeu à confirmer).
- Touch point : format d'Adaptateur v0 et Cœur — consommés ; owner : epic-synchro-switch-sur-pc.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E03
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-08, AD-09, AD-10, AD-11
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-11--émulateur-hors-emplacement-par-défaut-jeu-à-confirmer

## Notes

- Open question: OQ-13 — liste de départ hors Switch (émulateurs et portages) à confirmer par l'utilisateur à l'ouverture de E03 ; OQ-9 — largeur du catalogue peut-être réduite d'abord. (utilisateur)
- Open question: OQ-18 — création d'entrées imkvdb pour les forks de Ryujinx ; spike prévu par l'architecture. OQ-19 — Switch 2 : quel émulateur, quelle disposition. (E03)
- Open question: Recommandation : John (`bmad-agent-pm`, `prd-epic`) dans un chat neuf si la liste OQ-13 change le périmètre ; Winston (`arch-epic`) pour le schéma `contracts/catalog/adapter.schema.json`.
