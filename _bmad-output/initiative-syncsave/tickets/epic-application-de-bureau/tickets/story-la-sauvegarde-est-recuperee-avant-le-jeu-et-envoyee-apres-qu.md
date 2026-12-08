---
id: 3
type: story
title: "La sauvegarde est récupérée avant le jeu et envoyée après, quel que soit le lanceur"
parent: epic-application-de-bureau
covers: [E04-REQ-96, E04-REQ-97, E04-REQ-98, E04-REQ-99, E04-REQ-100, E04-REQ-101, E04-REQ-102, E04-REQ-103, E04-REQ-104, E04-REQ-105, E04-REQ-106, E04-REQ-107]
okrs: [OKR-3, OKR-4]
invariants: [INV-3, INV-9, INV-16, INV-18]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/localapi/localapi-v1.yaml
  - internal/client/procs/procs.go
after: [2]
refined: true
hitl: false
risk: high
---

# La sauvegarde est récupérée avant le jeu et envoyée après, quel que soit le lanceur

## Description

L'accroche au lancement du bureau (OQ-17, AD-17) : le Démon surveille les processus des émulateurs du catalogue, récupère les Têtes à leur démarrage et envoie à leur fermeture ; `syncsave run -- <commande>` offre une porte bloquante de 10 s au plus, utilisable dans n'importe quel lanceur (raccourci, Steam en mode Bureau, ES-DE). Un Conflit ouvert s'affiche avant le jeu, par les cartes de la story 4.2. Le Démon mesure le délai d'envoi (OKR-4) et les sessions sans intervention (OKR-3). Un spike, manuel, vérifie avec Eden réel le moment où l'émulateur lit la sauvegarde pendant sa liste de jeux. Personne n'intervient pendant la construction.

## Requirements

- **E04-REQ-96 — Émulateur lancé :** WHEN un émulateur du catalogue démarre hors de `syncsave run`, le Démon doit récupérer les Têtes de ses Sauvegardes.
- **E04-REQ-97 — Aucune écriture pendant le jeu :** IF une Tête récupérée ne peut être écrite parce que l'émulateur tourne, THEN le Démon doit laisser la Sauvegarde « En retard », sans rien écrire.
- **E04-REQ-98 — Émulateur fermé :** WHEN un émulateur du catalogue se ferme, le Démon doit lancer l'envoi de ses Sauvegardes changées.
- **E04-REQ-99 — Porte bloquante :** WHEN le joueur lance `syncsave run -- <commande>`, le Démon doit finir la récupération avant de lancer la commande, en 10 secondes au plus.
- **E04-REQ-100 — Porte dépassée :** IF la récupération dépasse 10 secondes, THEN `syncsave run` doit lancer la commande et marquer les Sauvegardes concernées « Non vérifiée ».
- **E04-REQ-101 — Fin de commande :** WHEN la commande lancée par `syncsave run` se termine, le Démon doit lancer l'envoi des Sauvegardes changées.
- **E04-REQ-102 — Code de sortie :** `syncsave run` doit rendre le code de sortie de la commande lancée.
- **E04-REQ-103 — Conflit avant le jeu :** IF la récupération de `syncsave run` trouve un Conflit ouvert, THEN l'application doit présenter ce Conflit avant le lancement de la commande.
- **E04-REQ-104 — Plus tard au lancement :** WHEN le joueur reporte ce Conflit, `syncsave run` doit lancer la commande avec la version de cet Appareil.
- **E04-REQ-105 — Sans application :** IF aucune application n'est ouverte pendant `syncsave run`, THEN le Démon doit lancer la commande avec la version de cet Appareil et garder le Conflit ouvert.
- **E04-REQ-106 (OKR-4) — Délai d'envoi :** WHEN le Service accepte la Version envoyée après une sortie, le Démon doit enregistrer en horloge monotone la durée depuis la sortie.
- **E04-REQ-107 (OKR-3) — Session sans intervention :** WHEN une session de jeu se termine, le Démon doit enregistrer si la récupération et l'envoi ont réussi sans action du joueur.

Critères propres à la story :

- `syncsave run` doit exister en sous-commande et passer par l'API locale quand un Démon tient l'état local, comme les autres opérations (AD-03) ; ses opérations figurent dans `contracts/localapi/localapi-v1.yaml`.
- La surveillance des processus doit réutiliser `internal/client/procs` ; les noms d'exécutables viennent des Adaptateurs du catalogue, jamais d'une liste codée dans le Démon.
- `syncsave run` doit transmettre à la commande ses arguments sans les réinterpréter, et marcher avec un chemin Windows qui contient des espaces.
- Une session interrompue par un redémarrage est marquée « interrompue » et sort du calcul (AD-16).
- Les mesures partent seulement avec l'accord du joueur, par le relais de la story 2.4 (INV-19).
- Le spike consigne dans les Notes de cette story, ou dans un fichier qu'il nomme, le moment où Eden lit la sauvegarde et la marge mesurée.

## Invariants & Boundaries

- Binding invariants : `INV-3` (aucune écriture pendant que l'émulateur tourne ; aucune Version locale non envoyée remplacée), `INV-9` (« Non vérifiée » signalée), `INV-16` (durées en horloge monotone), `INV-18` (« Plus tard » lance le jeu avec la version de cet Appareil et garde le Conflit ouvert).
- Must not change : la règle d'E02-REQ-26 (aucune écriture d'un dossier pendant que son émulateur tourne) ; les opérations `prepare` et `finish` de l'API locale ; la porte de 10 s d'AD-17.
- Hors de cette story : raccourcis Steam en mode Jeu et plugin Decky (E05) ; création d'un raccourci du bureau par l'application (question ouverte, Sally) ; intégration à ES-DE, EmuDeck ou RetroDECK (après le MVP).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-96, E04-REQ-97 | émulateur simulé démarré, Tête plus récente sur le Service | Tête récupérée ; Sauvegarde « En retard » ; dossier intact tant que le processus tourne | test d'intégration, lister de processus simulé |
| E04-REQ-98 | émulateur simulé fermé après une écriture | envoi lancé ; Sauvegarde « À jour » | test d'intégration |
| E04-REQ-99, E04-REQ-102 | `syncsave run -- <émulateur simulé>` avec une Tête plus récente | dossier écrit avant le lancement ; code de sortie de la commande rendu (0 puis 3) | test de bout en bout, Linux et Windows |
| E04-REQ-100 | Service qui ne répond pas | commande lancée après 10 s au plus ; Sauvegardes « Non vérifiée » | test d'intégration, horloge monotone simulée |
| E04-REQ-101 | commande qui écrit puis se termine | envoi lancé à la fin | test de bout en bout |
| E04-REQ-103, E04-REQ-104 | Conflit ouvert, application ouverte, « Plus tard » | carte présentée avant le lancement ; commande lancée avec la version locale ; Conflit toujours ouvert | test de bout en bout, interface servie au navigateur |
| E04-REQ-105 | Conflit ouvert, aucune application | commande lancée avec la version locale ; Conflit toujours ouvert | test d'intégration |
| E04-REQ-106 (OKR-4) | Version acceptée 3 s après la sortie, horloge monotone simulée | durée de 3 000 ms enregistrée | test unitaire du Démon |
| E04-REQ-107 (OKR-3) | session sans action, puis session où le joueur a tranché un Conflit | première comptée sans intervention, seconde avec | test unitaire du Démon |

Verify: Dans GitHub Actions, un émulateur simulé lancé par `syncsave run` démarre sur la dernière Version, son code de sortie est rendu et l'envoi part à la fermeture, avec la durée monotone enregistrée ; un Service muet fait démarrer la commande après 10 s en « Non vérifiée » ; un émulateur qui tourne n'est jamais écrit. Contrôle manuel différé : spike avec Eden réel sur le PC du fondateur, jeu lancé depuis un raccourci `syncsave run`, sauvegarde partie dans le délai d'OKR-4.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-03, AD-16, AD-17 ; Réponses aux questions techniques du PRD, OQ-17)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#choix-et-sécurité
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#cas-particuliers
- contract — contracts/localapi/localapi-v1.yaml
- code — internal/client/procs/procs.go

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-17 : quelle accroche au lancement sur le bureau (surveillance des processus, raccourci syncsave run, Steam, ES-DE) ? » résolue sur l'approche : surveillance des processus plus `syncsave run` ; le spike de la story fixe le détail (moment de la récupération pendant la liste de jeux d'Eden).
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — L'ajout d'un appareil par code passe à la story 5 ; le spike avec Eden réel devient un contrôle manuel différé.
- Assumption: La porte sûre est `syncsave run` ; la surveillance des processus récupère sans écrire pendant que l'émulateur tourne (E02-REQ-26). Si le spike montre qu'Eden ne lit la sauvegarde qu'au lancement d'un jeu, assouplir la règle demande une décision d'architecture (Winston), pas cette story. `[HYPOTHÈSE]`
- Open question: Faut-il un raccourci du bureau créé par l'application pour lancer un émulateur par `syncsave run` ? Aucun écran de l'UX ne le décrit. (Sally, `ux-epic` E04 ; ne bloque pas)
