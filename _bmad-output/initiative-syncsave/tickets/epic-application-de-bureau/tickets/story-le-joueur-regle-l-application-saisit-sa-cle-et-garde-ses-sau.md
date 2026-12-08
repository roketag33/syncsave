---
id: 6
type: story
title: "Le joueur règle l'application, saisit sa clé et garde ses sauvegardes quand la licence s'arrête"
parent: epic-application-de-bureau
covers: [E04-REQ-84, E04-REQ-85, E04-REQ-86, E04-REQ-87, E04-REQ-88, E04-REQ-89, E04-REQ-90, E04-REQ-91, E04-REQ-92, E04-REQ-93, E04-REQ-94, E04-REQ-95]
invariants: [INV-13, INV-15, INV-19, INV-20]
context:
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/localapi/localapi-v1.yaml
after: [5, "7.2", "7.3"]
refined: true
hitl: false
risk: medium
---

# Le joueur règle l'application, saisit sa clé et garde ses sauvegardes quand la licence s'arrête

## Description

L'onglet Réglages (ECR-26), le troisième choix de l'accueil `account.key` (ECR-10), l'écran ECR-27 quand le Démon suspend l'envoi pour la licence, et les notifications système (ECR-23). L'application consomme la licence et sa cause de suspension (7.2, E07-REQ-34), la saisie de la clé et le lien de l'espace compte (7.3, E07-REQ-79) et le lien d'achat (7.4, E07-REQ-59), tous par l'API locale. Personne n'intervient.

## Requirements

- **E04-REQ-84 — Clé à l'accueil :** WHEN le joueur choisit `account.key`, l'application doit transmettre au Démon la clé saisie ou collée.
- **E04-REQ-85 — Clé refusée :** IF le Démon refuse la clé de licence, THEN l'application doit afficher `licence.key_invalid`.
- **E04-REQ-86 — Réglages :** L'onglet Réglages doit offrir la langue, le démarrage avec la session, les rapports anonymes, le compte, la licence, le stockage et « À propos ».
- **E04-REQ-87 — Langue changée :** WHEN le joueur change la langue, l'application doit présenter chaque texte dans la nouvelle langue, sans redémarrer.
- **E04-REQ-88 — Accord retiré :** WHEN le joueur décoche les rapports anonymes, le Démon doit cesser tout envoi de rapport.
- **E04-REQ-89 — Licence affichée :** L'onglet Réglages doit afficher l'état de la licence et les jours d'essai restants, comptés par le Service.
- **E04-REQ-90 — Espace compte :** WHEN le joueur ouvre l'espace compte, l'application doit ouvrir dans le navigateur le lien d'accès que rend le Démon.
- **E04-REQ-91 — Licence suspendue :** WHILE le Démon expose une suspension pour la licence, l'application doit afficher ECR-27 dans la variante de sa cause.
- **E04-REQ-92 — Récupération gardée :** WHILE l'envoi est suspendu pour la licence, l'application doit garder ouverts « Récupérer mes sauvegardes », la restauration et l'export.
- **E04-REQ-93 — Achat sur le site :** WHEN le joueur choisit « Acheter la licence », l'application doit ouvrir dans le navigateur le lien d'achat que rend le Démon.
- **E04-REQ-94 — Notifications limitées :** L'application doit notifier le système seulement pour un Conflit détecté, un échec de plus de 15 minutes, un stockage déconnecté ou un essai bientôt terminé.
- **E04-REQ-95 — Aucune notification de réussite :** L'application ne doit émettre aucune notification pour un envoi réussi.

Critères propres à la story :

- La clé se saisit dans un champ unique qui accepte le collage ; la normalisation (espaces, tirets, casse) reste au Service (E07-REQ-73).
- ECR-27 s'affiche une fois par cause, puis reste accessible depuis Réglages > Licence ; texte `licence.paused` pour l'essai terminé ; les variantes « Remboursée » et « Non vérifiable » utilisent les clés que fixe E07, ou un emplacement marqué si elles manquent encore.
- Le jour d'essai restant et toute date de fin viennent du Service, jamais de l'horloge de l'Appareil (INV-16).
- Le démarrage avec la session se règle par l'entrée posée par la story 4.1.
- Les nouvelles clés de texte doivent exister en anglais, en français et en espagnol (INV-13).

## Invariants & Boundaries

- Binding invariants : `INV-13` (trois langues), `INV-15` (licence jamais otage : récupération, restauration et export gardés), `INV-19` (retrait de l'accord respecté), `INV-20` (la clé de licence, jamais un mot de passe).
- Must not change : la règle de suspension du Démon et du Service (7.2) ; aucune Sauvegarde touchée pour une raison de licence (E07-REQ-33) ; aucun achat dans l'application, seulement l'ouverture de la page du site (OQ-3).
- Hors de cette story : variante `hosting.ended` de l'option hébergée (E09) ; connexion du stockage du joueur dans les réglages (E08) ; « Relier cet appareil à un autre compte » (mis de côté, voir les Notes de l'epic).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-84 | clé d'une précommande collée à l'accueil, avec espaces et tirets | compte créé à licence active, sans essai | test de bout en bout, faux fournisseur de E07 |
| E04-REQ-85 | clé inconnue | `licence.key_invalid` affiché | test de bout en bout |
| E04-REQ-86, E04-REQ-87 | onglet Réglages, langue passée au français puis à l'espagnol | toutes les rubriques présentes ; textes changés sans redémarrage | test de composant |
| E04-REQ-88 | rapports décochés après un accord | aucune requête vers `/v1/telemetry` ensuite | test négatif sur un Service de test qui compte les requêtes |
| E04-REQ-89 | essai entamé depuis 3 jours (horloge du Service simulée) | « 11 jours restants » | test de bout en bout |
| E04-REQ-90 | « Ouvrir l'espace compte » | le navigateur reçoit le lien d'accès rendu par le Démon | test de la couche native, ouverture simulée |
| E04-REQ-91, E04-REQ-92 | essai de plus de 14 jours (horloge du Service simulée) | ECR-27 avec `licence.paused` ; « Récupérer mes sauvegardes » écrit la dernière Version ; restauration et export possibles | test de bout en bout |
| E04-REQ-93 | « Acheter la licence » | le navigateur reçoit le lien d'achat rendu par le Démon | test de la couche native, ouverture simulée |
| E04-REQ-94, E04-REQ-95 | Conflit détecté, échec de 16 min, envoi réussi | une notification pour le Conflit et l'échec ; aucune pour l'envoi réussi | test unitaire de la règle des notifications |

Verify: Dans GitHub Actions, horloge du Service simulée : un essai terminé fait afficher ECR-27, « Récupérer mes sauvegardes » écrit la dernière Version et la restauration reste possible ; une clé de précommande saisie à l'accueil crée un compte à licence active ; une clé fausse affiche `licence.key_invalid` ; la langue change sans redémarrage ; décocher les rapports arrête tout envoi.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-de-licence
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-10--essai-terminé--récupérer-ses-sauvegardes
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-15, AD-21, AD-22)
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve : les écrans qui consomment la licence (7.2), la clé et l'espace compte (7.3) se construisent après eux, pour que 4.5 n'attende que 7.1.
- Assumption: Seuil de 15 minutes pour notifier un échec, repris de l'UX (ECR-23). `[HYPOTHÈSE]`
- Assumption: L'accord des rapports vit dans le Démon (story 4.5) ; l'application ne garde que la langue et ses propres préférences d'affichage. `[HYPOTHÈSE]`
