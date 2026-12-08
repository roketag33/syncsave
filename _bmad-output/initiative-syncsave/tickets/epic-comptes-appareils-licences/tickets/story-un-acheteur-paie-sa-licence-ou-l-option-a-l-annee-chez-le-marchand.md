---
id: 4
type: story
title: "Un acheteur paie sa licence ou l'option à l'année chez le marchand"
parent: epic-comptes-appareils-licences
covers: [E07-REQ-44, E07-REQ-45, E07-REQ-46, E07-REQ-47, E07-REQ-48, E07-REQ-49, E07-REQ-50, E07-REQ-51, E07-REQ-52, E07-REQ-53, E07-REQ-54, E07-REQ-55, E07-REQ-56, E07-REQ-57, E07-REQ-58, E07-REQ-59, E07-REQ-60]
okrs: [OKR-7]
invariants: [INV-13, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - contracts/openapi/syncsave-v1.yaml
after: [2]
refined: true
hitl: false
risk: high
---

# Un acheteur paie sa licence ou l'option à l'année chez le marchand

## Description

Depuis un Appareil relié ou depuis le site, l'acheteur ouvre la page d'achat, paie chez le marchand de référence au même prix pour tous, et les webhooks signés du fournisseur activent la licence, enregistrent une licence non rattachée ou une précommande avec sa clé, repoussent l'option à l'année ou appliquent un remboursement (AD-15, ECR-27, PARC-10). Le module `billing` isole Paddle, principal, et Polar, de secours, derrière une seule interface, vérifiée dans l'intégration continue avec un faux fournisseur et des webhooks signés par un secret de test ; sans fournisseur configuré, l'achat disparaît et tout le reste marche. Personne n'intervient pour construire la story ; brancher les clés du mode test de Paddle est un contrôle humain différé, après la porte 1, qui ne bloque pas la story.

## Requirements

- **E07-REQ-44 — Interface de fournisseur :** Le module `billing` du Service doit isoler chaque fournisseur de paiement derrière une seule interface.
- **E07-REQ-45 — Deux adaptateurs :** Le Service doit offrir un adaptateur Paddle, principal, et un adaptateur Polar, de secours, choisis par configuration.
- **E07-REQ-46 — Aucun fournisseur :** IF aucun fournisseur de paiement n'est configuré, THEN le Service doit masquer l'achat et garder toutes ses autres fonctions.
- **E07-REQ-47 — Lien d'achat :** WHEN un Appareil relié demande l'achat, le Service doit rendre un lien d'achat qui porte une référence opaque à usage unique.
- **E07-REQ-48 — Page d'achat :** WHEN un acheteur ouvre la page d'achat, le Service doit présenter la licence à 12 € et l'option hébergée à 12 € par an.
- **E07-REQ-49 — Même prix :** Le Service doit présenter le même prix à chaque acheteur.
- **E07-REQ-50 — Aucun moyen de paiement chez nous :** Le Service ne doit recevoir ni stocker aucun numéro de carte ni autre moyen de paiement.
- **E07-REQ-51 — Webhook invalide :** IF la signature d'un webhook du fournisseur est invalide, THEN le Service doit rejeter l'événement sans rien changer.
- **E07-REQ-52 — Webhook rejoué :** IF un webhook déjà traité revient, THEN le Service doit l'accepter sans le traiter une seconde fois.
- **E07-REQ-53 — Achat rattaché :** WHEN le fournisseur confirme un achat qui porte une référence d'achat, le Service doit passer la licence de ce compte à « active ».
- **E07-REQ-54 — Achat sans compte :** WHEN le fournisseur confirme un achat sans référence d'achat, le Service doit enregistrer une licence active non rattachée, avec sa clé.
- **E07-REQ-55 — Précommande :** WHEN le fournisseur confirme une précommande payée, le Service doit enregistrer une licence « précommandée » non rattachée, avec sa clé.
- **E07-REQ-56 — Option achetée :** WHEN le fournisseur confirme l'achat de l'option à l'année, le Service doit repousser d'un an la fin de l'option, à son horloge.
- **E07-REQ-57 — Remboursement :** WHEN le fournisseur notifie un remboursement, le Service doit passer la licence à « remboursée » ou fermer l'option remboursée.
- **E07-REQ-58 (OKR-7) — Compteurs de vente :** WHEN le fondateur lance la commande des compteurs, le Service doit afficher les licences payées, les options à l'année et les remboursements.
- **E07-REQ-59 — Achat depuis le Démon :** WHEN le joueur lance l'achat sur un Appareil relié, le Démon doit afficher le lien d'achat du Service.
- **E07-REQ-60 — Page d'achat en trois langues :** La page d'achat doit présenter chaque texte en anglais, en français et en espagnol.

Critères propres à la story :

- Le Service doit garder seulement l'empreinte de chaque clé de licence reçue, lue sans espaces, tirets ni casse (E07-REQ-73, appliquée à l'enregistrement).
- La référence d'achat ne doit porter ni l'identifiant du Joueur ni aucune donnée personnelle ; elle expire après usage.
- Les secrets des fournisseurs (clé d'API, secret des webhooks) viennent de secrets Docker ou de fichiers montés, jamais de l'image ni de Git ; `deploy/roketlab/.env.example` en nomme les emplacements, sans valeur.
- Le faux fournisseur n'existe que dans les tests ; la configuration de production ne peut pas le choisir.
- Les textes de la page d'achat passent par `i18n/{en,fr,es}` ; l'intégration continue échoue si une clé manque (AD-22).
- Les dates de licence et d'option sont posées par l'horloge du Service, jamais par celle du fournisseur ni d'un Appareil (INV-16).

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues), `INV-16` (aucune horloge d'appareil).
- Must not change : le droit d'envoi suit les règles de la story 7.2 (trois Appareils, suspension seulement) ; un remboursement ne supprime aucune Sauvegarde ni Version (INV-15).
- Touch point : la story 1.2 enregistre aussi la précommande payée et son compteur par formule (E01-REQ-21, E01-REQ-26), à partir du même événement du fournisseur ; elle réutilise l'interface construite ici.
- Hors de cette story : ouverture des comptes Paddle et Polar, produits et prix configurés chez le marchand, clés réelles (porte 1, utilisateur) ; saisie de la clé par le joueur (7.3) ; plafond et suppression de l'option hébergée (E09).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E07-REQ-44, E07-REQ-45 | suite de conformité de l'interface lancée contre le faux fournisseur, l'adaptateur Paddle et l'adaptateur Polar | mêmes événements normalisés pour un même scénario ; adaptateur choisi par la configuration | test de conformité commun |
| E07-REQ-46 | Service lancé sans fournisseur | page d'achat absente, lien d'achat refusé avec un code stable ; synchro, compte et licence inchangés | test d'intégration |
| E07-REQ-47, E07-REQ-59 | `syncsave licence buy` sur un Appareil relié | lien d'achat affiché ; référence opaque, refusée à un second usage | test d'intégration |
| E07-REQ-48, E07-REQ-49, E07-REQ-60 | page d'achat ouverte en `/en`, `/fr`, `/es`, par deux visiteurs différents | 12 € et 12 € par an, identiques pour les deux ; textes dans les trois langues | test HTTP du Service |
| E07-REQ-50 | revue des routes et des tables | aucun champ de carte ni de moyen de paiement | test de contrat |
| E07-REQ-51 | webhook signé avec un mauvais secret, pour chaque adaptateur | rejet ; aucune licence changée | test négatif, signatures calculées avec un secret de test |
| E07-REQ-52 | même webhook valide envoyé deux fois | une seule licence ou option enregistrée ; compteur incrémenté une fois | test d'intégration |
| E07-REQ-53 | achat confirmé avec la référence d'un compte en essai | licence active ; le jeton suivant de l'Appareil donne le droit d'envoi | test de bout en bout, faux fournisseur |
| E07-REQ-54, E07-REQ-55 | achat sans référence, puis précommande payée | une licence active non rattachée et une licence « précommandée », chacune avec l'empreinte de sa clé | test d'intégration |
| E07-REQ-56 | achat de l'option à l'année, puis renouvellement | fin de l'option à un an, puis à deux ans, à l'horloge du Service | test d'intégration, horloge simulée |
| E07-REQ-57 | remboursement de la licence, puis de l'option | licence « remboursée », envoi suspendu à la synchro suivante ; option fermée | test de bout en bout |
| E07-REQ-58 (OKR-7) | `syncsave-server admin stats` après les cas ci-dessus | licences payées, options à l'année et remboursements comptés | test de la commande |

Verify: Dans GitHub Actions, avec le faux fournisseur et des webhooks signés par un secret de test : `syncsave licence buy` donne un lien, le faux fournisseur confirme l'achat, la licence passe à « active » et le Démon envoie de nouveau ; une signature fausse est rejetée, un webhook rejoué ne compte qu'une fois, un remboursement suspend l'envoi. Contrôle humain différé, après la porte 1, hors de l'intégration continue : l'utilisateur ouvre le compte Paddle, configure les produits, branche les clés du mode test dans les secrets de la pile, puis refait l'achat avec une carte de test et lit la licence active.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-comptes-appareils-licences/epic-comptes-appareils-licences.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15 module `billing`, AD-22, AD-23 ; Conventions de cohérence, configuration du Service)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#web-e01-e07
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-10--essai-terminé--récupérer-ses-sauvegardes
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, section Produit et vente
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Périmètre (Prix, formules et vente) ; Carte des epics, E07 (Saved for this epic)

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve, née du redécoupage de l'ancienne 7.2 : le paiement se construit sans compte marchand, derrière l'interface de fournisseur ; la story 1.2 la réutilise pour la précommande.
- Assumption: Les formats de webhook et de signature de Paddle Billing et de Polar viennent de leur documentation publique ; l'essai en mode test les confirme. `[HYPOTHÈSE]`
- Assumption: Le renouvellement de l'option à l'année repousse sa fin d'un an à partir de la fin en cours, ou de l'heure de réception si elle est passée. `[HYPOTHÈSE]`
- Assumption: La page d'achat suit DESIGN.md et la voix de la page de présentation (vouvoiement en français, tutoiement en espagnol) ; sans `ux-epic`, le builder suit ECR-04 et ECR-27. `[HYPOTHÈSE]`
- Open question: Qui émet la clé de licence chez Paddle, le marchand ou le Service ? L'interface rend la clé dans l'événement de paiement dans les deux cas ; la réponse se lit pendant l'essai en mode test. (utilisateur après la porte 1, puis cette story)
- Open question: Conditions générales de vente et identité de l'éditeur (OQ-31) : un emplacement marqué sur la page d'achat ; pas d'ouverture publique de la vente sans eux. (utilisateur, ne bloque pas la construction)
- Contrôle en plus (risque élevé) : un webhook d'achat arrivé avant la création du compte de sa référence, ou après son expiration, ne doit jamais perdre l'achat : la licence est enregistrée non rattachée, avec sa clé.
