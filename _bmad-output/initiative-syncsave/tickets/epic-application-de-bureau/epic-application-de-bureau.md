---
type: epic
title: "Application de bureau Windows et Linux"
parent: initiative-syncsave
covers: [E04, CAP-5]
okrs: [OKR-3, OKR-4, OKR-5]
invariants: [INV-3, INV-4, INV-5, INV-7, INV-8, INV-9, INV-13, INV-14, INV-15, INV-16, INV-17, INV-18, INV-19, INV-20]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: [epic-synchro-switch-sur-pc]
refined: false
risk: high
---

# Application de bureau Windows et Linux

## Description

Une application légère dans la zone de notification, cliente de l'API locale du Démon : mise en route sans mot de passe ni e-mail, par clé de licence et code d'appairage `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-26]`, choix du stockage (Service ou WebDAV/Nextcloud au MVP, OQ-9), état de chaque sauvegarde parmi les sept états, conflits tranchés un par un sans action groupée (UXQ-9), historique, « Synchroniser maintenant » ([PRD, E04](../../prd-syncsave/prd-syncsave.md#e04-application-de-bureau-windows-et-linux)).

## Outcome

Un joueur installe l'application et réussit sa première synchro en moins de 10 minutes, palier Passable d'OKR-5.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-5 | installation → première synchro, médiane | — | 10 min | 5 min | 3 min | durée monotone mesurée par le client ; 5 tests observés | à affiner |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis | à affiner |
| OKR-4 | délai d'envoi p95 | — | 60 s | 15 s | 5 s | durée monotone, rapports anonymes | à affiner |

## Invariants

Hérités de l'initiative : INV-3, INV-4, INV-5, INV-7, INV-8, INV-9, INV-13, INV-14, INV-15, INV-16, INV-17, INV-18, INV-19, INV-20.

## Done when

- Un joueur installe l'application et réussit sa première synchro en moins de 10 minutes, sans chemin saisi (OKR-5, INV-14).
- Un conflit se tranche au bureau sans version présélectionnée, et « Plus tard » garde le conflit ouvert (INV-5, INV-18).
- Un échec reste visible dans ECR-24 jusqu'à sa résolution (INV-9).

## Boundaries

- Non-goal : interface manette (E05) et console (E06).
- Touch point : Démon et API locale — consommés ; owner : epic-synchro-switch-sur-pc.
- Touch point : compte et appairage — consommés ; owner : epic-comptes-appareils-licences.
- Touch point : catalogue de départ et logique « jeu à confirmer » — consommés, avec l'écran de liaison manuelle ECR-25 porté ici ; owner : epic-catalogue-et-identite-des-jeux.
- Touch point : Démon Linux empaqueté et distribution signée (AD-24) — produits ici, consommés par epic-steam-deck-mode-jeu, epic-client-firmwares-alternatifs et epic-stockage-du-joueur.

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E04
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-03, AD-17, AD-22, AD-24
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04

## Notes

- Open question: OQ-17 accroche au lancement (spike d'écriture pendant la liste de jeux d'Eden) ; OQ-24 signature de code Windows (utilisateur, coût) ; OQ-26 méthode de connexion (utilisateur) ; OQ-11 télémétrie (utilisateur). → Résolu le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-17, penchant de l'architecture retenu (surveillance des processus des émulateurs du catalogue, plus `syncsave run -- <commande>` pour une porte bloquante), le spike de la story 3 fixe le détail ; OQ-24, pas de signature au prototype, signer avant la bêta publique de E04 avec le moyen le moins cher auquel l'utilisateur est éligible ; OQ-26, clé de licence et code d'appairage, aucun mot de passe ni e-mail ; OQ-11, rapports anonymes désactivés par défaut, activés seulement par accord explicite.
- Source conflict: L'UX (ECR-10) connecte par un code e-mail à 6 chiffres ; le PRD v1.6 retient la clé de licence et le code d'appairage. Le PRD l'emporte. → Résolu le 2026-12-07 : l'UX v1.1.0 suit le PRD (clé de licence et code d'appairage ; variante e-mail gardée si OQ-26 la retient). → Mis à jour le 2026-12-07 [DÉCISION DÉLÉGUÉE] : OQ-26 écarte la variante e-mail au MVP.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Epic aligné sur PRD v1.7.0 et UX v1.2.0 : aucune connexion par e-mail ; le choix du stockage (ECR-11) ne propose au MVP que le Service et WebDAV/Nextcloud, Google Drive et Dropbox en seconde vague (OQ-9) ; pas d'action groupée sur les conflits (UXQ-9) ; installateur Windows non signé au prototype, signé avant la bêta publique (OQ-24).
- Source conflict: L'architecture garde OKR-5 à 15 min Passable ; le PRD v1.6 fixe 10 min, que vise le « Fait quand » de E04. Le PRD l'emporte. → Résolu le 2026-12-07 : l'architecture v1.1.0 reprend 10 / 5 / 3 min.
- Open question: Recommandation : Sally (`ux-epic`) pour les écrans du bureau, Winston (`arch-epic`) pour l'accroche et le shell (Tauri v2 pressenti), dans des chats neufs.
