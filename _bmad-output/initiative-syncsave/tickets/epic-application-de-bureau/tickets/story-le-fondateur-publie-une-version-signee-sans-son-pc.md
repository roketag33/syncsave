---
id: 8
type: story
title: "Le fondateur publie une version signée sans son PC"
parent: epic-application-de-bureau
covers: [E04-REQ-125, E04-REQ-126, E04-REQ-127, E04-REQ-128, E04-REQ-129, E04-REQ-130, E04-REQ-131, E04-REQ-132, E04-REQ-133, E04-REQ-134, E04-REQ-135, E04-REQ-136, E04-REQ-137, E04-REQ-138, E04-REQ-139, E04-REQ-140, E04-REQ-141, E04-REQ-142, E04-REQ-143, E04-REQ-144, E04-REQ-145, E04-REQ-146, E04-REQ-147, E04-REQ-148, E04-REQ-149, E04-REQ-150, E04-REQ-151, E04-REQ-152, E04-REQ-153, E04-REQ-154, E04-REQ-155]
invariants: [INV-3, INV-10, INV-12, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - contracts/distribution/manifest.md
  - contracts/catalog/signed-catalog.md
  - .github/workflows/ci.yml
  - .github/workflows/deploy.yml
  - deploy/roketlab/README.md
  - deploy/roketlab/compose.yaml
after: []
refined: true
hitl: false
risk: high
---

# Le fondateur publie une version signée sans son PC

## Description

Le fondateur publie une version des clients depuis GitHub, sans binaire sur son PC : la CI construit et essaie les paquets, GitHub garde la clé de signature dans un environnement protégé et signe après l'approbation du fondateur, le Service de roketlab sert la version. Un essai de mise à jour de bout en bout passe avant toute publication, parce que le programme de mise à jour de la première version est figé chez les joueurs.

## Requirements

- **E04-REQ-125 — Clés du dépôt :** WHERE le dépôt liste des clés publiques de distribution, les paquets publiables de la CI doivent embarquer exactement ces clés.
- **E04-REQ-126 — Clé de test :** WHERE le dépôt ne liste aucune clé de distribution, les paquets de la CI doivent embarquer une clé de test jetée après la construction.
- **E04-REQ-127 — Version unique :** Chaque paquet publiable doit porter la version de l'application de bureau, Démon du plugin Decky et paquet muOS compris.
- **E04-REQ-128 — Version divergente :** IF un paquet publiable porte une autre version, THEN la CI doit échouer.
- **E04-REQ-129 — Adresse du Service :** Chaque Démon livré dans un paquet publiable doit connaître l'adresse publique du Service sans réglage du joueur.
- **E04-REQ-130 — Paquets en artefacts :** La CI de `main` doit garder en artefacts l'installateur Windows, l'AppImage, le Démon Linux brut, le plugin Decky et le paquet muOS.
- **E04-REQ-131 — Noms versionnés :** Chaque fichier publié doit porter sa version dans son nom.
- **E04-REQ-132 — Mise à jour Windows :** WHEN un manifeste signé annonce N+1 à une application N installée par NSIS, la CI doit constater l'application et le Démon en N+1.
- **E04-REQ-133 — Mise à jour AppImage :** WHEN un manifeste signé annonce N+1 à une AppImage N, la CI doit constater l'AppImage et son Démon en N+1.
- **E04-REQ-134 — Mise à jour du Démon seul :** WHEN un manifeste signé annonce N+1 à un Démon Linux seul installé en N, la CI doit constater ce Démon en N+1.
- **E04-REQ-135 — Mise à jour falsifiée :** IF le manifeste de l'essai est falsifié, THEN la CI doit constater le refus et la version N toujours en place.
- **E04-REQ-136 — Lancement à la main :** Le workflow de publication doit partir seulement d'un lancement manuel sur `main`.
- **E04-REQ-137 — Clés protégées :** Les clés privées de distribution et du catalogue doivent vivre dans deux environnements GitHub distincts, protégés par l'approbation du fondateur et limités à `main`.
- **E04-REQ-138 — Approbation avant signature :** Le workflow de publication doit attendre l'approbation du fondateur avant de recevoir la clé.
- **E04-REQ-139 — Approbation refusée :** IF le fondateur refuse l'approbation ou la laisse expirer, THEN rien ne doit être signé ni publié.
- **E04-REQ-140 — Artefacts de la CI verte :** WHEN le fondateur lance la publication, le workflow doit publier les artefacts de la CI verte de la tête de `main`, sans rien reconstruire.
- **E04-REQ-141 — CI absente ou rouge :** IF la CI de la tête de `main` n'est pas verte, THEN la publication doit échouer sans rien publier.
- **E04-REQ-142 — Version demandée fausse :** IF la version demandée n'est pas celle de l'application de bureau, THEN la publication doit échouer sans rien publier.
- **E04-REQ-143 — Version déjà dépassée :** IF la version demandée n'est pas plus récente que la version publiée, THEN la publication doit refuser de la remplacer.
- **E04-REQ-144 — Clé non embarquée :** IF la clé de signature n'est pas listée dans le dépôt au commit publié, THEN la publication doit échouer sans rien publier.
- **E04-REQ-145 — Signature isolée :** Le workflow doit signer dans un job à part, sur un runner hébergé par GitHub, seul à recevoir la clé, qu'il efface à la fin.
- **E04-REQ-146 — Remplacement sûr :** WHILE une version en remplace une autre, le manifeste servi doit nommer seulement des fichiers présents et complets.
- **E04-REQ-147 — Contrôle public :** WHEN la version est en place, le workflow doit contrôler par HTTPS la signature du manifeste, puis la taille et le SHA-256 de chaque fichier.
- **E04-REQ-148 — Étiquette :** WHEN le contrôle public réussit, le workflow doit poser l'étiquette Git `vX.Y.Z` sur le commit construit.
- **E04-REQ-149 — Contrôle public en échec :** IF le contrôle public échoue, THEN le workflow doit échouer sans poser d'étiquette.
- **E04-REQ-150 — Reprise :** WHEN la publication est relancée pour la version publiée avec des fichiers identiques, le workflow doit reprendre au contrôle public.
- **E04-REQ-151 — Clé jamais montrée :** La clé privée ne doit apparaître dans aucun journal, aucun artefact et aucune image.
- **E04-REQ-152 — Clé hors de roketlab :** Aucune clé privée de distribution ni du catalogue ne doit se trouver sur roketlab.
- **E04-REQ-153 — Envoi d'image retenté :** IF l'envoi d'une image vers GHCR échoue, THEN le workflow doit le retenter, trois essais sans avancer au plus, dix en tout ; un essai qui a envoyé une nouvelle couche ne compte pas (constaté le 2026-12-31). `[HYPOTHÈSE : trois et dix]`
- **E04-REQ-154 — Runbook :** Le runbook de roketlab doit décrire publier, corriger une mauvaise version, changer ou perdre une clé, et garder une copie des clés.
- **E04-REQ-155 — Scripts essayés :** La CI doit essayer les scripts du conteneur de publication avec des clés jetables.

Critères propres à la story :

- La version unique est celle de `tauri.conf.json` ; une version publiée est strictement `X.Y.Z`.
- Fichiers publiés : `desktop` Windows et Linux, `daemon` `linux-amd64` (binaire brut, pas l'archive), `decky` `linux-amd64`, `muos` `linux-arm64`. L'archive du Démon Linux avec son unité systemd reste un artefact de la CI.
- L'essai de mise à jour (E04-REQ-132 à E04-REQ-135) doit partir de paquets construits comme ceux qui sont publiés, seules la clé de test et la version changeant : la CI n'a jamais la clé de production et ne peut donc pas signer pour les paquets publiables. Le Démon essayé est inscrit auprès d'un Service local en HTTP sur l'adresse de bouclage.
- L'essai doit constater que l'état local du Démon et un dossier de sauvegarde sont inchangés après la mise à jour (INV-3).
- Le dépôt doit rester vert, tests et paquets compris, que les deux listes de clés publiques soient vides ou remplies.
- Environnements : `release` (secret `DISTRIBUTION_SIGNING_KEY`) et `catalog` (secret `CATALOG_SIGNING_KEY`), avec l'approbation de l'utilisateur et la branche `main` seule. Un geste d'exploitation les crée, hors du workflow. Tout refus possible se décide avant de demander l'approbation.
- Conteneur ponctuel sur roketlab, qui pose des fichiers déjà signés, sans clé ni réseau : image `ghcr.io/roketag33/syncsave-release`, créé par l'API de Portainer, limite de processeur prise dans la réserve de 0,20 cœur et limite de mémoire déclarée (INV-12). Le runner garde son absence de socket Docker.
- La paire de distribution et la paire du catalogue restent distinctes, et l'outil refuse toujours de signer un manifeste avec la clé du catalogue (E04-REQ-29).
- Le contrat de distribution, le contrat du catalogue signé, les commentaires du code et le runbook doivent dire où vivent désormais les clés privées, avec le risque accepté (AD-24).
- Deux publications ne doivent jamais courir en même temps, ni une publication pendant un déploiement de la pile.

## Invariants & Boundaries

- Binding invariants : `INV-3` (une mise à jour ne touche aucune sauvegarde), `INV-10` (distribution par roketlab, aucun service tiers pour le joueur), `INV-12` (conteneur borné), `INV-16` (la version seule ordonne les versions).
- Must not change : le volume des versions reste en lecture seule dans le Service ; les images et le déploiement de la pile gardent leur retour en arrière ; un Démon sans clé embarquée refuse toujours toute mise à jour (E04-REQ-34) ; un paquet d'une demande de fusion n'est jamais publiable.
- Hors de cette story : la création réelle des clés et la publication réelle, gestes d'exploitation faits après la fusion ; le premier catalogue distant ; la page de téléchargement, le genre `decky` et le lecteur du manifeste (4.7) ; Android ; la signature de code Windows (OQ-24).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-125, E04-REQ-126 | liste vide, puis liste avec une clé jetable | `syncsave update keys` de chaque paquet affiche la clé de test, puis exactement la liste du dépôt | GitHub Actions |
| E04-REQ-127, E04-REQ-128 | paquets de la CI ; puis un paquet à la version changée | même version partout ; échec du contrôle | GitHub Actions, test négatif du contrôle |
| E04-REQ-129 | Démon de chaque paquet, sans réglage | adresse de `SYNCSAVE_SERVICE_URL`, plugin Decky et muOS compris | GitHub Actions |
| E04-REQ-130, E04-REQ-131 | CI verte de `main` | cinq fichiers, chacun avec la version dans son nom | GitHub Actions |
| E04-REQ-132 | N installée par NSIS, manifeste N+1 signé par la clé de test | application relancée, application et Démon en N+1, état et sauvegarde intacts | GitHub Actions, `windows-latest` |
| E04-REQ-133, E04-REQ-134 | N installée, manifeste N+1 | fichier remplacé, processus relancé en N+1, état et sauvegarde intacts | GitHub Actions, `ubuntu-24.04` |
| E04-REQ-135 | un octet du manifeste changé, sur les trois installations | refus avec `code`, binaire N identique octet pour octet | GitHub Actions, test négatif |
| E04-REQ-136 | déclencheurs du workflow | `workflow_dispatch` seul ; une autre branche que `main` est refusée | contrôle du workflow dans la CI |
| E04-REQ-137, E04-REQ-138, E04-REQ-139 | réglages du workflow et des environnements | seul le job de signature déclare `environment: release` et lit la clé ; tout refus passe avant lui ; approbation et branche `main` exigées | contrôle du workflow dans la CI ; environnements relus par l'API de GitHub à la mise en service |
| E04-REQ-140, E04-REQ-141 | tête de `main` verte, puis rouge ou sans CI | artefacts de ce commit repris tels quels ; échec sans approbation demandée ni conteneur créé | essai des scripts avec de fausses réponses de GitHub |
| E04-REQ-142, E04-REQ-143, E04-REQ-144 | autre version ; version antérieure ; clé absente du dépôt | échec, version publiée inchangée octet pour octet | essai Docker et essai des scripts |
| E04-REQ-145 | job de signature ; demande de création envoyée à Portainer | fichier de clé effacé même après un échec ; conteneur sans réseau ni clé, limites déclarées, supprimé même après un échec | essai des scripts avec un faux Portainer |
| E04-REQ-146 | remplacement de N par N+1, coupé à chaque étape | manifeste N ou N+1 complet, chaque fichier nommé présent | essai Docker |
| E04-REQ-147, E04-REQ-148, E04-REQ-149 | version en place ; puis un fichier servi différent | étiquette sur le commit construit ; échec sans étiquette | essai des scripts avec un Service local |
| E04-REQ-150 | publication relancée, fichiers identiques, puis différents | contrôle public et étiquette ; refus | essai Docker et essai des scripts |
| E04-REQ-151, E04-REQ-155 | journaux et images des essais, clés jetables | aucun octet de clé privée ; `shellcheck` sans remarque | GitHub Actions |
| E04-REQ-152 | piles, scripts et demande de création du conteneur | aucune clé privée de distribution ni du catalogue montée, copiée ou demandée | test de la pile Compose ; essai des scripts |
| E04-REQ-153 | deux échecs d'envoi simulés, puis trois | succès au troisième ; échec du workflow | essai du script, repris par `deploy.yml` |
| E04-REQ-154 | lecture de `deploy/roketlab/README.md` | les quatre procédures et le risque accepté | revue |

Verify: Dans GitHub Actions, une version N installée passe à N+1 sur Windows (NSIS), en AppImage et en Démon seul, et un manifeste falsifié la laisse en N ; l'essai de publication signe avec une clé jetable, remplace une version et refuse une version plus ancienne, sans qu'une clé privée paraisse au journal. Contrôle d'exploitation différé, après la fusion : lancer la publication, l'approuver, puis lire la version sur la page de téléchargement.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-09, AD-19, AD-24 ; Déploiement sur roketlab)
- contract — contracts/distribution/manifest.md ; contracts/catalog/signed-catalog.md
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, section Le 2026-12-22 : décision de l'utilisateur
- runbook — deploy/roketlab/README.md

## Notes

- Decision: 2026-12-22 — Les deux clés privées de signature, distribution et catalogue, vivent dans GitHub, dans deux environnements protégés par l'approbation de l'utilisateur. Il avait d'abord accepté roketlab (« Vas-y »), puis a choisi GitHub (« Oui ») le même jour : d'autres projets ont un accès complet à Docker sur roketlab, et une clé y serait prise avec eux. Risque et bornes : AD-24 et registre.
- Decision: 2026-12-22 — Une mauvaise version se corrige en publiant plus haut : les clients refusent un retour en arrière (E04-REQ-33).
- Assumption: `after` est vide : la 4.1, la 5.1, la 6.4 et la 2.4 sont construites et sur `main`. Le genre `decky` est fixé par le contrat écrit dans la 4.7 ; cette story ne modifie pas le lecteur du manifeste, et fusionne après la 4.7, dont son essai du fichier `decky` a besoin.
- Assumption: Après un contrôle public en échec, la version en place n'est pas retirée : un fichier abîmé est refusé par chaque client, et E04-REQ-150 permet de relancer. `[HYPOTHÈSE]`
- Assumption: Si des fichiers différents portent la version déjà publiée, `publish` refuse et le fondateur monte la version. `[HYPOTHÈSE]`
- Assumption: Un secret GitHub ne se relit pas : l'utilisateur garde lui-même une copie de chaque clé privée. `[HYPOTHÈSE]`
- Assumption: L'image `syncsave-release` est construite avec les autres par `deploy.yml` et reste privée sur GHCR. `[HYPOTHÈSE]`
- Open question: Faut-il exiger une approbation manuelle avant de signer ? → Résolu le 2026-12-22 par l'utilisateur : oui, environnement GitHub protégé. Reste une limite : qui prend la main sur son compte GitHub peut approuver à sa place ; la double authentification du compte est la vraie barrière.
- Risque élevé : une clé divulguée ou un programme de mise à jour cassé touche tous les joueurs. Contrôle en plus : chercher dans les journaux publics de l'essai l'en-tête PEM et le contenu base64 des clés jetables, et constater leur absence.
