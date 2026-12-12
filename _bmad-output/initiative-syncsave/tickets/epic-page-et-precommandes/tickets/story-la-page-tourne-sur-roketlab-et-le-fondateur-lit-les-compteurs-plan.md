---
title: 'La page tourne sur roketlab et le fondateur lit les compteurs'
type: feature
ticket: 3
created: '2026-12-12'
status: built
baseline_revision: 'b6d9d89656928699e0aed4d7e47a1dc838e8f2ef'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - AGENTS.md
warnings: [oversized]
deferred:
  - summary: >-
      SYNCSAVE_TRUSTED_PROXIES croit tout le sous-réseau du réseau partagé proxy, pas seulement Traefik.
    evidence: |-
      Tout conteneur de proxy peut poser un X-Forwarded-For cru et contourner la limite par adresse (E01-REQ-54) ; fermer demande une ipv4_address fixe pour Traefik dans sa stack, puis cette seule adresse ici.
    location: >-
      deploy/roketlab/compose.yaml
    severity: medium
---

<intent-contract>

## Intent

**Traces:** E01-REQ-25, E01-REQ-27, E01-REQ-28, E01-REQ-29, E01-REQ-30, INV-10, INV-12, OKR-1

**Problem:** Seule une pile de développement existe (`deploy/roketlab/compose.dev.yaml`) ; rien ne fait tourner le Service sur roketlab derrière Traefik, et le fondateur n'a aucune commande pour lire les inscrits d'OKR-1 par communauté, famille d'appareils et variante de titre.

**Approach:** Ajouter la commande `syncsave-server admin counters` (lecture seule de `waitlist_signups`), un Compose de production pour la stack Portainer `syncsave` (Traefik, réseau `proxy`, Postgres sur `syncsave-internal` seul, secrets en fichiers), des tests sur ce fichier, un workflow qui publie l'image sur GHCR et redéploie la stack par l'API Portainer depuis un runner auto-hébergé sur roketlab, et un runbook français des gestes uniques du fondateur.

## Boundaries & Constraints

**Always:**
- INV-10 : tout tourne en conteneurs sur roketlab ; image sur GHCR, aucun service cloud tiers à l'exécution ; aucun secret réel dans Git (fichiers sur l'hôte montés en secrets Docker, variables de stack, secrets GitHub).
- INV-12 : `syncsave-server` 0.40 cœur / 256M, `syncsave-postgres` 0.30 / 512M ; somme ≤ 0.70 ; 0.10 gardé pour `syncsave-backup` (E02) et 0.20 de réserve (AD-19).
- E01-REQ-27 : l'administration reste dans le binaire (`docker exec`) ; aucune route nouvelle ; la sonde `/healthz` (et les futures `/readyz`, `/metrics`) n'est pas routée par Traefik.
- E01-REQ-30 : Postgres sans `ports:`, seulement sur `syncsave-internal` (`internal: true`).
- Noms uniques sur le réseau partagé `proxy` : services et conteneurs `syncsave-server`, `syncsave-postgres`.
- `SYNCSAVE_TRUSTED_PROXIES` posée et obligatoire (`:?`) dans le Compose de production (revues 1.4 F5 et 7.1).

**Never:**
- Le compteur de précommandes (story 1.2, E01-REQ-26) ; `/readyz` et `/metrics` (story 2.4) ; le conteneur `syncsave-backup` (E02).
- Modifier `.github/workflows/ci.yml` ou `compose.dev.yaml` ; lancer `go test`, un binaire compilé ou `docker` sur ce poste.
- Ouvrir publiquement la page (porte 2) ou inventer des valeurs de secrets.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E01-REQ-25 | compteurs | 3 inscriptions : `essai`/a/steam_deck+windows_pc, `reddit`/b/steam_deck, sans communauté/a sans enquête | stdout : total 3, communautés 2, par communauté `essai 1`, `reddit 1`, `(none) 1` ; par famille `steam_deck 2`, `windows_pc 1`, `(no answer) 1` ; par variante `a 2`, `b 1` ; code 0 | — |
| E01-REQ-25 | base vide | aucune inscription | `signups: 0`, `communities: 0`, sections vides ; code 0 | — |
| E01-REQ-25 | argument en trop | `admin counters extra` | usage sur stderr, code 2 | — |
| E01-REQ-27 | route publique | Traefik reçoit `/healthz` | non routé (404 de Traefik) | règle `!Path` contrôlée par test |
| E01-REQ-30 | Postgres | Compose de production | aucun `ports:`, réseau `syncsave-internal` seul, `internal: true` | test du fichier |
| INV-12 | limites | Compose de production | 0.40 + 0.30 ≤ 0.70 | test du fichier |

</intent-contract>

## Code Map

- `cmd/syncsave-server/main.go` -- `usage`, `adminUsage`, switch de `admin()` (l. 402) : ajouter `counters`.
- `cmd/syncsave-server/billing.go` -- `adminStats` (l. 92) : modèle exact à suivre (config.Load, openStore, Migrate, logs sur stderr, réponse seule sur stdout).
- `cmd/syncsave-server/billing_test.go` -- `TestAdminStats` : modèle de test d'intégration (`pgtest.NewDatabase`, `t.Setenv`, `store.Open`, `CreateSignup`, `SaveSurvey`).
- `internal/server/store/store.go` -- `NewSignup`, `CreateSignup`, `SaveSurvey` ; ajouter `SignupCounters`.
- `internal/server/store/migrations/0001_waitlist.sql` -- colonnes `community` (NULL possible), `title_variant` (a|b), `survey_devices text[]` (NULL tant que l'enquête n'est pas répondue, `{}` si répondue sans appareil).
- `internal/server/web/forms.go` -- `deviceCodes` : familles d'appareils (windows_pc, linux_pc, steam_deck, linux_handheld, android_handheld, mac, other).
- `deploy/roketlab/compose.dev.yaml` -- modèle d'environnement, secrets, healthcheck, sécurité ; ne pas modifier.
- `deploy/roketlab/compose_test.go` -- `checkLimits`, `environment`, `mount` réutilisables ; ajouter les tests de production.
- `deploy/roketlab/Dockerfile` -- image construite par le workflow ; inchangée.
- `.github/workflows/ci.yml` -- workflow `ci` ; actions épinglées par tag majeur (`actions/checkout@v7`) ; inchangé.

## Tasks & Acceptance

**Execution:**
- [x] `internal/server/store/store.go` -- ajouter `SignupCounters(ctx) (SignupCounters, error)` : total, nombre de communautés distinctes non nulles, comptes par communauté, par famille d'appareils (`unnest(survey_devices)` ; une inscription sans réponse ou sans appareil compte dans une ligne « sans réponse »), par variante ; trié par clé -- E01-REQ-25.
- [x] `cmd/syncsave-server/counters.go` -- `adminCounters(args, stdout, stderr)` sur le modèle d'`adminStats`, format ci-dessous ; brancher `counters` dans `admin()` et les deux textes d'usage de `main.go` -- E01-REQ-25, E01-REQ-27.
- [x] `cmd/syncsave-server/counters_test.go` -- test d'intégration des trois premières lignes de la matrice -- E01-REQ-25.
- [x] `deploy/roketlab/compose.yaml` -- stack de production (Design Notes) -- E01-REQ-28 à 30, INV-10, INV-12.
- [x] `deploy/roketlab/compose_test.go` -- `TestProductionStack` : services et `container_name` attendus, image GHCR, somme CPU ≤ 0.70, Postgres sans ports et seulement sur le réseau interne `internal: true`, serveur sans ports, sur `proxy` (externe) et `syncsave-internal`, labels Traefik (`websecure`, `tls`, `certresolver=le`, port 8080, `traefik.docker.network=proxy`, règle avec `Host(` et `!Path(\`/healthz\`)`), `SYNCSAVE_TRUSTED_PROXIES` et `SYNCSAVE_PUBLIC_URL` posées et non vides, `SYNCSAVE_PUBLIC_URL` en https.
- [x] `.github/workflows/deploy.yml` -- jobs `image` et `deploy` (Design Notes).
- [x] `deploy/roketlab/README.md` -- runbook français : gestes uniques et Verify de la story.

**Acceptance Criteria:**
- E01-REQ-25 (OKR-1) : WHEN le fondateur lance `docker exec syncsave-server /syncsave-server admin counters`, the system shall afficher le total, le nombre de communautés et les inscrits par communauté, famille d'appareils et variante de titre.
- E01-REQ-28 : WHEN la stack Portainer `syncsave` est créée depuis `deploy/roketlab/compose.yaml` avec ses variables et secrets, the system shall démarrer `syncsave-server` et `syncsave-postgres` avec healthchecks et limites déclarées.
- E01-REQ-29 : the system shall n'exposer le Service que par un routeur Traefik `websecure` en TLS Let's Encrypt sur `${SYNCSAVE_HOST}`, sans port publié sur l'hôte.
- WHEN un commit arrive sur `main` et que `ci` réussit, the system shall publier `ghcr.io/roketag33/syncsave-server:<sha>` et `:latest`, puis, seulement si la variable de dépôt `SYNCSAVE_DEPLOY` vaut `true`, mettre à jour la stack, tester `https://syncsave.roketlab.duckdns.org/` et revenir au tag précédent en cas d'échec.

## Implementation Notes

- `SignupCounters` lit les quatre requêtes dans un seul instantané en lecture seule (`readOnlySnapshot`) ; la clé vide porte « sans communauté » et « sans appareil », traduite en `(none)` et `(no answer)` par `admin counters` ; tri par octets en Go, comptes nuls omis. Une famille compte une inscription une fois (`count(DISTINCT id)`).
- `admin counters` applique les migrations avant de lire, comme `admin stats` (modèle exact demandé) ; sur la base de production, c'est sans effet.
- Le test d'intégration ajoute un quatrième cas : enquête répondue sans appareil, comptée en `(no answer)`.
- Compose de production : réseaux et volumes avec `name:` explicite (`syncsave-internal`, `syncsave-pgdata`, `syncsave-blobs`, `syncsave-releases`) pour que le runbook et le futur `syncsave-backup` les nomment sans préfixe de projet ; `restart: unless-stopped` ; `SYNCSAVE_PUBLIC_URL` vaut `https://${SYNCSAVE_HOST:?…}`. `SYNCSAVE_BILLING_SANDBOX` garde `true` par défaut `[HYPOTHÈSE : passer à false est un geste du fondateur au moment de vendre]`.
- Workflow : avant de tester `/`, le job `deploy` attend par l'API Docker de Portainer que `syncsave-server` tourne l'image du nouveau tag et soit `healthy`, pour ne pas valider l'ancien conteneur ; `/` suit la redirection 302 vers la langue. Avertissement si le tag courant est `latest` ou le même sha (retour arrière impossible). `PORTAINER_INSECURE_TLS` facultatif pour un Portainer local à certificat autosigné. L'identifiant d'environnement Portainer vient du secret `PORTAINER_ENDPOINT_ID` ; `PORTAINER_URL`, `PORTAINER_TOKEN`, `PORTAINER_STACK_ID` sont des secrets et l'adresse publique la variable `SYNCSAVE_SERVICE_URL`, comme demandé par l'orchestrateur (correction de l'orchestrateur après l'implémentation).
- Revue : le retour arrière renvoie l'ancien fichier de stack (`GET /api/stacks/ID/file`) avec l'ancien tag, et refuse de « revenir » à `latest` ; seul le commit en tête de `main` est déployé et pousse `:latest`.
- Vérifié sur ce poste : `gofmt -l .` vide, `go vet ./...` et `GOOS=windows go vet ./...`, `CGO_ENABLED=0 go build ./...`, compilations linux/amd64 du Service et windows/amd64 du Démon, `go mod tidy -diff` vide, YAML des deux fichiers chargé par PyYAML, scripts du workflow passés à `bash -n`. `go test` et `docker compose config` sur `compose.yaml` restent à la CI ou à roketlab.

## Plan Change Log

## Review Triage Log

### 2026-12-12 — Review pass
- verdicts: 7 findings — high 0, medium 3, low 2, false 0, maybe-false 0 (plus 2 rejetés sans défaut de code)
- findings:
  - `[medium]` `[patch]` Le retour arrière renvoie le nouveau `compose.yaml` et peut « revenir » à `latest` déjà remplacé — corrigé : l'ancien fichier de stack est lu avant la mise à jour et renvoyé avec l'ancien tag ; sans tag antérieur connu, le job échoue sans prétendre revenir.
  - `[medium]` `[patch]` Deux pushes rapprochés peuvent déployer le plus ancien en dernier, et `:latest` suit le dernier build fini — corrigé : le job `deploy` ne met à jour que si le sha est la tête de `main` (`git ls-remote`), et `:latest` n'est poussé que dans ce cas.
  - `[low]` `[reject]` Le plan dit l'environnement lu dans la stack alors que le code exige `PORTAINER_ENDPOINT_ID` — défaut du seul fichier de plan : le secret est voulu par l'orchestrateur ; note d'implémentation corrigée.
  - `[low]` `[patch]` Le commentaire d'`adminCounters` dit « lecture seule » alors qu'il migre — commentaire corrigé ; le comportement suit `admin stats`.
  - `[medium]` `[reject]` CrowdSec n'est pas attaché au routeur par défaut — choix marqué `[HYPOTHÈSE]` (CrowdSec à l'entrypoint, comme TranscriptMax), imposé par la consigne ; variable facultative `SYNCSAVE_TRAEFIK_MIDDLEWARES` pour l'ajouter.
  - `[medium]` `[defer]` Le sous-réseau `proxy` entier est cru pour `X-Forwarded-For` — réel ; la correction demande une adresse fixe de Traefik dans sa propre stack, hors de ce dépôt ; limite et parade ajoutées au runbook.
  - `[low]` `[reject]` Clés vides en double dans `by_device_family` si une chaîne vide était stockée — inatteignable : le formulaire filtre les codes par `deviceCodes`, aucune chaîne vide n'entre.

### 2026-12-12 — Revue de suivi (workflow, Compose, compteurs, runbook)
- verdicts : 9 constats — high 0, medium 2, low 3, rejetés 4 ; analyse statique seulement (shellcheck des scripts extraits, PyYAML), rien lancé contre roketlab.
- constats :
  - `[medium]` `[patch]` La garde « tête de `main` » sautait le déploiement en silence quand `git ls-remote` échouait (pas de `pipefail`, `head` vide donc `current=false`, job vert) — corrigé : `set -euo pipefail` et échec explicite si la tête est illisible ; `git` ajouté aux outils vérifiés sur le runner et à l'`apt-get` du runbook (sans `git`, `actions/checkout` télécharge une archive et `ls-remote` ne peut rien lire). Même `pipefail` dans l'étape `Push` du job `image`.
  - `[medium]` `[patch]` Le runner tourne sur roketlab et contrôle le site par son nom public : si la box n'a pas de « hairpin NAT », chaque déploiement sain échoue puis revient en arrière — corrigé : variable de dépôt facultative `SYNCSAVE_CHECK_RESOLVE` (ex. `127.0.0.1`), passée à `curl --resolve` pour les ports 443 et 80 dans `answers` et dans le contrôle d'exposition ; vide, rien ne change. Contrôle ajouté au runbook (étape 6). `[HYPOTHÈSE : Traefik écoute sur 127.0.0.1:443 et :80 de roketlab (ports publiés sur toutes les interfaces), ce qui rend 127.0.0.1 utilisable comme valeur]`
  - `[low]` `[patch]` `PORTAINER_STACK_ID` et `PORTAINER_ENDPOINT_ID` en secrets : GitHub masque ces petits nombres (« 1 », « 3 ») partout dans les journaux, shas compris — corrigé : lus d'abord dans des variables de même nom, les secrets restant acceptés ; runbook passé aux variables. `[HYPOTHÈSE : ces identifiants ne sont pas secrets]`
  - `[low]` `[patch]` Défense en profondeur sur `workflow_run` : garde ajoutée `head_repository.full_name == github.repository` (la garde `event == 'push'` excluait déjà les PR de forks).
  - `[low]` `[patch]` Runbook dans le désordre : l'étape 2 demandait le jeton de l'étape 3 et l'image de l'étape 4 — la création de la clé de signature et le `chown`/`chmod` passent à l'étape 4, avec l'image `:<sha>` publiée plutôt que `:latest`.
  - `[reject]` Healthcheck dans une image distroless : il appelle `/syncsave-server healthcheck` (client HTTP Go, lit `SYNCSAVE_HTTP_ADDR`), pas `curl` ; correct.
  - `[reject]` Requêtes de `SignupCounters` : instantané `REPEATABLE READ` en lecture seule, `community` jamais vide (contrainte `^[a-z0-9_-]{1,64}$`), aucun e-mail lu ni imprimé ; tests couvrant liste vide, enquête sans appareil, argument en trop.
  - `[reject]` Appels Portainer : `GET /api/stacks/$ID`, `GET …/file` (`StackFileContent`), `PUT …?endpointId=` avec `stackFileContent`, `env` (toutes les variables gardées, `IMAGE_TAG` seul remplacé), `prune`, `pullImage` — conformes à l'approche TranscriptMax ; permissions minimales (`packages: write` sur le seul job `image`) ; job `deploy` sauté, jamais en file, sans `SYNCSAVE_DEPLOY=true` ; aucun secret affiché.
  - `[defer]` Secrets en `file:` dans une stack Portainer : Compose hors Swarm les monte en bind depuis l'hôte (droits de l'hôte, `uid`/`mode` ignorés), ce que le runbook suit ; à confirmer au premier déploiement réel que la version de Compose embarquée par Portainer ne copie pas le fichier depuis son propre conteneur (hypothèse déjà listée).

## Design Notes

**Sortie de `admin counters`** (stdout seul, une clé par ligne, sections triées, prête pour la section précommandes de la story 1.2) :
```
signups: 3
communities: 2
by_community:
  (none): 1
  essai: 1
by_device_family:
  (no answer): 1
  steam_deck: 2
by_title_variant:
  a: 2
```
Une inscription peut compter dans plusieurs familles (enquête à choix multiples) ; la somme de `by_device_family` peut donc dépasser `signups`.

**Compose de production** : `name: syncsave` ; services `syncsave-server` (image `ghcr.io/roketag33/syncsave-server:${IMAGE_TAG:-latest}`, `container_name: syncsave-server`, `read_only`, `no-new-privileges`, healthcheck `/syncsave-server healthcheck`, réseaux `proxy` + `syncsave-internal`) et `syncsave-postgres` (image et commande de `compose.dev.yaml`, `POSTGRES_PASSWORD_FILE`, réseau `syncsave-internal` seul). Volumes nommés `syncsave-pgdata`, `syncsave-blobs`, `syncsave-releases`. Secrets en fichiers sous `${SYNCSAVE_SECRETS_DIR:-/opt/syncsave/secrets}` sur l'hôte : `postgres-password`, `database-url` (lu par `SYNCSAVE_DATABASE_URL_FILE`), `licence-signing-key`, `storage-key`, `billing-api-key`, `billing-webhook-secret`. Règle Traefik : `Host(\`${SYNCSAVE_HOST}\`) && !Path(\`/healthz\`) && !Path(\`/readyz\`) && !Path(\`/metrics\`)`. Middlewares du routeur : `syncsave-headers${SYNCSAVE_TRAEFIK_MIDDLEWARES:-}` (en-têtes HSTS définis dans les labels ; la variable ajoute par exemple `,crowdsec@file`). En-tête : liste des variables de stack Portainer.

**Workflow** `deploy.yml` : déclenché par `workflow_run` du workflow `ci` (`completed`, branche `main`, événement `push`, conclusion `success`) et par `workflow_dispatch`. Job `image` (ubuntu-24.04, `packages: write`) : checkout du `head_sha`, `docker login ghcr.io` avec `GITHUB_TOKEN`, `docker build` puis `docker push` des tags `<sha>` et `latest`, sans action tierce. Job `deploy` (`runs-on: [self-hosted, linux, syncsave]`, `if: vars.SYNCSAVE_DEPLOY == 'true'`, `concurrency` sans annulation) : lit la stack (`GET /api/stacks/$ID`), garde l'`IMAGE_TAG` courant, envoie `PUT` avec le fichier `deploy/roketlab/compose.yaml`, l'environnement existant où seul `IMAGE_TAG` change, `pullImage: true`, `prune: false` ; teste `/` en boucle ; en cas d'échec, renvoie la stack avec l'ancien tag et échoue ; puis contrôle (sans retour arrière) que `/healthz` répond 404 et que `http://` redirige vers `https://`. Outils requis sur le runner : `curl`, `jq`.

**Hypothèses soumises à l'utilisateur :**
- `[HYPOTHÈSE : le workflow de publication et de déploiement automatique, le runbook et le runner auto-hébergé sont ajoutés au périmètre de la story à la demande de l'orchestrateur (« que tout marche tout seul »)]`
- `[HYPOTHÈSE : le déploiement suit la CI verte (workflow_run de ci) plutôt que chaque push, pour ne jamais déployer un commit rouge]`
- `[HYPOTHÈSE : CrowdSec agit au niveau de l'entrypoint de Traefik, comme pour TranscriptMax ; un middleware par routeur reste possible par la variable facultative SYNCSAVE_TRAEFIK_MIDDLEWARES]`
- `[HYPOTHÈSE : la redirection HTTP vers HTTPS est globale dans le Traefik de roketlab ; le workflow la contrôle sans la configurer]`
- `[HYPOTHÈSE : SYNCSAVE_TRUSTED_PROXIES reçoit le sous-réseau du réseau Docker proxy, lu par docker network inspect ; il n'a pas de valeur par défaut]`
- `[HYPOTHÈSE : les secrets sont des fichiers de l'hôte sous /opt/syncsave/secrets (chemins absolus, Portainer ne voyant pas le dossier du dépôt)]`
- `[HYPOTHÈSE : le dépôt étant privé, l'image GHCR l'est aussi ; Portainer s'y connecte avec un jeton read:packages enregistré comme registre]`
- `[HYPOTHÈSE : en-tête HSTS d'un an sans includeSubDomains posé par Traefik sur le seul hôte syncsave]`

## Verification

**Commands:**
- `gofmt -l .` -- expected: vide
- `go vet ./...` et `GOOS=windows go vet ./...` -- expected: aucun message
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `go mod tidy -diff` -- expected: vide
- `uv run --no-project --with pyyaml python -c "import yaml,sys; [yaml.safe_load(open(f, encoding='utf-8')) for f in sys.argv[1:]]" deploy/roketlab/compose.yaml .github/workflows/deploy.yml` -- expected: aucun message
- `go test -count=1 ./cmd/syncsave-server/ ./deploy/roketlab/` -- expected: vert, dans la CI seulement (règle Defender de ce poste)

**Manual checks (if no CLI):**
- Verify de la story sur roketlab après les gestes uniques du runbook (fondateur).

## Auto Run Result

Status: built

- Résumé : commande `admin counters` (inscrits par communauté, famille d'appareils, variante), stack Portainer de production `deploy/roketlab/compose.yaml`, tests du fichier, workflow `deploy.yml` (image GHCR puis mise à jour Portainer depuis un runner roketlab, avec retour arrière), runbook `deploy/roketlab/README.md`.
- Fichiers : `internal/server/store/store.go` (SignupCounters), `cmd/syncsave-server/counters.go` et `counters_test.go`, `cmd/syncsave-server/main.go` (branchement, usage), `deploy/roketlab/compose.yaml`, `deploy/roketlab/compose_test.go` (TestProductionStack), `.github/workflows/deploy.yml`, `deploy/roketlab/README.md`.
- Revue (quick) : 3 corrections (2 medium, 1 low), 1 report (proxy de confiance), 3 rejets motivés dans le journal de triage.
- Follow-up review recommended : true — deux entrées medium corrigées dans un workflow jamais exécuté (retour arrière et garde de tête de `main` sur l'API Portainer réelle).
- Vérification : `gofmt -l .` vide, `go vet ./...` et `GOOS=windows go vet ./...`, `CGO_ENABLED=0 go build ./...`, `go mod tidy -diff` vide, YAML chargé par PyYAML. Non lancés sur ce poste (règle Defender) : `go test` (CI), `docker compose config` sur `compose.yaml` (roketlab).
- Risques : requêtes SQL et workflow jamais exécutés ; hypothèses de l'infrastructure roketlab (CrowdSec à l'entrypoint, redirection HTTPS globale, résolveur `le`, secrets sous `/opt/syncsave/secrets` lus par Portainer) à confirmer au premier déploiement.
