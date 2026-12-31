---
title: "L'envoi part et se rattrape sans ouvrir SyncSave"
type: feature
ticket: '5'
created: '2026-12-31'
status: built
baseline_revision: '06da993'
risk: 'high'
review: 'quick'
lenses_ran: [self]
---

# Construction de la story 10.5

Demandé par l'utilisateur le 2026-12-31 : que l'application continue de sauvegarder sans son interface, sans rien d'ouvert pendant une partie.

## Ce qui est fait

- `Later.kt` : trois travaux de `JobScheduler`, tous avec réseau exigé et gardés après un redémarrage. Le régulier passe toutes les 15 min, le plus court qu'Android accepte. Un autre part 30 s après que l'interface se ferme avec quelque chose à envoyer, sauf si elle revient avant. Le dernier passe 5 min après « Jouer ». Ces deux-là réessaient de moins en moins souvent tant qu'il reste un envoi.
- `Session.background` : la même session, le même Cœur et le même fil que l'interface. Interface visible : rien. L'interface qui s'ouvre interrompt le travail en cours.
- `Folders.background` : quels émulateurs laisser de côté. `Closure.background` : la seule preuve est la marque « arrêté » d'Android, relue à chaque question.
- `internal/client/daemon` : `CatchUpWithout`, une synchro qui laisse intactes les Liaisons des émulateurs mis de côté.
- Réglage « Sauvegarder en arrière-plan », oui par défaut.

## Permissions

| Permission | Pourquoi | Question au joueur |
| --- | --- | --- |
| `RECEIVE_BOOT_COMPLETED` | garder les travaux après un redémarrage de la console ; aucun code ne tourne au démarrage | aucune |
| `POST_NOTIFICATIONS` | dire qu'une sauvegarde attend un choix | aucune : jamais demandée, à donner dans les réglages d'Android |

## Décisions

- `[HYPOTHÈSE]` Ni service au premier plan ni notification permanente (E10-REQ-48 remplacée).
- `[HYPOTHÈSE]` Un dossier du stockage partagé (melonDS, RetroArch du site) est toujours lu : le lire ne réveille pas l'émulateur, et il faut le lire pour y recevoir une partie.
- `[HYPOTHÈSE]` Un émulateur qui sert lui-même son dossier (Eden, RetroArch de Google Play) ne reçoit rien en arrière-plan : le lire efface la marque « arrêté », donc la preuve. Il reçoit par « Jouer ».
- `[HYPOTHÈSE]` Un tel émulateur, joué hors de SyncSave puis arrêté de force avant tout travail, n'est relu qu'à l'ouverture de SyncSave, à la partie suivante, ou au bout de 96 travaux, soit un jour. L'envoi est retardé, jamais perdu.

## Limites d'Android

- 15 min est un minimum : en veille, Android regroupe les travaux, et les espace encore pour une application peu ouverte.
- « Forcer l'arrêt » de SyncSave annule ses travaux jusqu'à sa prochaine ouverture. Certains constructeurs font de même quand on balaie l'application ; à vérifier sur la Retroid.
- Un travail réveille le processus de SyncSave quelques secondes.

## Preuves

| Exigence | Essai Go | Essai instrumenté |
| --- | --- | --- |
| E10-REQ-47, 51, 52 | `TestInTheBackground` | `BackgroundTest.a_`, `b_` |
| E10-REQ-50 | | `BackgroundTest.c_` |
| réglage, interface ouverte | | `BackgroundTest.d_` |
| E10-REQ-54, INV-4 | | `BackgroundTest.e_` |
| processus mort, console redémarrée | | `apps/android/ci/app.sh`, `plays_alone` |
