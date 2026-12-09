# Jeton de licence

Contrat de la story 7.2 (E07, AD-15, AD-16). Le Service émet pour chaque Appareil un jeton de licence signé en Ed25519. Le Démon le vérifie hors ligne avec les clés publiques embarquées dans son binaire, et le renouvelle à chaque synchro en ligne. Le jeton ne prend jamais les sauvegardes en otage : sans licence valable, seul l'envoi est suspendu (INV-15) ; rien n'est supprimé ni écrasé (INV-3). Le code commun du Service et du Démon est `internal/core/licence`.

## Forme

```
sslt1.<charge>.<signature>
```

- `sslt1.` est le préfixe du format v1.
- `<charge>` est la charge JSON, encodée en base64url sans remplissage (RFC 4648 §5).
- `<signature>` est la signature Ed25519 de 64 octets, encodée en base64url sans remplissage.
- Le jeton pèse au plus 4 096 octets.
- Le base64url est lu strictement : un remplissage `=`, un saut de ligne, un caractère hors de l'alphabet ou des bits de fin non nuls sont refusés.

## Message signé

Le message signé est la chaîne `syncsave-licence-token-v1`, puis un saut de ligne (`\n`), puis les octets exacts de la charge. Ce préfixe sépare les domaines : une signature de jeton ne vaut pour rien d'autre, ni pour un catalogue (AD-09), ni pour un binaire (AD-24). Aucune forme canonique n'est à recalculer : la signature couvre les octets de la charge et rien d'autre.

## Charge

Un seul objet JSON, sans autre champ, dans cet ordre quand le Service l'écrit :

```json
{
  "format": "syncsave-licence-token-v1",
  "key_id": "<16 hex>",
  "player_id": "<uuid du Joueur>",
  "device_id": "<uuid de l'Appareil>",
  "licence_state": "trial | trial_ended | preordered | active | refunded",
  "issued_at": "2026-12-01T10:00:00Z",
  "expires_at": "2026-12-31T10:00:00Z",
  "rights": {
    "upload_until": "2026-12-15T10:00:00Z",
    "device_seat": true,
    "hosting_until": null
  }
}
```

- `format` vaut toujours `syncsave-licence-token-v1`.
- `key_id` nomme la clé qui a signé : les 16 premiers caractères hexadécimaux minuscules du SHA-256 de la clé publique Ed25519 brute (32 octets), même règle que les clés du catalogue.
- Toutes les heures sont en RFC 3339, en UTC (`Z`), à la seconde, et viennent de l'horloge du Service (INV-16).
- `expires_at` vaut `issued_at` plus 30 jours (OQ-30).
- `rights.upload_until` est la fin du droit d'envoi, `null` sans droit d'envoi.
- `rights.device_seat` dit si l'Appareil tient un des trois sièges de la licence.
- `rights.hosting_until` est la fin de l'option hébergée, `null` sans option.

## Émission par le Service

`GET /v1/licence`, authentifiée par le jeton d'Appareil, répond `200` avec `{"token": "<jeton>", "licence": {<charge en clair>}}` (voir `contracts/openapi/syncsave-v1.yaml`). Le Démon garde le jeton tel quel ; il ne croit la charge qu'après avoir vérifié le jeton.

- **Fin d'essai paresseuse.** À chaque lecture, un Joueur `trial` dont le début d'essai date d'au moins 14 jours passe à `trial_ended`, à l'horloge du Service.
- **Sièges.** Les trois Appareils actifs les plus anciens (par `created_at`, puis identifiant) tiennent un siège. Un Appareil retiré ou de type `web` n'en tient pas et ne compte pas.
- **Droit d'envoi** (`upload_until`) :
  - `active` ou `preordered` : `expires_at` `[HYPOTHÈSE : une précommande donne le droit d'envoi comme une licence active]` ;
  - `trial` : la plus proche de la fin d'essai et de `expires_at` ;
  - `trial_ended`, `refunded` : `null` ;
  - Appareil sans siège : `null`, quel que soit l'état.
- **Option hébergée** : `hosting_until` est la fin posée par `admin licence set --hosting-days N` (horloge du Service plus N jours), `null` sinon.
- Sans clé de signature chargée, la route répond `503 licence_unavailable`. En production, le Service refuse de démarrer sans clé.
- Le jeton n'est jamais écrit dans un journal, un chemin d'URL ni une chaîne de requête : il ne voyage que dans le corps de la réponse.

## Refus au Service

Sans droit d'envoi, le Service refuse seulement ce qui ajoute une Version (INV-15) :

| Requête | Refus | Codes |
|---|---|---|
| `PUT /v1/blobs/{version_id}` | `403`, avant la lecture du corps | `licence_trial_ended`, `licence_refunded`, `licence_device_limit` |
| `POST /v1/commits` d'une Version absente de la Sauvegarde | `403` | mêmes codes |

L'état prime sur le siège : un compte remboursé dont l'Appareil n'a pas de siège reçoit `licence_refunded`. Restent permis : `GET` des archives, des Sauvegardes, des changements et de l'historique ; validation d'une Version déjà gardée (restauration) ; résolution d'un Conflit ; `GET /v1/licence`.

## Vérification par le Démon

Dans cet ordre, sans aucun appel réseau :

1. Taille, préfixe, alphabet base64url, deux parties, base64url strict, signature de 64 octets.
2. Signature Ed25519 par une des clés de confiance embarquées. **Rien de la charge n'est lu avant cette étape.**
3. JSON strict de la charge (aucun champ inconnu, aucune donnée après l'objet), `format`, `key_id` égal à la clé qui a signé, état connu, heures lisibles, `expires_at` après `issued_at`.

Tout refus donne `licence_invalid`.

**Heure bornée (AD-16).** Le Démon juge la seule fin de validité du jeton (`expires_at`) à la plus grande de trois heures : l'heure système, la date de construction du binaire, la dernière heure du Service vue (l'`issued_at` du dernier jeton vérifié, qui ne recule jamais). Cette heure ne sert qu'à la licence : aucune décision, aucun tri, aucune mesure d'une Sauvegarde ou d'une Version ne la lit (INV-16, E07-REQ-28). Hors ligne, le Démon ne compare aucune heure à `upload_until` : seule exception à INV-16 que nomme le ticket, la fin de validité suffit, et un jeton qui porte un `upload_until` laisse partir l'envoi jusqu'à `expires_at` ; une fois `upload_until` passé, c'est le Service qui refuse (`403`), et son refus suspend l'envoi de la même façon (revue de suivi de la story 7.2).

**Cause de suspension**, dans cet ordre :

| Cas | Cause |
|---|---|
| jeton illisible, mal signé, ou d'un autre Appareil ou Joueur | `licence_invalid` |
| heure bornée ≥ `expires_at` | `licence_expired` |
| état `trial_ended` | `licence_trial_ended` |
| état `refunded` | `licence_refunded` |
| `device_seat` faux | `licence_device_limit` |
| `upload_until` nul, état `trial` | `licence_trial_ended` |
| idem, autre état | `licence_no_upload` |

L'état prime sur le siège, comme dans le refus du Service : une même situation donne la même cause des deux côtés.

**Règles du Démon.**
- La vérification n'est active que si le binaire embarque au moins une clé de confiance (`internal/core/licence/keys.json`, vide aujourd'hui) `[HYPOTHÈSE : sans clé embarquée, le Démon ne vérifie pas la licence et laisse la décision au Service ; les binaires distribués de E04 embarqueront la clé]`.
- Sans jeton reçu, le Démon ne suspend pas l'envoi : le Service décide `[HYPOTHÈSE]`.
- À chaque synchro en ligne, le Démon demande un nouveau jeton. Un jeton vérifié et de cet Appareil remplace l'ancien ; en cas d'échec, l'ancien reste.
- Avec une cause, l'envoi seul est suspendu : la Version reste dans le dossier de l'émulateur et dans la file, la Sauvegarde reste `local_changes` et la cause s'expose à part (`licence` de `GET /v1/status` de l'API locale). Récupération, `prepare`, restauration, choix d'un Conflit et export restent permis (INV-15).
- Un refus de licence du Service (`403` avec un des codes ci-dessus) a le même effet, pour ce tour de synchro.

## Clés

- **Clé privée.** PEM PKCS#8 Ed25519, générée par `syncsave-server admin licence keygen --out FICHIER` (fichier créé en 0600, refusé s'il existe ; la sortie standard donne `key_id` et la clé publique en base64). Elle vit dans un secret Docker sur roketlab, lu par `SYNCSAVE_LICENCE_KEY_FILE`. Jamais dans l'image, dans Git, dans une variable d'environnement en clair ni dans un journal.
- **Clés de confiance.** `internal/core/licence/keys.json`, embarqué dans le Démon :

```json
{
  "format": "syncsave-licence-keys-v1",
  "keys": [
    {"key_id": "<16 hex>", "public_key": "<base64 standard, 32 octets>", "note": "<texte libre>"}
  ]
}
```

  Un champ inconnu, un `key_id` qui ne correspond pas à sa clé, une clé de mauvaise taille ou un doublon rendent le fichier invalide. Ces clés sont une racine de confiance distincte de celle du catalogue. La paire de production, sa rotation et la clé publique des binaires distribués viennent avec E04 (AD-24).

## Vecteurs

La paire de test vient de la graine Ed25519 `000102…1f` (32 octets). `TestContractVectors` (`internal/core/licence`) lit le bloc ci-dessous, signe chaque charge avec cette graine, vérifie le résultat attendu, vérifie que deux signatures du même message sont identiques, et journalise le `key_id` et chaque jeton calculé. Dans les charges, `{key_id}` tient la place du `key_id` de la paire de test.

`[HYPOTHÈSE : vecteurs sans jeton figé, faute de pouvoir exécuter Go sur le poste de rédaction ; le key_id et les jetons calculés par la première CI seront recopiés ici, dans les champs key_id et token, que le test compare alors]`

Altérations : `payload` change un octet de la charge décodée après signature ; `signature` change un octet de la signature ; `prefix` remplace `sslt1.` par `sslt2.`.

```json vectors
{
  "seed": "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
  "key_id": "{key_id}",
  "tokens": [
    {
      "name": "trial",
      "payload": "{\"format\":\"syncsave-licence-token-v1\",\"key_id\":\"{key_id}\",\"player_id\":\"0193a5b0-0000-7000-8000-000000000001\",\"device_id\":\"0193a5b0-0000-7000-8000-000000000002\",\"licence_state\":\"trial\",\"issued_at\":\"2026-12-01T10:00:00Z\",\"expires_at\":\"2026-12-31T10:00:00Z\",\"rights\":{\"upload_until\":\"2026-12-15T10:00:00Z\",\"device_seat\":true,\"hosting_until\":null}}",
      "result": "valid",
      "token": ""
    },
    {
      "name": "active",
      "payload": "{\"format\":\"syncsave-licence-token-v1\",\"key_id\":\"{key_id}\",\"player_id\":\"0193a5b0-0000-7000-8000-000000000001\",\"device_id\":\"0193a5b0-0000-7000-8000-000000000002\",\"licence_state\":\"active\",\"issued_at\":\"2026-12-20T08:30:00Z\",\"expires_at\":\"2027-01-19T08:30:00Z\",\"rights\":{\"upload_until\":\"2027-01-19T08:30:00Z\",\"device_seat\":true,\"hosting_until\":\"2027-12-20T08:30:00Z\"}}",
      "result": "valid",
      "token": ""
    },
    {"name": "trial, payload altered", "base": "trial", "alter": "payload", "result": "licence_invalid"},
    {"name": "active, signature altered", "base": "active", "alter": "signature", "result": "licence_invalid"},
    {"name": "trial, other prefix", "base": "trial", "alter": "prefix", "result": "licence_invalid"},
    {
      "name": "other format",
      "payload": "{\"format\":\"syncsave-licence-token-v2\",\"key_id\":\"{key_id}\",\"player_id\":\"0193a5b0-0000-7000-8000-000000000001\",\"device_id\":\"0193a5b0-0000-7000-8000-000000000002\",\"licence_state\":\"active\",\"issued_at\":\"2026-12-20T08:30:00Z\",\"expires_at\":\"2027-01-19T08:30:00Z\",\"rights\":{\"upload_until\":\"2027-01-19T08:30:00Z\",\"device_seat\":true,\"hosting_until\":null}}",
      "result": "licence_invalid"
    },
    {
      "name": "unknown field",
      "payload": "{\"format\":\"syncsave-licence-token-v1\",\"key_id\":\"{key_id}\",\"player_id\":\"0193a5b0-0000-7000-8000-000000000001\",\"device_id\":\"0193a5b0-0000-7000-8000-000000000002\",\"licence_state\":\"active\",\"issued_at\":\"2026-12-20T08:30:00Z\",\"expires_at\":\"2027-01-19T08:30:00Z\",\"rights\":{\"upload_until\":\"2027-01-19T08:30:00Z\",\"device_seat\":true,\"hosting_until\":null},\"lifetime\":true}",
      "result": "licence_invalid"
    },
    {
      "name": "key_id of another key",
      "payload": "{\"format\":\"syncsave-licence-token-v1\",\"key_id\":\"0000000000000000\",\"player_id\":\"0193a5b0-0000-7000-8000-000000000001\",\"device_id\":\"0193a5b0-0000-7000-8000-000000000002\",\"licence_state\":\"active\",\"issued_at\":\"2026-12-20T08:30:00Z\",\"expires_at\":\"2027-01-19T08:30:00Z\",\"rights\":{\"upload_until\":\"2027-01-19T08:30:00Z\",\"device_seat\":true,\"hosting_until\":null}}",
      "result": "licence_invalid"
    },
    {
      "name": "expires before issue",
      "payload": "{\"format\":\"syncsave-licence-token-v1\",\"key_id\":\"{key_id}\",\"player_id\":\"0193a5b0-0000-7000-8000-000000000001\",\"device_id\":\"0193a5b0-0000-7000-8000-000000000002\",\"licence_state\":\"active\",\"issued_at\":\"2027-01-19T08:30:00Z\",\"expires_at\":\"2026-12-20T08:30:00Z\",\"rights\":{\"upload_until\":null,\"device_seat\":true,\"hosting_until\":null}}",
      "result": "licence_invalid"
    },
    {
      "name": "time not in UTC",
      "payload": "{\"format\":\"syncsave-licence-token-v1\",\"key_id\":\"{key_id}\",\"player_id\":\"0193a5b0-0000-7000-8000-000000000001\",\"device_id\":\"0193a5b0-0000-7000-8000-000000000002\",\"licence_state\":\"active\",\"issued_at\":\"2026-12-20T09:30:00+01:00\",\"expires_at\":\"2027-01-19T08:30:00Z\",\"rights\":{\"upload_until\":null,\"device_seat\":true,\"hosting_until\":null}}",
      "result": "licence_invalid"
    }
  ],
  "decisions": [
    {"token": "trial", "device_id": "0193a5b0-0000-7000-8000-000000000002", "player_id": "0193a5b0-0000-7000-8000-000000000001", "now": "2026-12-10T00:00:00Z", "cause": ""},
    {"token": "trial", "device_id": "0193a5b0-0000-7000-8000-000000000002", "player_id": "0193a5b0-0000-7000-8000-000000000001", "now": "2026-12-15T10:00:00Z", "cause": ""},
    {"token": "trial", "device_id": "0193a5b0-0000-7000-8000-000000000002", "player_id": "0193a5b0-0000-7000-8000-000000000001", "now": "2026-12-31T10:00:00Z", "cause": "licence_expired"},
    {"token": "active", "device_id": "0193a5b0-0000-7000-8000-000000000002", "player_id": "0193a5b0-0000-7000-8000-000000000001", "now": "2027-01-01T00:00:00Z", "cause": ""},
    {"token": "active", "device_id": "0193a5b0-0000-7000-8000-000000000009", "player_id": "0193a5b0-0000-7000-8000-000000000001", "now": "2027-01-01T00:00:00Z", "cause": "licence_invalid"},
    {"token": "active", "device_id": "0193a5b0-0000-7000-8000-000000000002", "player_id": "0193a5b0-0000-7000-8000-000000000001", "now": "2027-02-19T08:30:00Z", "cause": "licence_expired"}
  ]
}
```
