---
id: 4
type: story
title: "L'application trouve les sauvegardes des émulateurs dans un dossier que le joueur autorise"
parent: epic-application-android
covers: [E10-REQ-19, E10-REQ-20, E10-REQ-21, E10-REQ-22, E10-REQ-23, E10-REQ-24, E10-REQ-25, E10-REQ-26, E10-REQ-27, E10-REQ-28, E10-REQ-29, E10-REQ-30, E10-REQ-31, E10-REQ-32, E10-REQ-33, E10-REQ-34]
invariants: [INV-1, INV-2, INV-9, INV-13, INV-14]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/catalog/adapter.schema.json
  - contracts/catalog/signed-catalog.md
  - catalog/v0/catalog.json
  - internal/core/detect/detect.go
  - internal/core/detect/retroarch.go
  - internal/core/adapters/adapters.go
  - .github/workflows/ci.yml
after: [3, "3.5"]
refined: true
hitl: false
risk: high
---

# L'application trouve les sauvegardes des émulateurs dans un dossier que le joueur autorise

## Description

Le joueur choisit un émulateur de jeu dans la liste de ceux installés, autorise son dossier dans le sélecteur d'Android ouvert au bon endroit, puis voit ses jeux reliés aux mêmes Sauvegardes que sur son PC. L'application lit ces dossiers et n'y écrit encore rien.

## Requirements

- **E10-REQ-19 — Émulateurs proposés :** L'application doit proposer les émulateurs de jeu installés que le catalogue déclare pour Android.
- **E10-REQ-20 — Catalogue Android :** Le catalogue doit pouvoir déclarer pour un Adaptateur ses paquets Android et leur dossier de départ, par un ajout compatible au format.
- **E10-REQ-21 — Sélecteur au bon endroit :** WHEN le joueur autorise un émulateur, l'application doit ouvrir le sélecteur d'Android sur le dossier attendu.
- **E10-REQ-22 — Aucun chemin tapé :** L'application ne doit jamais demander de taper un chemin.
- **E10-REQ-23 — Accès durable :** WHEN le joueur autorise un dossier, l'application doit garder l'accès après un redémarrage.
- **E10-REQ-24 — Mauvais dossier :** IF le dossier choisi ne contient pas la disposition attendue, THEN l'application doit le refuser et montrer lequel choisir.
- **E10-REQ-25 — Dossier parent accepté :** WHEN le joueur choisit un dossier qui contient celui attendu, l'application doit trouver ce dernier seule. `[HYPOTHÈSE : trois niveaux au plus]`
- **E10-REQ-26 — Même Sauvegarde :** L'application doit donner à une Sauvegarde la même clé canonique que le Démon du PC.
- **E10-REQ-27 — Dossier des jeux :** WHERE l'identité vient de l'empreinte d'une ROM, l'application doit proposer d'autoriser le dossier des jeux en lecture seule.
- **E10-REQ-28 — Sans dossier des jeux :** IF le joueur refuse ce dossier, THEN l'application doit présenter les jeux à confirmer.
- **E10-REQ-29 — Profils :** IF un émulateur de jeu a plusieurs profils, THEN l'application doit faire choisir le joueur une fois.
- **E10-REQ-30 — Périmètre :** L'application ne doit envoyer aucun octet d'une ROM, d'un BIOS, d'une clé, d'un firmware ou d'un save state.
- **E10-REQ-31 — Accès retiré :** IF Android ou le joueur retire un accès, THEN l'application doit afficher « Échec » et proposer de l'autoriser de nouveau.
- **E10-REQ-32 — Pas de suppression déduite :** IF un dossier devient illisible, THEN l'application ne doit déduire aucune suppression.
- **E10-REQ-33 — Émulateur sans accès :** IF un émulateur de jeu garde ses sauvegardes dans un dossier fermé, THEN l'application doit dire quel réglage les rend accessibles.
- **E10-REQ-34 — Rien d'écrit :** WHILE le joueur autorise et relie ses dossiers, l'application ne doit rien écrire dans ces dossiers.

Critères propres à la story :

- Émulateurs de jeu couverts : Eden (sauvegardes en dossiers, profils) et RetroArch (un fichier par jeu, cœurs du catalogue), dans ses deux distributions, Play et site. Les autres suivent par le catalogue.
- Pour RetroArch du site, le dossier attendu est dans le stockage partagé, pas chez le fournisseur de l'application.
- Le dossier autorisé doit contenir le parent du dossier d'une Sauvegarde : l'écriture sûre de la 10.2 crée ses voisins temporaires à côté.
- Un Démon ancien doit lire un catalogue qui porte l'ajout Android, ou garder son catalogue courant par la règle `min_daemon_version` ; le choix est écrit dans le contrat.
- La lecture d'une ROM sert à calculer son empreinte sur l'appareil ; ni la ROM ni son chemin ne quittent la console.
- Deux dossiers autorisés qui se recouvrent ne doivent pas relier une Sauvegarde deux fois.
- L'écran de liste doit rester utilisable pendant l'analyse, qui peut être annulée.
- Une désinstallation de l'émulateur de jeu affiche le même « Échec » qu'un accès retiré, sans effacer la Liaison.

## Invariants & Boundaries

- Binding invariants : `INV-1` et `INV-2` (sauvegardes seules), `INV-9` (accès perdu visible), `INV-13` (trois langues), `INV-14` (aucun chemin saisi, lu comme dans les Notes de l'epic).
- Must not change : les clés canoniques des Sauvegardes existantes ; les entrées Windows et Linux du catalogue ; les noms des émulateurs hors de l'application.
- Hors de cette story : toute écriture chez l'émulateur de jeu, l'envoi et la récupération (10.2) ; arrière-plan (10.5) ; accès à tous les fichiers ; root.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E10-REQ-19 | faux émulateurs A et B installés, C absent | A et B proposés, C absent | test instrumenté |
| E10-REQ-20 | catalogue avec ajout Android, lu par la version courante et par la précédente | accepté ; comportement écrit au contrat pour l'ancienne | tests Go du catalogue et du schéma |
| E10-REQ-21, E10-REQ-22 | « Autoriser » sur A, puis B | sélecteur ouvert sur la racine du bon fournisseur ; aucun champ de texte | test instrumenté avec pilotage du sélecteur |
| E10-REQ-23 | accès donné, émulateur Android redémarré | jeux toujours lisibles, sans nouvelle demande | test instrumenté en deux temps |
| E10-REQ-24, E10-REQ-25 | dossier vide ; dossier parent ; dossier trop haut | refus et dossier à choisir ; accepté ; refus | test instrumenté |
| E10-REQ-26 | même arborescence sur le PC simulé et chez les faux fournisseurs | clés canoniques et identifiants de Version égaux | test Go et test instrumenté comparés |
| E10-REQ-27, E10-REQ-28 | dossier des jeux donné, puis refusé | jeu reconnu par empreinte ; jeu présenté à confirmer | test instrumenté, ROM factice |
| E10-REQ-29 | deux profils | une question, réponse gardée après redémarrage | test instrumenté |
| E10-REQ-30 | ROM, BIOS, clé, firmware et save state factices partout dans l'arborescence | aucun dans une Version ; seule la ROM ouverte, pour son empreinte | journal des ouvertures du faux fournisseur ; contenu d'archive |
| E10-REQ-31, E10-REQ-32 | accès révoqué ; faux émulateur désinstallé | « Échec » et bouton d'autorisation ; Liaison et base inchangées, aucune suppression en file | test instrumenté |
| E10-REQ-33 | émulateur au dossier fermé selon le catalogue | consigne propre à cet émulateur, dans les trois langues | test instrumenté |
| E10-REQ-34 | parcours complet | aucun appel d'écriture, de création, de renommage ou de suppression au journal du faux fournisseur | test instrumenté |

Verify: Dans GitHub Actions, sur les API 30, 33 et 36, l'application relie les jeux de deux faux émulateurs, l'un en dossiers, l'autre en fichiers, aux mêmes clés de Sauvegarde qu'un Démon Linux sur la même arborescence, garde l'accès après un redémarrage, refuse un mauvais dossier, signale un accès retiré et n'écrit rien chez le fournisseur. Contrôle différé, sur une vraie console : autoriser Eden et RetroArch, et comparer la liste des jeux à celle du PC.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-android/epic-application-android.md, sections Spike documentaire et Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07, AD-08, AD-09, AD-10, AD-11 ; réponse OQ-21)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md, sections Modèles d'état, Bureau (E04) pour ECR-12 à ECR-14 et ECR-25
- contract — contracts/catalog/adapter.schema.json ; contracts/catalog/signed-catalog.md
- web — https://developer.android.com/training/data-storage/shared/documents-files

## Notes

- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Un dossier par émulateur de jeu, désigné dans le sélecteur ; ni accès à tous les fichiers, ni chemin tapé.
- Assumption: Noms de paquet et dossiers réels d'Eden et de RetroArch pris dans leur code public, corrigés ensuite par le catalogue distant. `[HYPOTHÈSE]`
- Assumption: L'application déclare dans son manifeste les paquets qu'elle veut voir ; un émulateur de jeu ajouté par le catalogue distant et inconnu du manifeste reste accessible par un choix « Autre dossier », sans être détecté seul. `[HYPOTHÈSE]`
- Assumption: Un dossier RetroArch réglé ailleurs par le joueur est accepté s'il a la disposition attendue. `[HYPOTHÈSE]`
- Risque élevé : relier un dossier au mauvais jeu ferait écrire une sauvegarde étrangère à la story suivante. Contrôle en plus : comparer les clés obtenues sur tout le jeu de cas de l'epic E03, pas seulement sur l'exemple nominal.
- Spike 10.1 : ouvrir le sélecteur par l'adresse de la racine du fournisseur ; exiger un dossier au-dessus de la sauvegarde ; detect.Env.FS et ManualRoots servent déjà un dossier autorisé.

### melonDS sur Android (ajout du 2026-12-28)

L'utilisateur joue à la DS avec melonDS sur sa Retroid Pocket : melonDS entre dans les émulateurs couverts, avec Eden et RetroArch `[HYPOTHÈSE : dans cette story plutôt que par le catalogue seul]`. Faits lus dans le code de la version 2.0.1 ([SramProvider.kt](https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/java/me/magnum/melonds/impl/emulator/SramProvider.kt), [SharedPreferencesSettingsRepository.kt](https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/java/me/magnum/melonds/impl/SharedPreferencesSettingsRepository.kt), [cœur 654270e](https://github.com/rafaelvcaetano/melonDS-android-lib/tree/654270ec019d7311366c5efc09bb1359e8c6223e)) :

- Paquet `me.magnum.melonds` (la version nocturne ajoute `.nightly`).
- Dossier : celui de la ROM par défaut (« Save next to ROM file ») ; sinon celui de « Save file directory ». Si melonDS ne connaît pas le dossier de la ROM, la sauvegarde va dans le dossier privé `Android/data/me.magnum.melonds/files/saves`, hors de portée de SAF.
- Nom : celui du document de la ROM, dernière extension remplacée par `.sav`. Pour un `.zip`, c'est le nom de l'archive ; melonDS sur PC prend celui de la ROM qu'elle contient. L'empreinte les réunit.
- Format : la mémoire brute de la cartouche, sans en-tête ni pied. Le code qui en fixe la taille et le remplissage, la liste des jeux et l'écriture sont ceux de melonDS 1.1 sur PC : le fichier passe d'un côté à l'autre sans conversion.
- Un fichier vide est créé au premier lancement d'un jeu : le Cœur ne l'envoie pas et y laisse arriver la partie du compte (E03-REQ-64).
- Les save states sont rangés par défaut dans le même dossier : seul `*.sav` est lu.

Réglage à conseiller (E10-REQ-33) : dans melonDS, « Save Files », désactiver « Save next to ROM file » et choisir un dossier dédié du stockage partagé, par exemple `Saves/DS`. SyncSave demande alors l'écriture sur ce seul dossier, et le dossier des jeux en lecture seule pour l'empreinte. Changer ce réglage ne déplace pas les sauvegardes existantes : le joueur les copie d'abord.

Ce qui change pour l'adaptateur `melonds` :

- Les réglages de melonDS sont privés sous Android : le dossier autorisé arrive par `ManualRoots`, et la détection le prend comme dossier des sauvegardes ou des ROM.
- `detect.Env.HashROM` doit lire la ROM à travers SAF : par défaut, un pilote non natif ne calcule aucune empreinte. La règle `nds` lit en un seul passage, donc sans copie. Une ROM en `.zip` demande une lecture d'archive propre à SAF.
- Un dossier de sauvegardes séparé du dossier des jeux : la détection ne cherche aujourd'hui les ROM que sous la racine autorisée. Il faut lui passer aussi le dossier des jeux, sinon chaque jeu reste « à confirmer » (E10-REQ-28).
- L'adaptateur déclare des processus pour Windows et Linux seulement ; la preuve que melonDS est fermé relève de la 10.2.
