---
id: 1
type: spike
title: "Le Cœur Go lit et écrit une sauvegarde par SAF sur un émulateur Android"
parent: epic-application-android
covers: []
invariants: [INV-1, INV-2, INV-3, INV-7, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - contracts/archive/version-format.md
  - internal/core/fsx/fsx.go
  - internal/core/fsx/file.go
  - internal/core/version/version.go
  - internal/core/detect/detect.go
  - .github/workflows/ci.yml
after: []
refined: true
hitl: false
risk: high
---

# Le Cœur Go lit et écrit une sauvegarde par SAF sur un émulateur Android

## Description

La documentation publique désigne la voie : le Cœur Go lié par gomobile, et les dossiers des émulateurs ouverts par SAF (epic, section Spike documentaire). Elle ne prouve pas que l'écriture sûre d'AD-07 tient sur un fournisseur de documents. Ce spike le prouve, ou l'infirme, sur un émulateur Android dans GitHub Actions, sans console. Les stories 10.3 et 10.4 attendent sa réponse, et toutes les suivantes avec elles.

## Approach

1. Lier un paquet Go de façade par `gomobile bind`, avec la version de Go de `go.mod`, pour `arm64` et `amd64`.
2. Faire passer les accès aux dossiers de sauvegarde du Cœur par une interface, avec un pilote pour le système de fichiers.
3. Écrire en Kotlin un pilote SAF de cette interface, appelé par le Cœur à travers le lien gomobile.
4. Écrire une application de test séparée qui porte trois faux fournisseurs de documents, décrits plus bas.
5. Jouer la même suite de conformité sur le pilote fichiers et sur le pilote SAF.
6. Lancer la suite sur des émulateurs Android dans un job de CI neuf, avec KVM.
7. Écrire la réponse et ses conséquences dans les Notes de l'epic.

Seuil de sortie : tous les critères sont verts, ou un critère a échoué trois fois pour une cause comprise et la voie de repli est écrite. Budget : une construction `[HYPOTHÈSE]`. Le code de l'interface, le pilote SAF, la suite et le job de CI restent si les critères sont verts ; l'écran d'essai est jetable.

**Les faux fournisseurs** imitent le code public lu le 2026-12-22 :

| Fournisseur | Imite | Particularités à reproduire |
| --- | --- | --- |
| A, dossiers entiers | Eden | aucun drapeau de renommage ni de suppression sur les dossiers ; suppression refusée pour un dossier non vide ; renommage qui remplace en silence un fichier de même nom |
| B, un fichier par jeu | RetroArch | deux racines ou une seule selon la distribution ; à la création, suffixe ` (2)` ajouté au nom déjà pris |
| C, collisions évitées | Dolphin | renommage vers un nom libre quand la cible existe, donc un nom rendu différent du nom demandé |

Un quatrième cas passe par le vrai fournisseur du stockage partagé d'Android, dossier choisi hors de `Android/data`.

## Acceptance Criteria

1. **Lien gomobile :** `gomobile bind` doit produire une AAR avec la version de Go de `go.mod`, sans changer les compilations `CGO_ENABLED=0` des autres binaires.
   Verify: job Android de la CI et jobs Go existants, verts sur le même commit.
2. **Bibliothèque alignée :** Chaque bibliothèque native de l'APK doit être alignée sur 16 Ko.
   Verify: `zipalign -c -P 16 -v 4` et lecture des segments ELF, dans la CI.
3. **Comportement inchangé :** Les tests existants de `internal/core` et de `internal/client` doivent passer sans changement de leurs attentes.
   Verify: `go test -count=1 ./...` dans la CI.
4. **Même empreinte :** Une même arborescence doit donner le même identifiant de Version par le pilote fichiers et par le pilote SAF.
   Verify: test instrumenté, sur un dossier et sur un fichier seul, noms accentués compris.
5. **Écriture sûre :** Le pilote SAF doit écrire une Version par coffre, voisin temporaire et renommage, sur les trois faux fournisseurs et sur le stockage partagé.
   Verify: test instrumenté ; contenu lu après coup égal à la Version, ancienne Version dans le coffre.
6. **Changement concurrent :** IF le contenu change entre le contrôle et l'échange, THEN le Cœur doit laisser ce contenu en place et rendre `ErrLocalChanged`.
   Verify: test instrumenté qui écrit par le fournisseur au point d'arrêt des tests du Cœur.
7. **Coupure :** IF le processus est tué à une étape de l'écriture, THEN la reprise doit rendre l'ancienne ou la nouvelle Version complète, ou la garder à part.
   Verify: test instrumenté qui arrête l'écriture à chaque étape, puis relance la reprise.
8. **Nom rendu :** IF le fournisseur rend un autre nom que le nom demandé, THEN le pilote doit échouer sans laisser de fichier de sauvegarde sous un mauvais nom.
   Verify: test instrumenté sur les fournisseurs B et C.
9. **Périmètre :** Le Cœur ne doit ouvrir aucun fichier de la liste de refus à travers le pilote SAF.
   Verify: journal des ouvertures du faux fournisseur, avec une ROM, une clé et un firmware factices dans l'arborescence.
10. **Accès durable :** L'accès au dossier choisi doit survivre à la mort du processus et à un redémarrage de l'émulateur Android.
    Verify: test instrumenté en deux temps, avec redémarrage par `adb` entre les deux.
11. **Émulateur de jeu fermé :** Le spike doit dire si `FLAG_STOPPED` d'une autre application passe à vrai après un arrêt forcé, puis à faux après un lancement.
    Verify: test instrumenté avec `adb shell am force-stop` sur l'application des faux fournisseurs ; résultat par version d'Android dans l'epic.
12. **Durée :** Le spike doit mesurer la durée d'empreinte et d'écriture d'un dossier de 200 fichiers et 20 Mo par SAF.
    Verify: durée monotone au résumé du job ; au-delà de 10 s, l'epic nomme la conséquence pour la porte avant le jeu.
13. **Versions d'Android :** Les critères 4 à 11 doivent être joués sur les niveaux d'API 30, 33, 34, 35 et 36.
    Verify: matrice du job Android ; une version dont l'image manque est nommée dans l'epic.
14. **Décision écrite :** L'epic doit porter la décision finale, les écarts trouvés et l'effet sur AD-02, AD-03 et AD-07.
    Verify: Notes de l'epic, ligne `Decision:` datée.

Verify: Dans GitHub Actions, le job Android construit l'AAR avec la version de Go du dépôt, puis la suite de conformité passe sur le pilote fichiers et, à travers trois faux fournisseurs et le stockage partagé, sur le pilote SAF, des API 30 à 36 ; aucun job existant ne change de résultat. Contrôle différé, sans effet sur la construction : la même application d'essai sur une vraie console, avec les vrais émulateurs.

## Repli

- IF gomobile échoue avec la version de Go du dépôt, THEN essayer la même façade en `-buildmode=c-shared` avec un pont JNI écrit à la main.
- IF les deux échouent, THEN le Cœur devient un exécutable Go livré parmi les bibliothèques natives de l'APK et parle au pilote SAF par une socket locale.
- La réécriture du moteur en Kotlin reste le dernier recours : deux moteurs pourraient décider différemment (AD-02).
- IF le renommage d'un dossier échoue sur le fournisseur A, THEN l'écriture se fait fichier par fichier après la copie au coffre, avec un journal de reprise ; l'epic nomme alors la fenêtre pendant laquelle le dossier est mélangé.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-android/epic-application-android.md, sections Spike documentaire et Notes
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-02, AD-03, AD-07, AD-08, AD-11, AD-16 ; réponse OQ-21)
- contract — contracts/archive/version-format.md
- web — https://pkg.go.dev/golang.org/x/mobile/cmd/gomobile
- web — https://developer.android.com/training/data-storage/shared/documents-files
- web — https://developer.android.com/guide/practices/page-sizes
- web — https://github.com/ReactiveCircus/android-emulator-runner

## Notes

- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — `hitl` passe à false : la console physique n'est plus nécessaire. Le dépôt est public, les runners Linux de GitHub donnent KVM, et les faux fournisseurs reproduisent le code public des vrais.
- Assumption: Un paquet de façade sous `mobile/` et l'application sous `apps/android/` ; la façade n'expose que des types acceptés par gomobile. `[HYPOTHÈSE]`
- Assumption: Le job Android est un job séparé de la CI ; le PC de l'utilisateur ne construit ni l'AAR ni l'APK (Defender). `[HYPOTHÈSE]`
- Assumption: Le dossier du coffre, les archives et l'état local restent dans le stockage privé de l'application, par le pilote fichiers. `[HYPOTHÈSE]`
- Risque élevé : une écriture qui perd un fichier sur un fournisseur atypique détruirait une progression. Contrôle en plus : une suite aléatoire de lectures, écritures et coupures compare le dossier au modèle attendu, graine affichée au journal.
