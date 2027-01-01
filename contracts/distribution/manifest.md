# Manifeste signé des binaires du client

Contrat de la story 4.1 (E04, AD-24). Une nouvelle version du Démon, ou de l'application de bureau avec son Démon, arrive sur un appareil déjà installé par le Service auto-hébergé, sans cloud tiers (INV-10). Le workflow de publication signe, après l'approbation du fondateur, un manifeste qui nomme chaque binaire d'une version (story 4.8) ; le Service le publie tel quel ; le Démon le vérifie avant tout téléchargement, puis vérifie chaque binaire avant toute installation. Le code commun est `internal/core/releasesign`.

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
  - `kind` : `daemon` (le Démon seul), `desktop` (l'installateur de l'application et du Démon : NSIS sur `windows-amd64`, AppImage sur `linux-amd64`, image disque sur `darwin-universal` ; voir « Application Mac »), `muos` (le paquet `.muxzip` de la console muOS sur `linux-arm64`, story 6.4 ; voir « Paquet muOS ») ou `decky` (le `.zip` du plugin Decky du Steam Deck sur `linux-amd64`, story 4.7 : le joueur l'installe à la main depuis la page de téléchargement, aucun Démon ne l'installe) ou `android` (l'APK de l'application Android sur `android-arm64`, story 10.7 ; voir « Application Android ») ;
  - `target` : `windows-amd64`, `linux-amd64`, `linux-arm64`, `linux-armv7`, `android-arm64` ou `darwin-universal` (un Mac, quelle que soit sa puce) ;
  - un genre ou une cible a toujours la forme `^[a-z][a-z0-9-]{0,31}$` : 1 à 32 lettres minuscules ASCII, chiffres ou `-`, en commençant par une lettre `[HYPOTHÈSE]` ;
  - `name` : 1 à 128 lettres ASCII, chiffres, `.`, `_` ou `-`, commençant par une lettre ou un chiffre, jamais `manifest.json` ; c'est le nom sous lequel le Service sert le fichier ;
  - `size` : de 1 octet à 2 Gio (`MaxFileBytes`) ;
  - `sha256` : le SHA-256 des octets du fichier, 64 caractères hexadécimaux minuscules.
- Un nom n'apparaît qu'une fois ; un couple (`kind`, `target`) aussi.
- **Le lecteur est tolérant, l'outil est strict** (story 4.7). Un lecteur (Démon, Service, `release-tool verify`) accepte un genre ou une cible qu'il ne connaît pas, s'ils ont la forme valide, et ignore ce fichier : un Démon déjà installé continue de se mettre à jour quand un nouveau genre apparaît. La CI le prouve pour `android` et `darwin-universal` avec le code de la v0.1.0, première version publiée : il vérifie sans erreur un manifeste qui nomme un APK et une image disque. Les autres règles (nom, taille, SHA-256, doublons, nombre de fichiers) valent aussi pour un fichier ignoré, et une forme invalide refuse le manifeste (`update_invalid_manifest`). `release-tool sign` refuse tout genre et toute cible hors des listes ci-dessus.
- Un champ JSON inconnu reste refusé : un nouveau champ demande un nouveau `format`, servi à côté de celui-ci `[HYPOTHÈSE]`.
- Le manifeste ne porte aucune date : seule `version` ordonne les versions (INV-16).

Forme canonique, produite par `release-tool sign` : JSON compact, champs dans l'ordre `format`, `version`, `files`, fichiers triés par `name`, chacun dans l'ordre `kind`, `target`, `name`, `size`, `sha256`. Signer deux fois le même manifeste donne la même enveloppe. Le Démon ne recalcule pas cette forme : il lit les octets signés.

## Ordre des contrôles

Le Démon et `release-tool verify` passent par `releasesign`, dans cet ordre :

1. Taille, JSON strict de l'enveloppe, `format`, `key_id` présent, base64 strict, signature de 64 octets (`update_invalid_manifest`).
2. Clé connue : aucune clé de confiance donne `update_no_trusted_key`, une clé inconnue `update_untrusted_key`.
3. Signature Ed25519 (`update_invalid_signature`). **Rien du manifeste n'est lu avant cette étape.**
4. JSON strict du manifeste et toutes les règles ci-dessus (`update_invalid_manifest`).
5. Pour un binaire, après son téléchargement : taille exacte (`update_size_mismatch`), lue jusqu'à `size + 1` octets au plus, puis SHA-256 (`update_digest_mismatch`).

Pour ses routes `/v1/releases`, le Service lit le manifeste **sans** vérifier sa signature, seulement pour savoir quels noms il peut servir. Rien de ce qu'il lit ainsi ne fait foi. Sa page de téléchargement, elle, passe par les contrôles 1 à 4 (voir « Page de téléchargement »).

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
- La liste du dépôt porte la clé de production depuis le 2026-12-22. Sans clé, le Démon ne demande rien au Service et toute mise à jour à distance est désactivée (`update_no_trusted_key`, E04-REQ-34). Tant que la liste est vide, les paquets de la CI embarquent une clé de test, jetée dès sa création : ils ne se mettront jamais à jour et ne sont pas publiables (E04-REQ-126). Dès qu'elle nomme une clé, ils embarquent exactement la liste (E04-REQ-125). `packaging/check-daemon.sh` compare ce que `syncsave update keys` affiche avec les listes du dépôt (E04-REQ-35).
- **Où vit la clé privée** (AD-24, décision de l'utilisateur du 2026-12-22) : dans le secret `DISTRIBUTION_SIGNING_KEY` de l'environnement GitHub `release`, limité à `main` et ouvert seulement après l'approbation du fondateur, à chaque version. Un seul job la reçoit, le temps de signer. Elle n'entre ni dans le dépôt, ni sur roketlab, ni dans un journal, un artefact ou une image. Le fondateur en garde une copie, un secret GitHub ne se relisant pas.
- **Risque accepté** : qui prend la main sur le compte GitHub du fondateur peut approuver à sa place et signer une fausse mise à jour. La double authentification du compte le borne. Une prise de contrôle de roketlab ne permet pas de signer.
- Aucune clé de distribution ne peut être une clé du catalogue : `release-tool sign` refuse une clé listée dans `catalog/keys.json` ou dans `--catalog-keys` (E04-REQ-29), et un test vérifie que les deux fichiers n'ont aucun id commun.
- Rotation : plusieurs clés peuvent être de confiance à la fois. Pour changer de clé, ajouter la nouvelle, publier un Démon qui la porte, signer ensuite avec elle, puis retirer l'ancienne dans une version suivante. Retirer une clé révoque tous les manifestes qu'elle a signés.
- `syncsave update keys` affiche les ids des clés embarquées, une ligne par usage : `distribution: <ids|none>`, `catalogue: <ids|none>`, `licence: <ids|none>` (clés de `internal/core/licence/keys.json`, story 7.2).

## Outil du fondateur

`cmd/release-tool` tourne dans le workflow `release.yml` (`sign`, `verify`) et, pour créer une paire, là où le fondateur le lance (`keygen`) :

- `release-tool keygen --out FICHIER` crée une paire Ed25519 ; la clé privée (PEM PKCS#8) est lisible par son seul propriétaire (mode 0600, ou liste d'accès protégée sous Windows) et refusée dans un dépôt Git ; l'outil affiche `key_id`, la clé publique et l'entrée à ajouter à `packaging/keys/distribution.json`.
- `release-tool sign --key FICHIER --version X.Y.Z --file GENRE:CIBLE:CHEMIN [--file …] --out DOSSIER [--catalog-keys FICHIER]` écrit dans `DOSSIER`, absent ou vide, une copie de chaque binaire sous son nom de fichier et `manifest.json`, l'enveloppe signée.
- `release-tool verify --dir DOSSIER [--public-key BASE64]` vérifie l'enveloppe avec les clés embarquées, ou avec la seule clé donnée, puis la taille et le SHA-256 de chaque binaire.

Codes de sortie : 0 succès, 1 refus ou échec, 2 erreur d'usage. Aucun message ne nomme une clé ; seuls les chemins donnés en ligne de commande peuvent apparaître.

## Publication

`.github/workflows/release.yml` (story 4.8) publie les fichiers que la CI verte de la tête de `main` a construits et essayés, sans rien reconstruire. `packaging/release-files.sh` fixe leur liste ; la version, celle de `apps/desktop/src-tauri/tauri.conf.json`, est dans chaque nom :

| Genre et cible | Nom |
|---|---|
| `desktop` `windows-amd64` | `SyncSave-X.Y.Z-x64-setup.exe` |
| `desktop` `linux-amd64` | `SyncSave-X.Y.Z-x86_64.AppImage` |
| `desktop` `darwin-universal` | `SyncSave-X.Y.Z-macos.dmg` |
| `daemon` `linux-amd64` | `syncsave-X.Y.Z-linux-amd64` |
| `decky` `linux-amd64` | `SyncSave-X.Y.Z-decky.zip` |
| `muos` `linux-arm64` | `SyncSave-X.Y.Z-arm64.muxzip` |
| `android` `android-arm64` | `SyncSave-X.Y.Z-android.apk` |

L'APK arrive à part (story 10.7) : la CI le construit sans signature, et le job qui signe la version lui donne d'abord sa signature Android (`packaging/android/sign.sh`). Tant que cette clé n'existe pas, la version est publiée sans lui, avec un avertissement. Une clé à moitié réglée, ou dont l'empreinte n'est pas celle de `packaging/keys/android.sha256`, arrête la publication avant toute signature.

Le volume des versions est changé par `deploy/roketlab/release/place.sh`, dans cet ordre : contrôle de la signature et des fichiers avec les clés du dépôt ; refus d'une version qui n'est pas plus récente (INV-16), sauf la même version avec les mêmes fichiers ; écriture de chaque fichier sous un nom temporaire puis renommage ; renommage de `manifest.json` en dernier ; retrait des fichiers de l'ancienne version. Coupé n'importe où, le manifeste servi ne nomme que des fichiers présents et complets.

## Service

Le dossier écrit par `sign` est monté en lecture seule sur le conteneur du Service (`SYNCSAVE_RELEASES_DIR`, volume `releases` de `deploy/roketlab/compose.dev.yaml`). Deux routes publiques, sans jeton (`contracts/openapi/syncsave-v1.yaml`) :

- `GET /v1/releases/manifest` sert `manifest.json` octet pour octet ;
- `GET /v1/releases/files/{name}` sert un fichier que le manifeste publié nomme.

Rien de publié, un nom absent du manifeste ou un fichier manquant répondent 404 `release_not_found`. Le Service ne réécrit rien, ne date rien et n'ouvre aucun fichier hors du dossier, lien symbolique compris. Comme toute route, elles répondent 503 `sync_disabled` quand le Service n'a pas de stockage de versions.

### Page de téléchargement

Story 4.7. `/{lang}/download` (`en`, `fr`, `es`) montre la version et les fichiers d'un manifeste dont la signature vaut pour une clé embarquée dans le Service, et rien d'autre : sans un tel manifeste, elle dit qu'aucune version n'est disponible. Elle propose `desktop` `windows-amd64`, `desktop` `darwin-universal`, `desktop` `linux-amd64`, `decky` `linux-amd64`, `muos` `linux-arm64` et `android` `android-arm64`, chacun seulement si le fichier est dans le dossier avec la taille du manifeste ; elle ne recalcule aucun SHA-256. Ses liens passent par `GET /v1/releases/files/{name}`. `SYNCSAVE_DOWNLOAD_PUBLIC=true` l'annonce (lien sur l'accueil, page indexable) ; sinon elle existe à son adresse, avec `noindex`.

## Démon

- **Genre et cible.** Le Démon installe des fichiers `desktop` quand il a été compilé pour l'application (`buildinfo.Packaging` vaut `desktop`), sinon des fichiers `muos` quand `SYNCSAVE_APP_DIR` est posé (le paquet muOS le pose, story 6.4), sinon des fichiers `daemon`. Sa cible vient de `GOOS` et `GOARCH`.
- **Vérification** (`syncsave update check`, `POST /v1/update/check`). Sans clé embarquée : `disabled`, `update_no_trusted_key`, aucune requête. Avant toute inscription : `disabled`, `not_enrolled`. Sinon le Démon demande le manifeste sans envoyer son jeton, hors du verrou des opérations, et le vérifie. 404 : `up_to_date` (rien n'est publié). Service injoignable ou en erreur : `refused`, `update_unreachable`.
- **Ordre des versions** (INV-16). La version du manifeste est comparée à celle du Démon selon la précédence de la gestion sémantique de version (`0.3.0-dev` précède `0.3.0`, la métadonnée de construction est ignorée) :
  - plus récente : `available` si le manifeste nomme un fichier pour ce genre et cette cible, sinon `refused`, `update_no_file` (aussi quand il ne nomme que des genres inconnus) ;
  - égale (un rejeu compris) : `up_to_date`, rien n'est installé ;
  - plus ancienne : `refused`, `update_downgrade` (E04-REQ-33). Une version du Démon illisible ne prouve aucun ordre et donne aussi `update_downgrade`.
- **Installation** (`syncsave update apply`, `POST /v1/update/apply`). Le Démon refait la vérification, puis télécharge le fichier dans `<dossier d'état>/updates/<name>.part`, en lisant au plus `size + 1` octets, vérifie la taille et le SHA-256, et ne garde le fichier sous `<name>` qu'en cas d'accord. Un fichier refusé ou partiel est supprimé ; un fichier que le Service ne sert pas donne `update_no_file`, un téléchargement coupé `update_unreachable`. Le téléchargement a 30 minutes et continue quand l'appelant de `POST /v1/update/apply` raccroche : l'application n'attend que 10 minutes une réponse (story 4.7). Il prend ensuite le verrou des opérations : l'installation attend la fin de tout envoi ou de toute écriture de Sauvegarde (E04-REQ-36, INV-3). Elle ne touche ni l'état local ni un dossier de sauvegarde.
  - `daemon` : le fichier vérifié est copié en `<exe>.new`, `<exe>` devient `<exe>.old`, `<exe>.new` devient `<exe>` ; si le second renommage échoue, `<exe>.old` revient en place. L'exécutable en place reste identique octet pour octet tant que tout n'a pas réussi.
  - `desktop` sous Windows : l'installateur NSIS vérifié est lancé détaché et silencieux, avec `/S` puis `/R` pour relancer l'application ; l'installateur remplace l'application et le Démon en place pour l'utilisateur courant (constaté par l'essai de la story 4.8) ; voir « Installateur Windows » pour un fichier tenu par un autre programme.
  - `desktop` sous Linux : l'AppImage vérifiée remplace le fichier désigné par `$APPIMAGE`, de la même façon que l'exécutable ; l'application, qui surveille ce fichier, se relance alors d'elle-même avec son nouveau Démon (story 4.8) `[HYPOTHÈSE : l'AppImage d'où tourne l'application est inscriptible par le joueur ; à confirmer]`.
  - `desktop` sous macOS : voir « Application Mac ».
  - Échec : `refused`, `update_install_failed`, la version en place est gardée.
  - Succès : `installed`, `restart_required` vaut `true`. Le Démon répond, puis s'arrête proprement ; systemd (`Restart=always`) ou l'application lance la nouvelle version.
- **Démon seul, celui du Steam Deck compris** (story 5.4). Tant qu'un émulateur du catalogue tourne, ou si la liste des processus est illisible, rien n'est installé : `postponed`, `update_game_running`. Le Démon ne réessaie pas de lui-même : le joueur redemande.
- **Avancement et adresse** (story 5.4). Pendant le téléchargement, `GET /v1/status` rend `update_progress` (version, octets reçus, taille) ; il rend toujours `daemon_version`. `download_url` d'un résultat est l'adresse courte `<Service>/download`.
- **Application de bureau** `[HYPOTHÈSE, 2026-12-31]`. Son Démon cherche à son démarrage puis toutes les 24 h, et réessaie après 15 minutes si le Service n'a pas répondu. Il n'installe rien de lui-même : l'application affiche la version trouvée et, sauf réglage contraire, demande l'installation quand personne ne regarde sa fenêtre (`background`), jamais pendant un jeu.
- **Console muOS** (story 6.4). Voir « Paquet muOS » ci-dessous : report pendant un jeu, installation par transaction, relance par `exec`, vérification automatique.
- **Refus visibles** (INV-9). Le dernier refus est gardé en mémoire par le processus du Démon et rendu par `GET /v1/status` dans `update_failure` (`code`, et `version` quand la signature a été vérifiée), jusqu'à une vérification ou une installation réussie ; `syncsave status` l'affiche et l'application le liste dans Problèmes. Un état `disabled` ne remplace pas un refus.

## Plugin Decky

Story 5.4 (E05-REQ-70 à E05-REQ-79). Aucun Démon n'installe le genre `decky` : Decky remplace le plugin, à la main.

- **Depuis le panneau.** Sur un geste du joueur, le backend du plugin appelle `POST /v1/update/apply`, puis attend que `GET /v1/status` donne la nouvelle `daemon_version`. Si elle n'arrive pas en 45 s, il remet l'ancien binaire, gardé sous `syncsave.previous`, et le relance.
- **À l'installation d'un plugin plus récent.** Au chargement, le plugin remplace `~/.local/bin/syncsave` par le Démon qu'il embarque si sa version est strictement plus récente et si l'unité systemd lance bien ce fichier. Même retour à l'ancien. Rien pendant un jeu ni pendant une opération du Démon : nouvel essai toutes les 60 s.
- **Compatibilité.** Un champ absent ou un état inconnu ne fait rien planter ; un Démon sans ces opérations répond `not_found`, et le panneau dit de réinstaller le plugin.

## Paquet muOS

Story 6.4 (E06-REQ-67 à E06-REQ-72). La CI ou le fondateur publie le paquet de la console avec `release-tool sign --file muos:linux-arm64:SyncSave-X.Y.Z-arm64.muxzip`, à côté des autres fichiers de la version ; le genre `muos` est le seul ajout au manifeste (enveloppe, préfixe signé, clé et champs inchangés).

- **Contenu du paquet.** Le constructeur est strict : `packaging/cfw/muos` écrit toujours la même liste d'entrées (`mux_launch.sh`, `syncsave`, `syncsave.conf`, `hooks/retroarch-wrapper.sh`, `hooks/halt-wrapper.sh`, `VERSION` sous le dossier d'application, et le script d'init). **Le Démon est tolérant**, car une console se met à jour seule, sans autre chemin : il doit accepter les paquets des versions futures. Avant toute écriture :
  - `syncsave` et `VERSION` sont obligatoires ; `VERSION` est égale à la version du manifeste et `syncsave` est un exécutable ELF 64 bits petit-boutiste pour arm64 ;
  - une autre entrée connue peut manquer : le fichier installé reste en place ;
  - une entrée inconnue du Démon est ignorée, jamais décompressée ni écrite ; la nouvelle version apporte depuis son propre binaire ce qui lui manque ;
  - toute entrée, inconnue comprise, apparaît une fois, est un fichier ordinaire (ni dossier, ni lien), porte un chemin relatif sans `..` ni barre oblique inverse et annonce au plus 256 Mio ; un paquet a au plus 256 entrées.

  Sinon : `refused`, `update_invalid_package`, rien n'est écrit.
- **Noms figés.** Les entrées `mnt/mmc/MUOS/application/SyncSave/syncsave` et `mnt/mmc/MUOS/application/SyncSave/VERSION` gardent ce nom dans tout paquet du genre `muos` : ce sont les noms que cherchent les consoles déjà installées, où que soit leur dossier. Si muOS change de dossier d'applications, le paquet à installer à la main prend un nouveau genre, que les Démons en place ignorent.
- **Jamais pendant un jeu** (E06-REQ-71). Si un émulateur du catalogue tourne, ou si la liste des processus est illisible, rien n'est téléchargé : `postponed`, `update_game_running` ; la vérification est refaite sous le verrou des opérations juste avant l'installation. Un report n'est pas un refus : il ne remplace pas `update_failure`.
- **Installation** (E06-REQ-70), sous le verrou des opérations, dans le dossier d'application : reprise d'une installation interrompue ; chaque entrée connue du paquet, sauf `syncsave.conf` (écrit seulement s'il manque), écrite en `<fichier>.new` et synchronisée ; copie du binaire en place en `syncsave.old`, sauf s'il est déjà le nouveau binaire (même version réinstallée : `syncsave.old` garde le binaire de la version précédente) ; journal `.update-commit` (liste des entrées, écrit par renommage) comme point de validation ; renommages `.new` → fichier, binaire en dernier ; journal retiré. Le script d'init va dans `<dossier d'application>/../../init/` s'il existe `[HYPOTHÈSE]`. Rien d'autre n'est écrit : ni `state/` (`state.json`, coffre, file), ni `run/`, ni un dossier de sauvegarde (INV-3).
- **Coupure.** Au démarrage du Démon, et avant chaque installation, la reprise achève les renommages si le journal est là, et retire les `.new` sinon : tous les fichiers anciens ou tous nouveaux. Un Démon qui achève ainsi des renommages à son démarrage est l'ancien binaire à côté des nouveaux fichiers : il fait aussitôt `exec` du binaire installé. Si le binaire manque ou est vide, `mux_launch.sh` et le script d'init remettent `syncsave.old` avant de lancer le Démon.
- **Relance.** Le Démon de la console n'a pas de superviseur : après `installed`, il s'arrête proprement, libère son verrou et fait `exec` du binaire installé avec les mêmes arguments ; si cet `exec` échoue, il lance `syncsave.old`, qui ne vérifie alors aucune mise à jour de lui-même `[HYPOTHÈSE : pendant toute la vie de ce processus, pour ne pas réinstaller en boucle un binaire signé qui ne se lance pas]`.
- **Vérification automatique** `[HYPOTHÈSE : au démarrage du Démon puis toutes les 24 h de son horloge monotone quelle que soit l’issue, Service injoignable compris (au plus une fois par jour) ; seulement Wi-Fi levé, ou d'état inconnu quand son pilote ne le dit pas ; persister l'instant exigerait une horloge de la console (INV-16)]`. Elle installe directement une version plus récente ; un report est rejoué au premier tour sans jeu. Le Démon seul ne se met à jour que sur demande.
- **Refus visible** (INV-9). Tant que `update_failure` est posé et qu'aucun échec de synchronisation n'est affiché, l'accueil de la console montre `console.update.refused`.

## Application Android

Story 10.7 (E10-REQ-64 à E10-REQ-72). Le Cœur tourne dans l'application (`mobile/updates.go`) ; genre `android`, cible `android-arm64`, un seul APK.

- **Deux signatures.** Celle du manifeste, vérifiée par le Cœur avant tout téléchargement, puis taille et SHA-256 avant de donner le fichier à Android. Celle de l'APK, vérifiée par Android, qui refuse un autre identifiant, une autre clé ou un `versionCode` plus petit. Aucune ne remplace l'autre.
- **Version.** `versionName` est celle du manifeste ; `versionCode` vaut `X × 1000000 + Y × 1000 + Z`.
- **Installation.** L'APK vérifié passe à `PackageInstaller` sous le verrou des opérations du Cœur : aucune Sauvegarde ne s'écrit ni ne part jusqu'à la réponse d'Android (INV-3). Android remplace l'application par-dessus son état.
- **Refus.** `update_no_file` et `update_downgrade` ne disent rien au joueur : il n'y a rien de plus récent pour lui. Une vérification qui échoue est refaite à l'ouverture suivante.
- **Version d'essai.** `app.syncsave.debug`, signée par une clé publique, n'a aucune clé de confiance ni la permission d'installer : elle ne demande jamais rien au Service.

## Application Mac

Genre `desktop`, cible `darwin-universal` : une image disque (`packaging/macos/build.sh`) qui contient `SyncSave.app`, avec son Démon, pour Apple Silicon et Intel.

- **À sa place seulement.** Le Démon ne remplace que l'application d'un dossier Applications, celui du Mac ou celui du joueur. Ailleurs (image disque, téléchargements, copie temporaire de macOS), la vérification répond `disabled`, `update_app_misplaced`, sans rien demander au Service.
- **Préparer.** Sous le verrou des opérations, hors de tout jeu, le Démon ouvre l'image vérifiée en lecture seule, copie l'application à côté de celle en place, sous un nom caché, puis contrôle sa signature (`codesign --verify --deep --strict`) et que son Démon tourne sur ce Mac et annonce la version du manifeste. Un refus laisse tout en place.
- **Remplacer.** Une copie du Démon, hors de l'application (`<dossier d'état>/app-update/`), arrête l'application puis son Démon, échange les deux dossiers d'un seul renommage (`RENAME_SWAP`), et relance l'application, sans fenêtre si elle n'en avait pas.
- **Revenir.** Si l'application et son Démon ne répondent pas ensemble dans les 90 secondes, l'échange est refait dans l'autre sens et la version d'avant repart. `app-update/failed.json` garde la version en échec : elle reste proposée, avec `update_install_failed` dans Problèmes, et ne s'installe plus d'elle-même. Un état écrit par la version en échec n'est pas défait.
- **Signature d'Apple.** Sans compte développeur, l'application est signée « ad hoc ». macOS refuse donc la première ouverture d'un fichier téléchargé par un navigateur ; le joueur passe une fois par Réglages Système, Confidentialité et sécurité, « Ouvrir quand même ». Le Démon télécharge les versions suivantes sans la marque de quarantaine : cette étape ne devrait pas revenir `[HYPOTHÈSE : à confirmer sur un vrai Mac]`.
- **Autorisations.** macOS retient ses accords (Documents, disques externes) pour une signature donnée. Une signature ad hoc change à chaque version : macOS devrait donc reposer la question après chaque mise à jour, au moment où un émulateur concerné est lu (RetroArch range ses sauvegardes dans Documents) `[HYPOTHÈSE, d'après la documentation d'Apple ; la CI ne peut pas le montrer]`. Tant que le joueur n'a pas répondu, la synchro attend ; l'attente ne compte pas comme un démarrage raté. Un identifiant de signature commun à toutes les versions éviterait la question, mais n'importe quel programme signé ad hoc pourrait alors prendre l'accord donné à SyncSave : écarté.
- **Le jour où l'utilisateur a un compte Apple** (99 $ par an) : mettre l'identité « Developer ID Application » à la place de `-` dans `packaging/macos/tauri.macos.json`, signer aussi le Démon avec elle, notariser l'image (`xcrun notarytool submit --wait`) puis l'agrafer (`xcrun stapler staple`) dans `build.sh`, avec les secrets dans un environnement GitHub protégé. Retirer ensuite `Gatekeeper` de `internal/server/web/download.go` et les étapes 2 et 3 de la page. Le premier passage à cette signature repose une dernière fois la question des dossiers.

## Installateur Windows

Genre `desktop`, cible `windows-amd64` : `packaging/windows/installer-hooks.nsh`, autour de l'installateur de Tauri. Lancé en silence (`/S`), donc par une mise à jour :

- **Attendre d'abord.** Un antivirus ou l'Explorateur peut lire un fichier de SyncSave. L'installateur attend jusqu'à 30 secondes que l'application et le Démon puissent être renommés, pendant que SyncSave continue. Passé ce délai, il abandonne (code 2) sans avoir rien fermé.
- **Ne fermer que SyncSave.** Il arrête les processus dont l'image est le fichier installé, jamais un autre programme qui lit ce fichier.
- **Mettre de côté.** Il renomme les deux fichiers en `.old`, pendant 30 secondes de plus s'il le faut, puis écrit les nouveaux. Un fichier qui ne s'écrit pas arrête tout.
- **Revenir.** S'il abandonne après avoir fermé SyncSave, il remet les deux fichiers d'avant et relance l'application avec les arguments de `/ARGS`, donc sans fenêtre si elle n'en avait pas.
- **Le dire.** Le Démon note la version lancée dans `<dossier d'état>/update-installing.json`. S'il voit l'installateur échouer, ou s'il redémarre dans une version plus ancienne que celle-là, il rend `update_install_failed` dans `update_failure`. La version reste proposée, et le joueur peut la demander tout de suite.
- **Réessayer plus tard** `[HYPOTHÈSE : trois heures]`. L'installation automatique attend trois heures de fonctionnement, puis la fin du jeu. L'installateur compte ce délai de son côté (`HKCU\Software\SyncSave`, `UpdateFailedVersion` et `UpdateFailedAt`, en minutes depuis le démarrage de Windows) : la 0.4.0 ne sait pas qu'il a échoué et le relancerait au bout d'une minute.

Lancé à la main, il pose les questions habituelles de Tauri et de NSIS. Une seule change : devant un fichier qui ne s'écrit pas, « Ignorer » n'est plus proposé, car il laisserait deux versions mélangées. La désinstallation silencieuse attend de la même façon.

Limites. Une coupure de courant entre le renommage et l'écriture laisse l'application absente jusqu'à la prochaine installation, qui reprend les `.old`. Un jeu lancé pendant les 30 secondes d'attente n'arrête pas l'installateur.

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
| `update_invalid_package` | Démon | paquet muOS vérifié mais au contenu refusé : entrée obligatoire absente, entrée répétée, mal formée ou trop grosse, trop d'entrées, `VERSION` différente du manifeste, binaire non arm64 (story 6.4) |
| `update_app_misplaced` | Démon | l'application Mac ne tourne pas depuis un dossier Applications : état `disabled`, rien n'est demandé |
| `update_game_running` | Démon | un jeu tourne sur la console (story 6.4) ou à côté du Démon seul (story 5.4) : mise à jour reportée, état `postponed` |
| `not_enrolled` | Démon | l'appareil n'a pas encore de compte ; rien n'est demandé |
| `release_not_found` | Service | rien n'est publié, ou nom absent du manifeste publié |

Aucun code ni message ne contient un chemin ou une clé.
