---
id: 2
type: story
title: "Un visiteur précommande une des deux formules"
parent: epic-page-et-precommandes
covers: [E01-REQ-18, E01-REQ-19, E01-REQ-20, E01-REQ-21, E01-REQ-22, E01-REQ-23, E01-REQ-24, E01-REQ-26, E01-REQ-64, E01-REQ-65]
okrs: [OKR-2]
invariants: [INV-13]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
after: [1, 3, 4]
refined: true
hitl: true
risk: high
---

# Un visiteur précommande une des deux formules

## Description

Sur le domaine réel mis en ligne par la story 3, un visiteur choisit « Précommander », choisit la licence seule ou la licence avec un an d'hébergement, au même prix pour tous, paie dans la surcouche du marchand de référence, et le Service enregistre la précommande payée avec la formule et le prix vus ; un remboursement la fait passer à « remboursée », et le fondateur lit le compteur de précommandes par formule. Les prix sont tranchés `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-1, UXQ-3]` : précommande de la licence à 9 €, remboursable jusqu'à la livraison, licence avec un an d'hébergement à 21 € ; aucun prix tiré au hasard. Une personne intervient : le fondateur ouvre les comptes Paddle (principal) et Polar (secours) à son nom après la porte 1 et fournit les clés du mode test.

## Requirements

- **E01-REQ-18 — Prix configurés :** WHEN le fondateur change les prix configurés, la page doit afficher les nouveaux prix sans nouvelle version du binaire.
- **E01-REQ-19 — Paiement en surcouche :** WHEN un visiteur choisit « Précommander », la page doit ouvrir le paiement du marchand de référence en surcouche.
- **E01-REQ-64 — Choix de la formule :** WHEN un visiteur choisit « Précommander », la page doit lui faire choisir une des deux formules avant le paiement.
- **E01-REQ-65 — Résumé de précommande :** Avant le paiement, la page doit afficher la formule, son prix, la livraison prévue et le remboursement possible jusqu'à la livraison.
- **E01-REQ-20 — Aucun moyen de paiement chez nous :** Le Service ne doit recevoir ni stocker aucun numéro de carte ni autre moyen de paiement.
- **E01-REQ-21 — Précommande payée :** WHEN le fournisseur confirme un paiement, le Service doit enregistrer une précommande payée avec la formule et le prix vus par l'acheteur.
- **E01-REQ-22 — Webhook invalide :** IF la signature d'un webhook du fournisseur est invalide, THEN le Service doit rejeter l'événement.
- **E01-REQ-23 — Remboursement :** WHEN le fournisseur notifie un remboursement, le Service doit passer la précommande à l'état « remboursée ».
- **E01-REQ-24 — Paiement refusé :** IF le fournisseur refuse le paiement, THEN la page doit revenir à l'écran de précommande avec le message du fournisseur.
- **E01-REQ-26 (OKR-2) — Compteur de précommandes :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les précommandes payées par formule.

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues : choix de la formule, résumé de précommande, politique de remboursement, confirmation).
- Must not change : l'inscription sur la liste d'attente reste acquise après un paiement refusé (PARC-01) ; les montants, les deux formules et le même prix pour tous posés par la story 4 (E01-REQ-37 à E01-REQ-43).
- Hors de cette story : licence, clé de licence et conversion de la précommande (E07) ; le module `billing` isole le fournisseur (AD-15). Mis à jour le 2026-12-08 [DÉCISION DÉLÉGUÉE] : l'interface de fournisseur naît avec la story 7.4 (paiement de la licence, faux fournisseur en CI) ; la 1.2 la réutilise pour la précommande au lieu que E07 étende la 1.2.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E01-REQ-18 | prix configurés changés, Service redémarré sans nouvelle image | les deux formules de la section Prix et le résumé ECR-04 montrent les nouveaux prix | test d'intégration |
| E01-REQ-64 | clic « Précommander » sans formule choisie | la page demande de choisir la licence seule ou la licence avec un an d'hébergement avant tout paiement | test de bout en bout en mode test |
| E01-REQ-65 | formule choisie | résumé avec formule, prix, livraison prévue, remboursement possible jusqu'à la livraison, dans la langue de la page | test de rendu |
| E01-REQ-19, E01-REQ-20 | formule choisie, paiement lancé | surcouche du marchand ouverte ; aucun champ de carte servi par le Service | test de bout en bout en mode test |
| E01-REQ-21 | webhook de paiement signé, mode test, formule avec hébergement | précommande `payée` avec la formule et le prix vus (21 €) | test d'intégration |
| E01-REQ-22 | webhook à signature fausse | 4xx, aucune ligne créée ni modifiée | test négatif |
| E01-REQ-23 | webhook de remboursement signé | précommande `remboursée` | test d'intégration |
| E01-REQ-24 | carte de test refusée | retour à ECR-04 avec le message du marchand ; inscription intacte | test de bout en bout en mode test |
| E01-REQ-26 (OKR-2) | 1 précommande de test payée par formule | `docker exec … syncsave-server admin counters` affiche les précommandes payées par formule | commande en production |

Verify: en mode test du marchand retenu, choisir la licence seule, précommander avec une carte de test acceptée, voir ECR-05 « Précommande confirmée », puis lire en base la précommande payée, sa formule et son prix ; recommencer avec une carte refusée et revenir à ECR-04.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-page-et-precommandes/epic-page-et-precommandes.md, section Requirements
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07 (ECR-04, ECR-05)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-01--découvrir-sinscrire-précommander
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#page-de-présentation-e01 (section 7, Prix)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15 module `billing`, AD-23)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Périmètre et non-objectifs (Prix, formules et vente) ; Carte des epics, E07 (Paddle en principal, Polar en secours, pas Lemon Squeezy)
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, section Produit et vente

## Notes

- Unknown: Porte 1 et OQ-1 — quel fournisseur de paiement (deux accords à obtenir), quels prix ; UXQ-3 — un prix tiré au hasard par visiteur, ou deux ou trois formules affichées ensemble. La story ne démarre pas avant la réponse de l'utilisateur. → Résolu en partie le 2026-12-07 [DÉCISION DÉLÉGUÉE] : prix (OQ-1 : licence à 12 €, précommande à 9 € remboursable jusqu'à la livraison, option hébergée à 12 € par an), formules (UXQ-3 : le même prix pour tous, la licence seule et la licence avec un an d'hébergement, aucun prix tiré au hasard), marchands (Paddle en principal, Polar en secours). Reste ouvert : la porte 1, c'est-à-dire les comptes Paddle et Polar ouverts par l'utilisateur, à son nom, et les clés du mode test ; la story ne démarre pas sans eux.
- Assumption: Les clés du fournisseur sont des secrets Docker, jamais dans l'image ni dans Git (Conventions de cohérence).
- Assumption: La formule avec hébergement est vendue comme un seul produit chez le marchand, à la somme des deux prix (21 € en précommande), sans remise `[HYPOTHÈSE de l'UX v1.2.0]`.
- Contrôle en plus (risque élevé) : un webhook mal vérifié fausserait OKR-2 ; vérifier aussi qu'un webhook rejoué n'enregistre pas deux précommandes.
- Story 1 n'affiche pas l'action « Précommander » du héros ni de bouton dans la section Prix ; les montants affichent la clé i18n pricing.pending (« Prix en attente »). → Mis à jour le 2026-12-07 : la story 4 affiche les montants et les deux formules, toujours sans action de paiement ; cette story ajoute « Précommander » au héros et aux deux formules.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE 2026-12-07] — Titre, description et exigences alignés sur UXQ-3 : l'ancien titre « Un visiteur précommande à un prix testé » devient « Un visiteur précommande une des deux formules » ; le nom du fichier ne change pas. E01-REQ-64 et E01-REQ-65 ajoutées ; la story attend aussi la story 4.
- Decision: 2026-12-12 (utilisateur) — Porte 1 tranchée : marchand **Polar** (principal), Paddle en secours ; vente sous la micro-entreprise de l'utilisateur. La surcouche de paiement est le checkout intégré de Polar. La story se construit et se vérifie en CI avec le faux fournisseur de `internal/server/billing/billingtest` ; le Verify en bac à sable Polar attend le compte Polar de l'utilisateur et ses clés en secrets Docker.
