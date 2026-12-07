---
type: epic
title: "Stockage du joueur"
parent: initiative-syncsave
covers: [E08, CAP-2, CAP-9]
okrs: [OKR-3, OKR-5]
invariants: [INV-3, INV-4, INV-8, INV-9, INV-11, INV-15]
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

# Stockage du joueur

## Description

Les versions vivent dans le stockage du joueur (WebDAV dont Nextcloud, Google Drive, Dropbox) avec la même promesse sans perte ; les métadonnées restent sur roketlab (AD-13) ([PRD, E08](../../prd-syncsave/prd-syncsave.md#e08-stockage-du-joueur)).

## Outcome

Un joueur avec un seul compte Nextcloud synchronise son PC et son Steam Deck sans que roketlab garde ses sauvegardes.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis | à affiner |
| OKR-5 | installation → première synchro | — | 10 min | 5 min | 3 min | durée monotone | à affiner |

## Invariants

Hérités de l'initiative : INV-3, INV-4, INV-8 (précision v1.6 : SyncSave élague, sans toucher aux 10 dernières versions), INV-9, INV-11, INV-15.

## Done when

- Un joueur avec un seul compte Nextcloud synchronise entre PC et Steam Deck ; roketlab ne garde que les métadonnées (PRD, Fait quand).
- Deux envois concurrents vers le stockage du joueur aboutissent à un conflit à deux versions (AD-06, INV-4).
- L'élagage ne supprime aucune des 10 dernières versions (INV-8).

## Boundaries

- Non-goal : rclone sur les clients (AD-13).
- Touch point : validation conditionnelle et format de Version — consommés ; owner : epic-synchro-switch-sur-pc.
- Touch point : compte et espace compte web — consommés ; owner : epic-comptes-appareils-licences ; Démon Linux du Steam Deck ; owner : epic-application-de-bureau.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E08
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-04, AD-06, AD-13
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04

## Notes

- Open question: OQ-25 — l'utilisateur accepte-t-il que la synchro dépende de roketlab en mode stockage du joueur (« vos sauvegardes restent chez vous ») ? (utilisateur)
- Open question: OQ-9 — Google Drive et Dropbox peuvent attendre une seconde vague (examens d'application). (utilisateur)
