---
id: 2
type: story
title: "La sauvegarde passe d'Eden à Lichii sur le même PC, même hors réseau"
parent: epic-synchro-switch-sur-pc
covers: [E02-REQ-23, E02-REQ-24, E02-REQ-25, E02-REQ-26, E02-REQ-27, E02-REQ-28, E02-REQ-29, E02-REQ-30, E02-REQ-31, E02-REQ-32, E02-REQ-33, E02-REQ-34, E02-REQ-35, E02-REQ-36, E02-REQ-37, E02-REQ-38, E02-REQ-39, E02-REQ-40, E02-REQ-41, E02-REQ-42]
okrs: [OKR-4]
invariants: [INV-3, INV-6, INV-7, INV-9, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
after: [1]
refined: true
hitl: false
risk: high
---

# La sauvegarde passe d'Eden à Lichii sur le même PC, même hors réseau

## Description

À la sortie d'Eden, le Démon recopie la nouvelle Version dans Lichii s'il est fermé et sans modification non envoyée, même hors réseau, puis l'envoie au Service dès que le réseau revient. Cette story pose l'écriture sûre, la décision à trois points, la file d'envoi et les sept états que toutes les interfaces afficheront.

## Requirements

- **E02-REQ-23 — Décision à trois points :** Le Cœur doit choisir envoi, récupération, conflit ou rien en comparant base, état local et Tête connue, par empreinte seulement.
- **E02-REQ-24 — Copie avant écriture :** WHEN le Démon va écrire une Version reçue, il doit d'abord archiver la version locale dans le coffre.
- **E02-REQ-25 — Écriture atomique :** Le Démon doit écrire une Version reçue dans un emplacement temporaire voisin, puis la mettre en place par renommage.
- **E02-REQ-26 — Émulateur ouvert :** IF le processus de l'émulateur de la Liaison tourne, THEN le Démon doit reporter l'écriture jusqu'à sa fermeture.
- **E02-REQ-27 — Empreinte fraîche :** WHEN le Démon va écrire une Version reçue, il doit recalculer juste avant l'empreinte complète des fichiers locaux.
- **E02-REQ-28 — Jamais d'écrasement non envoyé :** IF une Liaison porte une modification non envoyée, THEN le Démon doit refuser d'y écrire une Version reçue.
- **E02-REQ-29 — Propagation locale :** WHEN une nouvelle Version d'Eden est prête, le Démon doit l'écrire dans Lichii si Lichii est fermé et sans modification non envoyée.
- **E02-REQ-30 — Propagation hors réseau :** WHILE le Service est injoignable, le Démon doit faire la propagation locale entre Eden et Lichii.
- **E02-REQ-31 — Conflit local :** IF Eden et Lichii ont tous deux écrit depuis leur base commune, THEN le Démon doit ouvrir un Conflit.
- **E02-REQ-32 — Famille de format :** IF deux Liaisons n'ont ni la même famille de format ni des familles déclarées compatibles, THEN le Démon doit refuser de les synchroniser.
- **E02-REQ-33 — Suppression jamais propagée :** IF une Sauvegarde disparaît localement, THEN le Démon doit la passer à l'état « absente » sans propager de suppression.
- **E02-REQ-34 — Fichier stable :** Le Démon doit attendre la durée de stabilité de l'Adaptateur avant d'envoyer une Sauvegarde.
- **E02-REQ-35 — Rétrécissement :** IF une Version est vide ou plus petite que la moitié de sa base, THEN le Démon doit refuser de l'envoyer sans confirmation du joueur.
- **E02-REQ-36 — Envoi à la sortie :** WHEN l'opération `finish` s'exécute, le Démon doit envoyer la nouvelle Version de la Sauvegarde.
- **E02-REQ-37 — File d'envoi :** IF le Service est injoignable à la sortie, THEN le Démon doit garder la Version en file, à l'état « Envoi en attente ».
- **E02-REQ-38 — Rattrapage :** WHEN le Démon démarre, se réveille ou retrouve le réseau, il doit reprendre la file d'envoi.
- **E02-REQ-39 — Synchroniser maintenant :** WHEN le joueur lance « Synchroniser maintenant », le Démon doit synchroniser toutes les Liaisons.
- **E02-REQ-40 — Sept états :** Le Démon doit exposer pour chaque Sauvegarde un des sept états du diagramme d'états du PRD.
- **E02-REQ-41 — Échec visible :** IF un envoi est refusé ou le stockage est en erreur, THEN le Démon doit passer la Sauvegarde à l'état « Échec » avec sa cause.
- **E02-REQ-42 (OKR-4) — Délai d'envoi :** WHEN le Service accepte une Version envoyée par `finish`, le Démon doit enregistrer le délai depuis la sortie, en horloge monotone.

## Invariants & Boundaries

- Binding invariants : `INV-3` (jamais d'écrasement non envoyé), `INV-6` (jamais l'horloge), `INV-7` (copie avant écriture), `INV-9` (échec visible), `INV-16` (aucune horloge d'appareil).
- Must not change : le format de Version et la validation conditionnelle de la story 1.
- Hors de cette story : accroche au lancement définitive (E04, OQ-17).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E02-REQ-23 | base, local et Tête connue variés (rien, local seul, Tête seule, les deux) ; dates de fichiers falsifiées | rien, envoi, récupération, conflit ; la date ne change aucune décision | tests unitaires sur cas fixes |
| E02-REQ-24, E02-REQ-25, E02-REQ-27 | écriture d'une Version reçue dans Lichii | copie dans `vault/` avant ; écriture temporaire puis renommage ; empreinte recalculée juste avant | test d'intégration |
| E02-REQ-26 | Lichii ouvert (processus présent) | écriture reportée ; faite à la fermeture | test d'intégration |
| E02-REQ-28 | Lichii porte une modification non envoyée | aucune écriture ; Conflit ou envoi selon la décision | test négatif (CM-1) |
| E02-REQ-29, E02-REQ-30 | Service arrêté, sauvegarde modifiée dans Eden, `syncsave finish` | Lichii contient la nouvelle Version | test de bout en bout hors réseau |
| E02-REQ-31 | Eden et Lichii modifiés tous deux depuis la base | Conflit « Eden sur ce PC » / « Lichii sur ce PC » ; rien d'écrasé | test négatif |
| E02-REQ-32 | Liaison d'une famille non compatible | synchro refusée, état « Échec » avec cause | test négatif |
| E02-REQ-33 | dossier de sauvegarde supprimé localement | état « absente » ; aucune suppression au Service ni dans l'autre Liaison | test négatif |
| E02-REQ-34, E02-REQ-35 | fichier modifié depuis moins que la durée de stabilité ; Version vide ou réduite de plus de moitié | envoi différé ; envoi refusé sans confirmation | tests négatifs |
| E02-REQ-36, E02-REQ-37, E02-REQ-38 | `finish` avec Service arrêté, puis Service relancé | état « Envoi en attente », puis envoi automatique et « À jour » | test de bout en bout |
| E02-REQ-39 | `syncsave sync` | toutes les Liaisons synchronisées | test d'intégration |
| E02-REQ-40, E02-REQ-41 | parcours de tous les cas ci-dessus ; stockage en erreur | chaque Sauvegarde porte un des sept états ; « Échec » porte sa cause | test d'intégration |
| INV-3 | un cas fixe de non-écrasement cassé volontairement | l'intégration continue échoue et bloque la livraison (CM-1) | test du pipeline |
| E02-REQ-42 (OKR-4) | `finish` puis Version acceptée | délai en millisecondes d'horloge monotone enregistré localement | test unitaire avec horloge simulée |

Verify: Sur le PC du fondateur, Service arrêté : jouer dans Eden (ou modifier une copie de sa sauvegarde), lancer `syncsave finish`, ouvrir Lichii et retrouver la progression ; relancer le Service et voir l'état repasser « À jour » avec un délai d'envoi enregistré.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-synchro-switch-sur-pc/epic-synchro-switch-sur-pc.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-05, AD-07, AD-08, AD-10, AD-16, AD-17 ; Conventions de cohérence)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-03--même-pc--eden-puis-lichii
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#modèles-détat
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Noms partagés et coutures (diagramme d'états), Parcours UJ-2

## Notes

- Open question: OQ-23 — la famille `switch-save-fs` est-elle vraiment commune à Eden et Lichii ? Vérifier sur les sauvegardes du fondateur au début de la story ; sinon, déclarer les familles compatibles dans le catalogue. (E02) → Résolu en partie le 2026-12-07 [DÉCISION DÉLÉGUÉE] : la réponse de l'architecture est retenue (AD-10, famille commune) ; la vérification sur les sauvegardes du fondateur reste à faire au début de la story, avec le même repli. Les sept états affichés sont confirmés par l'architecture v1.2.0 et l'UX v1.2.0.
- Assumption: Faute d'accroche (OQ-17), `finish` s'appelle par la ligne de commande et à la fin du processus de l'émulateur déclaré par l'Adaptateur.
- Contrôle en plus (risque élevé) : rejouer la suite de cas fixes (conflit, rétrécissement, hors réseau, deux Liaisons sur un PC) sur une copie réelle des 25 fichiers du fondateur.
- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Suites de la revue de la story 2.1, à traiter au début de cette story : (1) une règle de portabilité des chemins entre systèmes, écrite dans `contracts/archive/version-format.md` et appliquée par le Service avant d'accepter une Version : noms réservés de Windows (`CON`, `NUL`…), `:` hors du premier segment, point ou espace final, chemins qui ne diffèrent que par la casse ; (2) une ACL réservée au propriétaire quand `--state-dir` ou `SYNCSAVE_STATE_DIR` pointe hors du profil Windows (AD-03) ; (3) rattacher un envoi à un Conflit ouvert (INV-18), et ne pas décider « à jour » sur la seule base locale.
