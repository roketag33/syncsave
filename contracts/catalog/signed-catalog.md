# Catalogue signé d'Adaptateurs

Contrat de la story 3.1 (E03, AD-09). Le catalogue d'Adaptateurs arrive sur un Démon déjà installé sans nouvelle version de l'application. Il est signé par le fondateur, publié sur le Service par la ligne de commande et vérifié par le Démon avant tout usage. Son format est celui de `adapter.schema.json`, que la signature ne change pas.

## Enveloppe

Un catalogue publié est une enveloppe JSON, un seul objet sans autre champ :

```json
{
  "format": "syncsave-signed-catalog-v1",
  "key_id": "0123456789abcdef",
  "catalog": "<octets JSON du catalogue, base64 standard avec remplissage>",
  "signature": "<signature Ed25519, 64 octets, base64 standard avec remplissage>"
}
```

- `format` vaut toujours `syncsave-signed-catalog-v1`. Un autre format est refusé (`invalid_envelope`).
- `key_id` nomme la clé qui a signé : les 16 premiers caractères hexadécimaux minuscules du SHA-256 de la clé publique Ed25519 brute (32 octets).
- `catalog` porte les octets exacts du catalogue en base64. Aucune forme canonique n'est à recalculer : la signature couvre ces octets et rien d'autre.
- `signature` est la signature Ed25519 du message signé.
- L'enveloppe pèse au plus 8 Mio (`MaxEnvelopeBytes`).
- Le base64 est lu strictement : un remplissage ou des bits de fin non conformes sont refusés.

## Message signé

Le message signé est la chaîne `syncsave-signed-catalog-v1`, puis un saut de ligne (`\n`), puis les octets du catalogue. Ce préfixe sépare les domaines : une signature de catalogue ne vaut jamais pour autre chose, par exemple pour la distribution signée des binaires (AD-24), qui aura sa propre clé.

## Ordre des contrôles

Le Service, le Démon et `catalog-tool verify` passent par le même Cœur (`internal/core/catalogsign`), dans cet ordre :

1. Taille, puis JSON strict de l'enveloppe, puis `format`, puis base64.
2. Clé connue : aucune clé de confiance donne `no_trusted_key`, une clé inconnue donne `untrusted_key`.
3. Signature Ed25519. **Rien du catalogue n'est lu avant cette étape** (E03-REQ-08).
4. `format_version` égal au format que lit ce Cœur, `0` aujourd'hui (E03-REQ-11).
5. `min_daemon_version` comparé à la version du Démon. Seul le Démon fait ce contrôle : le Service sert les catalogues de tous les Démons (E03-REQ-10).
6. Toutes les règles de l'embarqué (`adapters.Parse`) :
   - aucun champ inconnu ;
   - famille de clé et stratégie de traduction connues : un catalogue reçu ne livre que des données ;
   - règles INV-2 : aucune racine, aucun `save_layout` et aucun motif de sauvegarde ne vise un dossier ou un fichier de la liste de refus (`keys`, `firmware`, `registered`, `nand/system` à toute profondeur, clés, ROM, BIOS) ;
   - le chemin complet est jugé aussi. La fin de chaque racine (les dossiers après `{VARIABLE}`) est jointe au `save_layout`. `{profile}` et `{title_id}` y prennent des noms neutres, puis chaque nom de dossier refusé (`keys`, `firmware`, `registered`, `nand`, `system`) que leur motif accepte, casse ignorée. Une racine `{APPDATA}/eden/nand` avec un `save_layout` `system/save/…` est donc refusée, comme un `profile_pattern` qui accepte `system` sous `nand/`.

Le Démon rejuge à l'exécution, à chaque détection, les noms réels qu'il trouve. Il écarte tout dossier de profil, de jeu ou de sauvegarde dont le chemin est refusé : fin de la racine (ou nom du dossier lié à la main) suivie du chemin réel sous la racine. Il le journalise avec l'identifiant de l'Adaptateur et le nombre de dossiers, jamais un chemin.

`catalog-tool verify` contrôle en plus le schéma `adapter.schema.json` après la signature (`schema_violation`).

## Clés de confiance

Les clés publiques de confiance sont dans `catalog/keys.json`, embarqué dans les binaires du Démon et du Service :

```json
{
  "format": "syncsave-catalog-keys-v1",
  "keys": [
    {"key_id": "<16 hex>", "public_key": "<base64 standard, 32 octets>", "note": "<texte libre>"}
  ]
}
```

- La liste porte la clé de production depuis le 2026-12-22. Sans clé, tout catalogue distant est refusé et l'embarqué reste en usage.
- Un champ inconnu, un `key_id` qui ne correspond pas à sa clé, une clé de mauvaise taille ou un doublon rendent le fichier invalide.
- Le Démon et le Service lisent les mêmes clés `[HYPOTHÈSE du ticket]`.
- Seules des clés publiques entrent dans le dépôt. La clé privée vit dans le secret `CATALOG_SIGNING_KEY` de l'environnement GitHub `catalog`, distinct de celui de la distribution, limité à `main` et ouvert seulement après l'approbation du fondateur (AD-09, AD-24, décision de l'utilisateur du 2026-12-22). Aucun workflow ne l'utilise encore. Elle n'entre ni dans un dépôt, ni sur roketlab ; le fondateur en garde une copie. Le Service ne lit jamais de clé privée. Risque accepté : qui prend la main sur le compte GitHub du fondateur peut approuver à sa place et signer un faux catalogue.

## Rotation et révocation

Plusieurs clés peuvent coexister dans `catalog/keys.json`. Pour changer de clé :

1. Générer la nouvelle clé avec `catalog-tool keygen`.
2. Ajouter son entrée à `catalog/keys.json` et publier une nouvelle version des binaires.
3. Signer les catalogues suivants avec la nouvelle clé.
4. Retirer l'ancienne clé dans une version ultérieure.

Retirer une clé révoque ses catalogues : un Démon dont le catalogue gardé était signé par une clé retirée l'écarte à son prochain démarrage et reprend l'embarqué.

## Outil du fondateur : `catalog-tool`

- `catalog-tool keygen --out FICHIER` génère une paire Ed25519.
  - La clé privée est écrite en PKCS#8 PEM, lisible par son seul propriétaire : mode 0600, et sous Windows une liste d'accès (DACL) protégée, sans héritage, dont l'unique entrée donne l'accès à l'utilisateur courant, propriétaire du fichier. Le fichier est créé d'emblée avec cette liste. Si elle ne peut pas être posée, ou si l'écriture échoue, l'outil sort en code 1 et ne laisse aucun fichier.
  - L'outil refuse un fichier existant, un dossier absent, ou un dossier situé dans un dépôt ou un worktree Git, quel qu'il soit `[HYPOTHÈSE : tout dépôt Git, pas seulement SyncSave]`.
  - Il affiche la clé publique, le `key_id` et l'entrée à ajouter à `catalog/keys.json`.
- `catalog-tool sign --key FICHIER --in CATALOGUE --out SORTIE|-` valide le catalogue (schéma puis règles du Cœur) et écrit l'enveloppe. Un catalogue invalide est refusé et rien n'est écrit.
- `catalog-tool verify --in FICHIER|- [--public-key BASE64]` contrôle une enveloppe avec les clés embarquées, ou avec la seule clé donnée.
  - En cas de succès, il affiche `catalog_version`, `format_version`, `min_daemon_version`, `key_id` et le nombre d'Adaptateurs, et sort en code 0.
  - En cas de refus, il écrit `catalog-tool verify: <code>: <détail>` et sort en code 1.

## Publication

La publication passe par la ligne de commande du Service seulement. Aucune route HTTP ne publie (AD-19) :

```
docker exec -i syncsave-server syncsave-server admin publish-catalog --file - < signed.json
```

- La commande lit au plus 8 Mio, applique les migrations, contrôle l'enveloppe avec les clés embarquées dans le binaire du Service, puis la garde dans la table `catalogs`.
- La table est créée par la migration `0006_catalog.sql`. Les catalogues y sont ordonnés par `catalog_version` seulement, jamais par une date (INV-16).
- En cas de succès, la sortie standard porte `catalog_version`, `key_id`, puis `published`, ou `already published` quand la même enveloppe est republiée alors qu'elle est la plus haute publiée.
- Une enveloppe publiée autrefois, puis dépassée par une version plus haute, est refusée (`catalog_not_newer`) : les Démons ne reçoivent que la plus haute. Le détail dit de signer son contenu de nouveau sous une `catalog_version` plus haute que la plus haute publiée, puis de le publier.
- En cas de refus, la sortie d'erreur porte un problème RFC 9457 sur une ligne, le code de sortie vaut 1 et rien n'est gardé.

| Code | Statut | Cause |
|------|--------|-------|
| `invalid_envelope` | 400 | enveloppe illisible, trop grande, d'un autre format ou mal encodée |
| `no_trusted_key` | 422 | aucune clé de confiance embarquée |
| `untrusted_key` | 422 | `key_id` inconnu des clés embarquées |
| `invalid_signature` | 422 | signature fausse |
| `unsupported_catalog_format` | 422 | `format_version` inconnu |
| `invalid_catalog` | 422 | catalogue contraire aux règles du Cœur, dont INV-2 |
| `catalog_not_newer` | 409 | une autre enveloppe porte cette version, ou une version plus haute est publiée, même pour une enveloppe publiée autrefois |

`GET /v1/catalog`, réservé aux Appareils enrôlés, sert l'enveloppe de plus haute version, octet pour octet :

- l'en-tête `ETag` vaut `"<catalog_version>"` ;
- quand `If-None-Match` porte cette version, la réponse est 304 ; le Service la donne d'après la seule version, sans lire l'enveloppe en base ;
- tant que rien n'est publié, la réponse est 404 `catalog_not_found` (voir `contracts/openapi/syncsave-v1.yaml`).

## Règles du Démon

**Catalogue en usage.** C'est le plus haut valide entre l'embarqué et le catalogue gardé dans `catalog.signed.json`, dans le dossier d'état, à part de `state.json` `[HYPOTHÈSE]`. Le fichier gardé est vérifié de nouveau à chaque démarrage. S'il est altéré, signé par une clé retirée, illisible ou pas plus récent que l'embarqué, il est écarté avec une ligne de journal, et l'embarqué reprend.

**Rythme.**
- Le Démon interroge le Service au démarrage, puis toutes les 24 h sur l'horloge du catalogue (E03-REQ-07, INV-16).
- Après un échec (Service injoignable ou en erreur), il réessaie 1 h plus tard `[HYPOTHÈSE]`.
- L'horloge du catalogue est monotone et ne lit jamais l'heure murale. Sous Linux (Steam Deck, consoles portables, puis Android), c'est `CLOCK_BOOTTIME`, qui compte aussi le temps de veille : un appareil endormi un jour interroge le Service à son réveil. Si le noyau ne la donne pas, le Démon reprend l'horloge monotone du processus. Ailleurs, c'est l'horloge monotone du processus `[DÉCISION DÉLÉGUÉE]`. Elle ne sert qu'au catalogue : les autres délais (stabilité, sessions) gardent l'horloge monotone du processus.
- Il ne fait aucune requête avant l'enrôlement.
- Il envoie la version en usage dans `If-None-Match`.
- La requête part hors du verrou des opérations : un Service lent ne retarde ni un `prepare` du lanceur ni aucune autre opération. La réponse est jugée ensuite, sous le verrou, contre le catalogue en usage à ce moment.

**Refus.** Un catalogue reçu est refusé, et le catalogue courant gardé, dans les cas suivants :
- un contrôle du Cœur échoue : le code est celui du tableau, ou `daemon_too_old` ;
- il change `system`, `format_family`, `key_family`, `slot` ou la stratégie d'un Adaptateur du catalogue en usage, ou la famille qui nomme les Sauvegardes d'une famille déjà connue (`catalog_changes_keys`) ;
- il change ce qui choisit les Liaisons synchronisées, avec le même code `catalog_changes_keys` :
  - l'ordre relatif des Adaptateurs du catalogue en usage, car la première Liaison d'un jeu dans l'ordre du catalogue donne sa famille de référence (E02-REQ-32) ; un nouvel Adaptateur doit venir après eux ;
  - le `profile_pattern` d'un Adaptateur déjà présent, qui choisit le profil ;
- sa version n'est pas plus haute que la version en usage : il est alors ignoré (`catalog_not_newer`), y compris le rejeu d'un ancien catalogue (E03-REQ-12).

Un Adaptateur retiré par un catalogue plus récent est permis `[HYPOTHÈSE]` : ses Liaisons restent, avec leurs bases.

**Application.** Un catalogue accepté est appliqué sans redémarrage (E03-REQ-13) :
1. Il est d'abord gardé.
2. Le Démon refait la détection et la liaison dans le même processus, sans poser de question.
3. Les émulateurs que l'ancien catalogue ne trouvait pas sont nommés dans `new_emulators` jusqu'au catalogue accepté suivant (E03-REQ-17).

Les Liaisons existantes, leurs bases et les dossiers de sauvegarde restent intacts, que le catalogue soit accepté ou refusé.

**Visibilité.**
- `GET /v1/catalog` de l'API locale et `syncsave status` donnent la version en usage, son origine (`embedded` ou `received`) et le résultat du dernier contrôle (`last_check`), sans date (E03-REQ-16).
- Chaque émulateur détecté porte sa méthode (`auto`, `manual`) et la version du catalogue en usage lors de sa dernière détection ou liaison, remise à jour à chaque détection (`detection_catalogs`, OKR-6, E03-REQ-18).
- Les journaux nomment les codes et les identifiants d'Adaptateurs, jamais un chemin.

## Applications Android (story 10.4)

`android_apps` déclare les émulateurs d'un appareil Android : leurs paquets, les Adaptateurs qui lisent leurs sauvegardes et l'endroit où ouvrir le sélecteur de dossiers.

- **Compatibilité.** Un Démon 0.1.0, déjà publié, refuse tout champ inconnu : un catalogue qui porte `android_apps` demande `min_daemon_version` 0.2.0. Ce Démon garde alors son catalogue courant avec le code `daemon_too_old` ; la story 3.7 (Nintendo DS) demandait déjà cette version. `catalog-tool sign` et `verify` le contrôlent.
- Un Démon de PC lit ce champ et ne s'en sert pas.
- Aucune racine Android n'entre dans `roots` : le joueur désigne le dossier, et le Cœur y cherche la disposition de l'Adaptateur, trois niveaux plus bas au plus.
- `left_screens` et `game_screens` (story 10.2, facultatifs, toujours ensemble) nomment les écrans de l'émulateur : ceux qui ne reviennent qu'une fois le jeu quitté, et ceux qui tiennent un jeu. L'application s'en sert, avec l'accès à l'usage, pour savoir qu'un jeu est quitté. Un écran absent des deux listes compte comme un jeu ouvert.
- Une application ajoutée par un catalogue reçu, mais inconnue du manifeste de l'application Android, n'est pas reconnue comme installée ; elle reste proposée sous « Un autre émulateur ».

## Sources de jaquettes

`cover_sources` liste les sites auxquels un Démon peut demander les jaquettes, une fois l'accord du joueur donné (AD-27). Ce sont des noms (`gametdb`) ; le Démon connaît leurs adresses et laisse de côté un nom inconnu.

- **Couper une source.** Publier un catalogue de version plus haute sans elle. Chaque Démon le lit dans les 24 h, et n'appelle plus la source. Un Démon qui vient de démarrer n'appelle rien avant d'avoir demandé le catalogue.
- **Tout couper.** Publier un catalogue sans `cover_sources`.
- **Compatibilité.** Les 0.3.0 et 0.4.0 publiées refusent un champ inconnu : un catalogue qui porte `cover_sources` demande `min_daemon_version` 0.5.0, et elles gardent alors le leur (`daemon_too_old`). `catalog-tool sign` et `verify` le contrôlent. Le Service doit être à jour avant de publier un tel catalogue : il le refuserait lui aussi.
- **Attention :** un catalogue publié pour autre chose doit reprendre `cover_sources`, sinon il coupe les jaquettes.
