---
title: 'Le fondateur publie une version signée sans son PC'
type: feature
ticket: '8'
created: '2026-12-22'
status: built
baseline_revision: 'c6e2b6ed35b12aeff7923ff8d9f039d333351397'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - AGENTS.md
  - _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/tickets/story-le-fondateur-publie-une-version-signee-sans-son-pc.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - contracts/distribution/manifest.md
  - .github/workflows/ci.yml
  - .github/workflows/deploy.yml
  - deploy/roketlab/README.md
warnings: [oversized]
deferred:
  - summary: >-
      Les binaires publiés sont construits sans Cargo.lock commité : les crates Rust se résolvent à neuf à chaque CI.
    evidence: |-
      apps/desktop/src-tauri/Cargo.lock n'est pas dans le dépôt ; la question est ouverte à l'utilisateur dans NOTES-REPRISE.md. Une crate compromise entrerait dans une version signée sans qu'un commit la montre. Le job desktop publie le fichier en artefact cargo-lock, prêt à commiter.
    location: >-
      apps/desktop/src-tauri/Cargo.toml
    severity: medium
  - summary: >-
      Une application AppImage relancée après un plantage retrouve l'ancien Démon, resté seul.
    evidence: |-
      Si l'application est tuée sans passer par Quitter, son Démon survit ; l'application suivante le trouve par la sonde (daemon.rs, reach) et le garde, même d'une version plus ancienne, jusqu'à la fin de la session. Aucune sauvegarde n'est en jeu. Comportement antérieur à cette story.
    location: >-
      apps/desktop/src-tauri/src/daemon.rs
    severity: low
  - summary: >-
      Qui prendrait le contrôle du runner de roketlab pourrait encore empoisonner un cache de GitHub Actions lu par les jobs d'essai de main.
    evidence: |-
      Un job sur main, celui de roketlab compris, peut écrire un cache de la branche. Les fichiers publiés n'en lisent plus aucun d'objets compilés (compiled-cache: false) ; les jobs d'essai en lisent encore, donc un essai pourrait mentir, pas un fichier publié. Fermer tout à fait demanderait de retirer ce runner ou d'essayer sans cache.
    location: >-
      .github/actions/desktop-setup/action.yml
    severity: low
---

<intent-contract>

## Intent

**Traces:** E04-REQ-125 à E04-REQ-155 ; INV-3, INV-10, INV-12, INV-16

**Problem:** Aucun paquet de la CI n'est publiable (versions divergentes, plugin Decky et Démon seul sans adresse, clés jetées), et rien ne publie une version signée. Le programme de mise à jour de la première version sera figé chez les joueurs sans avoir jamais été essayé en vrai.

**Approach:** Une version et une adresse dans tous les paquets, un essai réel N vers N+1 à chaque CI, puis un workflow manuel qui reprend les artefacts de la CI verte, signe dans un environnement GitHub protégé, pose les fichiers sur roketlab par un conteneur ponctuel, contrôle la version publique et étiquette le commit.

## Boundaries & Constraints

**Always:** INV-3 (une mise à jour ne touche aucune sauvegarde), INV-10 (distribution par roketlab), INV-12 (conteneur borné), INV-16 (la version seule ordonne). Tout refus possible se décide avant la demande d'approbation. La clé n'atteint qu'une étape d'un job.

**Never:** créer une clé réelle, toucher aux secrets, aux environnements ou à roketlab ; lancer release.yml ; monter les versions en écriture dans le Service ; publier un paquet d'une demande de fusion ; la page de téléchargement et le genre decky du lecteur (4.7).

## I/O & Edge-Case Matrix

| ID | Input / State | Expected Output / Behavior | Essai |
|----|--------------|---------------------------|-------|
| E04-REQ-125, 126 | liste à une clé, à deux clés, vide | clés exactes, sinon clé de test | jobs de paquets ; job release-scripts |
| E04-REQ-127, 128 | une version différente dans un fichier ou un paquet | échec | version.mjs --test ; release-files |
| E04-REQ-129 | Démon de chaque paquet, sans réglage | adresse du Service connue ; autre adresse refusée | check-daemon.sh ; console_test.go |
| E04-REQ-130, 131 | CI de main | cinq fichiers versionnés, un artefact | release-files |
| E04-REQ-132 à 134 | N installée, N+1 signée | processus relancés en N+1, état et sauvegarde intacts | packaging/updatetest |
| E04-REQ-135 | un octet du manifeste, puis du binaire | refus avec code, binaires identiques | packaging/updatetest |
| E04-REQ-136 à 139, 151 | release.yml | lancement manuel seul, environnement et clé dans le seul job sign | release_test.go |
| E04-REQ-140 à 142 | CI verte, rouge, absente, étrangère ; mauvaise version | artefacts repris, ou échec avant l'approbation | test_release.py (CiRun) |
| E04-REQ-143, 150 | version plus ancienne, égale, plus récente | refus, reprise, remplacement | test_release.py (Published) ; test-release.sh |
| E04-REQ-144 | clé absente du dépôt | rien de signé ne reste | test-release.sh |
| E04-REQ-145, 152 | création du conteneur, échec à chaque étape | ni réseau ni clé, limites, toujours supprimé | test_release.py (Portainer) |
| E04-REQ-146 | pose coupée à chaque commande | N ou N+1 entière, puis reprise | test-release.sh |
| E04-REQ-147 à 149 | version servie, abîmée, falsifiée | étiquette, ou échec sans étiquette | test_release.py (PublicCheck, Tag) |
| E04-REQ-153 | deux, puis trois échecs d'envoi | succès, échec | test_release.py (PushImage) |

</intent-contract>

## Code Map

- `packaging/version.mjs` -- la version unique et son contrôle
- `packaging/build-daemon.sh`, `packaging/check-daemon.sh`, `packaging/keys/ci-keys.sh` -- un seul chemin de construction et de contrôle d'un Démon
- `packaging/release-files.sh` -- les cinq fichiers et `files.txt`
- `packaging/updatetest/` -- l'essai réel de mise à jour (étiquette de compilation `updatetest`)
- `.github/actions/desktop-setup/` -- outils et caches communs aux jobs de paquets et d'essai
- `.github/workflows/release.yml`, `.github/scripts/` -- la publication et ses essais
- `deploy/roketlab/release/` -- image et pose des fichiers signés, essai Docker

## Tasks & Acceptance

**Execution:**
- [x] `.github/workflows/ci.yml` -- paquets publiables, essai de mise à jour, essais des scripts
- [x] `packaging/**` -- version, construction, contrôle, essai réel
- [x] `.github/workflows/release.yml`, `.github/scripts/**`, `deploy/roketlab/release/**` -- chaîne de publication
- [x] `.github/workflows/deploy.yml` -- envoi des images retenté
- [x] `apps/desktop/src-tauri/src/appimage.rs`, `cmd/syncsave/account.go` -- défauts du client trouvés
- [x] `contracts/**`, `deploy/roketlab/README.md` -- contrats et runbook

## Implementation Notes

- La décision sur la clé est arrivée pendant la construction : environnement GitHub protégé, pas roketlab. L'action `keys` a disparu, l'image du conteneur ne porte que des fichiers publics déjà signés, référencée par son empreinte.
- Défaut du client corrigé : après la mise à jour d'une AppImage, l'application et son Démon continuaient en version N alors que l'écran annonçait le redémarrage de la synchro. L'application surveille maintenant son fichier et se relance (`appimage.rs`), Démon compris.
- Défaut du client corrigé : `syncsave account start` et `join` exigeaient `--server` même dans un Démon qui connaît son Service.
- Défaut des paquets corrigé : le Démon du plugin Decky, le Démon seul et le paquet muOS n'avaient ni version ni adresse ; créer un compte depuis le Deck échouait avec `invalid_server_url`.
- L'image `syncsave-release` est construite par `release.yml`, avec les fichiers d'une version, et non par `deploy.yml` comme le supposait la story.
- Le contrôle public et la comparaison avec la version publiée tournent sur le runner de roketlab : CrowdSec peut refuser les adresses de GitHub.
- Le genre `decky` (4.7) est signé et essayé depuis la fusion de la 4.7 dans cette branche ; le repli des essais sans ce genre a été retiré.

## Plan Change Log

## Review Triage Log

### 2026-12-22 — Review pass
- verdicts: 8 findings — high 1, medium 3, low 3, false 1, maybe-false 0
- Revue menée dans la session de construction, sans sous-agent, à la demande de l'orchestrateur.
- findings:
  - `[high]` `[patch]` Un job tourné sur roketlab avant la signature pouvait remplacer, par le jeton d'exécution du runner, l'artefact qui porte `release-tool` ou les fichiers à signer, et donc lire la clé — corrigé : le job `check` donne les empreintes par ses sorties, que le job `sign` contrôle juste avant la signature ; un test l'exige.
  - `[medium]` `[patch]` Les paquets publiés étaient compilés à partir d'objets Go et Rust gardés en cache, qu'un job de roketlab sur `main` peut écrire — corrigé : aucun cache d'objets compilés pour un fichier publié ; la CI n'y perd pas de temps.
  - `[medium]` `[patch]` AppImage : après l'installation, l'ancien Démon continuait et la mise à jour restait proposée — corrigé par `appimage.rs`, constaté par l'essai réel.
  - `[medium]` `[defer]` Aucun Cargo.lock commité — question déjà ouverte à l'utilisateur ; reportée, artefact `cargo-lock` prêt.
  - `[low]` `[patch]` Portainer ne liste ses registres par `/api/registries` qu'à un administrateur — corrigé : repli sur la liste de l'environnement.
  - `[low]` `[defer]` Démon orphelin après un plantage de l'application AppImage — antérieur, reporté.
  - `[low]` `[defer]` Cache empoisonné lu par les jobs d'essai — reporté.
  - `[false]` `[reject]` Une entrée du workflow pourrait injecter une commande — la version ne passe que par l'environnement, est comparée à `X.Y.Z` avant tout affichage, et un test refuse toute expression dans un script.

## Verification

**Commands:**
- `gh workflow run ci -R roketag33/syncsave --ref story-4.8` -- tous les jobs verts
- `node packaging/version.mjs --test` -- chaque divergence refusée

## Auto Run Result

Status: built

- **Résumé :** paquets de la CI publiables (une version, une adresse, les clés de production), essai réel de N vers N+1 sur NSIS, AppImage et Démon seul, publication manuelle signée dans un environnement GitHub protégé et posée sur roketlab par un conteneur ponctuel.
- **Fichiers :** voir Code Map ; `contracts/distribution/manifest.md`, `contracts/catalog/signed-catalog.md` et le runbook disent où vivent les clés et le risque accepté.
- **Revue :** 4 corrections (1 haute, 2 moyennes, 1 basse), 3 constats reportés, 1 rejeté.
- **Seconde revue conseillée :** oui ; risque nommé : `release.yml` n'a jamais tourné en vrai. L'enchaînement des jobs, l'approbation, le tirage de l'image par Portainer et le contrôle public ne sont essayés qu'avec de faux serveurs.
- **Vérification :** CI de la branche `story-4.8` verte, essai de mise à jour compris ; gofmt, go vet (linux, windows, étiquette updatetest), `node packaging/version.mjs --test`.
- **Risques restants :** première publication réelle à suivre de près ; mise à jour sur un vrai PC, Steam Deck ou console non constatée.
