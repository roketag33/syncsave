---
id: 2
type: story
title: "Une sauvegarde du PC reprend sur une console Android, et l'inverse"
parent: epic-application-android
covers: [E10-REQ-35, E10-REQ-36, E10-REQ-37, E10-REQ-38, E10-REQ-39, E10-REQ-40, E10-REQ-41, E10-REQ-42, E10-REQ-43, E10-REQ-44, E10-REQ-45, E10-REQ-46]
invariants: [INV-3, INV-7, INV-9, INV-14, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - internal/client/daemon/prepare.go
  - internal/client/daemon/sync.go
  - internal/core/fsx/file.go
  - mobile/folders.go
  - mobile/games.go
  - apps/android/app/src/main/kotlin/app/syncsave/android/Folders.kt
after: [4]
refined: true
hitl: false
risk: high
---

# Une sauvegarde du PC reprend sur une console Android, et l'inverse

## Description

Le joueur touche « Jouer » dans SyncSave : la dernière version arrive, puis melonDS s'ouvre. Quand il revient dans SyncSave, sa partie part. Il ne copie jamais un fichier. melonDS d'abord, puis RetroArch et Eden par le même chemin.

## Requirements

Repris de l'epic sans changement : E10-REQ-35 à E10-REQ-46.

Critères propres à la story :

- **Fermeture, dans cet ordre.** SyncSave tient l'émulateur pour fermé si l'une de ces preuves tient :
  1. `FLAG_STOPPED` est vrai, lu avant tout accès à un fournisseur de cet émulateur ;
  2. avec l'accès à l'usage, facultatif : aucune activité de l'émulateur depuis le démarrage de la console ;
  3. avec l'accès à l'usage, pour melonDS : sa dernière activité reprise est `RomListActivity`, après la dernière `EmulatorActivity`. La liste des jeux ne revient que si le jeu est quitté.
- **Sinon, un seul bouton.** « Fermer melonDS » ouvre sa fiche Android ; le joueur choisit « Forcer l'arrêt » et revient. SyncSave relit alors `FLAG_STOPPED` et continue seul, sans autre question.
- **Preuve gardée.** Une fermeture établie vaut tant que SyncSave reste au premier plan ; elle tombe dès qu'il le quitte. Le contrôle du Cœur juste avant l'échange relit cette preuve.
- **Autre dossier choisi.** Quand le joueur remplace le dossier d'un émulateur, les bases des Sauvegardes de l'ancien ne valent plus : les oublier, pour qu'un contenu différent ouvre un Conflit au lieu de passer pour la suite.
- **Rien à écrire, rien à demander.** SyncSave demande de fermer l'émulateur seulement si une Version reçue est à écrire. L'envoi n'en a pas besoin.
- **Fichier vide.** Un `.sav` de 0 octet n'est jamais envoyé, et la partie du compte le remplace (E03-REQ-64).
- **Écriture bornée.** Dans le dossier des jeux, le Cœur ne crée, ne renomme et ne supprime que la sauvegarde visée et ses voisins temporaires. Un test compare tout le reste, octet par octet.
- **Une écriture commencée finit.** La limite de 10 s porte sur l'attente du réseau, pas sur l'écriture.
- **Lancement.** « Jouer » ouvre l'émulateur sur sa liste de jeux. Ouvrir le jeu directement est un plus, à essayer sur la console.

## Ce que la 10.4 a établi

- melonDS reste en mémoire après la partie (console de l'utilisateur : processus en cache, `stopped=false`, aucun service). Le drapeau seul ne suffit donc presque jamais.
- Un jeu laissé ouvert est mis en pause, pas quitté ([EmulatorActivity.kt](https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/java/me/magnum/melonds/ui/emulator/EmulatorActivity.kt), `onPause`). Au retour, il reprend avec la sauvegarde qu'il a en mémoire.
- melonDS écrit **toute** la mémoire de la cartouche, 2 s après chaque sauvegarde dans le jeu, en vidant le fichier d'abord ([SaveManager.cpp](https://github.com/rafaelvcaetano/melonDS-android-lib/blob/654270ec019d7311366c5efc09bb1359e8c6223e/src/android/SaveManager.cpp)). Deux conséquences : une version reçue pendant une partie en pause serait écrasée à la sauvegarde suivante ; une lecture faite dans ces 2 s peut être coupée. Il faut donc deux mesures égales, espacées de la durée de stabilité, avant l'envoi.
- `killBackgroundProcesses` ne ferme plus une autre application depuis Android 14, la version de la console de l'utilisateur.
- `EmulatorActivity` est en `singleTask` : `startActivityForResult` rend sans doute aussitôt une annulation et ne dit pas la fin de la partie. `[HYPOTHÈSE, à essayer]`
- Le stockage partagé n'appartient pas à melonDS : lire ou écrire le dossier de ses jeux ne le réveille pas, et n'efface pas `FLAG_STOPPED`. C'est faux pour Eden et RetroArch de Play : lire le drapeau avant le premier balayage.
- L'accès en écriture au dossier des sauvegardes est déjà pris. `mobile/folders.go` refuse encore toute écriture : c'est là que la 10.2 l'ouvre, pour le rôle `saves` seulement.
- `Ops` lit déjà par `Config.FS` ; restent à y faire passer la mesure (`manifestOf`), l'écriture (`fsx.Apply`, `fsx.ApplyFile`) et la reprise après coupure (`detectRecovered`, aujourd'hui sautée pour un pilote non natif).
- Une copie modifiée d'un jeu est un autre jeu : voir la proposition du plan de la 10.4.

## Invariants & Boundaries

- Binding invariants : `INV-3`, `INV-7`, `INV-9`, `INV-14`, `INV-16`.
- Must not change : les clés des Sauvegardes ; le comportement des Démons de PC et des consoles Linux.
- Hors de cette story : envoi en arrière-plan (10.5) ; trancher un conflit et restaurer (10.6) ; service d'accessibilité, root.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E10-REQ-35, 42, 46 | partie d'un Démon PC simulé, console avec un `.sav` vide puis plein | la partie du PC est dans le fichier avant l'ouverture de melonDS ; celle de la console arrive au PC ; mesure finie | test instrumenté |
| E10-REQ-36 | Service muet | jeu ouvert en 10 s, « Non vérifiée » | test instrumenté |
| E10-REQ-37, 38 | faux melonDS ouvert, en cache, arrêté | aucune écriture dans les deux premiers cas ; « Fermer melonDS », puis écriture sans autre question | test instrumenté |
| E10-REQ-39 à 41 | version locale non envoyée ; processus tué à chaque étape | jamais remplacée ; version entière à la reprise ; copie au coffre | suite de conformité, sur le stockage partagé |
| E10-REQ-43, 45 | trois jeux, un en échec | un état par jeu | test instrumenté |
| E10-REQ-44 | deux contenus sans base commune | Conflit, rien d'écrit | test Go et test instrumenté |
| INV-1, INV-2 | dossier des jeux entier | aucun autre fichier créé, changé ou envoyé | empreintes avant et après ; contenu des archives |

Verify: Dans GitHub Actions, une sauvegarde faite par un Démon PC simulé reprend dans le dossier de jeux d'un faux melonDS, puis l'inverse, sur les API 30, 34 et 36 ; un melonDS resté ouvert empêche l'écriture. Contrôle différé, sur la console de l'utilisateur : une vraie partie DS dans les deux sens, sans copier un fichier.

## Notes

- Risque élevé : la preuve 3 dépend de noms d'écrans de melonDS 2.0.1. Une mise à jour peut les changer ; ces noms doivent venir du catalogue, et un nom inconnu vaut « ouvert ».
- Risque : « Forcer l'arrêt » avant chaque récupération lassera. L'accès à l'usage le rend rare ; le proposer après la première fois, jamais l'exiger.
- `[DÉCISION DÉLÉGUÉE 2026-12-28]` Le lien entre deux copies d'un même jeu ne se construit pas ici et AD-08 ne change pas : une copie modifiée sur la console et l'originale sur le PC restent deux sauvegardes. Ce lien sera une story à part, d'après la proposition du plan de la 10.4.
