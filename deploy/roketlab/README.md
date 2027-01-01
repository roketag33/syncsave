# SyncSave sur roketlab : runbook du fondateur

Ce dossier porte deux piles :

- `compose.dev.yaml` : pile de développement, sur ton poste (voir `.env.example`) ;
- `compose.yaml` : pile de production `syncsave`, déployée comme stack Portainer sur roketlab, derrière Traefik (AD-19).

La production compte trois conteneurs : `syncsave-server` (0,40 cœur, 256 Mo), `syncsave-postgres` (0,30 cœur, 512 Mo) et `syncsave-backup` (0,10 cœur, 384 Mo), la copie nocturne vers ton Google Drive. Soit 0,80 cœur attribué et 0,20 de réserve (INV-12). Aucun port n'est publié sur l'hôte : on n'entre que par Traefik, en HTTPS, sur `SYNCSAVE_HOST`. `/healthz`, `/readyz` et `/metrics` ne sont pas routés, et le Service répond 404 à toute requête qui y arrive par Traefik, ou directement depuis un autre conteneur du réseau `proxy` (adresse comprise dans `SYNCSAVE_TRUSTED_PROXIES`). Postgres ne vit que sur le réseau interne `syncsave-internal` ; `syncsave-server` et `syncsave-backup` sortent vers Internet (GlitchTip, Google Drive) par le réseau `syncsave-egress`, qui n'est pas celui de Traefik.

Après chaque commit sur `main` dont la CI est verte, le workflow `.github/workflows/deploy.yml` publie les images `ghcr.io/roketag33/syncsave-server:<sha>` et `ghcr.io/roketag33/syncsave-backup:<sha>`, plus `:latest`, avec trois essais au plus par image. Si la variable de dépôt `SYNCSAVE_DEPLOY` vaut `true`, il met ensuite la stack à jour par l'API Portainer, depuis un runner auto-hébergé sur roketlab. Si la page ne répond pas, il revient au tag précédent.

Les gestes ci-dessous se font une seule fois. Aucun secret ne va dans Git : les secrets vivent dans des fichiers de roketlab, dans Portainer et dans les réglages du dépôt GitHub.

## 1. Vérifier ce que la stack suppose de roketlab

Ces points viennent de la configuration actuelle de roketlab (relevé du 2026-12-06 et TranscriptMax). Vérifie-les avant de créer la stack :

- un réseau Docker externe `proxy`, partagé avec Traefik : `docker network ls | grep proxy` ;
- un entrypoint Traefik `websecure` (443) et un résolveur de certificats Let's Encrypt nommé `le` ;
- la redirection HTTP vers HTTPS faite globalement par Traefik, sur l'entrypoint 80 ;
- CrowdSec branché au niveau de l'entrypoint de Traefik. S'il passe plutôt par un middleware de routeur, mets son nom dans la variable `SYNCSAVE_TRAEFIK_MIDDLEWARES`, précédé d'une virgule, par exemple `,crowdsec@file`.

Le domaine retenu est `syncsave.roketlab.duckdns.org` (décision du 2026-12-12). DuckDNS résout les sous-domaines de `roketlab.duckdns.org` vers la même adresse ; vérifie-le avec `nslookup syncsave.roketlab.duckdns.org`.

## 2. Créer les fichiers de secrets sur roketlab

Les secrets sont des fichiers de l'hôte, sous `/opt/syncsave/secrets` (ou le dossier de la variable `SYNCSAVE_SECRETS_DIR`). Compose les monte dans les conteneurs sous `/run/secrets/`, avec leur propriétaire et leurs droits : le dossier reste fermé à tous sauf root, et chaque fichier appartient à l'utilisateur du conteneur qui le lit (65532 pour `syncsave-server`, image distroless ; 70 pour `syncsave-postgres`, image alpine).

En root (`sudo -i`), le dossier n'étant ouvert qu'à root :

```sh
install -d -m 0700 -o root -g root /opt/syncsave/secrets
cd /opt/syncsave/secrets
umask 077

# Mot de passe de Postgres : lettres et chiffres seulement, il entre dans une URL.
openssl rand -hex 32 > postgres-password

# Adresse de la base, lue par le Service (SYNCSAVE_DATABASE_URL_FILE).
printf 'postgres://syncsave:%s@syncsave-postgres:5432/syncsave?sslmode=disable\n' \
  "$(cat postgres-password)" > database-url

# Clé qui scelle les identifiants de stockage des joueurs : base64 de 32 octets.
# La perdre oblige chaque joueur à reconnecter son stockage : garde-en une copie hors de roketlab.
openssl rand -base64 32 > storage-key

# Secrets du prestataire de paiement : vides tant que rien n'est vendu.
touch billing-api-key billing-webhook-secret

# Mot de passe du dépôt restic de la copie nocturne : il chiffre tout ce qui
# part sur Google Drive. Le perdre rend toutes les copies illisibles :
# garde-en une copie hors de roketlab (gestionnaire de mots de passe).
openssl rand -base64 48 > restic-password
```

La copie nocturne écrit dans ton Google Drive par rclone. Un seul geste, sur ton PC (il faut un navigateur) : installe rclone depuis [rclone.org](https://rclone.org/downloads/), puis lance

```sh
rclone authorize "drive"
```

Le navigateur s'ouvre : connecte-toi au compte Google qui recevra les copies et accepte. rclone affiche alors un jeton JSON (`{"access_token":...,"refresh_token":...}`). Sur roketlab, toujours en root dans `/opt/syncsave/secrets`, crée le fichier `rclone.conf` avec ce jeton collé sur la ligne `token`, en une seule ligne :

```ini
[gdrive]
type = drive
scope = drive.file
token = {"access_token":"...","token_type":"Bearer","refresh_token":"...","expiry":"..."}
```

Google ne voit que des paquets chiffrés par restic. Le dossier `syncsave-backup` apparaît à la racine de ton Drive à la première copie.

La clé de signature des licences se crée avec le binaire du Service : elle vient à l'étape 4, après la publication de la première image.

Pour vendre plus tard (Polar en principal, décision du 2026-12-12), écris la clé d'API et le secret des webhooks dans `billing-api-key` et `billing-webhook-secret`, puis renseigne les variables `SYNCSAVE_BILLING_*` de la stack.

Les précommandes (story 1.2) ne s'ouvrent sur la page que si les deux produits de précommande existent chez Polar et que leurs ids sont posés : `SYNCSAVE_BILLING_PRICE_PREORDER` (licence seule) et `SYNCSAVE_BILLING_PRICE_PREORDER_HOSTED` (licence avec un an d'hébergement). Les montants affichés viennent de `SYNCSAVE_PRICE_LICENCE_PREORDER`, `SYNCSAVE_PRICE_LICENCE_LAUNCH`, `SYNCSAVE_PRICE_HOSTED_PREORDER`, `SYNCSAVE_PRICE_HOSTED_LAUNCH` et `SYNCSAVE_PRICE_HOSTED_YEARLY` (euros entiers ; vides : 9, 12, 21, 24 et 12) ; garde-les égaux, à la main, aux prix des produits chez Polar. `docker exec syncsave-server /syncsave-server admin counters` affiche ensuite les précommandes payées par formule. Aucun nouveau secret.

Pour proposer Google Drive aux joueurs plus tard (story 8.2), crée le client OAuth chez Google (type « Web application », portée `drive.file` seule, adresse de retour `https://<SYNCSAVE_HOST>/oauth/google/callback`). Écris son secret dans `/opt/syncsave/secrets/google-client-secret` (propriétaire 65532, mode 0400), puis pose `SYNCSAVE_GOOGLE_CLIENT_ID` et `SYNCSAVE_GOOGLE_CLIENT_SECRET_PATH=/opt/syncsave/secrets/google-client-secret` dans les variables de la stack. Sans ces deux variables, Google Drive reste masqué. Cet accès n'a rien à voir avec celui de la copie nocturne.

## 3. Laisser Portainer tirer l'image privée

Le dépôt est privé, donc l'image GHCR l'est aussi. Crée sur GitHub un jeton classique avec la seule portée `read:packages`. Dans Portainer : **Registries > Add registry > Custom registry**, URL `ghcr.io`, authentification activée, ton identifiant GitHub et ce jeton.

## 4. Publier la première image et créer la clé de signature

Pousse un commit sur `main`, ou lance le workflow `deploy` à la main (**Actions > deploy > Run workflow**, branche `main`). Tant que `SYNCSAVE_DEPLOY` n'est pas posée, il publie l'image sans rien déployer. Note le sha du commit publié : c'est le premier `IMAGE_TAG`.

En root sur roketlab, connecte Docker à GHCR avec le jeton `read:packages` de l'étape 3, puis crée la clé de signature des licences :

```sh
docker login ghcr.io -u <ton identifiant GitHub>
docker run --rm --user 0 -v /opt/syncsave/secrets:/out \
  ghcr.io/roketag33/syncsave-server:<sha> admin licence keygen --out /out/licence-signing-key
docker logout ghcr.io
```

Le fichier ne doit pas exister avant : la commande refuse d'en écraser un. Garde une copie de la clé de signature hors de roketlab : la perdre invalide toutes les licences émises.

Enfin, toujours en root, donne chaque fichier de secret à son lecteur :

```sh
cd /opt/syncsave/secrets
chown 70:70 postgres-password
chown 65532:65532 database-url storage-key licence-signing-key billing-api-key billing-webhook-secret
chown 65532:65532 restic-password rclone.conf
chmod 0400 ./*
```

`syncsave-backup` tourne sous 65532, comme `syncsave-server`, pour lire les blobs : il lit `database-url` pour joindre la base, `restic-password` et `rclone.conf`.

## 5. Créer la stack `syncsave` dans Portainer

Vérifie d'abord que les huit fichiers des étapes 2 et 4 existent, clé de signature, `restic-password` et `rclone.conf` compris : `sudo ls -l /opt/syncsave/secrets`.

Relève le sous-réseau du réseau `proxy`, d'où Traefik parle au Service :

```sh
docker network inspect proxy -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}'
```

Dans Portainer : **Stacks > Add stack**, nom `syncsave`, méthode **Web editor**. Colle le contenu de `deploy/roketlab/compose.yaml`. Le workflow remplace ensuite ce contenu à chaque déploiement, ce qui ne marche qu'avec une stack créée par l'éditeur web, pas depuis un dépôt Git.

Variables d'environnement de la stack :

| Variable | Valeur |
|---|---|
| `SYNCSAVE_HOST` | `syncsave.roketlab.duckdns.org` |
| `SYNCSAVE_TRUSTED_PROXIES` | le sous-réseau relevé ci-dessus, par exemple `172.18.0.0/16` |
| `IMAGE_TAG` | le sha publié à l'étape 4 ; évite `latest`, qui empêche tout retour arrière |
| `SYNCSAVE_CONTACT_EMAIL`, `SYNCSAVE_PUBLISHER_NAME`, `SYNCSAVE_HOSTING_PROVIDER` | facultatives ; vides, les mentions légales affichent « à fournir » |
| `SYNCSAVE_DOWNLOAD_PUBLIC` | facultative ; `true` annonce la page de téléchargement (lien sur l'accueil, page indexable). Vide ou `false` : la page `/fr/download` existe à son adresse, sans être annoncée |
| `SYNCSAVE_SECRETS_DIR` | seulement si les secrets ne sont pas sous `/opt/syncsave/secrets` |
| `SYNCSAVE_TRAEFIK_MIDDLEWARES` | seulement si CrowdSec est un middleware de routeur (étape 1) |
| `SYNCSAVE_GLITCHTIP_SERVER_DSN` | facultative ; DSN du projet GlitchTip `syncsave-server`, qui reçoit les erreurs internes du Service. Vide : rien n'est envoyé |
| `SYNCSAVE_GLITCHTIP_CLIENTS_DSN` | facultative ; DSN du projet GlitchTip `syncsave-clients`, qui reçoit les erreurs que les clients signalent au relais, chemins personnels retirés. Vide : rien n'est envoyé |
| `SYNCSAVE_BACKUP_REPOSITORY` | facultative ; dépôt restic, par défaut `rclone:gdrive:syncsave-backup` |
| `SYNCSAVE_BACKUP_AT`, `SYNCSAVE_BACKUP_TZ` | facultatives ; heure de la copie nocturne, par défaut `03:30`, fuseau `Europe/Paris` |

Pour les deux DSN, crée dans ton GlitchTip deux projets, `syncsave-server` et `syncsave-clients`, et copie leur DSN (**Settings > Client Keys**). Aucun client ne reçoit jamais ces DSN : les applications passent par le relais `/v1/telemetry` du Service, et seulement avec l'accord du joueur.

Déploie la stack. Relève dans l'adresse de sa page (`...#!/N/docker/stacks/syncsave?id=NN...`) son identifiant `NN`, qui sera `PORTAINER_STACK_ID`, et le numéro d'environnement `N`, qui sera `PORTAINER_ENDPOINT_ID`.

## 6. Installer le runner auto-hébergé

Le runner ne fait que des appels `curl` à Portainer et au site, sans accès au socket Docker. Il reste au repos entre deux déploiements, ce qui ménage le processeur de roketlab.

1. Sur GitHub : **Settings > Actions > Runners > New self-hosted runner**, Linux x64. Suis les commandes affichées, sous un utilisateur dédié sans droits Docker, et ajoute le label `syncsave` à la question des labels (il porte déjà `self-hosted` et `linux`).
2. Installe-le comme service : `sudo ./svc.sh install && sudo ./svc.sh start`.
3. Installe les outils : `sudo apt-get install -y curl jq git`.
4. Vérifie que le runner joint le site par son nom public : `curl -sI https://syncsave.roketlab.duckdns.org/` (après l'étape 5). S'il échoue alors qu'il répond depuis un téléphone en 4G, ta box ne renvoie pas l'adresse publique vers le réseau local : pose la variable `SYNCSAVE_CHECK_RESOLVE` de l'étape 7, sinon chaque déploiement échouerait et reviendrait en arrière.

Dans Portainer, crée un jeton d'accès (**My account > Access tokens**) pour un utilisateur autorisé sur la stack.

## 7. Régler le dépôt GitHub

Dans **Settings > Secrets and variables > Actions** :

| Type | Nom | Valeur |
|---|---|---|
| Secret | `PORTAINER_URL` | l'adresse de Portainer vue du runner, par exemple `https://localhost:9443` |
| Secret | `PORTAINER_TOKEN` | le jeton de Portainer |
| Variable | `PORTAINER_STACK_ID` | l'identifiant `NN` relevé à l'étape 5 (une variable, pas un secret : GitHub masquerait ce petit nombre partout dans les journaux) |
| Variable | `PORTAINER_ENDPOINT_ID` | le numéro d'environnement `N` relevé à l'étape 5 (variable, même raison) |
| Variable | `PORTAINER_INSECURE_TLS` | `true` si Portainer, joint sur `localhost`, garde son certificat autosigné |
| Variable | `SYNCSAVE_SERVICE_URL` | facultative ; par défaut `https://syncsave.roketlab.duckdns.org` |
| Variable | `SYNCSAVE_CHECK_RESOLVE` | facultative ; `127.0.0.1` si, depuis roketlab, `curl -sI https://syncsave.roketlab.duckdns.org/` n'aboutit pas (box sans « hairpin NAT ») : les contrôles du workflow joignent alors Traefik sur cette adresse IPv4, sans passer par l'adresse publique |
| Variable | `SYNCSAVE_DEPLOY` | `true` pour activer le déploiement automatique |

Le prochain commit vert sur `main` déploie la stack. Le workflow lit la stack, ne change que `IMAGE_TAG`, attend que `syncsave-server` tourne la nouvelle image en bonne santé et que la page réponde 200. Sinon, il remet l'ancien tag et échoue. Il contrôle enfin que `/healthz` répond 404 depuis Internet et que `http://` redirige vers `https://`.

Mettre en ligne rend la page joignable à son adresse ; l'annoncer (porte 2) reste ta décision.

## Vérifier la story sur roketlab

```sh
docker ps --filter name=syncsave --format '{{.Names}} {{.Status}} {{.Ports}}'
# syncsave-server, syncsave-postgres et syncsave-backup « (healthy) », colonne des ports vide
# (syncsave-backup reste « health: starting » jusqu'à deux heures, le temps de sa première copie)

docker inspect syncsave-postgres -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}'
# syncsave-internal seulement

docker inspect syncsave-backup -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}'
# syncsave-egress syncsave-internal : jamais proxy

docker stats --no-stream syncsave-server syncsave-postgres syncsave-backup
# limites mémoire : 256MiB, 512MiB et 384MiB

docker exec syncsave-server /syncsave-server healthcheck && echo healthy
docker exec syncsave-backup wget -qO- http://syncsave-server:8080/readyz
# ok : la base répond (le réseau interne seulement)
docker exec syncsave-backup wget -qO- http://syncsave-server:8080/metrics | grep syncsave_http_requests_total

curl -sSL -o /dev/null -w '%{http_code}\n' https://syncsave.roketlab.duckdns.org/
# 200

curl -s -o /dev/null -w '%{http_code}\n' https://syncsave.roketlab.duckdns.org/healthz
# 404 : la sonde n'est pas routée

curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' http://syncsave.roketlab.duckdns.org/
# 3xx vers https://

docker exec syncsave-server /syncsave-server admin counters
```

`admin counters` affiche, une clé par ligne : le total des inscrits (`signups`), le nombre de communautés distinctes (`communities`), puis les inscrits par communauté (`(none)` : venus sans lien de communauté), par famille d'appareils (`(no answer)` : enquête non répondue ou sans appareil) et par variante de titre. L'enquête accepte plusieurs appareils : la somme des familles peut dépasser le total. Les ventes se lisent avec `docker exec syncsave-server /syncsave-server admin stats`.

## Revenir à une version précédente à la main

Dans Portainer, ouvre la stack, remplace `IMAGE_TAG` par le sha voulu et clique **Update the stack** avec **Re-pull image**. Les migrations restant additives, une image plus ancienne tourne sur la base plus récente.

## Publier une version

Le workflow `.github/workflows/release.yml` publie, sans rien reconstruire, les paquets que la CI verte de la tête de `main` a construits et essayés, mise à jour de N vers N+1 comprise. Il s'arrête une fois, pour te demander ton accord avant de signer.

1. **Monter la version**, si elle a déjà été publiée. Change-la partout où `node packaging/version.mjs` la lit (il nomme les fichiers qui divergent) : `apps/desktop/src-tauri/tauri.conf.json`, `apps/desktop/src-tauri/Cargo.toml`, puis `package.json` et `package-lock.json` de `apps/desktop` et de `apps/decky`. Pousse sur `main` et attends la CI verte et le déploiement.
2. **Lancer** : **Actions > release > Run workflow**, branche `main`, avec la version `X.Y.Z`. En ligne de commande : `gh workflow run release -f version=X.Y.Z`.
3. **Approuver** : GitHub t'envoie une demande pour l'environnement `release`. Avant ce point, le workflow a déjà refusé une CI rouge, une mauvaise version, une version qui n'est pas plus récente que la version publiée, ou des paquets sans ta clé publique. Approuve seulement si c'est toi qui viens de lancer cette version ; sinon, refuse et change ton mot de passe GitHub.
4. La suite est automatique : signature, livraison dans l'image `ghcr.io/roketag33/syncsave-release`, pose des fichiers dans le volume `syncsave-releases` par un conteneur ponctuel (sans réseau ni clé, 0,20 cœur pris dans la réserve), contrôle public par HTTPS, puis étiquette `vX.Y.Z` sur le commit.

Une publication et un déploiement de la pile ne courent jamais en même temps. GitHub ne garde qu'une tâche en attente par groupe : si tu pousses sur `main` pendant une publication, vérifie que le déploiement a bien eu lieu, et relance-le sinon.

### Si la publication échoue

- **Avant la signature** : rien n'est changé. Corrige la cause donnée par le journal et relance.
- **Pose ou contrôle public en échec** : les clients refusent d'eux-mêmes un fichier abîmé. Utilise **Re-run failed jobs** sur la même exécution : les mêmes fichiers sont reconnus, la pose est complétée et le contrôle refait. La version en place n'est pas retirée, et aucune étiquette n'est posée tant que le contrôle échoue.
- **« déjà publiée avec d'autres fichiers »** : un nouveau commit donne d'autres binaires. Monte la version.

## Corriger une mauvaise version

Une version publiée ne se retire pas : les clients refusent tout retour en arrière. Corrige le défaut (ou reviens au code d'avant), monte la version au-dessus de la mauvaise, puis publie. Les joueurs déjà passés à la mauvaise version reçoivent la suivante.

Si le défaut casse la mise à jour elle-même, les joueurs touchés devront réinstaller à la main. C'est pourquoi la CI essaie une vraie mise à jour à chaque commit : ne contourne jamais un job `Update test` rouge.

## Les clés de signature

Deux clés Ed25519 distinctes, gardées par GitHub et jamais sur roketlab (AD-24) :

| Environnement | Secret | Liste publique du dépôt | Sert à |
|---|---|---|---|
| `release` | `DISTRIBUTION_SIGNING_KEY` | `packaging/keys/distribution.json` | signer les versions des clients |
| `release` | `ANDROID_SIGNING_KEY`, `ANDROID_SIGNING_PASSWORD` | `packaging/keys/android.sha256` | signer l'application Android (à créer, voir plus bas) |
| `catalog` | `CATALOG_SIGNING_KEY` | `catalog/keys.json` | signer les catalogues (aucun workflow ne s'en sert encore) |

Les deux paires en service ont été créées le 2026-12-22, avec leurs environnements. Chaque environnement (**Settings > Environments**) exige ton approbation (**Required reviewers**) et n'accepte que la branche `main` (**Deployment branches**). Sans ces deux réglages, un environnement ne protège rien : relis-les avant la première publication.

**Risque accepté** : qui prend la main sur ton compte GitHub peut approuver à ta place et signer une fausse mise à jour, que les clients installeraient. La double authentification du compte est la vraie barrière. Une prise de contrôle de roketlab ou de Portainer ne permet pas de signer ; elle permettrait encore de servir un faux installateur à une première installation, tant que l'installateur Windows n'a pas de certificat (OQ-24).

### Créer une paire

Dans Git Bash, hors de tout dépôt. Rien de privé ne s'affiche ; remplace `release`, `DISTRIBUTION_SIGNING_KEY` et le nom du fichier par ceux du catalogue pour l'autre clé :

```sh
umask 077
openssl genpkey -algorithm ed25519 -out distribution.pem

# Clé publique et son id : ces deux valeurs vont dans le dépôt.
pub="$(openssl pkey -in distribution.pem -pubout -outform DER | tail -c 32 | base64)"
id="$(printf '%s' "$pub" | base64 -d | sha256sum | cut -c 1-16)"
printf '{"key_id": "%s", "public_key": "%s", "note": "distribution signing key"}\n' "$id" "$pub"

# La clé privée va dans l'environnement protégé, par l'entrée standard.
gh secret set DISTRIBUTION_SIGNING_KEY --env release -R roketag33/syncsave < distribution.pem
```

`release-tool keygen` et `catalog-tool keygen` donnent le même fichier et la même entrée, là où l'on peut lancer un binaire du projet.

### Créer la clé Android (une seule fois)

L'application Android a sa propre clé, en plus de celle de la distribution : Android n'accepte une mise à jour que signée par la même clé que la version installée. Tant qu'elle n'existe pas, le workflow `release` publie les autres paquets et l'annonce par un avertissement.

1. Dans Git Bash, à la racine du dépôt, sur `main` à jour : `bash packaging/android/create-key.sh ~/syncsave-cle-android`. Le dossier reçoit la clé et son mot de passe.
2. Réponds `y` pour que le script range `ANDROID_SIGNING_KEY` et `ANDROID_SIGNING_PASSWORD` dans l'environnement `release` (il faut `gh` connecté à ton compte).
3. Copie `~/syncsave-cle-android` dans ton gestionnaire de mots de passe ou sur une clé USB rangée. **Perdue, cette clé ne se remplace pas** : chaque joueur Android devrait désinstaller et réinstaller. Volée, elle permet de signer à ta place.
4. Commite `packaging/keys/android.sha256`, l'empreinte publique que le script a écrite : la publication refuse toute autre clé.

La version suivante contient alors l'APK. Une version déjà publiée sans lui ne peut pas le recevoir après coup : monte la version.

### Garder une copie

Un secret GitHub ne se relit pas. Avant d'effacer `distribution.pem` et `catalog.pem`, range leur contenu dans ton gestionnaire de mots de passe, avec les autres clés de SyncSave. Ils n'entrent ni dans le dépôt, ni sur roketlab, ni dans la copie nocturne.

### Changer de clé

1. Crée la nouvelle paire et ajoute son entrée à la liste publique, **sans retirer l'ancienne** et sans toucher au secret.
2. Publie une version : elle est encore signée par l'ancienne clé, et ses clients connaissent les deux.
3. Remplace le secret par la nouvelle clé. Les versions suivantes sont signées avec elle.
4. Quand les joueurs ont eu le temps de passer par cette version, retire l'ancienne entrée dans une version suivante. Un client resté avant l'étape 2 devra réinstaller à la main.

Si la clé a **fuité**, fais les étapes 1 à 4 sans attendre : tant qu'un client connaît l'ancienne clé, il accepte ce qu'elle signe.

### Clé perdue

Le secret de GitHub marche encore : fais un changement de clé tout de suite. Si le secret et ta copie sont perdus tous les deux, plus aucune mise à jour ne peut atteindre les clients installés : crée une paire, remplace l'entrée du dépôt, publie, et demande aux joueurs de réinstaller depuis la page de téléchargement. Leurs sauvegardes et leur compte restent en place.

## Copie nocturne

`syncsave-backup` copie chaque nuit à 03:30 (heure de Paris) la base et le volume des blobs dans le dépôt restic `rclone:gdrive:syncsave-backup` de ton Google Drive. Le dump de la base passe avant les blobs, dans le même instantané : chaque Version du dump y retrouve son archive. restic chiffre tout avant l'envoi ; Google ne voit que des paquets chiffrés.

- **Première copie** : au premier démarrage, le conteneur crée le dépôt (`restic init`) et copie tout de suite, sans attendre la nuit. Il refait de même à chaque démarrage si aucune copie n'a réussi depuis 26 h.
- **Rétention** : 7 copies quotidiennes, 4 hebdomadaires, 6 mensuelles ; `restic forget --prune` efface les autres, puis `restic check` vérifie la structure du dépôt.
- **Santé** : le conteneur est « healthy » si la dernière copie réussie a moins de 26 h, « unhealthy » sinon. Lis-la dans Portainer ou par `docker inspect syncsave-backup -f '{{.State.Health.Status}}'`. Une copie ratée est journalisée (`docker logs syncsave-backup`) et retentée toutes les heures le même jour, jusqu'à la réussite ; une panne qui dure fait passer le conteneur « unhealthy » au-delà de 26 h.
- **Copie à la main** : `docker exec syncsave-backup backup.sh`.
- **Instantanés** : `docker exec syncsave-backup restic snapshots`.

Si `rclone.conf` expire (jeton Google révoqué, mot de passe du compte changé), refais `rclone authorize "drive"` sur ton PC, remplace le fichier puis redémarre le conteneur : `docker restart syncsave-backup`.

## Être prévenu d'une panne

Chaque matin, `.github/workflows/watch.yml` contrôle que la page répond, que le certificat ne va pas expirer et que les trois conteneurs sont en bonne santé. Une copie nocturne en retard de plus de 26 h fait donc échouer ce contrôle. L'échec est l'alerte : GitHub l'envoie par e-mail à la personne qui a modifié l'horaire en dernier (**Settings > Notifications > Actions** de son compte). Pour contrôler tout de suite : **Actions > watch > Run workflow**, ou `gh workflow run watch`.

GitHub suspend l'horaire d'un dépôt public resté 60 jours sans commit ; il prévient par e-mail, et un clic dans l'onglet **Actions** le relance.

## Exercice de restauration

À faire une fois après la première copie, puis avant d'ouvrir l'option hébergée (AD-20) : on remet la dernière copie dans une base vide et on vérifie que chaque Version y retrouve son archive. Rien ne touche la base de production.

```sh
# 1. Restaurer le dernier instantané dans le volume d'état de syncsave-backup.
docker exec syncsave-backup restore.sh latest /state/restore-exercise

# 2. Démarrer une base vide et jetable sur le réseau interne (sur la réserve de 0,20 cœur).
docker run -d --name syncsave-restore-check --network syncsave-internal \
  --cpus 0.20 --memory 512m \
  -e POSTGRES_USER=syncsave -e POSTGRES_PASSWORD=exercice -e POSTGRES_DB=restore_check \
  postgres:19.0-alpine3.24
until docker exec syncsave-restore-check pg_isready -h 127.0.0.1 -U syncsave; do sleep 2; done

# 3. Remettre le dump dans cette base et chercher chaque archive.
docker exec -e PGHOST=syncsave-restore-check -e PGUSER=syncsave -e PGPASSWORD=exercice \
  -e PGDATABASE=restore_check syncsave-backup restore-check.sh /state/restore-exercise
# versions: N
# heads: M
# service archives: K
# missing archives: 0

# 4. Comparer avec la production (même nombre de Versions et de Têtes que la veille).
docker exec syncsave-postgres psql -U syncsave -d syncsave -Atc \
  "SELECT count(*) FROM versions" -c "SELECT count(*) FROM saves WHERE head_version_id IS NOT NULL"

# 5. Ranger.
docker rm -f syncsave-restore-check
docker exec syncsave-backup rm -rf /state/restore-exercise
```

`restore-check.sh` refuse une base qui n'est pas vide, et sort en erreur en listant les archives manquantes. Les nombres de la production peuvent dépasser ceux de la copie si des sauvegardes ont été envoyées depuis la nuit.

### Remettre le Service en route après la perte de roketlab

Sur une machine neuve avec Docker : refais les étapes 1 à 3, avec la **même** `restic-password` et un `rclone.conf` (celui de ta copie ou un nouveau `rclone authorize "drive"`). Les secrets ne sont pas dans la copie : remets aussi les copies gardées hors de roketlab de `storage-key` et de `licence-signing-key`, sans en générer de nouvelles. Une nouvelle `storage-key` rend illisibles les identifiants de stockage restaurés (chaque joueur devrait reconnecter son stockage) ; une nouvelle clé de signature invalide toutes les licences émises : saute donc la création de la clé de l'étape 4. `postgres-password` et `database-url` peuvent être neufs, la base étant recréée. Avant de déployer la stack complète :

1. restaure la copie comme à l'étape 1 de l'exercice, dans un dossier de l'hôte (`docker run --rm --user 65532:65532 -e RESTIC_REPOSITORY=rclone:gdrive:syncsave-backup -e RESTIC_PASSWORD_FILE=/s/restic-password -e RCLONE_CONFIG_SOURCE=/s/rclone.conf -v /opt/syncsave/secrets:/s:ro -v /opt/syncsave/restore:/restore --tmpfs /tmp ghcr.io/roketag33/syncsave-backup:latest restore.sh latest /restore/r`, le dossier `/opt/syncsave/restore` appartenant à 65532) ;
2. démarre `syncsave-postgres` seul, dans sa base encore vide. Compose exige pour cela les variables obligatoires de la stack et les huit fichiers de secrets de l'étape 2, même pour ce seul service : recrée-les d'abord. Ne crée pas encore la stack dans Portainer : `syncsave-server` y démarrerait aussi et créerait ses tables, vides, avant la restauration. Lance Postgres seul en ligne de commande, depuis une copie du dépôt sur l'hôte : `SYNCSAVE_HOST=… SYNCSAVE_TRUSTED_PROXIES=… SYNCSAVE_SECRETS_DIR=/opt/syncsave/secrets docker compose -p syncsave -f deploy/roketlab/compose.yaml up -d syncsave-postgres`, puis attends qu'il soit « healthy » (`docker ps`). Le dump est sur l'hôte : passe-le à `pg_restore` dans le conteneur par l'entrée standard :

   ```sh
   docker exec -i syncsave-postgres pg_restore --no-owner --no-privileges --exit-on-error \
     -U syncsave -d syncsave < /opt/syncsave/restore/r/syncsave.dump
   ```

   Si `syncsave-server` a démarré avant ce geste, il a déjà créé les tables, vides, et `pg_restore` échoue : supprime alors le volume `syncsave-pgdata` (`docker volume rm syncsave-pgdata`, stack arrêtée) et recommence l'étape ;
3. copie `blobs/` dans le volume `syncsave-blobs` en gardant le propriétaire 65532 (`docker run --rm -v syncsave-blobs:/v -v /opt/syncsave/restore/r/blobs:/src:ro alpine sh -c 'cp -a /src/. /v/ && chown -R 65532:65532 /v'`) ;
4. arrête ce Postgres (`docker compose -p syncsave -f deploy/roketlab/compose.yaml down`, sans `-v` : les volumes restent), déploie la stack entière dans Portainer comme à l'étape 3, puis refais l'exercice ci-dessus pour vérifier.

**Limite connue** `[HYPOTHÈSE : renvoi reporté, procédure manuelle dans le README]` : la copie a au plus un jour de retard. Un Appareil qui a envoyé une Version après la copie voit la Tête du Service reculer, et le Démon récupère alors l'ancienne Version : la Version plus récente n'est pas perdue, le Démon la range d'abord dans son coffre local (`vault/`, INV-7), mais rien ne la renvoie seul au Service. La détection de ce recul et le renvoi automatique touchent le moteur de synchro (INV-3) et le protocole : ils sont reportés à une suite de l'epic. En attendant, après une remise en route depuis une copie, rejoue d'abord chaque jeu concerné sur l'Appareil qui a la partie la plus récente, ou récupère la Version depuis son coffre.

## Hypothèses à confirmer

- `[HYPOTHÈSE : trois essais pour envoyer une image vers GHCR]`
- `[HYPOTHÈSE : après un contrôle public en échec, la version en place n'est pas retirée ; des fichiers différents sous la version déjà publiée sont refusés]`
- `[HYPOTHÈSE : le workflow de publication et de déploiement automatique, ce runbook et le runner auto-hébergé sont ajoutés au périmètre de la story à la demande de l'orchestrateur (« que tout marche tout seul »)]`
- `[HYPOTHÈSE : le déploiement suit la CI verte (workflow_run de ci) plutôt que chaque push, pour ne jamais déployer un commit rouge]`
- `[HYPOTHÈSE : CrowdSec agit au niveau de l'entrypoint de Traefik, comme pour TranscriptMax ; un middleware par routeur reste possible par la variable facultative SYNCSAVE_TRAEFIK_MIDDLEWARES]`
- `[HYPOTHÈSE : la redirection HTTP vers HTTPS est globale dans le Traefik de roketlab ; le workflow la contrôle sans la configurer]`
- `[HYPOTHÈSE : SYNCSAVE_TRUSTED_PROXIES reçoit le sous-réseau du réseau Docker proxy, lu par docker network inspect ; il n'a pas de valeur par défaut]`. Limite connue : tout conteneur du réseau `proxy`, pas seulement Traefik, peut alors poser un `X-Forwarded-For` cru par le Service et contourner la limite d'inscriptions par adresse. Pour la fermer, donner à Traefik une adresse fixe sur `proxy` (`ipv4_address` dans sa propre stack) et ne mettre ici que cette adresse.
- `[HYPOTHÈSE : les secrets sont des fichiers de l'hôte sous /opt/syncsave/secrets (chemins absolus, Portainer ne voyant pas le dossier du dépôt)]`
- `[HYPOTHÈSE : le dépôt étant privé, l'image GHCR l'est aussi ; Portainer s'y connecte avec un jeton read:packages enregistré comme registre]`
- `[HYPOTHÈSE : en-tête HSTS d'un an sans includeSubDomains posé par Traefik sur le seul hôte syncsave]`
- `[HYPOTHÈSE : SYNCSAVE_BILLING_SANDBOX vaut true par défaut en production aussi ; passer à false est un geste du fondateur, au moment de vendre]`
- `[HYPOTHÈSE : le résolveur de certificats de Traefik s'appelle le et l'entrypoint HTTPS websecure, comme pour les autres piles de roketlab]`
- `[HYPOTHÈSE : copie nocturne à 03:30 heure de Paris, rétention 7 quotidiennes, 4 hebdomadaires, 6 mensuelles ; restic check sans --read-data, la structure seulement]`
- Le scope `drive.file` a remplacé l'hypothèse du scope `drive` à la mise en place du 2026-12-13 : rclone ne voit que les fichiers qu'il a créés, ce qui suffit à restic. Limite connue : le `client_id` Google partagé de rclone, annoncé en retrait par ses journaux, reste finalement en service mais sera fortement bridé à partir du 2027-04-01 ([annonce du mainteneur, 2026-11-26](https://forum.rclone.org/t/google-drive-and-google-photos-users-action-required/54005?page=2)). Avant cette date, créer un client OAuth Google à son nom (type « Desktop app », application publiée : en mode « Testing », l'autorisation expire au bout d'une semaine, voir [rclone.org/drive](https://rclone.org/drive/#making-your-own-client-id)), le poser dans `rclone.conf` (`client_id`, `client_secret`) et refaire l'autorisation. Avec `drive.file`, rclone ne voit plus les fichiers créés sous l'ancien `client_id` : repartir alors d'un nouveau dépôt restic (`SYNCSAVE_BACKUP_REPOSITORY`) et garder l'ancien dossier le temps de la rétention.
- `[HYPOTHÈSE : syncsave-backup joint la base par le secret database-url (lisible par 65532) plutôt que par postgres-password, qui appartient à l'utilisateur 70 de Postgres]`
- `[HYPOTHÈSE : 384 Mo de mémoire pour syncsave-backup, le temps d'un pg_dump et d'un envoi restic]`
- `[HYPOTHÈSE : les erreurs internes envoyées à GlitchTip sont les journaux de niveau error du Service (réponses 500, paniques), pas les 503 attendus]`
- `[HYPOTHÈSE : le relais /v1/telemetry admet 60 évènements par heure et par adresse, répond 429 too_many_reports au-delà et 413 au-delà de 16 Kio]`
