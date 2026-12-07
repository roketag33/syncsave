---
type: epic
title: "Application Android"
parent: initiative-syncsave
covers: [E10, CAP-10]
okrs: [OKR-3, OKR-5]
invariants: [INV-3, INV-7, INV-9, INV-13, INV-14, INV-15, INV-16]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
after: [epic-synchro-switch-sur-pc]
refined: false
risk: medium
---

# Application Android

## Description

Une application Kotlin, émulateur par émulateur, précédée d'un prototype d'accès ; reste mince jusqu'à son lancement, juste après le MVP ([PRD, E10](../../prd-syncsave/prd-syncsave.md#e10-application-android)).

## Outcome

Le joueur sur console Android reprend une partie Eden ou RetroArch commencée sur PC.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis | à affiner |
| OKR-5 | installation → première synchro | — | 10 min | 5 min | 3 min | durée monotone | à affiner |

## Invariants

Hérités de l'initiative : INV-3, INV-7, INV-9, INV-13, INV-14, INV-15, INV-16.

## Done when

- Une sauvegarde Eden ou RetroArch faite sur PC reprend sur une console Android (PRD, Fait quand).
- Le prototype d'accès SAF et DocumentsProvider réussit sur les émulateurs retenus (OQ-21).

## Boundaries

- Non-goal : iOS (jamais).
- Touch point : Cœur Go — réutilisé ou réécrit selon le prototype ; owner : epic-synchro-switch-sur-pc.
- Touch point : adaptateurs Eden et RetroArch — consommés ; owner : epic-catalogue-et-identite-des-jeux ; appairage ; owner : epic-comptes-appareils-licences.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E10
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-02, AD-03, AD-08, AD-16

## Notes

- Open question: OQ-21 — accès Android par DocumentsProvider et SAF, émulateur par émulateur ; gomobile ou réécriture partielle. (E10, prototype) → Résolu en partie le 2026-12-07 [DÉCISION DÉLÉGUÉE] : approche de l'architecture retenue, Kotlin pour SAF et DocumentsProvider, le Cœur accède aux fichiers par une interface pour accepter un pilote SAF ; gomobile ou réécriture partielle se décide au prototype, qui teste `ACTION_OPEN_DOCUMENT_TREE` sur Dolphin, Eden et RetroArch.
- Open question: Une console Android physique est nécessaire pour le prototype. (utilisateur)
