---
title: 'Story 2.4 : copie nocturne restic vers Google Drive, sondes internes, GlitchTip et relais des rapports'
type: feature
ticket: '4'
created: '2026-12-12'
status: built
baseline_revision: '14dbf47429790f49498e934983d18cc50f77cde5'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - AGENTS.md
  - deploy/roketlab/README.md
  - contracts/telemetry/events.schema.json
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E02-REQ-57, E02-REQ-58, E02-REQ-59, E02-REQ-60, E02-REQ-61, E02-REQ-62, E02-REQ-63, E02-REQ-64, E02-REQ-65 ; INV-10, INV-11, INV-12, INV-19 ; OKR-3, OKR-4, OKR-6

**Problem:** La pile `syncsave` de roketlab n'a ni copie hors machine, ni `/readyz` ni `/metrics`, ni envoi d'erreurs à GlitchTip, ni relais `/v1/telemetry` : une perte du serveur perdrait les sauvegardes du fondateur, et les rapports consentis des clients (story 4.5) reçoivent 404.

**Approach:** Ajouter le conteneur `syncsave-backup` (image propre : `pg_dump` + restic + rclone, dépôt `rclone:gdrive:syncsave-backup` chiffré par restic, planifié chaque nuit, healthcheck d'âge 26 h, rétention, `restic init` au premier passage, exercice de restauration scripté), et dans le Service `/readyz`, `/metrics`, un rapporteur GlitchTip au DSN facultatif et le relais anonymisant des rapports consentis.

## Boundaries & Constraints

**Always:** INV-10 (tout tourne en conteneurs sur roketlab ; Google Drive ne reçoit que des données chiffrées par restic, aucun service tiers ne lit les données) ; INV-11 (aucun conteneur de stockage objet, `BlobStore` inchangé) ; INV-12 (limites : `syncsave-server` 0,40, `syncsave-postgres` 0,30, `syncsave-backup` 0,10 ; somme 0,80 ≤ 1,00, 0,20 de réserve) ; INV-19 (aucun rapport sans accord explicite, rapports anonymes, aucun chemin personnel transmis). Seul `syncsave-server` rejoint le réseau `proxy`. Le volume `syncsave-blobs` est monté en écriture dans `syncsave-server` seul et en lecture seule dans `syncsave-backup`. Le dump passe avant les blobs dans le même instantané (AD-20). Aucun secret (mot de passe restic, `rclone.conf`, DSN) dans Git : fichiers de secrets sous `SYNCSAVE_SECRETS_DIR`. Code et commentaires en anglais, documents en français.

**Never:** Aucune pile de supervision nouvelle (OQ-27). Aucun envoi des applications vers `syncsave-clients` côté clients (E03, E04 : ils passent par le relais). Aucun DSN transmis à un client. Ne pas toucher aux variables de facturation de `compose.yaml` (story 1.2 en parallèle : édits localisés). Ne pas réécrire `deploy/roketlab/README.md` : ajouter des sections. Ne pas exécuter de binaire fraîchement compilé sur ce poste (règle Defender) : ni `go test`, ni `go run`, ni docker, restic, rclone.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E02-REQ-57 | Pile de production | `compose.yaml` | services exactement `syncsave-server`, `syncsave-postgres`, `syncsave-backup`, chacun avec healthcheck ; aucun MinIO | test Go échoue en nommant le service |
| E02-REQ-58 | Montages | `compose.yaml` | `syncsave-blobs` en écriture dans `syncsave-server`, `:ro` dans `syncsave-backup`, absent ailleurs | test Go échoue |
| INV-12 | Limites | `compose.yaml` | 0,40 + 0,30 + 0,10 = 0,80 ; ≤ 1,00 | test Go échoue |
| E02-REQ-59 | Copie nocturne | dépôt restic absent puis présent | `restic init` si absent ; instantané contenant `syncsave.dump` puis `blobs/` ; `forget --prune` ; horodatage de succès écrit | échec : code ≠ 0, horodatage inchangé |
| E02-REQ-59 | Healthcheck | dernier succès il y a 27 h, ou jamais | `healthcheck.sh` sort 1 ; succès de moins de 26 h : sort 0 | — |
| E02-REQ-60 | Restauration | instantané restauré + Postgres vide | `pg_restore` réussit ; chaque Version `location='service'` retrouve son blob ; nombre de Versions et de Têtes affiché | script sort 1 en listant les blobs manquants |
| E02-REQ-62 | Sondes | requête directe sans `X-Forwarded-For` | `/healthz` 200, `/readyz` 200 si la base répond (503 sinon), `/metrics` 200 en texte Prometheus | requête portant `X-Forwarded-For` : 404 |
| E02-REQ-61 | Erreur interne, DSN configuré | panique d'un handler ou erreur 5xx journalisée | un événement arrive au DSN `syncsave-server` | envoi raté : journalisé, jamais bloquant |
| E02-REQ-65 | Aucun DSN | erreur interne provoquée | aucune requête sortante ; le Service démarre et sert | — |
| E02-REQ-63 | Démon sans accord | réglage par défaut | aucune requête vers `/v1/telemetry` | (déjà couvert : `TestNoReportWithoutTheAgreement`) |
| E02-REQ-64 | Rapport consenti avec chemin | `client_error` dont le message contient `C:\Users\alex\…` ou `/home/alex/…` | 202 ; le message envoyé à `syncsave-clients` et l'agrégat ne contiennent ni le nom ni le chemin | événement hors schéma : 400 ; sans DSN clients : 202, rien envoyé |

</intent-contract>

## Code Map

- `deploy/roketlab/compose.yaml` -- pile de production (story 1.3). Ajouter le service `syncsave-backup`, le réseau `syncsave-egress` (bridge non interne, sortie Internet pour Google), le volume `syncsave-backup-state`, les secrets `restic_password` et `rclone_conf`, `SYNCSAVE_GLITCHTIP_SERVER_DSN`/`_CLIENTS_DSN` (variables de stack facultatives) sur `syncsave-server`. Mettre à jour le commentaire d'en-tête (0,80 attribué). Ne pas toucher aux lignes `SYNCSAVE_BILLING_*`.
- `deploy/roketlab/compose_test.go` -- `TestProductionStack` : `prodCPUBudget` passe à 0,80, services attendus à trois, et nouveau contrôle des montages (E02-REQ-58) réutilisant `mount`/`readOnly`. `prodStack` gagne `Volumes []any`, `Networks`, `User`.
- `deploy/roketlab/Dockerfile` -- image du Service, modèle à suivre (pas à modifier).
- `deploy/roketlab/backup/` (nouveau, emplacement de l'arch-spine Monorepo) -- `Dockerfile`, `entrypoint.sh`, `backup.sh`, `healthcheck.sh`, `restore.sh`, `restore-check.sh`.
- `.github/workflows/deploy.yml` -- job `image` : construire et pousser `ghcr.io/roketag33/syncsave-backup:<sha>` et `:latest` comme le Service (même règle « latest seulement pour la tête de main »).
- `.github/workflows/ci.yml` -- job `docker` (ligne ~161) : ajouter `docker build` de l'image de copie, `shellcheck`, et un aller-retour restic local.
- `cmd/syncsave-server/main.go` -- `serve()` (l.158) construit `web.New`, `api.New`, `rootHandler` (l.371) ; c'est là qu'on branche sondes, métriques, rapporteur et relais. `rootHandler(sync, page, webhook)` : étendre sans casser `main_test.go`.
- `internal/server/web/server.go:171` + `handlers.go:25` -- `/healthz` actuel ; `middleware.go:81` `recoverPanics` (`s.logError`) : point d'accroche des erreurs internes du site.
- `internal/server/api/` -- API `/v1` ; repérer son propre `recover`/journal d'erreurs 5xx pour y brancher le rapporteur.
- `internal/server/config/config.go` -- variables d'environnement ; ajouter `SYNCSAVE_GLITCHTIP_SERVER_DSN`, `SYNCSAVE_GLITCHTIP_CLIENTS_DSN` (vides = désactivé) avec test dans `config_test.go`.
- `internal/server/store/migrations/` -- dernière : `0013_storage_error.sql` ; ajouter `0015_telemetry.sql`. `store.Ping` existe (`store.go:47`).
- `internal/server/telemetry/` (nouveau, emplacement de l'arch-spine) -- métriques Prometheus, sondes, rapporteur GlitchTip, relais `/v1/telemetry`, nettoyage des chemins.
- `contracts/telemetry/events.schema.json` -- ajouter l'événement `client_error`. `internal/client/servicetest/telemetry.go` et `internal/client/service/telemetry.go` : faux relais et client existants, ne pas changer.
- `contracts/openapi/syncsave-v1.yaml` -- ne pas y ajouter `/v1/telemetry` (sinon régénération du client de bureau) ; le contrat du relais reste `events.schema.json`.
- Blobs : `version.BlobKey` (`internal/core/version/version.go:291`) = `syncsave/<player>/v/<2 premiers hex>/<digest>.tar.zst` ; fichiers 0600, dossiers 0700, propriétaire 65532 (`fsblob.go`). Tables `blobs(player_id, version_id, location)`, `versions(save_id, version_id, …)`, `saves(head_version_id)`.

## Tasks & Acceptance

**Execution:**
- [x] `deploy/roketlab/backup/Dockerfile` -- `FROM postgres:19.0-alpine3.24` (même `pg_dump` que le serveur) ; `apk add --no-cache restic rclone ca-certificates tzdata` (paquets signés de la distribution, base épinglée) ; copier les scripts ; créer `/state` possédé par 65532 ; `USER 65532:65532` ; `ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]` -- les blobs sont 0600 à 65532, le conteneur doit tourner sous cet uid pour les lire.
- [x] `deploy/roketlab/backup/entrypoint.sh` -- POSIX sh ; copie `RCLONE_CONFIG_SOURCE` (secret, lecture seule) vers `/tmp/rclone.conf` inscriptible (rclone y rafraîchit le jeton) ; si aucun succès de moins de 26 h, lance `backup.sh` tout de suite ; puis boucle : toutes les 60 s, si `date +%H:%M` = `BACKUP_AT` (défaut `03:30`, fuseau `TZ` défaut `Europe/Paris`) et qu'aucune copie n'a tourné ce jour, lance `backup.sh` ; une copie ratée est journalisée et retentée à la prochaine échéance, le conteneur continue.
- [x] `deploy/roketlab/backup/backup.sh` -- `set -eu` ; `PGPASSWORD` lu depuis `PGPASSWORD_FILE` ; `restic cat config` sinon `restic init` ; `pg_dump -Fc` vers `/state/work/syncsave.dump` ; un seul `restic backup --host syncsave --tag nightly` du dump puis de `/data/blobs` ; `restic forget --prune --host syncsave --tag nightly --keep-daily 7 --keep-weekly 4 --keep-monthly 6` ; `restic check` ; écrire l'epoch dans `/state/last-success` seulement si tout a réussi ; supprimer le dump local.
- [x] `deploy/roketlab/backup/healthcheck.sh` -- sort 0 si `/state/last-success` existe et a moins de `BACKUP_MAX_AGE_HOURS` (défaut 26) heures, 1 sinon (AD-21).
- [x] `deploy/roketlab/backup/restore.sh` -- `restore.sh <snapshot|latest> <dossier>` : `restic restore` dans un dossier cible vide.
- [x] `deploy/roketlab/backup/restore-check.sh` -- `restore-check.sh <dossier restauré>` avec `PG*` pointant une base vide : `pg_restore --no-owner` du dump, puis requête SQL listant les Versions dont le blob est `location='service'` et vérifie que chaque fichier `blobs/syncsave/<player>/v/<xx>/<digest>.tar.zst` existe ; affiche le nombre de Versions, de Têtes et de blobs manquants ; sort 1 s'il en manque.
- [x] `deploy/roketlab/compose.yaml` -- service `syncsave-backup` : image `ghcr.io/roketag33/syncsave-backup:${IMAGE_TAG:-latest}`, `container_name`, `restart: unless-stopped`, `user: "65532:65532"`, `read_only: true`, `tmpfs: [/tmp]`, `no-new-privileges`, env (`PGHOST=syncsave-postgres`, `PGUSER`, `PGDATABASE`, `PGPASSWORD_FILE=/run/secrets/postgres_password`, `RESTIC_REPOSITORY=${SYNCSAVE_BACKUP_REPOSITORY:-rclone:gdrive:syncsave-backup}`, `RESTIC_PASSWORD_FILE`, `RCLONE_CONFIG_SOURCE=/run/secrets/rclone_conf`, `RESTIC_CACHE_DIR=/state/cache`, `BACKUP_AT`, `TZ`), secrets `postgres_password`, `restic_password`, `rclone_conf`, volumes `syncsave-blobs:/data/blobs:ro` et `syncsave-backup-state:/state`, réseaux `syncsave-internal` et `syncsave-egress`, healthcheck `healthcheck.sh` (interval 5m, start_period 2h), `depends_on` Postgres sain, limites `cpus: "0.10"`, `memory: 384M`, logging. Sur `syncsave-server` : `SYNCSAVE_GLITCHTIP_SERVER_DSN: ${SYNCSAVE_GLITCHTIP_SERVER_DSN:-}`, idem `_CLIENTS_DSN`, et le réseau `syncsave-egress` (pour joindre GlitchTip) -- `proxy` reste réservé à `syncsave-server`.
- [x] `deploy/roketlab/compose_test.go` -- étendre `TestProductionStack` (trois services, budget 0,80, `syncsave-backup` hors `proxy`, image GHCR `syncsave-backup`) ; ajouter `TestProductionBlobMounts` (E02-REQ-58) ; ajouter `TestBackupScripts` qui lit les scripts et vérifie la présence de `restic init`, `forget --prune`, du seuil 26 et l'ordre dump avant blobs dans `backup.sh`.
- [x] `internal/server/telemetry/metrics.go` -- registre minimal sans dépendance : compteurs `syncsave_http_requests_total{handler="v1|web|webhook",code="2xx|3xx|4xx|5xx"}`, somme et nombre des durées `syncsave_http_request_duration_seconds`, `syncsave_internal_errors_total`, `syncsave_telemetry_events_total{event}`, jauges Go (`go_goroutines`, `go_memstats_heap_alloc_bytes`) ; middleware d'instrumentation ; `Handler()` au format texte Prometheus 0.0.4.
- [x] `internal/server/telemetry/probes.go` -- `Probes{Ping func(ctx) error}` : `/readyz` 200 `ok` si la base répond en 2 s, 503 sinon ; `internalOnly` : 404 si la requête porte `X-Forwarded-For`, `X-Forwarded-Host` ou `X-Real-Ip` (venue par Traefik) ; s'applique à `/readyz` et `/metrics`.
- [x] `internal/server/telemetry/glitchtip.go` -- `Reporter` sur `github.com/getsentry/sentry-go` (AD-21, version la plus récente épinglée par `go get`) : `NewReporter(dsn, release)` rend un rapporteur nul si `dsn` est vide (aucune requête, E02-REQ-65) ; `Capture(err, attrs)` non bloquant ; DSN invalide : journalisé, désactivé, le Service démarre. Deux instances : serveur et clients.
- [x] `internal/server/telemetry/scrub.go` -- `ScrubPaths(s)` remplace les chemins personnels par `<path>` : Windows (`X:\Users\…`, `X:/Users/…`, UNC `\\host\…`), POSIX (`/home/…`, `/Users/…`, `/root/…`, `/var/home/…`, `/run/media/…`, `/storage/emulated/…`, `/mnt/…`), `~/…`, et toute valeur `%USERPROFILE%` ; tronque à 2 000 caractères. Construire en test les chaînes avec antislash par des littéraux bruts Go.
- [x] `internal/server/telemetry/relay.go` -- `POST /v1/telemetry` : corps ≤ 16 Kio, sans jeton, validé contre `contracts/telemetry/events.schema.json` (embarqué, `santhosh-tekuri/jsonschema`) ; 400 `invalid_request` en Problem JSON si hors schéma ; `first_sync` rangé dans l'agrégat ; `client_error` : message passé par `ScrubPaths`, compté dans l'agrégat (code seulement), envoyé au rapporteur clients s'il existe ; répond 202 ; limite de débit par adresse en réutilisant le limiteur existant de `api` si exposé, sinon 60 événements par heure et par adresse.
- [x] `internal/server/store/migrations/0015_telemetry.sql` + `internal/server/store/telemetry.go` -- tables `telemetry_first_sync(received_on date, client text, outcome text, duration_ms bigint NULL)` et `telemetry_client_errors(received_on date, client text, code text, count bigint, PRIMARY KEY(received_on, client, code))` ; méthodes `RecordFirstSync`, `RecordClientError` (upsert) ; aucune colonne d'identifiant d'appareil ni d'adresse.
- [x] `contracts/telemetry/events.schema.json` -- ajouter `client_error` à `oneOf` : `schema` 1, `event` `client_error`, `client`, `code` (motif `^[a-z0-9_.]{1,64}$`), `message` (chaîne ≤ 2 000), `additionalProperties: false`. Mettre la description à jour (relais livré par 2.4).
- [x] `internal/server/config/config.go` (+ test) -- deux DSN facultatifs.
- [x] `cmd/syncsave-server/main.go` -- brancher : rapporteurs, `/readyz` et `/metrics` dans `rootHandler`, `POST /v1/telemetry` routé vers le relais avant `/v1/`, middleware de métriques, capture des erreurs internes (panique et réponses 5xx de `/v1` et du site) ; `Flush` du rapporteur à l'arrêt.
- [x] Tests (`internal/server/telemetry/*_test.go`, `cmd/syncsave-server/main_test.go`, `internal/server/store/telemetry_test.go` avec `pgtest`) -- une ligne de matrice au moins par test : sondes internes/externes, `/metrics` lisible, DSN absent = zéro requête vers un `httptest` piégé, DSN présent = un événement reçu par un faux GlitchTip `httptest` (transport synchrone), relais : 202, 400 hors schéma, chemin Windows et POSIX retirés avant le faux GlitchTip clients et avant l'agrégat, aucun `Authorization` exigé.
- [x] `.github/workflows/deploy.yml` -- construire et pousser `syncsave-backup` (`-f deploy/roketlab/backup/Dockerfile deploy/roketlab/backup`) avec les mêmes labels et règle `latest` ; l'attente de santé du déploiement reste sur `syncsave-server`.
- [x] `.github/workflows/ci.yml` -- job `docker` : `shellcheck` des scripts, `docker build` de l'image de copie, puis aller-retour : réseau Docker, Postgres 19 jetable avec une table et des lignes, dossier de blobs de test possédé par 65532, `backup.sh` vers `RESTIC_REPOSITORY=/repo` local, `restore.sh latest`, comparaison des blobs (`diff -r`) et `pg_restore` dans une seconde base vide ; `healthcheck.sh` doit passer après la copie et échouer sur un horodatage vieux de 27 h. Contrôle Compose de production : `docker compose -f deploy/roketlab/compose.yaml config -q` avec les variables requises.
- [x] `deploy/roketlab/README.md` -- ajouter (sans réécrire) : secrets `restic-password` et `rclone.conf` à l'étape 2 (geste unique `rclone authorize "drive"` sur le PC, coller le jeton dans un `rclone.conf` `[gdrive] type = drive scope = drive token = …`, `chown 65532`), variables de stack (DSN, `SYNCSAVE_BACKUP_*`), section « Copie nocturne » (horaire, rétention, lecture de la santé, lancer une copie à la main par `docker exec syncsave-backup backup.sh`), section « Exercice de restauration » pas à pas, et la limite connue de la restauration (renvoi des Versions perdues reporté). Mettre à jour les phrases « deux conteneurs » et la liste « Hypothèses à confirmer ».

**Acceptance Criteria:**
- E02-REQ-59: WHEN la nuit suivant le déploiement passe, the system shall laisser un instantané restic chiffré contenant `syncsave.dump` et le contenu de `syncsave-blobs` dans `rclone:gdrive:syncsave-backup`.
- E02-REQ-60: WHEN le fondateur suit l'exercice de restauration du README sur une base vide, the system shall afficher les Versions de la veille, leurs Têtes et zéro blob manquant.
- E02-REQ-61: WHEN une erreur interne survient AND `SYNCSAVE_GLITCHTIP_SERVER_DSN` est configuré, the system shall envoyer un événement au projet `syncsave-server`.
- INV-10: the system shall ne joindre Google Drive qu'avec des données chiffrées par restic et ne garder aucun secret dans Git.

## Implementation Notes

Implémenté sans exécuter de binaire sur ce poste (règle Defender) : vérifié par `gofmt`, `go vet` (Linux et Windows), `go build` et les compilations croisées, `go mod tidy -diff`, `go mod verify`, `shellcheck` (par `shellcheck-py`) et une lecture YAML des trois fichiers ; les tests Go, le contrôle Compose de production et l'aller-retour restic tournent dans la CI après le push.

Hypothèses (à soumettre au fondateur) :
- `[HYPOTHÈSE : rétention 7 quotidiennes, 4 hebdomadaires, 6 mensuelles (AD-20)]`
- `[HYPOTHÈSE : copie à 03:30 Europe/Paris]`, et une copie immédiate au démarrage si aucune n'a réussi depuis 26 h.
- `[HYPOTHÈSE : scope rclone « drive » complet, jeton du client OAuth par défaut de rclone]`
- `[HYPOTHÈSE : forme de l'événement client_error : schema, event, client, code, message ≤ 2 000 caractères]`
- `[HYPOTHÈSE : 60 rapports par heure et par adresse ; au-delà 429 too_many_reports avec Retry-After ; corps de plus de 16 Kio : 413 request_too_large]`
- `[HYPOTHÈSE : restic check des métadonnées seulement chaque nuit]`
- `[HYPOTHÈSE : 384 Mo de mémoire pour syncsave-backup]`
- `[HYPOTHÈSE : syncsave-backup joint la base par le secret database-url (DATABASE_URL_FILE) et non par postgres-password, qui appartient à l'uid 70 de l'image Postgres et que 65532 ne peut pas lire]`
- `[HYPOTHÈSE : seuls les journaux de niveau error du Service (réponses 500, paniques, erreurs internes) partent vers syncsave-server ; les 503 attendus (base indisponible) n'y vont pas]`
- `[HYPOTHÈSE : /healthz passe aussi derrière le filtre des requêtes venues par Traefik, comme /readyz et /metrics]`
- `[HYPOTHÈSE : renvoi reporté, procédure manuelle dans le README]`

Risque de déploiement : `restic-password` et `rclone.conf` doivent exister dans `SYNCSAVE_SECRETS_DIR` avant le premier déploiement qui porte cette story, sinon Compose refuse la stack (le workflow revient alors au tag précédent). Le README le dit à l'étape 2 et à l'étape 3.

## Plan Change Log

- `NewReporter(dsn, release)` devient `NewReporter(ReporterOptions{DSN, Project, Release, Logger, Transport, RoundTripper})` : les tests injectent un transport synchrone et un `RoundTripper` compteur, et un DSN invalide se journalise sans fuite de la clé. Un DSN vide rend un `*Reporter` nil dont toutes les méthodes sont sans effet.
- La capture des erreurs internes passe par `telemetry.NewLogHandler`, un `slog.Handler` qui enveloppe le journal du Service : tout enregistrement de niveau error est compté (`syncsave_internal_errors_total`) et envoyé, chemins retirés, avec les seuls attributs `component`, `request_id`, `command`, `code`, `method` comme étiquettes. Les paniques et 500 de `api` et du site, déjà journalisés en error, y passent sans modifier ces paquets.
- `PGPASSWORD_FILE=/run/secrets/postgres_password` remplacé par `DATABASE_URL_FILE=/run/secrets/database_url` (voir hypothèse) ; `backup.sh` accepte les deux.
- `restore.sh` range l'instantané en `DIR/syncsave.dump` et `DIR/blobs/` (au lieu de l'arborescence brute de restic), pour que `restore-check.sh DIR` soit indépendant des chemins du conteneur.
- `tmpfs` supplémentaire `/var/lib/postgresql` sur `syncsave-backup` : l'image Postgres y déclare un `VOLUME`, qui aurait sinon créé un volume anonyme à chaque recréation.
- `Metrics.WriteTo` nommé `Write` (`go vet` réserve la signature `WriteTo` à `io.WriterTo`).
- `rootHandler(sync, page, webhook)` est gardé pour les tests existants ; `rootHandlerWith(..., serviceRoutes{Ready, Metrics, Telemetry})` porte les nouvelles routes.
- `deploy.yml` vérifie aussi que `/readyz` et `/metrics` répondent 404 depuis Internet.
- Après revue : `backup.sh` exclut les `.tmp-*` du volume des blobs, tient le code 3 de `restic backup` (instantané créé, fichier disparu pendant la lecture) pour un succès avec avertissement, et prend un verrou `flock -n` sous `/state` pour qu'une copie manuelle ne partage pas le dump de la copie nocturne ; `ScrubPaths` couvre `/media/<user>/…` et `\Users\<nom>\…` sans lecteur ; `telemetry.LogPanics` journalise en error (donc compte et envoie à GlitchTip) les paniques du relais et du webhook ; le README précise la remise en route de Postgres (variables et secrets d'abord, `pg_restore` par l'entrée standard).

## Review Triage Log

- Revue rapide (bmad-build-auto) : cinq constats corrigés par l'implémenteur — `.tmp-*` exclus et code 3 de restic tenu pour un succès avec avertissement ; verrou `flock -n` contre deux copies simultanées ; chemins `/media/<nom>` et `\\Users\\<nom>` sans lecteur retirés par `scrub.go` ; paniques du relais et du webhook journalisées vers GlitchTip (`telemetry.LogPanics`) ; README : dump amené par l'entrée standard de `docker exec -i … pg_restore`.
- Reportés : mesure d'OKR-3, OKR-4 et OKR-6 (aucun événement client encore) ; sondes `/readyz` et `/metrics` joignables par un autre conteneur du réseau `proxy` (le filtre ne regarde que `X-Forwarded-*`, écart à E02-REQ-62) ; renvoi automatique des Versions perdues après une restauration à un point plus ancien (procédure manuelle au README).
- Orchestrateur (2026-12-12) : migration renumérotée `0015_telemetry.sql`, la story 1.2 ayant pris `0014_preorder_formula.sql`.
- Revue de suivi (2026-12-13, sans Docker ni Google Drive sur ce poste ; tests et job `docker` à confirmer par la CI) :
  - Corrigé, moyen : une copie ratée n'était retentée que la nuit suivante (jour marqué avant la copie), soit 48 h sans copie pour une panne passagère de Drive. `entrypoint.sh` ne marque plus le jour qu'après une réussite, capturé avant la copie (une copie finie après minuit ne saute pas la nuit suivante), et retente toutes les `BACKUP_RETRY_MINUTES` (60) à partir de `BACKUP_AT` le même jour ; `BACKUP_AT` refuse désormais 24:00 à 29:59. CI : contrôle de l'image (rclone sur le PATH, `flock`, zone `Europe/Paris`, `pg_dump` 19) et deux essais de l'ordonnanceur (échec retenté, une seule copie réussie par jour). `[HYPOTHÈSE : nouvel essai toutes les heures le même jour plutôt que la nuit suivante]`
  - Corrigé, moyen (écart reporté par la revue rapide) : `/healthz`, `/readyz` et `/metrics` répondent aussi 404 à un pair TCP compris dans `SYNCSAVE_TRUSTED_PROXIES`, le sous-réseau du réseau `proxy` en production (`telemetry.InternalOnlyOutside`) ; le bouclage (healthcheck du conteneur) reste admis. Plus simple qu'un second port d'écoute, qui resterait joignable depuis `proxy`, un conteneur écoutant sur toutes ses interfaces. Limite : si `SYNCSAVE_TRUSTED_PROXIES` ne vaut que l'adresse fixe de Traefik, les autres conteneurs de `proxy` passent de nouveau. `[HYPOTHÈSE : le sous-réseau des proxys de confiance sert aussi à fermer les sondes]`
  - Corrigé, moyen (README) : la remise en route après perte de roketlab ne disait pas de reprendre les copies hors roketlab de `storage-key` et `licence-signing-key` ; en régénérer rend illisibles les identifiants de stockage restaurés ou invalide toutes les licences.
  - Vérifié sans changement : rafraîchissement du jeton rclone perdu au redémarrage sans effet (Google ne fait pas tourner le jeton de rafraîchissement ; client OAuth de rclone en production, pas d'expiration à 7 jours) ; `rclone` et `flock` dans l'image Alpine ; `/tmp` (tmpfs), `/state` et le cache restic inscriptibles par 65532 ; `restic init` protégé par sa propre vérification de `config` ; même image Postgres 19 pour `pg_dump` et le serveur ; passage à l'heure d'été et d'hiver sans double copie (garde « une fois par jour ») ; secrets en fichiers 0400 de 65532, jamais journalisés ni dans l'image ; consentement du Démon faux par défaut et seul envoi conditionné (`reportFirstSync`) ; Reporter nil sans DSN ; shellcheck couvre les cinq scripts.
  - Reportés, faibles : l'URL `database-url`, mot de passe compris, passe en argument de `pg_dump` (visible par `ps` de root sur l'hôte) ; `scrub.go` ne retire pas encore les chemins Android `/sdcard/…` et `/data/user/…` (Android vient plus tard) ; un mot de passe restic faux se journalise « no repository yet: restic init » avant l'échec de `restic init`, qui refuse d'écraser le dépôt.

## Auto Run Result

Status: built
followup_review_recommended: true
Tests Go, shellcheck en CI et aller-retour restic du job `docker` : à confirmer par la CI après le push (règle Defender du poste).

## Design Notes

- Planification par une boucle shell plutôt que `crond` : `crond` de busybox exige root, et le conteneur doit tourner sous 65532 pour lire les blobs 0600. L'horloge du conteneur ne sert qu'à l'horaire d'exploitation, jamais à une décision sur une sauvegarde (INV-6 intact).
- `rclone.conf` copié dans `/tmp` à chaque démarrage : rclone réécrit le jeton rafraîchi, un secret Docker est en lecture seule ; le jeton de rafraîchissement de Google reste valable.
- `syncsave-egress` : `syncsave-internal` est `internal: true`, donc sans sortie ; la copie (Google) et le Service (GlitchTip) ont besoin d'un réseau sortant, distinct de `proxy`.
- Restauration à un point plus ancien : le Démon voit alors la Tête du Service reculer (base locale inconnue du Service) et `engine.Decide` rend `Fetch`, qui réécrirait l'ancienne Version (copie gardée dans le coffre, INV-7). La détection et le renvoi touchent le moteur de synchro (INV-3) et le protocole ; ils sont reportés et notés comme suite de l'epic `[HYPOTHÈSE : renvoi reporté, procédure manuelle dans le README]`.
- Hypothèses à reporter dans les Implementation Notes : `[HYPOTHÈSE : rétention 7 quotidiennes, 4 hebdomadaires, 6 mensuelles (AD-20)]`, `[HYPOTHÈSE : copie à 03:30 Europe/Paris]`, `[HYPOTHÈSE : scope rclone « drive » complet, jeton du client OAuth par défaut de rclone]`, `[HYPOTHÈSE : forme de l'événement client_error]`, `[HYPOTHÈSE : 60 rapports par heure et par adresse]`, `[HYPOTHÈSE : restic check des métadonnées seulement chaque nuit]`, `[HYPOTHÈSE : 384 Mo de mémoire pour syncsave-backup]`.

## Verification

Ce poste bloque tout binaire fraîchement compilé (règle Defender, AGENTS.md) : n'y lancer que les commandes ci-dessous ; les tests Go et le job Docker tournent dans la CI après le push de l'orchestrateur.

**Commands:**
- `gofmt -l .` -- expected: vide
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: aucun message
- `CGO_ENABLED=0 go build ./...` -- expected: succès
- `go mod tidy -diff` -- expected: vide ; `go mod verify` -- expected: all modules verified
- `uv run --no-project --with pyyaml python -c "import yaml,sys;[yaml.safe_load(open(f)) for f in sys.argv[1:]]" deploy/roketlab/compose.yaml .github/workflows/ci.yml .github/workflows/deploy.yml` -- expected: aucune erreur
- `uv run --no-project --with shellcheck-py shellcheck deploy/roketlab/backup/*.sh` -- expected: aucun avertissement

**Manual checks (if no CLI):**
- Dans la CI : `go test -count=1 ./...` et le job `docker` (aller-retour restic) verts.
