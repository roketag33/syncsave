# Format de Version

Contrat d'AD-04, possédé par E02. Le code qui fait foi est `internal/core/version`. Tout client (Démon, application Android, client des firmwares) et tout stockage (pilote fichiers du Service, stockage du joueur) suit ce format.

## Manifeste

Le manifeste décrit tous les fichiers d'une Sauvegarde retenus par le périmètre (motifs de l'Adaptateur et liste de refus du Cœur, AD-11).

- Chaque chemin est relatif au dossier de la Sauvegarde, séparé par `/`, normalisé en Unicode NFC.
- Un chemin valide n'est ni vide ni absolu, ne commence pas par un lecteur (`C:`), ne contient ni `\`, ni NUL, ni segment vide, `.` ou `..`. Un chemin ne peut pas être à la fois un fichier et le dossier d'un autre fichier.
- Les fichiers sont triés par octets du chemin, sans doublon.
- Chaque fichier porte sa taille en octets et l'empreinte SHA-256 de son contenu, en hexadécimal minuscule.
- Le manifeste ne porte aucune date, ni de fichier ni d'Appareil (INV-6, INV-16).

Forme canonique : JSON sans espace ni retour à la ligne final, sans échappement HTML (`<`, `>` et `&` restent tels quels), chaînes échappées comme le fait `encoding/json` de Go (`\"`, `\\`, `\b`, `\f`, `\n`, `\r`, `\t` ; les autres caractères de contrôle en `\u00XX` avec des chiffres hexadécimaux minuscules ; U+2028 et U+2029 en ` ` et ` ` ; tout le reste en UTF-8 brut), champs dans cet ordre :

```json
{"format":"syncsave-manifest-v1","files":[{"path":"save.bin","size":8,"sha256":"<64 hex>"}]}
```

Un manifeste sans fichier a pour forme `{"format":"syncsave-manifest-v1","files":[]}`. Le Démon n'envoie pas de Version vide, et le Service la refuse (`empty_version`).

## Identifiant de Version

L'identifiant est `sha256:` suivi de l'empreinte SHA-256, en hexadécimal minuscule, des octets du manifeste canonique. Deux contenus identiques ont le même identifiant, quel que soit l'ordre de parcours du dossier ou la date des fichiers.

## Archive

Le blob d'une Version est une archive tar compressée en zstd :

1. premier membre `manifest.json` : les octets du manifeste canonique, au plus 4 Mio ;
2. puis un membre `files/<chemin>` par fichier, dans l'ordre du manifeste.

Chaque membre est un fichier régulier, mode `0644`, date de modification 0 (époque Unix), uid et gid 0. L'écrivain hache de nouveau chaque fichier pendant la copie et échoue si un fichier a changé depuis le manifeste.

## Vérification

Le Service vérifie chaque archive reçue avant de l'engager, et un client fait de même avant d'écrire une Version reçue (story 2.2). Une archive est acceptée seulement si :

- le premier membre est `manifest.json`, d'au plus 4 Mio, et son empreinte égale l'identifiant annoncé ;
- le manifeste se relit sans champ inconnu et se réencode à l'identique en forme canonique ;
- tous les chemins sont valides et aucun n'est sur la liste de refus du Cœur (ROM, images disque, BIOS, clés, firmware, dossiers système, save states : INV-1, INV-2) ;
- il contient au moins un fichier ;
- la somme des tailles ne dépasse pas le plafond (512 Mio par défaut, AD-11) ;
- chaque membre suit le manifeste : même nom, même taille, même empreinte ; aucun membre ne manque ni n'est en trop ;
- le flux zstd est lu jusqu'au bout.

Codes d'erreur de l'API `/v1` qui correspondent : `version_mismatch`, `forbidden_file`, `empty_version`, `version_too_large`.

## Clé de blob

La clé d'une archive est la même dans tous les stockages :

```text
syncsave/<uuid du Joueur>/v/<2 premiers hex>/<64 hex>.tar.zst
```

Le pilote fichiers du Service la range sous sa racine (`SYNCSAVE_BLOB_DIR`), en écrivant un fichier temporaire voisin, puis en le renommant.
