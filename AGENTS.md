<!-- bmad:context -->
<!-- Vérifié le 2026-12-07 sur c57808b. Géré par bmad-project-context : tout ce qui est écrit entre ces marqueurs est remplacé au prochain refresh. Gardez hors des marqueurs ce que vous voulez conserver. -->

## SyncSave

Synchronisation des seules sauvegardes de jeux émulés et recompilés entre les appareils d'un joueur (PC, Steam Deck, consoles portables Linux, puis Android), avec un service auto-hébergé. Un seul module Go (`go.mod`) porte le Cœur, le Démon (`cmd/syncsave`) et le Service (`cmd/syncsave-server`) ; Postgres pour les métadonnées, versions rangées par le pilote fichiers de `BlobStore` sur un volume Docker, sans MinIO (AD-12, AD-18) ; TypeScript reste décidé pour les interfaces, pas encore en place. La planification BMad vit dans `_bmad-output/initiative-syncsave/`, initiative active `initiative-syncsave` ; les décisions déléguées du 2026-12-07 sont dans `decisions-deleguees-2026-12-07.md`.

## Politique

- Écrire les documents en français et parler français à l'utilisateur.
- Marquer `[HYPOTHÈSE : …]` toute décision prise à la place de l'utilisateur et la lui soumettre en question ouverte ; ne jamais inventer de réponse aux questions qui lui reviennent (`NOTES-REPRISE.md` §4, questions OQ du PRD).
- Ne pas reposer en question les décisions de `NOTES-REPRISE.md` §3 : ce sont des exigences.
- Lancer chaque spécialiste BMad en headless, un par sous-agent neuf, avec un budget de temps et une revue légère ; donner à l'utilisateur des points d'étape courts.
- Commiter et pousser sur `main` après chaque phase, avec une ligne `Co-Authored-By` à la fin du message de commit.
- Garde-fous produit, à ne jamais enfreindre ; le texte qui fait foi est la section Invariants du PRD (INV-1 à INV-20) :
  - ne synchroniser que des sauvegardes en jeu ; exclure toute ROM, tout BIOS, toute clé et tout firmware (INV-1, INV-2) ;
  - ne jamais remplacer une version locale non envoyée (INV-3) ; en cas de conflit, garder les deux versions et laisser le joueur choisir (INV-4, INV-5) ;
  - décider sur l'empreinte du contenu, jamais sur l'horloge ni la date de modification d'un appareil (INV-6, INV-16) ;
  - faire tourner le service en conteneurs Docker sur roketlab, le serveur de l'utilisateur, sans cloud tiers ; la recommandation Cloudflare de la recherche technique est écartée (INV-10).

## Où sont les choses

Dans `_bmad-output/initiative-syncsave/` :

- ticket d'initiative : `initiative-syncsave.md` ; epics et stories : `tickets/` ;
- périmètre, invariants, questions ouvertes : `prd-syncsave/prd-syncsave.md` ;
- décisions d'architecture (AD-01 à AD-26) et contrats : `arch-spine-syncsave/arch-spine-syncsave.md` ; placer le nouveau code aux emplacements de sa section Monorepo ;
- UX : `ux-system-syncsave/EXPERIENCE.md` et `ux-system-syncsave/DESIGN.md`.

Android : façade Go `mobile/`, application `apps/android/app`, pilote SAF `apps/android/saf` et ses essais, vérifiés par `.github/workflows/android.yml` (`gh workflow run android --ref BRANCHE`, avec `-f emulators='[]'` pour sauter les essais SAF et `-f app_tests='PlayTest'` pour n'en jouer que certains), à part de la CI. L'APK à installer à la main est l'artefact `syncsave-android-debug` ; sa clé `apps/android/keys/` est publique et ne signe que `.debug` et `.e2e`. La version à publier (`app.syncsave`) est construite sans signature par la CI (`packaging/android/build.sh`) et signée par `release.yml` seul (`packaging/android/sign.sh`) ; la clé, que l'utilisateur crée avec `packaging/android/create-key.sh`, n'entre jamais dans le dépôt.

Mac : moteur `*_darwin.go`, mise à jour `internal/client/macapp`, paquet `packaging/macos/`, essais `packaging/updatetest/darwin_test.go`. Tout tourne dans `.github/workflows/mac.yml`, appelé par `ci.yml`, sur Apple Silicon et Intel ; l'image à installer à la main est l'artefact `package-macos`. Sur un autre système, contrôler avec `GOOS=darwin go vet ./...`. Un émulateur de plus sur Mac : chemin et nom du processus pris dans son code source, et notés au registre (section « Le 2027-01-01 : le Mac »).

Contrats d'API et de format : `contracts/` ; déploiement roketlab (Compose, Dockerfile, `.env.example`) : `deploy/roketlab/`.

## Lancer et vérifier

- Vérifier comme la CI (`.github/workflows/ci.yml`) : `gofmt -l .` vide, `go vet ./...` puis `GOOS=windows go vet ./...` et `GOOS=darwin go vet ./...`, `go mod verify`, `go mod tidy -diff`, `go test -count=1 ./...`, puis avec `CGO_ENABLED=0` : `go build ./...` et les compilations de `./cmd/syncsave-server` (linux/amd64) et `./cmd/syncsave` (linux/amd64 et windows/amd64).
- Contrôler Compose avec `docker compose --env-file deploy/roketlab/.env.example -f deploy/roketlab/compose.dev.yaml config -q`.
- Lancer `go test` sans démarrer Docker : les tests d'intégration démarrent un Postgres embarqué par binaire de test (`internal/server/pgtest`, branché depuis `TestMain`).
- Lancer les scripts BMad avec `uv run _bmad/scripts/<script>.py`, jamais avec `python` seul : ils déclarent Python ≥ 3.11 et leurs dépendances en en-tête PEP 723.
- Sur un nouveau poste, recréer `_bmad/custom/config.user.toml`, ignoré par git, avec `active_initiative = "initiative-syncsave"` sous `[core]` : BMad y lit l'initiative active.

## Conventions qui s'écartent des défauts

- Écrire le code, les identifiants et les commentaires en anglais, malgré des documents en français ; les autres conventions de code (identifiants, dates posées par le Service, erreurs, journaux) sont fixées dans l'arch-spine, section Conventions de cohérence.

## Pièges connus

- Le brief dit le modèle économique « validé par l'utilisateur » : c'est trop fort ; lire « direction acceptée, prix à tester », les prix restent reportés (`NOTES-REPRISE.md` §3).
- Sur le PC Windows actuel de l'utilisateur (propre à ce poste, pas au projet), une règle Defender ASR gérée par son informatique bloque tout exécutable fraîchement compilé, binaires de `go test` compris : n'y lancer que `gofmt`, `go vet`, `go build`, `go mod tidy -diff`, laisser les tests à la CI après un push, et ne jamais contourner la règle.
- Ne pas exiger un code précis pour la redirection de `/v1` vers `/v1/` : Go 1.27 répond 307, pas 301 ; tester un 3xx et l'en-tête `Location`.
- Dans un test qui simule un autre `GOOS`, ne pas juger un chemin avec `filepath.IsAbs`, qui suit l'hôte ; utiliser la règle du système simulé (`path.IsAbs` pour POSIX).
- Écrire les `pattern` des schémas JSON (compilés par `santhosh-tekuri/jsonschema`) en regex Go RE2 : pas de lookahead ni de backreference.
- Ne pas écrire de texte qui contient des `\` (chemins Windows, JSON, regex) par un heredoc du shell, qui peut les avaler : une fixture JSON de la story 2.2 a ainsi perdu ses échappements ; passer par un outil d'édition de fichier.
- Ne pas taper dans du code Go l'échappement Unicode d'un caractère invisible (barre oblique inverse, `u`, quatre chiffres hexadécimaux) par l'outil Edit ou Write : il peut arriver dans le fichier comme le vrai caractère, invisible ou refusé par gofmt (BOM), comme dans un test de la revue 7.1 ; construire ces caractères par `string(rune(0x200B))`.
- Quand un contrat change, régénérer aussi le client de bureau (`npm run generate` dans `apps/desktop`) : son schéma résout `localapi-v1.yaml` et les références vers `syncsave-v1.yaml`, et le job `desktop` de la CI échoue si le client commité diffère.

<!-- /bmad:context -->
