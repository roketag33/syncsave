---
type: epic
title: "Application Android"
parent: initiative-syncsave
covers: [E10, CAP-10]
okrs: [OKR-3, OKR-5]
invariants: [INV-1, INV-2, INV-3, INV-4, INV-5, INV-7, INV-9, INV-10, INV-13, INV-14, INV-15, INV-16, INV-18, INV-20]
sources:
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
companions:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
after: []
refined: true
risk: high
---

# Application Android

## Description

Une application Kotlin pour les consoles portables Android, émulateur par émulateur, précédée d'un prototype d'accès ([PRD, E10](../../prd-syncsave/prd-syncsave.md#e10-application-android)). Elle embarque le Cœur Go et l'exécuteur du Démon, et lit les dossiers des émulateurs que le joueur autorise dans le sélecteur d'Android.

L'utilisateur n'a pas de console Android. Tout se construit et s'essaie dans GitHub Actions, sur un émulateur Android, avec de faux fournisseurs de documents. Dans cet epic, « émulateur Android » désigne l'appareil simulé de la CI, et « émulateur de jeu » une application comme RetroArch. L'essai sur une vraie console est un contrôle différé.

## Outcome

Le joueur sur console Android reprend une partie Eden ou RetroArch commencée sur PC, et l'inverse, sans jamais perdre une progression.

## OKRs

| ID | Measure | Baseline | Passable | Good | Excellent | How Measured | Owning Stories |
| --- | --- | --- | --- | --- | --- | --- | --- |
| OKR-3 | sessions sans intervention | — | 95 % | 99 % | 99,9 % | rapports anonymes consentis (INV-19) ; une demande de fermer l'émulateur compte comme une intervention (E10-REQ-55) | 10.5, 10.6 |
| OKR-5 | installation → première synchro | — | 10 min | 5 min | 3 min | durée monotone depuis le premier lancement de l'application (E10-REQ-18, E10-REQ-46) | 10.3, 10.4, 10.2, 10.7 |

## Invariants

Hérités de l'initiative ; texte complet dans [l'initiative](../../initiative-syncsave.md#invariants).

- **INV-1 — Sauvegardes seulement** (hérité).
- **INV-2 — Aucun jeu ni clé** (hérité ; ni ROM, ni BIOS, ni clé, ni firmware, même dans un dossier autorisé en entier).
- **INV-3 — Jamais d'écrasement non envoyé** (hérité ; à travers SAF aussi).
- **INV-7 — Copie avant écriture** (hérité ; à travers SAF aussi).
- **INV-4 — Deux versions gardées** (hérité).
- **INV-5 — Choix du joueur** (hérité).
- **INV-18 — Choix reporté** (hérité).
- **INV-9** — échec visible, accès retiré compris.
- **INV-10** — APK et manifeste servis par roketlab.
- **INV-13** — trois langues.
- **INV-14** — aucun chemin à saisir : le joueur désigne un dossier, il ne tape rien (voir Notes).
- **INV-15** — licence jamais otage.
- **INV-16** — aucune horloge d'appareil, les dates de `UsageStatsManager` comprises.
- **INV-20** — aucun mot de passe SyncSave.

## Spike documentaire

Lu le 2026-12-22 dans la documentation publique et le code public des émulateurs, sans essai sur appareil.

| Sujet | Fait | Source |
| --- | --- | --- |
| `Android/data` | Depuis Android 11, le sélecteur refuse ce dossier, ses sous-dossiers, la racine du stockage et `Download`. La page ne lève cette règle pour aucune version suivante. | [documents et fichiers](https://developer.android.com/training/data-storage/shared/documents-files) |
| Accès durable | `takePersistableUriPermission` garde l'accès après un redémarrage ; il se perd si le dossier est déplacé ou supprimé. | même page |
| Accès à tous les fichiers | N'ouvre pas `Android/data` des autres applications. | [tous les fichiers](https://developer.android.com/training/data-storage/manage-all-files) |
| Règle de Google Play | Cette permission passe par un formulaire de déclaration ; la sauvegarde et la restauration figurent parmi les usages admis, sous conditions ; la synchro d'autres applications n'est pas citée. | [règle Play](https://support.google.com/googleplay/android-developer/answer/10467955) |
| Eden | Fournisseur `<paquet>.user` sur son dossier de fichiers ; dossiers sans drapeau de renommage ni de suppression, mais renommage codé ; suppression d'un dossier non vide refusée. | [manifeste](https://raw.githubusercontent.com/eden-emulator/mirror/master/src/android/app/src/main/AndroidManifest.xml), [fournisseur](https://raw.githubusercontent.com/eden-emulator/mirror/master/src/android/app/src/main/java/org/yuzu/yuzu_emu/features/DocumentProvider.kt) |
| RetroArch | Fournisseur `<paquet>.documents`. Version Play : une racine « User Data » sur `Android/data/<paquet>/files/RetroArch`. Autre version : seule la racine privée de l'application est exposée, et le manifeste demande l'accès à tous les fichiers. | [manifeste](https://raw.githubusercontent.com/libretro/RetroArch/master/pkg/android/phoenix/AndroidManifest.xml), [fournisseur](https://raw.githubusercontent.com/libretro/RetroArch/master/pkg/android/phoenix/src/com/retroarch/browser/provider/RetroDocumentsProvider.java), [changement 16393](https://github.com/libretro/RetroArch/pull/16393) |
| Dolphin | Fournisseur `<paquet>.user` sur son dossier utilisateur ; créer, renommer et supprimer possibles ; un nom déjà pris donne un autre nom. | [manifeste](https://raw.githubusercontent.com/dolphin-emu/dolphin/master/Source/Android/app/src/main/AndroidManifest.xml), [fournisseur](https://raw.githubusercontent.com/dolphin-emu/dolphin/master/Source/Android/app/src/main/java/org/dolphinemu/dolphinemu/features/DocumentProvider.kt) |
| PPSSPP, Azahar | Aucun fournisseur de documents déclaré ; restent les dossiers que le joueur place dans le stockage partagé. | [PPSSPP](https://raw.githubusercontent.com/hrydgard/ppsspp/master/android/AndroidManifest.xml), [Azahar](https://raw.githubusercontent.com/azahar-emu/azahar/master/src/android/app/src/main/AndroidManifest.xml) |
| Exécuter un binaire | Depuis la cible Android 10, `execve` est refusé sur les fichiers du dossier de l'application ; seul le code livré dans l'APK s'exécute. | [Android 10](https://developer.android.com/about/versions/10/behavior-changes-10) |
| Go sans cgo | Android n'a pas `/etc/resolv.conf` : le résolveur pur Go cherche `[::1]:53` et échoue. | [golang/go 34024](https://golang.org/issue/34024) |
| gomobile | `gomobile bind` produit une AAR ; le module est maintenu (révision du 2026-12-10), sans version stable, et déclare `go 1.26.0`. Aucun rapport d'échec trouvé avec Go 1.27, aucune preuve de réussite non plus. | [gomobile](https://pkg.go.dev/golang.org/x/mobile/cmd/gomobile), [go.mod](https://raw.githubusercontent.com/golang/mobile/master/go.mod) |
| Pages de 16 Ko | Exigées par Play pour les mises à jour dès le 2027-02-01, cible Android 15 et plus ; NDK r28 aligne par défaut. | [pages de 16 Ko](https://developer.android.com/guide/practices/page-sizes) |
| Services au premier plan | Pas de démarrage depuis l'arrière-plan, sauf exceptions (cible Android 12) ; pas de `dataSync` au démarrage de l'appareil (cible Android 15) ; `dataSync` limité à 6 h par 24 h (recherche technique, références 105 et 106). | [arrière-plan](https://developer.android.com/develop/background-work/services/fgs/restrictions-bg-start), [types](https://developer.android.com/about/versions/15/changes/foreground-service-types) |
| Travail différé | WorkManager répète au plus toutes les 15 minutes et ne garantit pas l'heure. | [WorkManager](https://developer.android.com/develop/background-work/background-tasks/persistent/getting-started/define-work) |
| Processus des autres | Dès Android 14, une application ne peut arrêter que ses propres processus. | [ActivityManager](https://developer.android.com/reference/android/app/ActivityManager) |
| Usage des autres | `UsageStatsManager` demande un accès que le joueur accorde dans les réglages. | [UsageStatsManager](https://developer.android.com/reference/android/app/usage/UsageStatsManager) |
| Installer hors de Play | Vérification du développeur depuis le 2026-09-30 dans quatre pays, étendue au monde en 2027 ; un compte à distribution limitée couvre 50 appareils sans pièce d'identité ni frais. | [vérification](https://developer.android.com/developer-verification) |
| Émulateur Android en CI | L'action s'appuie sur KVM des runners Ubuntu. | [android-emulator-runner](https://github.com/ReactiveCircus/android-emulator-runner) |

## Résultats du spike 10.1

Essayé le 2026-12-22 dans GitHub Actions, sur des émulateurs Android x86_64, avec des données inventées. Aucun vrai émulateur de jeu ni aucune console n'a servi.

| Critère | Résultat | API 30, 33, 34, 35, 36 |
| --- | --- | --- |
| 1. Lien gomobile | tenu : AAR `arm64` et `amd64`, Go 1.27.4, NDK 29 ; les autres binaires restent en `CGO_ENABLED=0` | construction |
| 2. Pages de 16 Ko | tenu : archive et segments ELF alignés ; la suite passe aussi sur une image à pages de 16 Ko (API 36) | construction |
| 3. Comportement inchangé | tenu : mêmes attentes ; seuls des appels internes ont reçu le pilote en paramètre | tests Go |
| 4. Même empreinte | tenu, noms accentués composés et décomposés compris | tenu partout |
| 5. Écriture sûre | tenu sur A, B, C et le stockage partagé | tenu partout |
| 6. Changement concurrent | tenu : `ErrLocalChanged`, contenu laissé en place | tenu partout |
| 7. Coupure | tenu : processus tué à 57 moments (dossier) et 15 (fichier) ; ancienne ou nouvelle version entière à chaque fois | tenu partout |
| 8. Nom rendu | tenu sur A, B et C ; voir la limite du renommage plus bas | tenu partout |
| 9. Périmètre | tenu, vu du fournisseur ; un dossier de sauvegarde qui contient un fichier refusé n'est pas écrit | tenu partout |
| 10. Accès durable | tenu après la mort du processus, un arrêt forcé du fournisseur et un redémarrage | tenu partout |
| 11. `FLAG_STOPPED` | vrai après un arrêt forcé, faux après un lancement ; **faux aussi après une simple lecture par SAF** ; faux pour un jeu quitté par le bouton Accueil | même résultat partout |
| 12. Durée | voir le tableau suivant ; au-delà de 10 s sur le stockage partagé | mesuré partout |
| 13. Versions d'Android | les cinq images existent, aucune ne manque | — |
| 14. Décision écrite | tenu | — |

Durées pour 200 fichiers et 20 Mo, empreinte puis écriture complète, coffre compris. Les runners partagés varient : l'API 34 a donné 8,5 s puis 10,8 s sur le stockage partagé.

| API | Faux fournisseurs | Stockage partagé | Fichiers privés, sans SAF |
| --- | --- | --- | --- |
| 30 | 0,3 s puis 2,9 à 3,1 s | 1,2 s puis **16,3 s** | 0,2 s puis 1,6 s |
| 33 | 0,2 s puis 2,2 à 2,4 s | 0,9 s puis **11,2 s** | 0,2 s puis 1,3 s |
| 34 | 0,3 s puis 3,0 à 4,0 s | 0,8 s puis **10,8 s** | 0,2 s puis 1,4 s |
| 35 | 0,3 s puis 3,5 à 3,6 s | 0,9 s puis **12,2 s** | 0,2 s puis 3,1 s |
| 36 | 0,2 s puis 2,5 à 2,6 s | 0,8 s puis 9,9 s | 0,3 s puis 2,1 s |
| 36, pages de 16 Ko | 0,2 à 0,3 s puis 2,5 à 2,6 s | 0,8 s puis 9,4 s | 0,2 s puis 3,0 s |

**Conséquence pour la porte avant le jeu.** L'empreinte tient sous 1,5 s partout. L'écriture d'une sauvegarde de nombreux petits fichiers sur le stockage partagé peut dépasser à elle seule les 10 s de E10-REQ-36. La limite doit donc porter sur l'attente du réseau : une écriture commencée va à son terme, avec sa progression affichée. Un fichier seul (RetroArch) n'est pas concerné.

**Écarts avec l'epic et faits nouveaux :**

- `FLAG_STOPPED` ne prouve la fermeture que s'il est lu avant tout accès au dossier : la lecture par SAF démarre le processus de l'émulateur de jeu et efface le drapeau. Le second contrôle du Cœur, juste avant l'échange, ne peut pas s'en servir. Proposition pour la 10.2 : lire le drapeau une fois, puis tenir l'émulateur pour fermé tant que SyncSave n'a pas quitté le premier plan. `[HYPOTHÈSE]`
- Un jeu quitté par le bouton Accueil n'a pas ce drapeau : le joueur devra forcer l'arrêt, ou accorder l'accès à l'usage.
- RetroArch ne sait renommer que depuis octobre 2025 dans son code public. Avec une version plus ancienne, le Cœur refuse d'écrire et la sauvegarde reste intacte ; la 10.2 doit le dire au joueur.
- Le sélecteur s'ouvre sur un fournisseur d'émulateur par l'adresse de sa **racine**. Les fournisseurs lus n'implémentent pas `findDocumentPath`, donc l'adresse d'un dossier profond n'est pas une voie sûre.
- Le pilote tient un client « instable » du fournisseur. La mort du fournisseur est ainsi survécue (essayé). Avec un client ordinaire, Android peut tuer aussi l'application (comportement connu de la plateforme, non essayé).
- Le joueur doit autoriser un dossier au-dessus de la sauvegarde : l'échange a besoin d'un voisin.
- Dans un dossier SAF, un renommage ne change pas de dossier. Le voisin temporaire d'un fichier seul est donc un fichier, pas un dossier.
- Un dossier de sauvegarde qui contient un fichier de la liste de refus est refusé en écriture (`denied_inside`), car l'échange obligerait à copier ce fichier. Sur PC, il est recopié sans être envoyé.

**Limite connue, non résolue.** Eden et RetroArch remplacent sans signe un fichier de même nom au renommage. Si l'émulateur de jeu crée sa sauvegarde entre le dernier contrôle et le renommage, ce fichier est perdu et rien ne le signale. SAF n'offre aucun renommage exclusif. La fenêtre dure deux appels au fournisseur ; elle existe aussi sur PC. Seule la fermeture établie de l'émulateur la ferme. Un dossier n'est pas concerné : le système refuse de remplacer un dossier non vide.

**Ce que le spike ne prouve pas :**

- les vrais Eden, RetroArch et Dolphin, ni une console : les faux fournisseurs imitent leur code public lu ce jour-là ;
- l'exécution sur `arm64` : la bibliothèque est construite et alignée, mais seule celle d'`amd64` a tourné ;
- une coupure de courant : le processus est tué, l'appareil ne l'est pas en pleine écriture. Les fichiers sont vidés sur le disque, pas les noms des dossiers ;
- une carte SD, un nom interdit par FAT, ou un fournisseur dont l'identifiant change au renommage ;
- la durée sur une vraie console.

**Effets sur l'architecture :**

- **AD-02 :** l'exception cgo est confirmée, bornée à l'AAR Android. `golang.org/x/mobile` entre dans `go.mod` comme outil et relève `x/net` et `x/term`, que d'autres binaires utilisent, d'une version mineure.
- **AD-03 :** la règle Android tient. Le Cœur est le seul à lire, écrire et décider ; Kotlin exécute six opérations sur des documents, sans aucune décision.
- **AD-07 :** la règle Android tient, avec trois ajouts : relecture avant et après l'échange, voisin fichier pour un fichier seul, fermeture lue avant le premier accès au dossier.

## Requirements

Application, compte et appairage (story 10.3) :

- **E10-REQ-01 — Cœur embarqué :** L'application doit exécuter les opérations du Démon dans son propre processus, sans API locale en écoute. `[HYPOTHÈSE]`
- **E10-REQ-02 — Une seule autorité :** L'application doit laisser au Cœur seul la lecture, l'écriture et la décision sur les Sauvegardes. (AD-03)
- **E10-REQ-03 — APK installable :** La CI doit produire à chaque envoi sur `main` un APK `arm64-v8a` pour Android 11 et plus. `[HYPOTHÈSE : API 30 au moins, cible 36]`
- **E10-REQ-04 — Pages de 16 Ko :** Chaque bibliothèque native de l'APK doit être alignée sur 16 Ko.
- **E10-REQ-05 — Permissions bornées :** L'APK ne doit pas demander l'accès à tous les fichiers. Il demande le réseau et déclare l'accès à l'usage, que le joueur accorde ou non dans les réglages d'Android (10.2).
- **E10-REQ-06 — Adresse du Service :** L'application doit connaître l'adresse du Service sans la demander au joueur.
- **E10-REQ-07 — Compte neuf :** WHEN le joueur choisit de commencer sur cet appareil, l'application doit créer le compte sans aucune saisie. (AD-14)
- **E10-REQ-08 — Rejoindre par un code :** WHEN le joueur a déjà un compte, l'application doit afficher le Code d'appairage, son compte à rebours et son QR code.
- **E10-REQ-09 — Code expiré :** WHEN le code expire, l'application doit en afficher un nouveau sans action du joueur.
- **E10-REQ-10 — Genre d'appareil :** L'application doit s'inscrire avec le genre d'appareil `android`.
- **E10-REQ-11 — Hors réseau :** IF le Service est injoignable pendant l'appairage, THEN l'application doit le dire et proposer un nouvel essai. (INV-9)
- **E10-REQ-12 — État gardé :** WHEN Android arrête le processus ou redémarre l'appareil, l'application doit retrouver son compte et son état.
- **E10-REQ-13 — Jeton protégé :** L'application doit garder son état dans son stockage privé, exclu des sauvegardes d'Android.
- **E10-REQ-14 — Licence visible :** L'application doit afficher l'état de licence rendu par le Cœur. (INV-15)
- **E10-REQ-15 — Se désappairer :** WHEN le joueur confirme le retrait, l'application doit retirer cet appareil sans toucher à une Sauvegarde.
- **E10-REQ-16 — Trois langues :** L'application doit prendre ses textes du catalogue commun, en anglais, français et espagnol. (INV-13, AD-22)
- **E10-REQ-17 — Manette et doigt :** Chaque action doit être possible à la manette seule et au doigt seul.
- **E10-REQ-18 — Début de la mesure :** WHEN l'application s'ouvre pour la première fois, elle doit commencer la mesure de la première synchro en temps monotone. (OKR-5)

Accès aux dossiers et détection (story 10.4) :

- **E10-REQ-19 — Émulateurs proposés :** L'application doit proposer les émulateurs de jeu installés que le catalogue déclare pour Android.
- **E10-REQ-20 — Catalogue Android :** Le catalogue doit pouvoir déclarer pour un Adaptateur ses paquets Android et leur dossier de départ, par un ajout compatible au format.
- **E10-REQ-21 — Sélecteur au bon endroit :** WHEN le joueur autorise un émulateur, l'application doit ouvrir le sélecteur d'Android sur le dossier attendu.
- **E10-REQ-22 — Aucun chemin tapé :** L'application ne doit jamais demander de taper un chemin. (INV-14)
- **E10-REQ-23 — Accès durable :** WHEN le joueur autorise un dossier, l'application doit garder l'accès après un redémarrage.
- **E10-REQ-24 — Mauvais dossier :** IF le dossier choisi ne contient pas la disposition attendue, THEN l'application doit le refuser et montrer lequel choisir.
- **E10-REQ-25 — Dossier parent accepté :** WHEN le joueur choisit un dossier qui contient celui attendu, l'application doit trouver ce dernier seule. `[HYPOTHÈSE : trois niveaux au plus]`
- **E10-REQ-26 — Même Sauvegarde :** L'application doit donner à une Sauvegarde la même clé canonique que le Démon du PC. (AD-08)
- **E10-REQ-27 — Dossier des jeux :** WHERE l'identité vient de l'empreinte d'une ROM, l'application doit proposer d'autoriser le dossier des jeux en lecture seule.
- **E10-REQ-28 — Sans dossier des jeux :** IF le joueur refuse ce dossier, THEN l'application doit présenter les jeux à confirmer.
- **E10-REQ-29 — Profils :** IF un émulateur de jeu a plusieurs profils, THEN l'application doit faire choisir le joueur une fois.
- **E10-REQ-30 — Périmètre :** L'application ne doit envoyer aucun octet d'une ROM, d'un BIOS, d'une clé, d'un firmware ou d'un save state. (INV-1, INV-2)
- **E10-REQ-31 — Accès retiré :** IF Android ou le joueur retire un accès, THEN l'application doit afficher « Échec » et proposer de l'autoriser de nouveau. (INV-9)
- **E10-REQ-32 — Pas de suppression déduite :** IF un dossier devient illisible, THEN l'application ne doit déduire aucune suppression. (AD-07)
- **E10-REQ-33 — Émulateur sans accès :** IF un émulateur de jeu garde ses sauvegardes dans un dossier fermé, THEN l'application doit dire quel réglage les rend accessibles.
- **E10-REQ-34 — Rien d'écrit :** WHILE le joueur autorise et relie ses dossiers, l'application ne doit rien écrire dans ces dossiers.

Synchro avant et après le jeu (story 10.2) :

- **E10-REQ-35 — Porte avant le jeu :** WHEN le joueur touche « Jouer », l'application doit récupérer la dernière version avant d'ouvrir l'émulateur de jeu. (AD-17)
- **E10-REQ-36 — Porte bornée :** IF la récupération dépasse 10 s, THEN l'application doit laisser jouer avec l'état « Non vérifiée ».
- **E10-REQ-37 — Émulateur fermé d'abord :** L'application doit écrire une Version reçue seulement quand la fermeture de l'émulateur de jeu est établie. (AD-07)
- **E10-REQ-38 — Fermeture non établie :** IF la fermeture n'est pas établie, THEN l'application doit demander au joueur de fermer l'émulateur, avec un raccourci vers sa fiche Android.
- **E10-REQ-39 — Copie et échange :** L'application doit copier la version locale au coffre avant toute écriture. (INV-7)
- **E10-REQ-40 — Version locale non envoyée :** IF la version locale n'est pas envoyée, THEN l'application ne doit jamais la remplacer. (INV-3)
- **E10-REQ-41 — Coupure :** IF le processus meurt pendant une écriture, THEN l'application doit remettre une version complète en place à sa reprise.
- **E10-REQ-42 — Retour du jeu :** WHEN le joueur revient dans SyncSave après une partie, l'application doit envoyer la nouvelle version.
- **E10-REQ-43 — Synchroniser maintenant :** WHEN le joueur le demande, l'application doit synchroniser toutes ses Sauvegardes.
- **E10-REQ-44 — Premier rapprochement :** IF la console et le compte ont des contenus différents sans base commune, THEN l'application doit ouvrir un Conflit. (INV-17)
- **E10-REQ-45 — États :** L'application doit afficher pour chaque jeu un des sept états du vocabulaire commun.
- **E10-REQ-46 — Fin de la mesure :** WHEN la première synchro réussit, l'application doit terminer la mesure de durée. (OKR-5)

Arrière-plan (story 10.5) :

- **E10-REQ-47 — Envoi après la partie :** WHEN le joueur a joué depuis « Jouer » ou ailleurs, l'application doit envoyer la nouvelle version sans être rouverte, au prochain travail d'Android.
- **E10-REQ-48 — Rien d'ouvert pendant une partie :** L'application ne doit garder ni service au premier plan ni notification permanente : des travaux brefs d'Android font l'envoi. `[HYPOTHÈSE 2026-12-31, remplace la notification de session]`
- **E10-REQ-49 — Limite d'Android :** IF Android arrête un travail, THEN l'application doit le reprendre plus tard ; une écriture commencée finit.
- **E10-REQ-50 — Rattrapage :** WHEN le réseau revient, l'application doit envoyer les versions en attente par un travail différé.
- **E10-REQ-51 — Partie lancée ailleurs :** WHEN un travail périodique trouve une sauvegarde changée et stable, l'application doit l'envoyer. Elle ne lit pas le dossier d'un émulateur qui le sert lui-même tant qu'Android le dit arrêté : le lire le réveillerait. Une fois par jour, elle le lit quand même. `[HYPOTHÈSE 2026-12-31]`
- **E10-REQ-52 — Écriture en fond :** WHILE l'interface est fermée, l'application ne doit écrire une Version reçue que si Android dit l'émulateur arrêté, relu juste avant l'écriture ; jamais sur la seule preuve d'un jeu quitté. `[HYPOTHÈSE 2026-12-31]`
- **E10-REQ-53 — Accès à l'usage facultatif :** WHERE le joueur accorde l'accès à l'usage, l'application doit s'en servir seulement pour les émulateurs de jeu reliés.
- **E10-REQ-54 — Échec en fond visible :** IF un envoi échoue ou un choix attend, THEN l'application doit le montrer à l'ouverture, et par une notification si le joueur l'a déjà permise ; elle ne la demande pas. (INV-9) `[HYPOTHÈSE 2026-12-31]`
- **E10-REQ-55 — Session comptée :** WHERE le joueur a donné son accord, l'application doit compter ses sessions sans intervention. (OKR-3, INV-19)

Conflits, historique et export (story 10.6) :

- **E10-REQ-56 — Deux versions :** WHEN un Conflit est ouvert, l'application doit montrer les deux versions sans en présélectionner une. (INV-4, INV-5)
- **E10-REQ-57 — Trancher :** WHEN le joueur confirme une version, l'application doit garder l'autre dans l'historique.
- **E10-REQ-58 — Confirmation tenue :** L'application doit demander un appui tenu, avec une alternative à appui simple dans les réglages.
- **E10-REQ-59 — Plus tard :** WHEN le joueur reporte, l'application doit lancer le jeu sur la version de l'appareil et garder le Conflit ouvert. (INV-18)
- **E10-REQ-60 — Historique :** L'application doit lister les versions gardées, dans l'ordre d'arrivée au Service. (INV-16)
- **E10-REQ-61 — Restaurer :** WHEN le joueur restaure une version, l'application doit suivre les règles d'écriture de E10-REQ-37 à E10-REQ-41.
- **E10-REQ-62 — Licence suspendue :** WHILE l'envoi est suspendu par la licence, l'application doit garder la récupération, la restauration et l'export. (INV-15)
- **E10-REQ-63 — Export :** WHEN le joueur demande l'export, l'application doit écrire ses sauvegardes dans un dossier qu'il choisit.

Distribution (story 10.7) :

- **E10-REQ-64 — Genre android :** Le manifeste signé doit pouvoir nommer un fichier de genre `android`, cible `android-arm64`. `[HYPOTHÈSE]`
- **E10-REQ-65 — Page de téléchargement :** WHERE une version porte un APK, la page de téléchargement doit le proposer avec la marche à suivre.
- **E10-REQ-66 — Clé Android gardée :** La publication doit signer l'APK avec une clé Android stable, gardée dans un environnement GitHub protégé, comme les autres clés de signature (AD-24). `[HYPOTHÈSE]`
- **E10-REQ-67 — Mise à jour proposée :** WHEN une version plus récente est publiée, l'application doit la vérifier, puis la présenter à l'installateur d'Android.
- **E10-REQ-68 — Fichier modifié :** IF la signature, la taille ou l'empreinte est fausse, THEN l'application doit refuser le fichier avant l'installateur.
- **E10-REQ-69 — Autre clé :** IF l'APK porte une autre clé Android, THEN la mise à jour doit échouer sans rien perdre.
- **E10-REQ-70 — Mise à jour sans perte :** WHEN la mise à jour finit, l'application doit garder son compte, ses accès et ses versions en attente. (INV-3)
- **E10-REQ-71 — Pas de mise à jour en cours d'écriture :** WHILE une Sauvegarde s'écrit ou s'envoie, l'application ne doit pas ouvrir l'installateur.
- **E10-REQ-73 — Une ligne et un bouton :** WHEN une version plus récente est connue, l'accueil doit la dire en une ligne, avec « Mettre à jour » ; une pression télécharge, montre l'avancement, puis installe. `[HYPOTHÈSE]`
- **E10-REQ-74 — Tout seul, jamais pendant un jeu :** WHILE la console est au repos, écran éteint, l'application doit installer seule une version plus récente, une fois par jour au plus, là où Android ne demande rien. `[HYPOTHÈSE]`
- **E10-REQ-75 — Réglage :** Le joueur doit pouvoir arrêter les mises à jour automatiques ; l'application ne demande alors plus rien au Service à ce sujet.
- **E10-REQ-76 — L'arrière-plan continue :** WHEN l'application a été remplacée, ses envois en arrière-plan doivent être prévus de nouveau sans ouverture, fenêtre ni notification.
- **E10-REQ-77 — Version d'essai à part :** L'application `.debug` ne doit jamais être publiée ni chercher de mise à jour.
- **E10-REQ-72 — Refus d'Android :** IF Android refuse l'installation, THEN l'application doit expliquer la cause connue.

### Le joueur, le jeu, la sauvegarde `[DÉCISION DE L'UTILISATEUR 2027-01-01]`

- **E10-REQ-78 — Qui joue :** WHEN le joueur ouvre l'application, elle doit demander qui joue, même avec un seul joueur, l'anneau sur le dernier. Choisir le joueur actif ne doit rien changer ni attendre, hors ligne compris.
- **E10-REQ-79 — Jamais au mauvais moment :** « Qui joue ? » ne doit pas venir devant un choix qui attend, pendant la mise en route, au retour d'une autorisation, d'une installation ou de l'émulateur, ni quand Android recrée l'écran.
- **E10-REQ-80 — Choisir et jouer :** WHEN le joueur touche « Jouer » sur une sauvegarde, l'application doit la mettre en place, puis ouvrir l'émulateur. (AD-25)
- **E10-REQ-81 — Pas la mauvaise sauvegarde :** IF le dossier ne contient pas la sauvegarde choisie, THEN l'émulateur ne doit pas s'ouvrir, et l'écran doit dire pourquoi et quoi faire. (INV-3, INV-4, INV-5)
- **E10-REQ-82 — Un nom d'abord :** WHEN le joueur crée une sauvegarde, l'application doit demander son nom avant tout ; « Retour » ne doit rien écrire.
- **E10-REQ-83 — La même cape partout :** La couleur d'un joueur doit suivre son rang dans le compte, la même sur chaque appareil, jamais le jaune.

### Le jeu s'ouvre tout seul `[DEMANDE DE L'UTILISATEUR 2027-01-01]`

- **E10-REQ-84 — Le jeu, pas la liste :** WHEN la sauvegarde choisie est en place et qu'une recette est prouvée, l'application doit ouvrir ce jeu dans l'émulateur. Les refus de E10-REQ-37 et E10-REQ-81 passent avant.
- **E10-REQ-85 — La même sauvegarde :** Une recette ne doit exister que si l'émulateur lit et écrit alors la même sauvegarde que depuis sa liste. Pour melonDS, l'application ne doit jamais donner l'adresse du fichier lui-même, qui peut mener à une sauvegarde dans son dossier privé. (INV-3)
- **E10-REQ-86 — Dit avant :** IF le jeu ne peut pas s'ouvrir tout seul, THEN l'écran doit le dire avant d'ouvrir l'émulateur, et nommer le jeu à choisir.
- **E10-REQ-87 — Le bon fichier ou rien :** L'application doit ouvrir un fichier de jeu seulement s'il est le seul possible pour cette sauvegarde. Elle ne doit ni le copier, ni l'envoyer, ni journaliser son chemin. (INV-1, INV-2)
- **E10-REQ-88 — Aucun jeu en cours perdu :** L'application ne doit pas demander un jeu à un émulateur ouvert qui se fermerait sans écrire sa sauvegarde.

## Story Coverage Matrix

| Story, dans l'ordre | Résultat | Exigences | OKR | État |
| --- | --- | --- | --- | --- |
| **10.1** (spike) | Le Cœur Go écrit une sauvegarde par SAF sur un émulateur Android | critères propres | — | affinée |
| **10.3** | L'application s'installe et relie la console au compte | E10-REQ-01 à 18 | OKR-5 | affinée |
| **10.4** | Les sauvegardes des émulateurs de jeu sont trouvées dans un dossier autorisé | E10-REQ-19 à 34 | OKR-5 | construite |
| **10.2** | Une partie du PC reprend sur Android, et l'inverse | E10-REQ-35 à 46 | OKR-5 | construite, essai sur console à faire |
| **10.5** | L'envoi part et se rattrape sans ouvrir SyncSave | E10-REQ-47 à 55 | OKR-3 | construite, sauf E10-REQ-55 |
| **10.6** | Conflits, historique et export sur la console | E10-REQ-56 à 63 | OKR-3 | entrée prévue |
| **10.7** | Téléchargement et mise à jour de l'APK signé | E10-REQ-64 à 77 | OKR-5 | construite ; clé Android à créer par l'utilisateur |

## Done when

- Dans la CI, une sauvegarde de type Eden et une de type RetroArch faites par un Démon PC simulé reprennent sur l'émulateur Android, puis l'inverse (PRD, Fait quand ; OQ-21).
- Dans la CI, aucune version non envoyée n'est perdue : émulateur de jeu ouvert, coupure, conflit, accès retiré, mise à jour.
- L'APK publiable est aligné sur 16 Ko et ne demande pas l'accès à tous les fichiers.
- La page de téléchargement propose l'APK, et une version N installée passe à N+1.
- **Contrôle différé, sur une vraie console :** une sauvegarde Eden et une RetroArch reprennent dans les deux sens, manette seule. Il ne bloque aucune construction ; il précède l'annonce d'Android aux joueurs.

## Boundaries

- Non-goals : iOS (jamais) ; accès à tous les fichiers ; root ou Shizuku ; Google Play dans un premier temps ; Android 10 et avant ; console 32 bits seule.
- Émulateurs de départ : melonDS, Eden et RetroArch, puis Dolphin avec le même mécanisme `[HYPOTHÈSE]`. PPSSPP et Azahar viennent ensuite, par le stockage partagé.
- Touch point : Cœur Go, interface d'accès aux fichiers — ajoutée par le spike ; owner : epic-synchro-switch-sur-pc.
- Touch point : format du catalogue et adaptateurs — étendus ; owner : epic-catalogue-et-identite-des-jeux.
- Touch point : appairage, licence, espace compte — consommés ; owner : epic-comptes-appareils-licences.
- Touch point : manifeste signé, page de téléchargement, publication — étendus par la 10.7 ; owner : epic-application-de-bureau.
- Texte pour les joueurs : aucune marque Nintendo, et aucun émulateur Switch nommé hors de l'application (page, FAQ, téléchargement).

## References

- parent — _bmad-output/initiative-syncsave/initiative-syncsave.md, section Capabilities
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E10
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md, AD-02, AD-03, AD-07, AD-08, AD-11, AD-14 à AD-17, AD-24, réponse OQ-21
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md, sections Modèles de composants, Modèles d'état, Plancher d'accessibilité, Résolution des conflits
- contract — contracts/distribution/manifest.md ; contracts/catalog/adapter.schema.json

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — OQ-21 : Kotlin pour SAF et DocumentsProvider ; le Cœur accède aux fichiers par une interface.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Le Cœur est réutilisé par `gomobile bind`, sous réserve du spike. Un exécutable Go dans l'APK marcherait, mais il faudrait cgo pour le DNS et un second canal vers SAF. Une réécriture en Kotlin créerait un second moteur de décision. `[HYPOTHÈSE]`
- Decision: 2026-12-22 — Réponse du spike 10.1 : le Cœur Go, lié par `gomobile bind` avec Go 1.27.4, écrit une sauvegarde par SAF avec coffre, voisin temporaire et renommage, sans version perdue, sur trois faux fournisseurs et le stockage partagé, des API 30 à 36. gomobile et SAF seul sont retenus ; aucun repli n'est nécessaire. Détail : section Résultats du spike 10.1.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — L'accès passe par SAF seul (`ACTION_OPEN_DOCUMENT_TREE`), sur le fournisseur de l'émulateur de jeu ou sur le stockage partagé. L'accès à tous les fichiers n'ouvre pas `Android/data` et complique Google Play. `[HYPOTHÈSE]`
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Distribution par roketlab d'abord, Google Play plus tard. `[HYPOTHÈSE]`
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Découpage en un spike et six stories, une voie de code. La story 2 garde son id ; l'appairage et l'accès aux dossiers passent devant elle. Les stories 10.2, 10.5, 10.6 et 10.7 s'affinent après le spike.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Porte d'epic levée : `after` est vide, chaque entrée nomme ce qu'elle attend.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Pas de `prd-epic` ni d'`ux-epic` : le parcours reprend ceux du bureau et de la console. Les écrans ECR-50 à ECR-56 sont à ajouter à EXPERIENCE.md.
- Decision: 2026-12-28 [DÉCISION DÉLÉGUÉE] — Le dossier des jeux de melonDS est accepté tel quel, sauvegardes comprises : c'est son réglage d'usine, et le joueur ne change rien (10.4).
- Fait: 2026-12-28 — L'APK de la 10.3 s'ouvre sur une vraie console arm64 sous Android 14 ; le doute laissé par les émulateurs de la CI est levé.
- Fait: 2026-12-28 — melonDS reste en mémoire après la partie : `FLAG_STOPPED` seul ne prouve presque jamais sa fermeture (10.2).
- Decision: 2026-12-28 — La fermeture d'un émulateur se prouve par `FLAG_STOPPED`, ou, avec l'accès à l'usage, par l'ordre des écrans montrés depuis le démarrage. La preuve tombe dès que SyncSave n'est plus l'application au premier plan. Aucune date n'est lue (10.2, AD-07).
- Decision: 2026-12-28 [HYPOTHÈSE] — L'accès à l'usage, prévu en 10.5 (E10-REQ-53), arrive en 10.2 : sans lui, melonDS serait à fermer avant chaque partie reçue. Il est proposé à partir de la deuxième fois.
- Decision: 2027-01-01 [HYPOTHÈSE] — Les recettes d'ouverture sont dans l'application, pas dans le catalogue : les versions 0.3.0 et 0.4.0 publiées refusent en bloc un catalogue qui a un champ inconnu (`DisallowUnknownFields`, `adapters.go`). Émulateurs, preuves et sources : EXPERIENCE.md, section Android.
- Decision: 2027-01-01 — L'étagère, décidée par l'utilisateur (AD-26), remplace « Les jeux de … » et « Quelle sauvegarde ? ». « Qui joue ? », la porte et les règles de lancement ne changent pas. Écrans : EXPERIENCE.md, section Android.
- Decision: 2027-01-01 [HYPOTHÈSE] — Les images se lisent à part de la synchro (`mobile/shelf.go`), sur les listes de fichiers de la dernière lecture, et s'arrêtent dès que le joueur fait autre chose ou quitte l'écran. Le moteur est celui du PC (`internal/client/daemon/shelf.go`) ; seule la date d'un fichier vient du fournisseur d'Android.
- Decision: 2027-01-01 [HYPOTHÈSE] — Avec l'accord pour les jaquettes, l'application demande le catalogue signé au Service avant toute demande à un site (AD-27). C'est la première fois qu'Android reçoit un catalogue ; sans accord, il garde celui de l'application.
- Fait: 2027-01-01 — Le RetroArch du site, jusqu'à la 1.22.2, ne demande pas `MANAGE_EXTERNAL_STORAGE` : le catalogue croit alors à celui de Google Play, et le sélecteur s'ouvre au mauvais endroit (`starts` de `retroarch`). À corriger dans le catalogue.
- Decision: 2026-12-31 [HYPOTHÈSE] — La 10.7 passe devant la 10.6, à la demande de l'utilisateur ; elle ne s'en sert pas.
- Fait: 2026-12-31 — Une application peut se mettre à jour sans confirmation à partir d'Android 12, même installée à la main au départ, une fois que le joueur l'a autorisée à installer des applications. Sous Android 11, chaque mise à jour se confirme (plan de la 10.7).
- Fait: 2026-12-31 — Google exigera des développeurs vérifiés pour toute installation sur les appareils Android certifiés, dans le monde entier en 2027 ; les mises à jour par roketlab en dépendront aussi.
- Source conflict: AD-02 impose `CGO_ENABLED=0` à chaque binaire ; gomobile exige cgo. Proposition : une exception bornée à l'AAR Android. Ne bloque pas le spike, qui garde les autres binaires sans cgo.
- Source conflict: INV-14 veut un émulateur trouvé sans chemin saisi ; Android impose que le joueur désigne le dossier. Lecture retenue : ouvrir le sélecteur au bon endroit et ne rien faire taper. `[HYPOTHÈSE]`
- Assumption: La fermeture d'un émulateur de jeu s'établit par son état arrêté (`FLAG_STOPPED`) ou, avec l'accès à l'usage, par l'absence d'activité depuis le démarrage de l'appareil. Le spike 10.1 l'a éprouvé : le drapeau dit vrai, mais une lecture par SAF l'efface ; il se lit une fois, avant tout accès au dossier. `[HYPOTHÈSE]`
- Assumption: Le suivi de session part de « Jouer », quand l'application est visible, seul moment où un service au premier plan peut démarrer librement ; son type se fixe à l'affinage de la 10.5. `[HYPOTHÈSE]`
- Assumption: Le code public lu est celui de la branche principale de chaque émulateur ; une version installée peut différer. `[HYPOTHÈSE]`
- Risque : demander de fermer l'émulateur avant chaque écriture peut faire manquer OKR-3. L'alternative, écrire sans preuve, laisserait RetroArch recopier par-dessus une partie plus ancienne gardée en mémoire.
- Risque : une mise à jour d'un émulateur de jeu change ou retire son fournisseur ; le catalogue distant corrige un chemin, pas une fermeture.
- Risque : sans développeur vérifié, l'installation hors de Play deviendra plus difficile en 2027.
- Open question: Quelle console Android pour le contrôle différé, et quand ? (utilisateur, ne bloque pas la construction)
- Open question: Compte de développeur Android vérifié : à distribution limitée pour les essais, ou complet avec pièce d'identité ? (utilisateur, avant l'annonce)
- Open question: Google Play, et quand ? (utilisateur, après la distribution par roketlab)
