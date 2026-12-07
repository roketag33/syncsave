---
type: epic
title: "Client des consoles portables Linux à firmware alternatif"
parent: initiative-syncsave
covers: [E06, CAP-7]
okrs: [OKR-3, OKR-4, OKR-5]
invariants: [INV-3, INV-5, INV-7, INV-9, INV-13, INV-14, INV-15, INV-16, INV-18, INV-20]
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

# Client des consoles portables Linux à firmware alternatif

## Description

Un binaire ARM statique, empaqueté d'abord pour muOS seul, KNULLI ensuite `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-12, OQ-9 : E06 commence avec un seul firmware]`, appairé par un code saisi ailleurs, avec RetroArch d'abord ; la console est aussi la preuve hors Windows écartée du prototype de E02 (OQ-8) ([PRD, E06](../../prd-syncsave/prd-syncsave.md#e06-client-des-consoles-portables-linux-à-firmware-alternatif)). C'est l'epic le moins sûr selon le PRD.

## Outcome

Le joueur multi-appareils reprend sur sa console la partie RetroArch du PC, et l'inverse, sans chemin saisi, même après une session hors réseau.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis | à affiner |
| OKR-4 | délai d'envoi p95 | — | 60 s | 15 s | 5 s | durée monotone | à affiner |
| OKR-5 | installation → première synchro | — | 10 min | 5 min | 3 min | durée monotone | à affiner |

## Invariants

Hérités de l'initiative : INV-3, INV-5, INV-7, INV-9, INV-13, INV-14, INV-15, INV-16, INV-18, INV-20.

## Done when

- Une sauvegarde RetroArch faite sur la console reprend sur le PC, et l'inverse, sans chemin saisi (PRD, Fait quand).
- Une session hors réseau garde l'envoi en attente et le rattrape au retour du Wi-Fi.
- Une console sans horloge temps réel synchronise sans erreur TLS (AD-16).

## Boundaries

- Non-goal : modifier les réglages de l'émulateur ou du firmware (save state automatique de muOS expliqué, jamais changé).
- Touch point : adaptateur RetroArch — consommé ; owner : epic-catalogue-et-identite-des-jeux.
- Touch point : Cœur et Démon — consommés ; owner : epic-synchro-switch-sur-pc ; Démon Linux et distribution signée ; owner : epic-application-de-bureau.
- Touch point : code d'appairage — consommé ; owner : epic-comptes-appareils-licences.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E06
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-02, AD-03, AD-13, AD-16, AD-17, AD-24
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#console-à-firmware-alternatif-e06

## Notes

- Open question: OQ-12 — firmwares de départ (un ou deux parmi muOS, KNULLI, ROCKNIX), à choisir par l'utilisateur. (utilisateur) → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : muOS d'abord, KNULLI ensuite ; ROCKNIX hors du départ. E06 commence avec un seul firmware (OQ-9).
- Open question: Une console physique est nécessaire pour tester (OQ-7). (utilisateur) → Toujours ouvert au 2026-12-07 : OQ-7 n'a tranché que le second appareil de E02 ; une console sous muOS reste à fournir par l'utilisateur.
- Open question: Recommandation : John (`prd-epic`) dans un chat neuf une fois OQ-12 tranchée, vu le risque de l'epic. → OQ-12 tranchée le 2026-12-07 : la recommandation s'applique maintenant, à l'ouverture de E06.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0 : muOS seul au départ, KNULLI ensuite (OQ-12, OQ-9) ; la console porte la preuve hors Windows (OQ-8).
