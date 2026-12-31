---
title: "Le joueur télécharge l'application Android et la met à jour"
type: feature
ticket: '7'
created: '2026-12-31'
status: built
baseline_revision: '14c0f0c'
risk: 'high'
review: 'quick'
lenses_ran: [self]
---

# Construction de la story 10.7

Demandé par l'utilisateur le 2026-12-31 : que l'application se mette à jour automatiquement, « avec peut-être un petit bouton pour mettre à jour et pas avoir à retélécharger à chaque fois ».

## Ce qu'Android permet

Lu le 2026-12-31 dans la documentation officielle.

| Question | Réponse | Source |
| --- | --- | --- |
| Qui peut demander une installation ? | Une application qui déclare `REQUEST_INSTALL_PACKAGES` et que le joueur a autorisée sur la page « Installer des applis inconnues ». | [Manifest.permission](https://developer.android.com/reference/android/Manifest.permission), [PackageManager.canRequestPackageInstalls](https://developer.android.com/reference/android/content/pm/PackageManager) |
| Sans confirmation ? | À partir d'Android 12 (API 31), si l'application le demande (`USER_ACTION_NOT_REQUIRED`), déclare `UPDATE_PACKAGES_WITHOUT_USER_ACTION`, et si elle est le propriétaire des mises à jour, l'installateur d'origine, **ou se met à jour elle-même**. | [SessionParams.setRequireUserAction](https://developer.android.com/reference/android/content/pm/PackageInstaller.SessionParams) |
| Quel `targetSdk` ? | Au moins 29 sous Android 12, 30 sous 13, 31 sous 14, 33 sous 15, 34 sous 16, 35 sous 17. Le nôtre est 36. Le seuil monte à chaque version. | même page |
| Installée à la main au départ ? | Sans effet : « se met à jour elle-même » suffit. Il faut l'autorisation ci-dessus, donnée à SyncSave et non au navigateur. | même page ; vérifié sur API 34 et 36, où l'application est posée par `adb` |
| Android 11 (API 30) ? | `setRequireUserAction` n'existe pas : Android demande à chaque fois. | même page |
| Et si Android demande quand même ? | Il faut toujours savoir traiter `STATUS_PENDING_USER_ACTION`. | [PackageInstaller](https://developer.android.com/reference/android/content/pm/PackageInstaller) |
| Les travaux planifiés ? | La documentation de [JobScheduler](https://developer.android.com/reference/android/app/job/JobScheduler) ne dit rien d'un remplacement. Le code d'Android ne les annule que si l'application est désactivée ou désinstallée ([JobSchedulerService](https://android.googlesource.com/platform/frameworks/base/+/refs/heads/main/apex/jobscheduler/service/java/com/android/server/job/JobSchedulerService.java)). SyncSave les prévoit de nouveau lui-même à [ACTION_MY_PACKAGE_REPLACED](https://developer.android.com/reference/android/content/Intent). | ci-contre |

**À partir de 2027**, Android n'installera sur les appareils certifiés que les applications de développeurs vérifiés ([Android developer verification](https://developer.android.com/developer-verification)). C'est commencé depuis le 2026-09-30 dans quatre pays, pour les magasins participants. Un compte gratuit à distribution limitée couvre 50 appareils. La question reste ouverte dans l'epic.

## Ce qui est fait

- `internal/core/releasesign` : genre `android`, cible `android-arm64`.
- `mobile/updates.go` : `CheckUpdate`, `ApplyUpdate`, par les opérations du Démon (`UpdateCheck`, `UpdateApply`) sans en changer le comportement ; `update.go` ne gagne qu'un cas de genre. L'installation tient le verrou des opérations.
- `Updates.kt` : l'installateur d'Android, l'autorisation, la version connue. `Session.kt` : la ligne, l'écran, le travail au repos. `Later.kt` : le travail quotidien, et `Replaced`, qui prévoit de nouveau les travaux après un remplacement.
- `packaging/android/` : construire sans signature, signer, créer la clé. `release.yml` signe l'APK puis la version entière.
- Page de téléchargement : une section Android, seulement si la version porte un APK.

## De la version d'essai à la version officielle

`app.syncsave.debug` et `app.syncsave` ont un autre identifiant et une autre clé : pour Android, ce sont deux applications. Le passage se fait une fois, à la main :

1. dans l'application d'essai, vérifier que tout est envoyé, puis « Désappairer cette console » ;
2. télécharger la version officielle depuis la page de téléchargement, l'installer, l'appairer et montrer de nouveau les dossiers ;
3. désinstaller l'application d'essai. Les sauvegardes sont dans les dossiers des émulateurs et sur le compte : rien n'est perdu.

## Limites

- L'application se ferme pour s'installer, et Android ne la laisse pas se rouvrir seule.
- Android 11 ferme SyncSave au moment où le joueur donne l'accord ; à sa réouverture, la mise à jour repart sans nouvelle pression. Reprendre l'accord ferme l'application sur toutes les versions (constaté sur émulateurs).
- « Au repos » est jugé par Android. Une console toujours éteinte, jamais en veille, ne se met à jour que par le bouton.
- Play Protect peut ajouter son propre avis sur une vraie console ; les émulateurs de la CI ne le montrent pas.
- Rien n'a été essayé sur la Retroid, ni avec la vraie clé, qui n'existe pas encore.

## Preuves

| Exigence | Essai Go | Essai sur émulateur Android (API 30, 34, 36) |
| --- | --- | --- |
| E10-REQ-64 | `TestAndroidFileIsSigned` ; code de la v0.1.0 devant un manifeste avec APK (`ci.yml`, `android-unsigned`) | |
| E10-REQ-65 | `internal/server/web`, `TestDownloadPage` | |
| E10-REQ-66 | `packaging/android/test-sign.sh`, clés jetables | |
| E10-REQ-67, 73 | `TestUpdateOfTheApplication` | `UpdateTest.a_` ; `app.sh`, `updates_itself` : 0.1.0-dev vers 0.1.1, par le bouton |
| E10-REQ-68, INV-16 | `TestUpdateRefusedBeforeAndroid` | `UpdateTest.a_`, `b_` |
| E10-REQ-69, 72 | | `UpdateTest.c_` : SyncSave refuse avant Android ; `app.sh` : Android refuse aussi |
| E10-REQ-70 | `TestUpdateOfTheApplication` | `AfterUpdateTest` |
| E10-REQ-71 | `TestUpdateHoldsTheOtherOperations` | |
| E10-REQ-74 | | `app.sh` : 0.1.1 vers 0.1.2, écran éteint ; rien écran allumé ; rien sous Android 11 |
| E10-REQ-75 | | `UpdateTest.a_` |
| E10-REQ-76 | | `app.sh`, `planned`, `plays_alone` |
| E10-REQ-77 | `TestTrialBuildNeverUpdates` | `check-app.sh` : aucune permission d'installer |
