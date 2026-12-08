---
id: 2
type: story
title: "Les sauvegardes des forks de Ryujinx suivent le joueur malgré l'index imkvdb"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-19, E03-REQ-20, E03-REQ-21, E03-REQ-22, E03-REQ-23, E03-REQ-24, E03-REQ-25, E03-REQ-26, E03-REQ-27]
okrs: [OKR-6]
invariants: [INV-3, INV-9, INV-14]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - contracts/catalog/adapter.schema.json
after: [1, "2.3"]
refined: true
hitl: false
risk: high
---

# Les sauvegardes des forks de Ryujinx suivent le joueur malgré l'index imkvdb

## Description

Les adaptateurs des forks de Ryujinx retrouvent le dossier de sauvegarde d'un jeu en lisant l'index imkvdb, propre à chaque appareil, et le Démon n'écrit que dans un SaveDataId déjà présent, sans jamais toucher l'index `[DÉCISION DÉLÉGUÉE 2026-12-07 : OQ-18]`. La seconde disposition d'Eden est gérée par le même travail. La première tâche est le spike nommé par l'architecture : lire comment Eden, Lichii et les forks de Ryujinx écrivent l'index et la seconde disposition, avant tout code d'écriture.

## Requirements

- **E03-REQ-19 — Forks trouvés :** WHEN le Démon démarre, il doit trouver chaque fork de Ryujinx du catalogue installé à son emplacement par défaut, sans chemin saisi.
- **E03-REQ-20 — Lecture de l'index :** Le Démon doit retrouver le dossier de sauvegarde d'un jeu d'un fork de Ryujinx par son TitleID et le profil local, en lisant l'index imkvdb.
- **E03-REQ-21 — Index jamais écrit :** Le Démon ne doit jamais créer, modifier ni supprimer une entrée de l'index imkvdb.
- **E03-REQ-22 — SaveDataId présent :** WHEN le Démon écrit une Version reçue dans un fork de Ryujinx, il doit l'écrire dans le SaveDataId déjà présent du jeu et du profil.
- **E03-REQ-23 — Jeu jamais lancé :** IF un jeu du compte n'a aucune entrée imkvdb sur l'Appareil, THEN le Démon doit demander au joueur de lancer ce jeu une fois.
- **E03-REQ-24 — Première liaison :** WHEN le jeu lancé une fois a créé sa sauvegarde, le Démon doit traiter sa Liaison comme une première liaison (INV-17, AD-07).
- **E03-REQ-25 — Index illisible :** IF l'index imkvdb est illisible ou d'un format inconnu, THEN le Démon doit passer les Sauvegardes de cet émulateur à l'état « Échec », sans y écrire.
- **E03-REQ-26 — Même jeu, Eden et fork :** WHEN Eden et un fork de Ryujinx gardent le même TitleID, le Démon doit relier leurs Liaisons à la même Sauvegarde.
- **E03-REQ-27 — Seconde disposition d'Eden :** Le Démon doit choisir la disposition d'Eden par l'existence de ses dossiers, sans jamais en créer.

## Invariants & Boundaries

- Binding invariants : `INV-3` (jamais d'écrasement non envoyé), `INV-9` (échec visible), `INV-14` (aucun chemin à saisir).
- Must not change : la stratégie `eden_profile_uuid` et les Sauvegardes d'Eden et de Lichii existantes (E02) ; la famille `switch-save-fs` commune (AD-10) ; aucune entrée imkvdb créée, aucun dossier de profil construit (AD-08).
- Must not change : la copie avant écriture, l'écriture atomique et le report pendant que l'émulateur tourne (AD-07) valent aussi pour les forks de Ryujinx.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| Spike OQ-18 | lecture du code d'écriture de l'index par Eden, Lichii et un fork de Ryujinx | note du spike dans le plan de la story : format de l'index, champs lus, seconde disposition d'Eden ; fixtures d'index tirées de cette lecture | revue du plan |
| E03-REQ-19 | appareil simulé sous Windows puis sous Linux, fork installé à son emplacement par défaut | fork trouvé, méthode « seul » | test de détection |
| E03-REQ-20 | fixture d'index qui associe deux TitleID à deux SaveDataId pour un profil | chaque jeu relié à son dossier de SaveDataId | test du Cœur |
| E03-REQ-21, E03-REQ-22 | second Démon simulé, fork avec une sauvegarde du jeu ; Version reçue d'Eden | Version écrite dans le SaveDataId présent ; index identique octet pour octet avant et après | test de bout en bout à deux Démons simulés |
| E03-REQ-23 | fork sans entrée imkvdb pour un jeu du compte | aucune écriture ; l'API locale porte une cause « lancer le jeu une fois » | test du Démon |
| E03-REQ-24 | même cas, puis le jeu crée sa sauvegarde (fixture) avec un contenu différent de la Tête | Conflit à deux Versions ; contenu identique : rapprochement sans Conflit | test de bout en bout |
| E03-REQ-25 | index tronqué, puis d'un format inconnu | Sauvegardes du fork à l'état « Échec » avec leur cause ; aucun fichier écrit | test négatif |
| E03-REQ-26 | Eden et un fork sur le même appareil simulé, même TitleID | une seule Sauvegarde ; deux Liaisons | test du Démon |
| E03-REQ-27 | dossier Eden de la seconde disposition seulement ; puis de la première seulement | chaque disposition lue et écrite à sa place ; aucun dossier de l'autre disposition créé | test du Cœur |
| INV-3 | fork avec une modification non envoyée ; Version reçue | aucune écriture ; la modification part d'abord | test de non-écrasement |

Verify: Dans GitHub Actions, deux Démons simulés face à un seul Service : une sauvegarde faite dans Eden sur le premier reprend dans un fork de Ryujinx sur le second, où le jeu a déjà une sauvegarde ; l'index imkvdb du second reste identique octet pour octet. Sur un troisième appareil simulé sans entrée imkvdb, rien n'est écrit et l'API locale demande de lancer le jeu une fois.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/epic-catalogue-et-identite-des-jeux.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07, AD-08, AD-10 ; Réponses aux questions techniques du PRD, OQ-18)
- context — _bmad-output/initiative-syncsave/contexte-infra-et-usage.md (dispositions d'Eden et de Lichii)
- contract — contracts/catalog/adapter.schema.json

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — OQ-18 : aucune nouvelle entrée imkvdb au MVP ; écriture seulement dans un SaveDataId déjà présent ; un jeu sans sauvegarde sur l'Appareil se lance une fois, puis la première liaison ouvre un Conflit (AD-07). Le spike reste la première tâche.
- Assumption: [HYPOTHÈSE : le premier fork de Ryujinx du catalogue est le fork maintenu le plus répandu au moment de la construction ; le constructeur le nomme dans le plan avec sa source, et un autre fork s'ajoute ensuite par le catalogue seul s'il garde la même disposition].
- Assumption: Les fixtures d'index imkvdb sont construites à partir du format lu par le spike, jamais copiées d'une console ou d'un firmware (INV-2).
- Assumption: La nouvelle stratégie de traduction (lecture de l'index) et la seconde disposition d'Eden étendent le schéma du catalogue, dont E03 est propriétaire ; un Démon plus ancien refuse le catalogue qui les utilise (E03-REQ-10).
- Contrôle en plus (risque élevé) : lancer l'émulateur simulé pendant l'écriture d'une Version reçue et vérifier que ni l'index ni le SaveDataId ne sont touchés avant sa fermeture.
