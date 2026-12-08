---
id: 1
type: story
title: "Un joueur synchronise son PC et son Steam Deck par son seul compte Nextcloud"
parent: epic-stockage-du-joueur
covers: [E08-REQ-01, E08-REQ-02, E08-REQ-03, E08-REQ-04, E08-REQ-05, E08-REQ-06, E08-REQ-07, E08-REQ-08, E08-REQ-09, E08-REQ-10, E08-REQ-11, E08-REQ-12, E08-REQ-13, E08-REQ-14, E08-REQ-15, E08-REQ-16, E08-REQ-17, E08-REQ-18, E08-REQ-19, E08-REQ-20, E08-REQ-21, E08-REQ-22, E08-REQ-23, E08-REQ-24, E08-REQ-25, E08-REQ-26]
okrs: [OKR-3, OKR-5]
invariants: [INV-3, INV-4, INV-9, INV-11, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - contracts/archive/version-format.md
  - internal/server/blob/blob.go
  - internal/server/blob/blobtest/blobtest.go
  - internal/client/service/service.go
  - internal/client/daemon/sync.go
after: ["2.3", "7.1"]
refined: true
hitl: false
risk: high
---

# Un joueur synchronise son PC et son Steam Deck par son seul compte Nextcloud

## Description

Le joueur connecte une fois son Nextcloud (Login Flow v2) ou un WebDAV générique (adresse, identifiant, mot de passe d'application) sur un Appareil relié ; le Démon teste le stockage, puis remet l'identifiant au Service, qui le garde chiffré et le rend à chaque Appareil appairé du compte, sans saisie (AD-13, ECR-11). Le Démon écrit chaque blob chez le joueur, sous la clé de blob commune, de façon atomique et sans jamais écraser, avant la validation conditionnelle d'AD-06 ; le Service ne garde que les métadonnées et l'emplacement de chaque Version. Un stockage en panne laisse la Version locale intacte, l'échec se voit, et l'envoi repart seul (PARC-09). Personne n'intervient : tout se vérifie contre un serveur WebDAV de test dans les tests Go et contre un conteneur Nextcloud dans l'intégration continue ; seul l'essai avec un vrai compte Nextcloud et un vrai Steam Deck est un contrôle humain différé.

## Requirements

- **E08-REQ-01 — Connexion WebDAV :** WHEN le joueur donne sur un Appareil relié une adresse WebDAV, un identifiant et un mot de passe d'application, le Démon doit tester le stockage avant d'enregistrer la connexion.
- **E08-REQ-02 — Test du stockage :** Le test du stockage doit créer le dossier du Joueur sous `syncsave/`, y écrire un fichier d'essai, le relire, puis le supprimer.
- **E08-REQ-03 — Échec du test :** IF le test du stockage échoue, THEN le Démon doit refuser la connexion avec un code stable qui en donne la cause et ne rien enregistrer.
- **E08-REQ-04 — Login Flow de Nextcloud :** WHEN le joueur choisit Nextcloud et donne l'adresse de son serveur, le Démon doit obtenir un mot de passe d'application par le Login Flow v2 de Nextcloud, ouvert dans le navigateur.
- **E08-REQ-05 — Adresse chiffrée :** IF l'adresse du stockage n'est pas en HTTPS, THEN le Démon et le Service doivent la refuser, sauf une adresse de bouclage.
- **E08-REQ-06 — Identifiant au Service :** WHEN le test du stockage réussit, le Démon doit remettre l'identifiant WebDAV au Service, qui le garde chiffré au repos.
- **E08-REQ-07 — Clé de chiffrement absente :** IF aucune clé de chiffrement des identifiants de stockage n'est configurée, THEN le Service doit refuser toute connexion de stockage avec un code stable et garder ses autres fonctions.
- **E08-REQ-08 — Accès d'un Appareil :** WHEN un Appareil relié du Joueur demande l'accès au stockage, le Service doit lui rendre l'identifiant WebDAV du compte.
- **E08-REQ-09 (OKR-5) — Second Appareil sans saisie :** WHEN un Appareil rejoint un compte dont le stockage est connecté, le Démon doit obtenir l'accès au stockage auprès du Service, sans aucune saisie.
- **E08-REQ-10 — Identifiant tenu secret :** Le Service et le Démon ne doivent écrire l'identifiant WebDAV dans aucun journal, aucune réponse d'erreur ni aucun rapport.
- **E08-REQ-11 — Coffre :** Le Démon doit garder l'identifiant WebDAV dans son état local, protégé comme le jeton d'Appareil.
- **E08-REQ-12 — Commandes du stockage :** Le Démon doit offrir la connexion, l'état et la reconnexion du stockage par son API locale et une sous-commande.
- **E08-REQ-13 — Blob chez le joueur :** WHILE le compte a un stockage du joueur connecté, le Démon doit écrire le blob de chaque nouvelle Version dans ce stockage, sous la clé de blob commune, avant la validation.
- **E08-REQ-14 — Écriture atomique :** Le Démon doit écrire chaque blob sous un nom temporaire, puis le déplacer vers sa clé sans écraser, pour qu'aucun blob partiel n'apparaisse sous une clé.
- **E08-REQ-15 — Immuabilité :** IF la clé d'un blob existe déjà dans le stockage du joueur, THEN le Démon doit laisser ce blob en place et poursuivre la validation.
- **E08-REQ-16 — Blob vérifié avant validation :** WHEN le Démon a écrit un blob, il doit relire sa taille dans le stockage avant de valider la Version.
- **E08-REQ-17 — Métadonnées seules au Service :** WHILE le compte a un stockage du joueur connecté, le Service doit valider une Version sans recevoir son blob et n'écrire aucun blob de ce Joueur sur le volume `syncsave-blobs`.
- **E08-REQ-18 — Emplacement de la Version :** Le Service doit enregistrer pour chaque Version l'emplacement de son blob, volume du Service ou stockage du joueur, et le rendre avec la Version.
- **E08-REQ-19 — Conflit :** WHEN deux Appareils valident chacun une Version sur la même base, le Service doit garder les deux Versions et ouvrir un Conflit, comme en mode hébergé.
- **E08-REQ-20 — Récupération chez le joueur :** WHEN le Démon récupère une Version rangée dans le stockage du joueur, il doit lire son blob dans ce stockage et le vérifier contre l'identifiant de Version avant toute écriture locale.
- **E08-REQ-21 — Stockage en panne :** IF le stockage du joueur refuse une écriture ou ne répond pas, THEN le Démon doit garder la Version locale, signaler l'échec avec un code stable de stockage et réessayer seul.
- **E08-REQ-22 (OKR-3) — Reprise seule :** WHEN le stockage du joueur répond de nouveau, le Démon doit envoyer les Versions en attente sans action du joueur.
- **E08-REQ-23 — Identifiant refusé :** IF le stockage refuse l'identifiant WebDAV, THEN le Démon doit exposer par son API locale l'état « stockage en erreur » jusqu'à une reconnexion.
- **E08-REQ-24 — Conformité :** Le client WebDAV doit passer la suite de conformité commune de `BlobStore` contre un serveur WebDAV de test.
- **E08-REQ-25 — Versions hébergées gardées :** WHEN le joueur connecte son stockage, le Service doit garder lisibles les Versions déjà rangées sur son volume, sans les déplacer.
- **E08-REQ-26 — Sans rclone :** Le Démon doit parler au stockage WebDAV par un client HTTP Go, sans rclone ni programme externe.

Critères propres à la story :

- Le client WebDAV vit dans `internal/client/blobtargets/webdav` (Monorepo) et respecte l'interface `blob.Store` d'`internal/server/blob` ; son test appelle `blobtest.Run` contre un serveur `golang.org/x/net/webdav` lancé par `httptest`, en TLS.
- L'écriture atomique passe par un `PUT` vers une clé temporaire sous `syncsave/<uuid du Joueur>/tmp/`, puis un `MOVE` avec `Overwrite: F` ; une réponse 412 au `MOVE` vaut « déjà présent » et réussit (E08-REQ-15) ; la clé temporaire est supprimée dans tous les cas.
- Un job dédié de `.github/workflows/ci.yml` lance un conteneur `nextcloud` épinglé par empreinte et rejoue la suite de conformité et le Login Flow v2 contre lui, derrière une étiquette de compilation (`nextcloud`) ; `go test ./...` reste sans Docker.
- Le Login Flow v2 se teste aussi dans `go test` contre un faux serveur qui suit sa documentation publique (démarrage, adresse de connexion, sondage, identifiant rendu).
- L'API du Service décrit dans `contracts/openapi/syncsave-v1.yaml` les routes de l'identifiant de stockage, l'emplacement d'une Version et la validation sans blob ; l'API locale décrit dans `contracts/localapi/localapi-v1.yaml` la connexion, l'état et la reconnexion du stockage. Les codes d'erreur sont stables, en `snake_case` (AD-23).
- Le Service lit la clé de chiffrement des identifiants d'un secret Docker ou d'un fichier monté, jamais de l'image ni de Git ; `deploy/roketlab/.env.example` et `compose.dev.yaml` en nomment l'emplacement, avec une clé de test pour la pile de développement.
- Une fois le stockage connecté, `PUT /v1/blobs/{version_id}` est refusé pour ce Joueur avec un code stable.
- La sous-commande lit le mot de passe d'application sur l'entrée standard, jamais en argument.
- Les migrations du Service restent numérotées et additives (Conventions de cohérence).

## Invariants & Boundaries

- Binding invariants : `INV-3` (une Version locale reste en place tant que le stockage refuse ou ne répond pas), `INV-4` (deux envois concurrents donnent un Conflit à deux Versions, par la validation conditionnelle du Service), `INV-9` (stockage en panne ou identifiant refusé visibles), `INV-11` (client WebDAV conforme au contrat de `BlobStore`), `INV-20` (le mot de passe d'application n'authentifie jamais le joueur auprès du Service).
- Must not change : la validation conditionnelle reste la seule voie d'écriture d'une Tête (AD-06) ; aucune écriture conditionnelle ni aucun verrou n'est demandé au fournisseur (AD-13) ; la clé de blob reste `syncsave/<uuid du Joueur>/v/<2 premiers hex>/<64 hex>.tar.zst` ; les sept états d'une Sauvegarde restent les seuls états affichés, la cause de stockage s'expose à part ; le mode hébergé de E02 marche comme avant pour un compte sans stockage connecté.
- Hors de cette story : élagage chez le joueur et export (8.3) ; panneau Stockage de l'espace compte (8.4) ; écran ECR-11 du bureau (E04) ; Google Drive et Dropbox (8.2, seconde vague) ; déplacement de blobs d'un stockage à un autre.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E08-REQ-24, E08-REQ-14, E08-REQ-15, E08-REQ-26 | `blobtest.Run` sur le client WebDAV face au serveur WebDAV de test ; écriture coupée au milieu ; même clé écrite deux fois | suite verte ; aucun blob partiel sous la clé ; seconde écriture réussie sans changer le blob ; aucun programme externe lancé | test Go `internal/client/blobtargets/webdav` |
| E08-REQ-24 (Nextcloud) | même suite contre un conteneur `nextcloud` | suite verte | job CI `nextcloud`, étiquette de compilation |
| E08-REQ-01 à E08-REQ-03, E08-REQ-05 | `syncsave storage connect --url <https> --user u` avec le bon mot de passe sur l'entrée standard, puis un faux, puis une adresse `http://` publique | test réussi et connexion enregistrée ; puis refus `storage_auth_failed` sans rien enregistrer ; puis refus `storage_url_insecure` | test de bout en bout |
| E08-REQ-04 | `syncsave storage connect --nextcloud <adresse>` face au faux serveur du Login Flow v2 | adresse de connexion affichée, sondage, identifiant obtenu puis testé | test Go ; job CI `nextcloud` |
| E08-REQ-06, E08-REQ-07, E08-REQ-10 | connexion réussie ; base lue directement ; Service lancé sans clé de chiffrement ; journaux et réponses d'erreur capturés | mot de passe absent en clair de la base ; refus `storage_encryption_unavailable` et le reste du Service répond ; aucune trace du mot de passe | test d'intégration du Service |
| E08-REQ-08, E08-REQ-09, E08-REQ-11 | second Démon appairé par la 7.1 au compte dont le stockage est connecté | il obtient l'identifiant sans saisie et le garde dans son état local protégé ; un Appareil d'un autre compte reçoit 404 | test de bout en bout à deux Démons simulés |
| E08-REQ-12, E08-REQ-23 | `syncsave storage status` après un 401 du stockage, puis `syncsave storage reconnect` | état « stockage en erreur » avec un code stable, puis « connecté » | test de bout en bout |
| E08-REQ-13, E08-REQ-16, E08-REQ-17, E08-REQ-18 | une sauvegarde modifiée sur le premier Démon, puis `syncsave sync` | blob présent sous sa clé dans le serveur WebDAV de test ; Version validée avec l'emplacement « stockage du joueur » ; volume des blobs du Service sans aucun fichier de ce Joueur ; `PUT /v1/blobs` refusé | test de bout en bout |
| E08-REQ-20 | second Démon, `syncsave prepare` | blob lu chez le joueur, vérifié, sauvegarde écrite ; un blob altéré est refusé sans rien écrire | test de bout en bout |
| E08-REQ-19 | les deux Démons modifient la même sauvegarde depuis la même base et synchronisent | deux blobs chez le joueur, deux Versions au Service, un Conflit ouvert, aucune Version perdue | test de bout en bout |
| E08-REQ-21, E08-REQ-22 | serveur WebDAV arrêté pendant `syncsave sync`, puis relancé | Version locale intacte, échec exposé avec un code de stockage ; envoi repris seul au retour, sans commande | test de bout en bout |
| E08-REQ-25 | compte avec des Versions hébergées de E02, puis connexion du stockage | les anciennes Versions restent récupérables depuis le volume du Service ; les nouvelles vont chez le joueur | test d'intégration |

Verify: Dans GitHub Actions, deux Démons simulés face à un Service et à un serveur WebDAV de test : `syncsave storage connect` sur le premier, appairage du second par la 7.1, qui reprend le stockage sans saisie ; une sauvegarde passe de l'un à l'autre, deux envois concurrents ouvrent un Conflit à deux Versions, un serveur WebDAV arrêté puis relancé laisse la Version locale intacte et l'envoi repart seul, et le volume des blobs du Service ne contient aucun blob du Joueur ; le job `nextcloud` rejoue la suite de conformité contre un conteneur Nextcloud. Contrôle humain différé, sans bloquer la construction : l'utilisateur, avec un compte Nextcloud réel, synchronise son PC et son Steam Deck.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/epic-stockage-du-joueur.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-04, AD-06, AD-12, AD-13, AD-14 ; Conventions de cohérence, Clé de blob ; Enveloppe d'exploitation, Secrets ; Monorepo)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-11)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-globaux (Stockage en erreur)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-09--échec-visible-et-rattrapage
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-04--second-pc--rapprochement-et-reprise
- code — internal/server/blob/blob.go (interface `Store`) ; internal/server/blob/blobtest/blobtest.go (`Run`) ; internal/core/version (`BlobKey`) ; internal/server/api/handlers.go (validation, `blob_missing`)

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — Ancienne inconnue « OQ-25 : l'utilisateur accepte-t-il la dépendance à roketlab en mode stockage du joueur ? » résolue : accepté, promesse « vos sauvegardes restent chez vous, et l'export marche toujours ».
- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Garde son id et son titre ; n'attend plus « 7.3 » ni « 4.1 », seulement la 7.1 ; `hitl` passe à false : serveur WebDAV de test et conteneur Nextcloud dans l'intégration continue, essai réel en contrôle humain différé.
- Source conflict: Aujourd'hui, `POST /v1/commits` exige que le blob ait été envoyé au Service (`blob_missing`, `internal/server/api/handlers.go`) ; AD-13 demande une validation sans blob en mode stockage du joueur. AD-13 l'emporte pour un compte dont le stockage est connecté ; le comportement hébergé ne change pas.
- Assumption: Le test du stockage crée `syncsave/<uuid du Joueur>/`, écrit, relit et supprime un fichier d'essai. `[HYPOTHÈSE]`
- Assumption: Adresses en HTTPS seulement, sauf le bouclage pour les tests ; mot de passe d'application lu sur l'entrée standard. `[HYPOTHÈSE]`
- Assumption: L'identifiant est chiffré en AES-256-GCM avec une clé venue d'un secret Docker ; sans clé, la connexion de stockage est refusée et le reste du Service marche. `[HYPOTHÈSE]`
- Assumption: Le Service fait confiance à la taille déclarée par le Démon après relecture dans le stockage ; un blob manquant se révèle à la récupération (8.3, E08-REQ-32). `[HYPOTHÈSE]`
- Assumption: Les Versions hébergées déjà présentes restent sur le volume du Service, sans migration ; seules les nouvelles vont chez le joueur. `[HYPOTHÈSE]`
- Assumption: Un seul `PUT` par blob, sans envoi par morceaux de Nextcloud : les sauvegardes pèsent quelques Mo ; le plafond de 512 Mio par Version (AD-11) reste la borne. `[HYPOTHÈSE]`
- Contrôle en plus (risque élevé) : un test vérifie qu'aucune réponse d'erreur, aucun journal JSON et aucun rapport ne contient le mot de passe d'application, même en cas d'échec du stockage.
