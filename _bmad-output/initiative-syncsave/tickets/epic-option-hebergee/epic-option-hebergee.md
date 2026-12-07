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

Le Service de roketlab ouvert aux joueurs payants : plafond par compte, copie hors machine, supervision, export ([PRD, E09](../../prd-syncsave/prd-syncsave.md#e09-option-hébergée-ouverte-aux-joueurs)). Ouvre au MVP seulement si la page montre une demande (OQ-9). Tranché le 2026-12-07 `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1, OQ-14, OQ-15, OQ-27, OQ-29]` : option à 12 € par an ; plafond de 1 Gio par compte ; historique de 10 versions plus celles de moins de 30 jours ; blobs rangés par le pilote fichiers sur le volume `syncsave-blobs`, sans MinIO ; supervision par GlitchTip et les healthchecks Docker, sans nouvelle pile ; sauvegardes hébergées supprimées 90 jours après la fin de l'option. Si E09 n'ouvre pas, la part hébergement des précommandes est remboursée (UX v1.2.0, section Prix).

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

- Open question: OQ-5 machine de copie hors site, OQ-14 historique et plafond par compte, OQ-15 protection des données, OQ-27 supervision existante. (utilisateur) → Résolu en partie le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-14, 10 versions plus celles de moins de 30 jours, plafond de 1 Gio par compte ; OQ-15, consentement, aucun tiers, données sur roketlab, sauvegardes hébergées supprimées 90 jours après la fin de l'option (relecture juridique avant l'ouverture publique) ; OQ-27, pas de nouvelle pile de supervision, GlitchTip et les healthchecks Docker. Reste ouvert : OQ-5 (et OQ-6), la machine de copie hors site, à choisir par l'utilisateur ; proposition du registre : takehome, par Tailscale, une fois sa clé d'hôte SSH vérifiée.
- Open question: E09 n'ouvre que si la page montre une demande (brief H-5) : seuil de demande à fixer par l'utilisateur. (utilisateur)
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0 et arch-spine v1.2.0 : 12 € par an, 1 Gio, 10 versions plus 30 jours, pilote fichiers sans MinIO, supervision sans nouvelle pile, suppression 90 jours après la fin de l'option. Le seuil de demande qui ouvre E09 n'est pas tranché par le registre et reste à l'utilisateur.
