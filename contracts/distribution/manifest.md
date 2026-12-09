# Manifeste signé des binaires du client

Contrat de la story 4.1 (E04, AD-24). Une nouvelle version du Démon, ou de l'application de bureau avec son Démon, arrive sur un appareil déjà installé par le Service auto-hébergé, sans cloud tiers (INV-10). Le fondateur signe sur son poste un manifeste qui nomme chaque binaire d'une version ; le Service le publie tel quel ; le Démon le vérifie avant tout téléchargement, puis vérifie chaque binaire avant toute installation. Le code commun est `internal/core/releasesign`.

La distribution a sa propre clé, distincte de celle du catalogue (AD-09, `contracts/catalog/signed-catalog.md`) : une signature de l'une ne vaut jamais pour l'autre.

## Enveloppe

Un manifeste publié est une enveloppe JSON, un seul objet sans autre champ, écrite sous le nom `manifest.json` :

```json
{
  "format": "syncsave-signed-release-v1",
  "key_id": "0123456789abcdef",
  "manifest": "<octets JSON du manifeste, base64 standard avec remplissage>",
  "signature": "<signature Ed25519, 64 octets, base64 standard avec remplissage>"
}
```

- `format` vaut toujours `syncsave-signed-release-v1`. Un autre format, celui du catalogue compris, est refusé (`update_invalid_manifest`).
- `key_id` nomme la clé qui a signé : les 16 premiers caractères hexadécimaux minuscules du SHA-256 de la clé publique Ed25519 brute (32 octets), calculés comme pour le catalogue, si bien qu'une clé du catalogue se reconnaît à son id.
- `manifest` porte les octets exacts du manifeste en base64. La signature couvre ces octets et rien d'autre.
- `signature` est la signature Ed25519 du message signé.
- L'enveloppe pèse au plus 1 Mio (`MaxEnvelopeBytes`). Le JSON est lu strictement (un seul objet, aucun champ inconnu, rien après) et le base64 aussi (remplissage et bits de fin conformes).

## Message signé

Le message signé est la chaîne `syncsave-signed-release-v1`, puis un saut de ligne (`\n`), puis les octets du manifeste. Ce préfixe diffère de celui du catalogue (`syncsave-signed-catalog-v1`) : les domaines sont séparés.

## Manifeste

```json
{"format":"syncsave-release-manifest-v1","version":"0.3.0","files":[{"kind":"daemon","target":"linux-amd64","name":"syncsave-0.3.0-linux-amd64","size":12345678,"sha256":"<64 hex minuscules>"}]}
```

- `format` vaut `syncsave-release-manifest-v1`.
- `version` est une version stricte `X.Y.Z` : nombres sans zéro de tête, ni préfixe `v`, ni préversion, ni métadonnée de construction.
- `files` nomme de 1 à 64 fichiers (`MaxFiles`), chacun avec :
  - `kind` : `daemon` (le Démon seul) ou `desktop` (l'installateur de l'application et du Démon : NSIS sur `windows-amd64`, AppImage sur `linux-amd64`) ;
  - `target` : `windows-amd64`, `linux-amd64`, `linux-arm64` ou `linux-armv7` ;
  - `name` : 1 à 128 lettres ASCII, chiffres, `.`, `_` ou `-`, commençant par une lettre ou un chiffre, jamais `manifest.json` ; c'est le nom sous lequel le Service sert le fichier ;
  - `size` : de 1 octet à 2 Gio (`MaxFileBytes`) ;
  - `sha256` : le SHA-256 des octets du fichier, 64 caractères hexadécimaux minuscules.
- Un nom n'apparaît qu'une fois ; un couple (`kind`, `target`) aussi.
- Le manifeste ne porte aucune date : seule `version` ordonne les versions (INV-16).

Forme canonique, produite par `release-tool sign` : JSON compact, champs dans l'ordre `format`, `version`, `files`, fichiers triés par `name`, chacun dans l'ordre `kind`, `target`, `name`, `size`, `sha256`. Signer deux fois le même manifeste donne la même enveloppe. Le Démon ne recalcule pas cette forme : il lit les octets signés.

## Ordre des contrôles

Le Démon et `release-tool verify` passent par `releasesign`, dans cet ordre :

1. Taille, JSON strict de l'enveloppe, `format`, `key_id` présent, base64 strict, signature de 64 octets (`update_invalid_manifest`).
2. Clé connue : aucune clé de confiance donne `update_no_trusted_key`, une clé inconnue `update_untrusted_key`.
3. Signature Ed25519 (`update_invalid_signature`). **Rien du manifeste n'est lu avant cette étape.**
4. JSON strict du manifeste et toutes les règles ci-dessus (`update_invalid_manifest`).
5. Pour un binaire, après son téléchargement : taille exacte (`update_size_mismatch`), lue jusqu'à `size + 1` octets au plus, puis SHA-256 (`update_digest_mismatch`).

Le Service lit le manifeste **sans** vérifier sa signature, seulement pour savoir quels noms il peut servir. Rien de ce qu'il lit ne fait foi.

## Clés de confiance

Les clés publiques de distribution sont dans `packaging/keys/distribution.json`, embarqué dans le Démon à la compilation :

```json
{
  "format": "syncsave-release-keys-v1",
  "keys": [
    {"key_id": "<16 hex>", "public_key": "<base64 standard, 32 octets>", "note": "<texte libre>"}
  ]
}
```

- La liste est lue strictement : aucun champ inconnu, une clé de 32 octets en base64 strict, un `key_id` égal à celui de sa clé, aucune clé en double.
- **La liste du dépôt est vide.** Sans clé, le Démon ne demande rien au Service et toute mise à jour à distance est désactivée (`update_no_trusted_key`, E04-REQ-34). Aucune clé privée n'est dans le dépôt, sur roketlab ni dans la CI : les tests créent leurs paires en mémoire, la CI en crée une à la volée pour vérifier que `syncsave update keys` affiche la clé écrite dans ce fichier (E04-REQ-35).
- Aucune clé de distribution ne peut être une clé du catalogue : `release-tool sign` refuse une clé listée dans `catalog/keys.json` ou dans `--catalog-keys` (E04-REQ-29), et un test vérifie que les deux fichiers n'ont aucun id commun.
- Rotation : plusieurs clés peuvent être de confiance à la fois. Pour changer de clé, ajouter la nouvelle, publier un Démon qui la porte, signer ensuite avec elle, puis retirer l'ancienne dans une version suivante. Retirer une clé révoque tous les manifestes qu'elle a signés.
- `syncsave update keys` affiche les ids des clés embarquées, une ligne par usage : `distribution: <ids|none>`, `catalogue: <ids|none>`, `licence: <ids|none>` (clés de `internal/core/licence/keys.json`, story 7.2).

## Outil du fondateur

`cmd/release-tool` tourne sur le poste du fondateur, où vit la clé privée :

- `release-tool keygen --out FICHIER` crée une paire Ed25519 ; la clé privée (PEM PKCS#8) est lisible par son seul propriétaire (mode 0600, ou liste d'accès protégée sous Windows) et refusée dans un dépôt Git ; l'outil affiche `key_id`, la clé publique et l'entrée à ajouter à `packaging/keys/distribution.json`.
- `release-tool sign --key FICHIER --version X.Y.Z --file GENRE:CIBLE:CHEMIN [--file …] --out DOSSIER [--catalog-keys FICHIER]` écrit dans `DOSSIER`, absent ou vide, une copie de chaque binaire sous son nom de fichier et `manifest.json`, l'enveloppe signée.
- `release-tool verify --dir DOSSIER [--public-key BASE64]` vérifie l'enveloppe avec les clés embarquées, ou avec la seule clé donnée, puis la taille et le SHA-256 de chaque binaire.

Codes de sortie : 0 succès, 1 refus ou échec, 2 erreur d'usage. Aucun message ne nomme une clé ; seuls les chemins donnés en ligne de commande peuvent apparaître.

## Service

Le dossier écrit par `sign` est monté en lecture seule sur le conteneur du Service (`SYNCSAVE_RELEASES_DIR`, volume `releases` de `deploy/roketlab/compose.dev.yaml`). Deux routes publiques, sans jeton (`contracts/openapi/syncsave-v1.yaml`) :

- `GET /v1/releases/manifest` sert `manifest.json` octet pour octet ;
- `GET /v1/releases/files/{name}` sert un fichier que le manifeste publié nomme.

Rien de publié, un nom absent du manifeste ou un fichier manquant répondent 404 `release_not_found`. Le Service ne réécrit rien, ne date rien et n'ouvre aucun fichier hors du dossier, lien symbolique compris. Comme toute route, elles répondent 503 `sync_disabled` quand le Service n'a pas de stockage de versions.

## Démon

- **Genre et cible.** Le Démon installe des fichiers `desktop` quand il a été compilé pour l'application (`buildinfo.Packaging` vaut `desktop`), sinon des fichiers `daemon`. Sa cible vient de `GOOS` et `GOARCH`.
- **Vérification** (`syncsave update check`, `POST /v1/update/check`). Sans clé embarquée : `disabled`, `update_no_trusted_key`, aucune requête. Avant toute inscription : `disabled`, `not_enrolled`. Sinon le Démon demande le manifeste sans envoyer son jeton, hors du verrou des opérations, et le vérifie. 404 : `up_to_date` (rien n'est publié). Service injoignable ou en erreur : `refused`, `update_unreachable`.
- **Ordre des versions** (INV-16). La version du manifeste est comparée à celle du Démon selon la précédence de la gestion sémantique de version (`0.3.0-dev` précède `0.3.0`, la métadonnée de construction est ignorée) :
  - plus récente : `available` si le manifeste nomme un fichier pour ce genre et cette cible, sinon `refused`, `update_no_file` ;
  - égale (un rejeu compris) : `up_to_date`, rien n'est installé ;
  - plus ancienne : `refused`, `update_downgrade` (E04-REQ-33). Une version du Démon illisible ne prouve aucun ordre et donne aussi `update_downgrade`.
- **Installation** (`syncsave update apply`, `POST /v1/update/apply`). Le Démon refait la vérification, puis télécharge le fichier dans `<dossier d'état>/updates/<name>.part`, en lisant au plus `size + 1` octets, vérifie la taille et le SHA-256, et ne garde le fichier sous `<name>` qu'en cas d'accord. Un fichier refusé ou partiel est supprimé ; un fichier que le Service ne sert pas donne `update_no_file`, un téléchargement coupé `update_unreachable`. Il prend ensuite le verrou des opérations : l'installation attend la fin de tout envoi ou de toute écriture de Sauvegarde (E04-REQ-36, INV-3). Elle ne touche ni l'état local ni un dossier de sauvegarde.
  - `daemon` : le fichier vérifié est copié en `<exe>.new`, `<exe>` devient `<exe>.old`, `<exe>.new` devient `<exe>` ; si le second renommage échoue, `<exe>.old` revient en place. L'exécutable en place reste identique octet pour octet tant que tout n'a pas réussi.
  - `desktop` sous Windows : l'installateur NSIS vérifié est lancé détaché et silencieux, avec `/S` puis `/R` pour relancer l'application `[HYPOTHÈSE : l'installateur remplace l'application et le Démon en place pour l'utilisateur courant ; à confirmer]`.
  - `desktop` sous Linux : l'AppImage vérifiée remplace le fichier désigné par `$APPIMAGE`, de la même façon que l'exécutable `[HYPOTHÈSE : l'AppImage d'où tourne l'application est inscriptible par le joueur ; à confirmer]`.
  - Échec : `refused`, `update_install_failed`, la version en place est gardée.
  - Succès : `installed`, `restart_required` vaut `true`. Le Démon répond, puis s'arrête proprement ; systemd (`Restart=always`) ou l'application lance la nouvelle version.
- **Refus visibles** (INV-9). Le dernier refus est gardé en mémoire par le processus du Démon et rendu par `GET /v1/status` dans `update_failure` (`code`, et `version` quand la signature a été vérifiée), jusqu'à une vérification ou une installation réussie ; `syncsave status` l'affiche et l'application le liste dans Problèmes. Un état `disabled` ne remplace pas un refus.

## Codes

| Code | Origine | Sens |
|---|---|---|
| `update_invalid_manifest` | `releasesign` | enveloppe ou manifeste illisible, trop gros, d'un autre format, ou qui enfreint une règle |
| `update_no_trusted_key` | `releasesign` | aucune clé de distribution embarquée ; la mise à jour est désactivée |
| `update_untrusted_key` | `releasesign` | `key_id` ne nomme aucune clé de confiance |
| `update_invalid_signature` | `releasesign` | la signature ne correspond pas au manifeste |
| `update_size_mismatch` | `releasesign` | le binaire n'a pas la taille du manifeste |
| `update_digest_mismatch` | `releasesign` | le binaire n'a pas le SHA-256 du manifeste |
| `update_downgrade` | Démon | version plus ancienne que celle installée, ou version du Démon illisible |
| `update_no_file` | Démon | aucun fichier pour ce genre et cette cible, ou fichier non servi |
| `update_unreachable` | Démon | Service injoignable, en erreur, ou téléchargement coupé |
| `update_install_failed` | Démon | le fichier vérifié n'a pas pu être gardé ou installé |
| `not_enrolled` | Démon | l'appareil n'a pas encore de compte ; rien n'est demandé |
| `release_not_found` | Service | rien n'est publié, ou nom absent du manifeste publié |

Aucun code ni message ne contient un chemin ou une clé.
