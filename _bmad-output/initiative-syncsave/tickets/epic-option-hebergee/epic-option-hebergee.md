---
type: epic
title: "Option hébergée ouverte aux joueurs"
parent: initiative-syncsave
covers: [E09, CAP-3]
okrs: [OKR-3, OKR-4]
invariants: [INV-8, INV-10, INV-11, INV-12, INV-15]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
after: [epic-synchro-switch-sur-pc]
refined: false
risk: high
---

# Option hébergée ouverte aux joueurs

## Description

Le Service de roketlab ouvert aux joueurs payants : plafond par compte, copie hors machine, supervision, export ([PRD, E09](../../prd-syncsave/prd-syncsave.md#e09-option-hébergée-ouverte-aux-joueurs)). Ouvre au MVP seulement si la page montre une demande.

## Outcome

Un joueur sans stockage synchronise ses appareils sur roketlab, avec une copie hors machine prouvée par une restauration à l'essai.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | journaux du service | à affiner |
| OKR-4 | délai d'envoi p95 | — | 60 s | 15 s | 5 s | durée monotone | à affiner |

## Invariants

Hérités de l'initiative : INV-8, INV-10, INV-11, INV-12, INV-15.

## Done when

- Un joueur sans stockage synchronise ses appareils, et une restauration depuis la copie hors machine réussit à l'essai (PRD, Fait quand ; AD-20).
- Un compte au plafond garde ses nouvelles versions sur l'appareil, sans suppression.
- La pile reste sous 1 cœur au p95 (CM-3, INV-12).

## Boundaries

- Non-goal : chiffrement de bout en bout au MVP (reporté par l'architecture, OQ-15).
- Touch point : copie nocturne posée par E02 — étendue ici ; owner : epic-synchro-switch-sur-pc.
- Touch point : achat de l'option à l'année — consommé ; owner : epic-comptes-appareils-licences.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E09
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-12, AD-18, AD-19, AD-20, AD-21

## Notes

- Open question: OQ-5 machine de copie hors site, OQ-14 historique et plafond par compte, OQ-15 protection des données, OQ-27 supervision existante. (utilisateur)
- Open question: E09 n'ouvre que si la page montre une demande (brief H-5) : seuil de demande à fixer par l'utilisateur. (utilisateur)
