---
title: "8.6 — Un lien d'accès envoyé ne livre pas le stockage de quelqu'un d'autre"
type: bugfix
ticket: '6'
created: '2026-12-22'
status: built
baseline_revision: '23d8c12'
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
  - _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/tickets/story-un-lien-d-acces-envoye-ne-livre-pas-le-stockage-de-quelqu-un-d-autre.md
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
---

<intent-contract>

## Intent

**Problem:** Un lien d'accès envoyé à quelqu'un d'autre lui ouvre le compte de l'expéditeur. S'il y connecte son stockage, les Appareils de l'expéditeur y ont accès, sauvegardes déjà présentes comprises.

**Approach:** Avant d'écrire quoi que ce soit, le Service lit dans le stockage à quels comptes SyncSave il sert, et refuse s'il ne sert qu'à d'autres. La page nomme les Appareils du compte et demande une confirmation.

</intent-contract>

## Modèle d'attaque

- **Qui :** A possède un compte et un Appareil relié. V est une autre personne, avec un navigateur et un stockage.
- **Comment :** A envoie son lien d'accès (10 minutes, usage unique). V l'ouvre, confirme, puis connecte son stockage dans le compte de A.
- **Ce que A gagnait :** un jeton court Google (portée `drive.file` : les fichiers de SyncSave seulement), ou l'identifiant WebDAV entier. Si V garde déjà ses sauvegardes SyncSave là, A les lit et peut les supprimer.
- **Ce que A maîtrise :** tout ce qui vient de son compte. Il peut transmettre à V un code, un nom d'Appareil trompeur, une preuve. Il peut aussi écrire par `/v1` une ligne de stockage avec l'adresse et l'identifiant de V. Une preuve donnée par le compte A ne prouve donc rien sur V.
- **Ce que A ne maîtrise pas :** le contenu du stockage de V, tant qu'il n'y a pas accès.

## Options comparées

| Option | Ce qu'elle ferme | Limite | Choix |
| --- | --- | --- | --- |
| 1. Le stockage dit à quels comptes il sert | l'accès aux sauvegardes déjà là, quoi que A envoie à V | rien pour qui n'a jamais utilisé SyncSave | **retenue** |
| 2. La page nomme les Appareils et demande une confirmation | l'erreur d'une personne attentive | A choisit le nom de ses Appareils | **retenue, en complément** |
| 3. Preuve fraîche d'un Appareil ou de la clé | peu : A transmet la preuve avec le lien | un geste et un écran de plus sur chaque Appareil | écartée |
| 4. Chercher en base si un autre compte a ce stockage | Google Drive (identifiant de compte sûr) | WebDAV a plusieurs adresses pour un même stockage, et A peut y inscrire celles de V pour le bloquer ; un compte perdu bloquerait son Google Drive pour toujours | écartée |
| 5. Fichier témoin signé | comme 1 | un secret de plus, et les stockages déjà connectés n'en ont pas | écartée : chaque clé d'archive porte déjà l'identifiant du compte |

Règle : le stockage est accepté s'il ne garde rien d'un autre compte, ou s'il garde déjà quelque chose de ce compte. Seul un accès au stockage permet d'y écrire ; y trouver la trace de A veut dire que A y avait déjà accès.

## Boundaries & Constraints

**Always:**
- Le contrôle passe avant le test de connexion, donc avant toute écriture. Il ne supprime et ne déplace rien.
- Il échoue fermé : liste incomplète, trop grande, illisible ou refusée, la connexion n'a pas lieu.
- Il ne se fie jamais à la ligne `storage_connections` du compte.

**Block If:** une solution demande un mot de passe, un e-mail, ou de sortir un jeton durable du Service.

## I/O & Edge-Case Matrix

| Cas | Résultat |
| --- | --- |
| Stockage neuf | connecté ; le dossier du compte y reste |
| Reconnexion du même compte | connecté |
| Stockage connecté avant ce changement | ses archives (et, en WebDAV, son dossier) le font reconnaître ; rien à migrer |
| Deux comptes qui partagent déjà un Drive | tous deux reconnus ; un troisième est refusé |
| Connexion interrompue | rien n'est enregistré ; un dossier vide peut rester, et le même compte recommence |
| Compte perdu, avec clé ou autre Appareil | le joueur ouvre ce compte et reconnecte |
| Fichiers mis à la corbeille par le joueur | le stockage est neuf |

## Tasks & Acceptance

- [x] `internal/e2e/storage_sentlink_test.go` -- l'attaque de bout en bout, écrite d'abord
- [x] `internal/client/blobtargets/` -- `CheckAccount` dans l'interface, pour `gdrive` et `webdav` ; `gdrive.Test` laisse le dossier du compte
- [x] `internal/server/web/storage.go`, `storage_google.go`, `account.go` -- contrôle, case, Appareils nommés
- [x] `web/landing/templates/account.html`, `i18n/` -- textes en trois langues, classes existantes
- [x] `internal/server/web/storage_owner_test.go` et tests des deux clients

**Traces:** E08-REQ-71, E08-REQ-72, E08-REQ-73, E08-REQ-74, E08-REQ-75

## Review Triage Log

Revue légère de l'auteur, le 2026-12-22 :

- `[high]` `[patch]` Sauter le contrôle quand le compte garde déjà la même adresse et le même identifiant laissait A préparer sa ligne par `/v1`. Le contrôle ne lit que le stockage (`TestWebDAVServesAnotherAccount`).
- `[medium]` `[patch]` Un Google Drive connecté sans aucune sauvegarde ne portait aucune trace. Le test de connexion y laisse le dossier du compte.
- `[medium]` `[patch]` Un fichier partagé par un tiers dans Google Drive aurait pu faire refuser ou accepter un stockage. La recherche se limite aux fichiers dont le joueur est propriétaire.
- `[low]` `[patch]` Le refus comptait comme un essai échoué, donc bloquait l'adresse du joueur après dix essais. Il ne compte plus.
- `[medium]` `[defer]` Adresse d'un autre dossier WebDAV : voir les risques restants.
- `[low]` `[defer]` `TestConformance/OneChunk/ConcurrentPutsOnTheSameKey` (client Google Drive) a échoué une fois dans le run 51142163010, avant tout changement de code. Cause probable, lue dans le code : un envoi concurrent voit par son identifiant un doublon que la recherche, faite juste avant, ne montrait pas, et rend la taille de ce doublon, supprimé ensuite. Le premier fichier reste en place. Hors de la story ; à corriger à part.

## Risques restants

- Une personne qui n'a jamais utilisé SyncSave et confirme quand même donne au compte de A l'accès à son stockage. Google Drive : les seuls fichiers de SyncSave, donc ceux du compte de A ; si elle crée ensuite son propre compte, sa connexion est refusée et lui montre qu'un autre compte s'en sert. Nextcloud et WebDAV : tout ce qu'ouvre le mot de passe d'application. Elle le retire chez son fournisseur.
- En WebDAV, le contrôle ne voit que le dossier dont l'adresse est donnée. Une personne à qui l'on fait saisir l'adresse d'un autre dossier donne quand même un mot de passe qui ouvre tout. La connexion par Nextcloud, dont l'adresse vient du serveur, n'a pas ce trou.
- Si A avait déjà eu accès avant ce changement, sa trace le fait reconnaître. Google Drive n'était pas encore ouvert aux joueurs.
- Une page de connexion de Nextcloud peut être envoyée sans passer par SyncSave ; seul Nextcloud peut protéger ce cas.
- Le comportement du vrai Google (portée `drive.file` et filtre `'me' in owners`) n'est vérifié que sur le faux serveur.

## Auto Run Result

Status: built

**Preuve de l'attaque :** run `ci` 51142163010, avant le correctif : `TestE2ESentLinkGoogleDrive` et `TestE2ESentLinkNextcloud` échouent, avec « reads their saves: true ».

**Vérification :** `gofmt`, `go vet` (Linux et Windows), `go build`, `go mod tidy -diff` sans défaut sur le poste ; tests Go verts dans le run `ci` 51142967360 sur le code du correctif ; run final dans le rapport de fin. Panneau regardé en français sur ordinateur et téléphone, dans un rendu local du gabarit.
