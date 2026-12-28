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

Une Sauvegarde d'un seul fichier tient dans une Version d'un seul fichier, au nom fixé par la stratégie de son Adaptateur, quel que soit son nom local : `save.srm` pour un `.srm` ou un `.sav` de RetroArch (`retroarch_rom`) et pour un `.sav` de melonDS (`melonds_sav`), octets inchangés, `card` suivi de l'extension de son motif pour une carte mémoire (`memory_card_file` : `card.ps2` pour PCSX2, `card.raw` pour une carte GameCube de Dolphin), `save.gci` pour un fichier GCI de Dolphin (`dolphin_gci`). Le Démon la réécrit sous le nom local du fichier sur chaque Appareil, et refuse une Version reçue qui ne contient pas exactement ce fichier.

### Portabilité des chemins

Une Version doit pouvoir s'écrire telle quelle sous Windows comme sous Linux. Un chemin est portable si aucun de ses segments :

- n'est un nom de périphérique réservé de Windows : `CON`, `PRN`, `AUX`, `NUL`, `COM1` à `COM9`, `LPT1` à `LPT9` (et `COM¹`, `COM²`, `COM³`, `LPT¹`, `LPT²`, `LPT³`, réservés aussi par les Windows récents), seul ou suivi d'une extension, casse ignorée et espaces finaux de la partie avant le premier point ignorés (`CON.txt`, `con`, `Nul.tar.gz`, `CON .txt` sont refusés ; `CONSOLE.bin`, `COM10` sont admis) ;
- ne contient `:`, `<`, `>`, `"`, `|`, `?`, `*` ni caractère de contrôle (catégorie Unicode Cc) ;
- ne finit par un point ou une espace.

De plus, deux chemins d'un même manifeste, ou deux de leurs dossiers, ne peuvent pas être égaux à la casse près (`save.bin` et `SAVE.BIN`, ou `Dir/a.bin` et `dir/b.bin`) : la comparaison passe chaque caractère en majuscule, caractère par caractère, comme le fait NTFS.

La règle s'applique au manifeste décodé, avant le contrôle de forme canonique : un chemin `a:b`, que la règle des lecteurs refuse aussi, est donc signalé comme non portable. Le Service l'applique à chaque archive reçue (`non_portable_path`, rien d'engagé) et le Démon l'applique avant d'écrire une Version reçue dans un dossier de sauvegarde. Le Démon ne bâtit pas de Version non portable : une Sauvegarde dont un chemin ne l'est pas reste en échec, cause `non_portable_path`.

## Identifiant de Version

L'identifiant est `sha256:` suivi de l'empreinte SHA-256, en hexadécimal minuscule, des octets du manifeste canonique. Deux contenus identiques ont le même identifiant, quel que soit l'ordre de parcours du dossier ou la date des fichiers.

## Archive

Le blob d'une Version est une archive tar compressée en zstd :

1. premier membre `manifest.json` : les octets du manifeste canonique, au plus 4 Mio ;
2. puis un membre `files/<chemin>` par fichier, dans l'ordre du manifeste ;
3. puis la fin d'archive tar (deux blocs de 512 octets nuls), éventuellement suivie d'octets nuls de remplissage, 64 Kio au plus.

L'archive ne porte rien d'autre que le manifeste et les fichiers qu'il liste. L'écrivain hache de nouveau chaque fichier pendant la copie et échoue si un fichier a changé depuis le manifeste.

### En-têtes tar

Chaque membre a un en-tête USTAR canonique (magic `ustar\0`, version `00`) :

- type `0`, fichier régulier ; aucun dossier, lien symbolique, lien dur, périphérique ni fichier creux (sparse) ;
- mode `0644`, date de modification 0 (époque Unix), uid et gid 0, noms d'utilisateur et de groupe vides, nom de lien vide, numéros de périphérique 0 ;
- le nom tient dans les champs `name` et `prefix` quand il est en ASCII et fait au plus 100 octets, ou se coupe au dernier `/` des 156 premiers octets en un préfixe d'au plus 155 octets et un nom de 1 à 100 octets (règle de `archive/tar`) ;
- sinon (nom non ASCII ou trop long), un seul en-tête étendu PAX `x` précède l'en-tête USTAR, avec un seul enregistrement, `path`, qui porte le nom complet.

Aucun autre en-tête n'est admis : ni enregistrement PAX autre que `path` (dates, `GNU.sparse.*`, attributs étendus), ni en-tête PAX global `g`, ni format GNU (nom long `L`, lien long `K`, sparse `S`), ni STAR, ni V7. La taille d'un fichier tient donc dans le champ USTAR (moins de 8 Gio).

### Flux zstd

Une ou plusieurs trames zstd standard (magic `0xFD2FB528`, RFC 8878), fenêtre d'au plus 8 Mio, blocs d'au plus 128 Kio. Aucune trame sautable (magic `0x184D2A50` à `0x184D2A5F`) : le lecteur la refuse avant de la décoder.

## Vérification

Le Service vérifie chaque archive reçue avant de l'engager, et un client fait de même avant d'écrire une Version reçue (story 2.2). Une archive est acceptée seulement si :

- le flux zstd ne contient que des trames standard, sans trame sautable, et il est lu jusqu'au bout, en s'arrêtant entre deux trames ;
- le premier membre est `manifest.json`, d'au plus 4 Mio, avec un en-tête canonique, et son empreinte égale l'identifiant annoncé ;
- le manifeste se relit sans champ inconnu et se réencode à l'identique en forme canonique ;
- tous les chemins sont valides, portables (section Portabilité des chemins), et aucun n'est sur la liste de refus du Cœur (ROM, images disque, BIOS, clés, firmware, dossiers système, save states : INV-1, INV-2) ;
- il contient au moins un fichier ;
- la somme des tailles ne dépasse pas le plafond (512 Mio par défaut, AD-11) ;
- chaque membre suit le manifeste : même nom, même taille, même empreinte, en-tête canonique ; aucun membre ne manque ni n'est en trop ;
- seuls des octets nuls suivent la fin de l'archive tar, 64 Kio au plus.

Le travail du lecteur est borné par le manifeste : chaque en-tête (remplissage du membre précédent, en-tête PAX éventuel et en-tête USTAR) occupe au plus 6 143 octets du flux tar, chaque membre sa taille déclarée, la fin 64 Kio ; les octets compressés lus restent sous 1 Mio plus 9/8 des octets tar produits, ce qui écarte les trames vides en série.

Codes d'erreur de l'API `/v1` qui correspondent : `version_mismatch`, `non_portable_path`, `forbidden_file`, `empty_version`, `version_too_large`.

## Clé de blob

La clé d'une archive est la même dans tous les stockages :

```text
syncsave/<uuid du Joueur>/v/<2 premiers hex>/<64 hex>.tar.zst
```

Une clé est immuable (AD-12) : une fois écrite, elle n'est jamais réécrite. Écrire une clé qui existe déjà laisse le contenu en place ; comme la clé dérive de l'identifiant de Version, ce contenu est une archive de la même Version. Le pilote fichiers du Service la range sous sa racine (`SYNCSAVE_BLOB_DIR`) : il écrit un fichier temporaire voisin, le synchronise, puis le lie sous la clé par un lien dur, qui échoue si la clé existe, et supprime le temporaire.
