# SyncSave sur roketlab : runbook du fondateur

Ce dossier porte deux piles :

- `compose.dev.yaml` : pile de développement, sur ton poste (voir `.env.example`) ;
- `compose.yaml` : pile de production `syncsave`, déployée comme stack Portainer sur roketlab, derrière Traefik (AD-19).

La production compte deux conteneurs : `syncsave-server` (0,40 cœur, 256 Mo) et `syncsave-postgres` (0,30 cœur, 512 Mo). Il reste 0,10 cœur pour `syncsave-backup` (E02) et 0,20 de réserve (INV-12). Aucun port n'est publié sur l'hôte : on n'entre que par Traefik, en HTTPS, sur `SYNCSAVE_HOST`. `/healthz`, `/readyz` et `/metrics` ne sont pas routés. Postgres ne vit que sur le réseau interne `syncsave-internal`.

Après chaque commit sur `main` dont la CI est verte, le workflow `.github/workflows/deploy.yml` publie l'image `ghcr.io/roketag33/syncsave-server:<sha>` et `:latest`. Si la variable de dépôt `SYNCSAVE_DEPLOY` vaut `true`, il met ensuite la stack à jour par l'API Portainer, depuis un runner auto-hébergé sur roketlab. Si la page ne répond pas, il revient au tag précédent.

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
```

La clé de signature des licences se crée avec le binaire du Service : elle vient à l'étape 4, après la publication de la première image.

Pour vendre plus tard (Polar en principal, décision du 2026-12-12), écris la clé d'API et le secret des webhooks dans `billing-api-key` et `billing-webhook-secret`, puis renseigne les variables `SYNCSAVE_BILLING_*` de la stack.

Les précommandes (story 1.2) ne s'ouvrent sur la page que si les deux produits de précommande existent chez Polar et que leurs ids sont posés : `SYNCSAVE_BILLING_PRICE_PREORDER` (licence seule) et `SYNCSAVE_BILLING_PRICE_PREORDER_HOSTED` (licence avec un an d'hébergement). Les montants affichés viennent de `SYNCSAVE_PRICE_LICENCE_PREORDER`, `SYNCSAVE_PRICE_LICENCE_LAUNCH`, `SYNCSAVE_PRICE_HOSTED_PREORDER`, `SYNCSAVE_PRICE_HOSTED_LAUNCH` et `SYNCSAVE_PRICE_HOSTED_YEARLY` (euros entiers ; vides : 9, 12, 21, 24 et 12) ; garde-les égaux, à la main, aux prix des produits chez Polar. `docker exec syncsave-server /syncsave-server admin counters` affiche ensuite les précommandes payées par formule. Aucun nouveau secret.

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
chmod 0400 ./*
```

## 5. Créer la stack `syncsave` dans Portainer

Vérifie d'abord que les six fichiers des étapes 2 et 4 existent, clé de signature comprise : `sudo ls -l /opt/syncsave/secrets`.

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
| `SYNCSAVE_SECRETS_DIR` | seulement si les secrets ne sont pas sous `/opt/syncsave/secrets` |
| `SYNCSAVE_TRAEFIK_MIDDLEWARES` | seulement si CrowdSec est un middleware de routeur (étape 1) |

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
# syncsave-server et syncsave-postgres « (healthy) », colonne des ports vide

docker inspect syncsave-postgres -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}'
# syncsave-internal seulement

docker stats --no-stream syncsave-server syncsave-postgres
# limites mémoire : 256MiB et 512MiB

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

## Remplir le volume des binaires signés

Comme en développement (`.env.example`), le volume s'appelle ici `syncsave-releases` :

```sh
docker run --rm -v syncsave-releases:/releases -v "$PWD/DIR:/src:ro" alpine \
  sh -c 'find /src -type f ! -name manifest.json -exec cp {} /releases/ \; && cp /src/manifest.json /releases/'
```

## Hypothèses à confirmer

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
