---
title: "Une sauvegarde du PC reprend sur une console Android, et l'inverse"
type: feature
ticket: '2'
created: '2026-12-28'
status: built
baseline_revision: '9576e4f'
risk: 'high'
review: 'quick'
lenses_ran: [self]
deferred:
  - summary: >-
      Une sauvegarde bien plus petite qu'avant est retenue, et la console ne propose pas de confirmer son envoi.
    evidence: |-
      ConfirmShrink n'existe qu'en ligne de commande et sur le bureau. L'écran du jeu dit pourquoi elle n'est pas envoyée.
    location: >-
      mobile/sync.go, stateTexts ; internal/client/daemon/sync.go, ConfirmShrink
    severity: low
  - summary: >-
      Un fichier « .syncsave-orphan-… » peut rester à côté d'une sauvegarde après une coupure suivie d'une partie jouée ailleurs.
    evidence: |-
      fsx garde l'ancien contenu quand il ne peut pas prouver qu'il est inutile. Il est aussi au coffre.
    severity: low
---

# Construction de la story 10.2

## Ce qui est fait

- `internal/client/daemon/driven.go` : ce qui change quand les dossiers passent par un pilote. Fermeture, fenêtre de stabilité, limite réseau de la porte, reprise avant détection. Le Démon d'un PC ne prend aucun de ces chemins.
- `internal/client/daemon/folders.go` : `Play` et `AfterPlay`, l'état de chaque jeu, et l'oubli des bases quand le dossier change.
- `internal/core/fsx` : une dernière question sur l'émulateur, après la dernière mesure, à travers un pilote seulement.
- `mobile/writes.go` : l'écriture dans le dossier des sauvegardes, et rien d'autre. `mobile/sync.go` : les opérations et les textes des états.
- `catalog/v0/catalog.json`, `left_screens` et `game_screens` : les écrans de melonDS. Contrat : `contracts/catalog/signed-catalog.md`.
- `apps/android/app` : `Closure.kt` (les preuves), la porte et l'accueil dans `Session.kt` et `MainActivity.kt`.
- `apps/android/emulators/src/melonds` : un faux melonDS avec les vrais noms d'écrans.

## Fermeture : ce qui prouve, ce qui ne prouve pas

| Situation | Verdict |
| --- | --- |
| « Forcer l'arrêt », ou émulateur jamais ouvert depuis son installation | fermé |
| Accès à l'usage, aucun écran depuis le démarrage de la console | fermé |
| Accès à l'usage, la liste des jeux suit directement un jeu | jeu quitté : attendre 5 s, mesurer, écrire |
| Jeu en pause, quitté par le bouton Accueil | ouvert |
| Jeu lancé par une autre application, puis liste ouverte par l'icône | ouvert : la liste peut couvrir un jeu encore vivant |
| Écran que le catalogue ne nomme pas | ouvert |
| Journal d'usage qui ne remonte pas au démarrage | ouvert, jusqu'au prochain jeu quitté |
| Émulateur qu'Android ne montre pas | ouvert, toujours |
| SyncSave n'est plus au premier plan | ouvert |

Lu dans le code de melonDS 2.0.1 le 2026-12-28 : [EmulatorActivity](https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/java/me/magnum/melonds/ui/emulator/EmulatorActivity.kt) n'ouvre que les réglages et les codes, et finit pour rendre la main ; `RomDetailsActivity` lance aussi un jeu et revient ensuite.

## Décisions

- `[HYPOTHÈSE]` La preuve 3 est plus stricte que dans la story : la liste doit suivre directement le jeu. Une application de lancement peut ouvrir `EmulatorActivity` dans une tâche à part ; l'icône de melonDS pose alors la liste par-dessus un jeu en pause.
- `[HYPOTHÈSE]` `RomDetailsActivity` compte comme la liste : elle lance un jeu et ne revient qu'une fois ce jeu quitté.
- `[HYPOTHÈSE]` « Jouer sans cette partie » est offert à côté de « Fermer » : la partie jouée ouvre ensuite un Conflit, rien n'est perdu.
- `[HYPOTHÈSE]` L'accueil écrit une partie reçue dès l'ouverture si l'émulateur est prouvé fermé, sans attendre « Jouer ». Il le dit.
- `[HYPOTHÈSE]` La limite de la porte est de 8 s d'attente du Service. La lecture des dossiers, l'écriture et la fenêtre de stabilité ne comptent pas : la porte peut dépasser 10 s quand une partie est à écrire ou à envoyer.
- `[HYPOTHÈSE]` Au retour d'un jeu, SyncSave attend toujours une fenêtre de stabilité (5 s pour melonDS), même si rien ne semble changé : la dernière sauvegarde atteint le fichier 2 s après le jeu.
- `[HYPOTHÈSE]` La réparation d'une écriture coupée se fait sans preuve de fermeture : sinon le jeu s'ouvrirait sans sauvegarde.
- `[HYPOTHÈSE]` En conflit, la console renvoie au PC, puisque son écran de choix vient en 10.6.
- Les confirmations de jeux faites sur la console partent maintenant au compte (`GamesTick`).

## Recherche d'une façon de perdre une partie

| Cas cherché | Réponse | Preuve |
| --- | --- | --- |
| Émulateur ouvert pendant l'écriture | refus à chacune des questions posées, dossier intact | `TestTheEmulatorOpensDuringTheWrite` |
| Dernière sauvegarde écrite juste après la sortie du jeu | attente, nouvelle mesure, puis Conflit ou envoi | `TestALateWriteOfTheEmulatorIsKept` |
| Processus tué à chaque appel au fournisseur, pour les trois émulateurs | sauvegarde entière, coffre rempli, rien à côté | `TestTheApplicationDiesAnywhere` |
| Fichier mis de côté, puis jeu oublié par la détection | remis en place avant la détection | même essai, RetroArch sans ses jeux |
| Autre dossier, fichier de même nom | Conflit ; la version non envoyée de l'ancien dossier part | `TestAnotherFolderStartsAgain` |
| Autre contenu trouvé en place juste après l'écriture | la base ne bouge pas : Conflit | `TestAContentPutOverTheWriteOpensAConflict` |
| Joueur qui quitte pendant l'écriture | l'écriture finit | `TestAWriteBegunEnds` |
| Demande qui viserait un jeu | refusée par le pilote | `TestOnlyTheSaveIsWritten` |
| Jeu en pause avec une progression non sauvegardée, puis « Forcer l'arrêt » | perdue par l'émulateur : l'écran demande de sauvegarder d'abord | texte |

## Couverture du tableau de vérification

| Ligne | Essai Go (`mobile/sync_linux_test.go`) | Essai instrumenté (`PlayTest`) |
| --- | --- | --- |
| E10-REQ-35, 42, 46 | `TestASaveGoesBothWays`, `TestAnEmptyFileTakesTheSaveOfTheAccount` | `a_melonDSBothWays`, `f_edenBothWays`, `g_retroArchBothWays` |
| E10-REQ-36 | `TestAMuteServiceDoesNotHoldTheGame` | `c_aMuteServiceDoesNotHoldTheGame` |
| E10-REQ-37, 38 | `TestAnOpenEmulatorStopsTheWrite` | `a_…`, `b_theUsageAccessSparesClosing`, `h_…`, `ClosureTest` |
| E10-REQ-39 à 41 | `TestTheApplicationDiesAnywhere`, `TestTwoProgressesOpenAConflict` | suite de conformité de `trial` sur le stockage partagé |
| E10-REQ-43, 45 | `TestOneStatePerGame` | `e_oneStatePerGame` |
| E10-REQ-44 | `TestTwoProgressesOpenAConflict` | `d_twoSavesAreBothKept` |
| INV-1, INV-2 | `TestOnlyTheSaveIsWritten` | `a_…` : empreintes du dossier, contenu des archives du Service |

## Ce que la CI ne prouve pas

- Aucun vrai émulateur : que melonDS 2.0.1 montre bien ces écrans dans cet ordre, et relit son `.sav` à l'ouverture du jeu, se vérifie sur la console.
- Une coupure de courant : le processus est tué, pas l'appareil.
- Une carte SD, ni un dossier de plusieurs milliers de jeux.
- L'ouverture directe d'un jeu n'est pas faite : « Jouer » ouvre la liste.
