---
title: "L'application trouve les sauvegardes des émulateurs dans un dossier que le joueur autorise"
type: feature
ticket: '4'
created: '2026-12-28'
status: built
baseline_revision: 'ac88356'
risk: 'high'
review: 'quick'
lenses_ran: [self]
deferred:
  - summary: >-
      Deux copies différentes d'un même jeu (une ROM modifiée sur la console, l'originale sur le PC) sont deux jeux, et le joueur ne peut pas les relier.
    evidence: |-
      L'empreinte nds couvre l'en-tête et le code ; ConfirmGame refuse un autre jeu dès qu'une empreinte est connue (game_identity_fixed). Voir la section « Copie modifiée d'un jeu ».
    location: >-
      internal/client/daemon/games.go, ConfirmGame ; internal/core/identity/identity.go, Resolve
    severity: medium
  - summary: >-
      Une ROM en .7z n'est pas lue : sa sauvegarde reste à confirmer, ou n'est pas vue si elle est dans un sous-dossier.
    evidence: |-
      melonDS pour Android ouvre aussi les .7z ; le Cœur ne lit que les .zip.
    severity: low
---

# Construction de la story 10.4

## Ce qui est fait

- `catalog/v0/catalog.json`, `android_apps` : melonDS, RetroArch et Eden, leurs paquets et l'endroit où ouvrir le sélecteur. Contrat et compatibilité : `contracts/catalog/signed-catalog.md`.
- `internal/core/detect/locate.go` : reconnaît le dossier d'un émulateur, ou le trouve trois niveaux plus bas au plus, sans ouvrir un fichier.
- `internal/core/detect/melonds.go` : prend le dossier autorisé comme dossier des jeux ou des sauvegardes, et le dossier des jeux à part (`Env.ContentRoots`).
- `internal/core/romhash` : empreinte et archive `.zip` à travers un pilote, donc à travers SAF.
- `internal/client/daemon/folders.go` : dossiers liés, liste des jeux par émulateur, rien de déduit d'un dossier illisible.
- `mobile/folders.go`, `mobile/games.go` : les dossiers autorisés vus comme un seul système de fichiers en lecture seule, le cache des empreintes, les opérations de l'écran.
- `apps/android/app` : `Folders.kt` (accès gardés par Android), quatre écrans dans `MainActivity.kt`.
- `apps/android/emulators` : quatre faux émulateurs aux vrais noms de paquet, pour la CI seulement. `internal/androidpc` : les mêmes dossiers, lus par un Démon Linux.

## Faits vérifiés à la source

Lus le 2026-12-28.

| Émulateur | Fait | Source |
| --- | --- | --- |
| melonDS 2.0.1 | Paquet `me.magnum.melonds`, `.nightly` pour la version nocturne ; aucun fournisseur de documents | [build.gradle.kts](https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/build.gradle.kts), [manifeste](https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/AndroidManifest.xml) |
| melonDS 2.0.1 | Réglages « Save Files » / « Save next to ROM file » ; en français « Fichiers de sauvegarde » / « Sauvegarder au même endroit que la ROM » | [strings.xml](https://github.com/rafaelvcaetano/melonDS-android/blob/2.0.1/app/src/main/res/values-b%2Bfr/strings.xml) |
| melonDS 2.0.1 | Réglage d'usine confirmé sur une vraie console : `.sav` à côté des jeux ; un `.sav` de 0 octet existe pour un jeu lancé et jamais sauvegardé | console de l'utilisateur, lue en USB |
| RetroArch | Paquets `com.retroarch`, `.aarch64`, `.ra32`. Play et site partagent `com.retroarch` et `.aarch64` ; seule la version du site demande `MANAGE_EXTERNAL_STORAGE` | [build.gradle](https://github.com/libretro/RetroArch/blob/a72a6593f26797a26a8e8c157d4a72d845364719/pkg/android/phoenix/build.gradle), [manifeste Play](https://github.com/libretro/RetroArch/blob/a72a6593f26797a26a8e8c157d4a72d845364719/pkg/android/phoenix/src/playStoreNormal/AndroidManifest.xml) |
| RetroArch | Site : sauvegardes dans `RetroArch/saves` du stockage partagé. Play : fournisseur `<paquet>.documents`, dont l'identifiant de racine est un chemin absolu | [platform_unix.c](https://github.com/libretro/RetroArch/blob/a72a6593f26797a26a8e8c157d4a72d845364719/frontend/drivers/platform_unix.c), [RetroDocumentsProvider.java](https://github.com/libretro/RetroArch/blob/a72a6593f26797a26a8e8c157d4a72d845364719/pkg/android/phoenix/src/com/retroarch/browser/provider/RetroDocumentsProvider.java) |
| Eden | Paquets `dev.eden.eden_emulator`, `.nightly`, `dev.legacy.eden_emulator` ; fournisseur `<paquet>.user`, racine `root`, dossier `root/` | [build.gradle.kts](https://github.com/eden-emulator/mirror/blob/db6678994b3e10eba37c7d7b39601c7224f966c1/src/android/app/build.gradle.kts), [DocumentProvider.kt](https://github.com/eden-emulator/mirror/blob/db6678994b3e10eba37c7d7b39601c7224f966c1/src/android/app/src/main/java/org/yuzu/yuzu_emu/features/DocumentProvider.kt) |
| Retroid Pocket Classic | Android 14, arm64, pages de 4 Ko, 1240x1080 en 320 dpi, sans stick | console de l'utilisateur, lue en USB |

## Décisions

- `[HYPOTHÈSE]` Le dossier des jeux est accepté tel quel : c'est le réglage d'usine de melonDS, et le joueur ne change ni réglage ni fichier. **Coût en sûreté :** Android donne alors à SyncSave l'accès en écriture à tout ce dossier, jeux compris. Contrepoids : le pilote de cette version refuse toute écriture, l'application le dit, et seul un `.sav` de même nom qu'un jeu DS est pris sous ce dossier. Un dossier de sauvegardes à part reste une option.
- `[HYPOTHÈSE]` L'accès en écriture est pris dès maintenant pour le dossier des sauvegardes, pour ne pas redemander le dossier à la 10.2. Celui des jeux est en lecture seule.
- `[HYPOTHÈSE]` Un `.sav` sans jeu du même nom n'est pris que dans le dossier choisi lui-même : il reste à confirmer. Plus bas, il est ignoré, car il peut venir d'un autre émulateur.
- `[HYPOTHÈSE]` `com.miHoYo.Yuanshen`, une version d'Eden qui prend le nom d'un autre jeu, n'est pas déclaré : SyncSave prendrait ce jeu pour Eden. « Un autre émulateur » reste possible.
- `[HYPOTHÈSE]` Le cache des empreintes est un fichier privé, `rom-hashes.json`. Il compare la taille et la date du fichier, ce qu'AD-05 permet pour une ROM seulement.
- `[HYPOTHÈSE]` L'application relit les dossiers à chaque ouverture. Pour Eden et RetroArch de Play, cette lecture réveille l'émulateur et efface `FLAG_STOPPED` : la 10.2 devra lire le drapeau avant.
- Un fichier trouvé par deux émulateurs n'est relié qu'au premier du catalogue.

## Copie modifiée d'un jeu

Une ROM modifiée (une correction ou une traduction, par exemple) n'a pas l'empreinte de l'originale, qui couvre l'en-tête et le code. SyncSave en fait deux jeux et ne les rapproche jamais sur la ressemblance du nom.

- **Ce que le joueur voit :** la sauvegarde est « Reconnu » des deux côtés, sous deux clés. L'application dit qu'une copie modifiée compte comme un autre jeu.
- **Ce qui n'est pas possible aujourd'hui :** relier les deux. La confirmation existe des deux côtés, mais elle ne sert qu'à une sauvegarde sans jeu trouvé ; quand une empreinte est connue, le Démon refuse un autre jeu (`game_identity_fixed`).
- **Sans rien construire :** ouvrir la même copie du jeu sur le PC et la console donne la même clé.
- **Proposition la plus sûre** `[HYPOTHÈSE, à construire avant ou avec la 10.2]` : un lien que le joueur choisit, jamais automatique.
  1. Chaque appareil publie, avec l'empreinte, le code de cartouche de l'en-tête (4 lettres, éditeur, version). Un patch ne le change en général pas.
  2. Quand deux jeux du compte ont le même code et deux empreintes, l'application demande : « Est-ce le même jeu que sur votre PC ? », avec oui et non.
  3. Oui crée une Liaison de jeu, de l'empreinte de la console vers celle du PC, partagée par le Service. L'identité doit alors accepter une confirmation explicite au-dessus d'une empreinte : c'est un changement d'AD-08.
  4. Le premier rapprochement ouvre un Conflit s'il y a deux contenus (E10-REQ-44) : rien n'est écrasé.

## Ce que la CI prouve, et ne prouve pas

- Mêmes clés et mêmes identifiants de Version qu'un Démon Linux, pour melonDS (jeux et sauvegardes ensemble, puis à part), RetroArch (site et Play) et Eden (un et deux profils).
- Le vrai sélecteur d'Android, les vrais noms de paquet, de faux émulateurs et des fichiers inventés.
- Aucun vrai émulateur, aucune carte SD, aucun dossier de plusieurs milliers de jeux.
