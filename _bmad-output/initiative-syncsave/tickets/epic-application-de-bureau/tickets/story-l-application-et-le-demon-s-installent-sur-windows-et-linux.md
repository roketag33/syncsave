---
id: 1
type: story
title: "L'application et le Démon s'installent sur Windows et Linux et se mettent à jour par une distribution signée"
parent: epic-application-de-bureau
covers: [E04-REQ-23, E04-REQ-24, E04-REQ-25, E04-REQ-26, E04-REQ-27, E04-REQ-28, E04-REQ-29, E04-REQ-30, E04-REQ-31, E04-REQ-32, E04-REQ-33, E04-REQ-34, E04-REQ-35, E04-REQ-36, E04-REQ-37]
invariants: [INV-3, INV-9, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - .github/workflows/ci.yml
  - deploy/roketlab/compose.dev.yaml
  - contracts/openapi/syncsave-v1.yaml
after: [4]
refined: true
hitl: false
risk: high
---

# L'application et le Démon s'installent sur Windows et Linux et se mettent à jour par une distribution signée

## Description

Un installateur Windows et un paquet Linux posent l'application de la story 4.4 et le Démon, sans droits d'administrateur, et les font démarrer avec la session ; le Démon Linux seul est livré avec une unité systemd utilisateur pour les clients sans fenêtre (E05, E06, E08). Le Service sert le manifeste des binaires des clients, signé en Ed25519 avec une clé distincte de celle du catalogue, et le Démon le vérifie avant toute mise à jour (AD-24). C'est ce qu'attendent les stories 5.1, 6.1 et 8.1. Personne n'intervient : la CI construit avec des paires de test, et l'installateur Windows reste non signé tant que l'utilisateur ne fournit pas de certificat (OQ-24).

## Requirements

- **E04-REQ-23 — Installateur Windows :** La construction doit produire un installateur Windows qui installe l'application et le Démon pour l'utilisateur, sans droits d'administrateur.
- **E04-REQ-24 — Paquet Linux :** La construction doit produire un paquet Linux amd64 de l'application et du Démon, installable sans droits d'administrateur.
- **E04-REQ-25 — Démon Linux seul :** La construction doit livrer le Démon Linux seul, avec une unité systemd utilisateur, pour les clients sans fenêtre.
- **E04-REQ-26 — Démarrage avec la session :** WHEN l'installation se termine, l'application doit démarrer avec la session de l'utilisateur.
- **E04-REQ-27 — Désinstallation sans perte :** WHEN le joueur désinstalle l'application, le désinstallateur doit garder l'état local du Démon et chaque dossier de sauvegarde.
- **E04-REQ-28 — Manifeste signé :** WHEN le fondateur publie une version des clients, l'outil de publication doit signer en Ed25519 le manifeste des binaires.
- **E04-REQ-29 — Clé distincte :** L'outil de publication doit refuser de signer le manifeste avec la clé du catalogue.
- **E04-REQ-30 — Publication par le Service :** Le Service doit servir sans authentification le dernier manifeste signé et les binaires qu'il nomme.
- **E04-REQ-31 — Vérification avant mise à jour :** WHEN le Démon trouve une version plus récente, il doit vérifier la signature du manifeste et l'empreinte de chaque binaire avant de l'installer.
- **E04-REQ-32 — Mise à jour refusée :** IF une signature ou une empreinte diffère, THEN le Démon doit refuser la mise à jour, garder la version en place et signaler l'échec.
- **E04-REQ-33 — Pas de retour en arrière :** IF le manifeste annonce une version antérieure à la version installée, THEN le Démon doit refuser la mise à jour.
- **E04-REQ-34 — Sans clé de production :** IF aucune clé publique de distribution de production n'est embarquée, THEN le Démon doit refuser toute mise à jour distante.
- **E04-REQ-35 — Clés embarquées :** La construction des clients doit embarquer les clés publiques du catalogue, de la licence et de la distribution lues dans le dépôt.
- **E04-REQ-36 — Mise à jour sans perte :** WHILE un envoi ou une écriture de Sauvegarde est en cours, le Démon ne doit installer aucune mise à jour.
- **E04-REQ-37 — Signature Windows facultative :** WHERE un certificat de signature de code est fourni à la CI, la construction doit signer l'installateur Windows.

Critères propres à la story :

- Le Démon doit garder `CGO_ENABLED=0` et ses cibles d'AD-02 ; la coque, elle, se construit dans son propre job, sans toucher aux compilations Go existantes.
- Les fichiers d'empaquetage doivent vivre dans `packaging/windows/` et `packaging/linux/` (section Monorepo).
- La route du manifeste et des binaires doit figurer dans `contracts/openapi/syncsave-v1.yaml`, et la vérification du Démon s'exposer par l'API locale et une sous-commande (`syncsave update check`, `syncsave update apply`), décrites dans `contracts/localapi/localapi-v1.yaml` (AD-03).
- Le format du manifeste (version, cible, nom, taille, empreinte SHA-256 de chaque binaire, signature) doit être décrit dans `contracts/distribution/manifest.md`.
- Un refus de mise à jour doit apparaître comme un échec dans Problèmes (E04-REQ-12), avec un `code` stable, jamais un chemin ni une clé.
- La vérification de la signature ne doit dépendre d'aucune heure d'Appareil ; seule la version du manifeste ordonne les versions (INV-16).

## Invariants & Boundaries

- Binding invariants : `INV-3` (une mise à jour ou une désinstallation ne remplace aucune Version locale non envoyée), `INV-9` (refus de mise à jour signalé), `INV-16` (aucune heure d'Appareil pour juger une version).
- Must not change : la compilation croisée du job `go` (`./cmd/syncsave` pour linux/amd64 et windows/amd64, `./cmd/syncsave-server`) ; l'image du Service et `compose.dev.yaml` restent valides (`docker compose ... config -q`) ; le catalogue garde sa propre clé (AD-09).
- Hors de cette story : signature de code Windows payante et identité de l'éditeur (utilisateur, OQ-24, OQ-31) ; paquets ARM des consoles (E06) ; installation sur SteamOS en mode Jeu (E05) ; publication réelle d'une version de production, geste du fondateur.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-23 | job de construction Windows | un installateur par utilisateur, qui contient l'application et le Démon | GitHub Actions, `windows-latest` |
| E04-REQ-24, E04-REQ-25 | job de construction Linux | une AppImage amd64 ; un Démon seul et son unité systemd utilisateur | GitHub Actions, `ubuntu-24.04` |
| E04-REQ-26 | installation sur le runner Windows en mode silencieux | entrée de démarrage avec la session créée pour l'utilisateur | test d'installation dans la CI ; contrôle manuel différé sur un Windows réel |
| E04-REQ-27 | désinstallation après une synchro simulée | état local du Démon et dossiers de sauvegarde toujours présents | test d'installation dans la CI |
| E04-REQ-28, E04-REQ-29 | outil de publication avec la paire de test, puis avec la clé du catalogue | manifeste signé ; refus avec la clé du catalogue | test unitaire de l'outil |
| E04-REQ-30 | requête sans jeton sur la route du manifeste du Service de test | manifeste et binaires servis | test d'intégration contre le Postgres embarqué |
| E04-REQ-31 | `syncsave update check` face à un manifeste valide plus récent | version proposée, signature et empreintes vérifiées | test d'intégration |
| E04-REQ-32 | manifeste à signature fausse, puis binaire modifié d'un octet | mise à jour refusée, version en place intacte, échec avec `code` stable | test négatif |
| E04-REQ-33 | manifeste valide d'une version antérieure | mise à jour refusée | test négatif |
| E04-REQ-34 | Démon construit sans clé de production | aucune mise à jour distante tentée | test unitaire |
| E04-REQ-35 | binaire construit avec les clés de test | les trois clés publiques lues dans le dépôt et présentes dans le binaire | test de construction |
| E04-REQ-36 | mise à jour demandée pendant un envoi simulé | installation différée jusqu'à la fin de l'envoi | test unitaire du Démon |
| E04-REQ-37 | construction sans le secret du certificat, puis avec un certificat de test auto-signé | installateur non signé, puis signé ; aucun échec du job sans le secret | GitHub Actions |

Verify: Dans GitHub Actions, les jobs construisent l'installateur Windows et l'AppImage Linux ; avec une paire de test, un manifeste valide est accepté par le Démon, un manifeste falsifié, un binaire modifié et une version antérieure sont refusés, la version en place restant intacte. Contrôles manuels différés : installation, démarrage avec la session et désinstallation sur un Windows et un Linux réels ; signature de l'installateur Windows avant la bêta publique.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-02, AD-09, AD-16, AD-24 ; Monorepo ; Déploiement sur roketlab)
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, sections Produit et vente (OQ-24) ; Le 2026-12-08 : la V1 sans l'utilisateur
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#surfaces-et-plateformes
- contract — contracts/openapi/syncsave-v1.yaml ; contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-24 et OQ-11 : signer l'installateur Windows ou non ; télémétrie anonyme retenue ou non. » résolue : pas de signature au prototype, signer avant la bêta publique avec le moyen le moins cher auquel l'utilisateur est éligible ; télémétrie anonyme désactivée par défaut, activée seulement par accord explicite.
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Redécoupée : 4.1 garde son id et porte l'installation et la distribution signée, que E05, E06 et E08 attendent ; la mise en route et la première synchro passent à la story 5. Plus d'attente sur 7.1 ni 3.4.
- Assumption: Installateur NSIS par utilisateur produit par Tauri, et AppImage sous Linux, installables sans droits d'administrateur, y compris en mode Bureau du Steam Deck. `[HYPOTHÈSE]`
- Assumption: Outil de publication des clients en commande du fondateur dans `cmd/` (par exemple `cmd/release-tool`, avec `keygen` et `sign`) ; la clé privée reste sur son poste, comme celle du catalogue (AD-09). `[HYPOTHÈSE]`
- Assumption: Le Service sert manifeste et binaires depuis un volume Docker monté en lecture seule, sous une route publique de `/v1`. `[HYPOTHÈSE]`
- Assumption: Clés publiques embarquées : fichiers du dépôt lus à la construction ; la CI utilise des paires de test générées par les tests ; la paire de licence vient de E07 (7.2). `[HYPOTHÈSE]`
- Assumption: La mise à jour de l'application elle-même passe par le Démon, qui vérifie le manifeste puis lance l'installateur vérifié ; le module de mise à jour propre à Tauri n'est pas utilisé, pour garder une seule clé et une seule vérification (AD-24). `[HYPOTHÈSE]`
- Open question: Identité de l'éditeur dans les métadonnées de l'installateur et du certificat (OQ-31). (utilisateur ; un emplacement marqué en attendant, ne bloque pas)
- Contrôle en plus (risque élevé) : un manifeste rejoué d'une version déjà installée ne doit déclencher aucune installation.
