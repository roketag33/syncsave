---
id: 5
type: story
title: "Un joueur synchronise par son Dropbox"
parent: epic-stockage-du-joueur
covers: [E08-REQ-44, E08-REQ-65, E08-REQ-66, E08-REQ-67, E08-REQ-68, E08-REQ-69, E08-REQ-70]
okrs: [OKR-3, OKR-5]
invariants: [INV-3, INV-8, INV-9, INV-11, INV-13, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/tickets/story-un-joueur-synchronise-par-son-google-drive.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - internal/server/blob/blob.go
  - internal/server/blob/blobtest/blobtest.go
after: [2]
refined: true
hitl: false
risk: medium
---

# Un joueur synchronise par son Dropbox

## Description

Le joueur connecte Dropbox depuis l'espace compte web, ouvert au besoin par l'application de bureau. Tout le chemin OAuth vient de la story 8.2 (autorisation liée à la session, jeton de rafraîchissement chiffré, jeton court remis aux Appareils, reconnexion) ; cette story y ajoute le fournisseur Dropbox et son client de blobs, limité au dossier de l'application. Dropbox offre une écriture qui n'écrase jamais : la clé de blob devient directement le chemin du fichier.

Personne n'intervient pendant la construction : tout passe par un faux serveur OAuth et un faux serveur de l'API Dropbox v2. L'application Dropbox de l'éditeur et l'essai réel sont un contrôle humain différé.

## Requirements

- **E08-REQ-44 — Dropbox :** WHEN le joueur connecte Dropbox, le Service doit obtenir par OAuth un jeton de rafraîchissement limité au dossier de l'application et le garder chiffré.
- **E08-REQ-65 — Règles OAuth de Dropbox :** Le Service et le Démon doivent appliquer à Dropbox les exigences E08-REQ-45, E08-REQ-47 à E08-REQ-54 et E08-REQ-58 à E08-REQ-64.
- **E08-REQ-66 — Conformité Dropbox :** Le client Dropbox doit passer la suite de conformité commune de `BlobStore` contre un faux serveur de l'API Dropbox v2.
- **E08-REQ-67 — Écriture sans écraser :** IF Dropbox répond qu'un fichier existe déjà sous la clé, THEN le client doit laisser ce fichier en place et rendre sa taille.
- **E08-REQ-68 — Gros blob :** IF un blob dépasse 150 Mio, THEN le client doit l'envoyer par une session de téléversement, sans fichier visible avant la fin de la session.
- **E08-REQ-69 — Contenu vérifié :** WHEN le client envoie un blob, il doit joindre son `content_hash` et traiter un refus de Dropbox comme un échec d'envoi.
- **E08-REQ-70 — Élagage chez Dropbox :** WHEN le Service élague une Version rangée chez Dropbox, il doit supprimer le fichier de sa clé, sous les règles E08-REQ-27 à E08-REQ-30.

Critères propres à la story :

- Le client vit dans `internal/client/blobtargets/dropbox` (Monorepo) et respecte `blob.Store`. Le chemin Dropbox est `/` suivi de la clé de blob, relatif au dossier de l'application.
- Un envoi simple utilise `files/upload` avec `mode: add`, `autorename: false`, `mute: true`. Une réponse 409 dont l'erreur est un conflit de fichier vaut « déjà présent ». Le client lit l'erreur structurée `error`, jamais le texte exact d'`error_summary`, qui varie.
- Portées demandées : `account_info.read`, `files.content.write`, `files.content.read`, `files.metadata.read`, et aucune autre.
- L'autorisation demande `token_access_type=offline`. La durée du jeton d'accès vient toujours d'`expires_in`, jamais d'une constante.
- Le Service garde l'`account_id` de Dropbox comme identité du compte ; l'adresse e-mail ne sert qu'à l'affichage.
- Une réponse 429 suit `Retry-After` ; sans cet en-tête, l'attente croît à chaque essai. Une écriture concurrente dans le même Dropbox produit aussi un 429 : ce n'est pas une panne du joueur.
- `SYNCSAVE_DROPBOX_CLIENT_ID` et `SYNCSAVE_DROPBOX_CLIENT_SECRET_FILE` configurent le fournisseur ; il est masqué tant que l'un manque.
- L'adresse de retour est `<SYNCSAVE_PUBLIC_URL>/oauth/dropbox/callback`.

## Invariants & Boundaries

- Binding invariants : `INV-3` (Version locale intacte tant que Dropbox refuse), `INV-8` (Versions gardées jamais élaguées), `INV-9` (accès retiré visible), `INV-11` (client conforme à `BlobStore`), `INV-13` (textes en trois langues), `INV-20` (Dropbox ne sert jamais à entrer dans SyncSave).
- Must not change : WebDAV et Google Drive marchent comme avant ; la concurrence se règle au Service (AD-13).
- Hors de cette story : accès au Dropbox entier ; déplacement de blobs d'un stockage à un autre ; textes de la page de présentation.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E08-REQ-44 | connexion depuis l'espace compte face au faux serveur OAuth | demande `token_access_type=offline`, PKCE S256 et les quatre portées ; jeton de rafraîchissement absent en clair de la base | test HTTP de l'espace compte |
| E08-REQ-65 (jeton, reprise) | second Démon appairé ; jeton d'accès expiré pendant l'envoi | jeton court reçu sans saisie, renouvelé seul ; aucun jeton de rafraîchissement dans les réponses ni les journaux | test de bout en bout |
| E08-REQ-65 (retour, retrait) | `state` faux ; `invalid_grant` au rafraîchissement ; Service sans application Dropbox | rien d'enregistré ; stockage en erreur puis reconnecté ; Dropbox masqué, WebDAV et Google Drive disponibles | test HTTP de l'espace compte |
| E08-REQ-66, E08-REQ-67 | `blobtest.Run` face au faux serveur ; même clé écrite deux fois avec un autre contenu | suite verte ; premier contenu gardé, sa taille rendue, aucun fichier renommé | test Go |
| E08-REQ-68 | blob de 151 Mio, puis session coupée avant la fin | fichier entier sous la clé ; après la coupure, aucun fichier | test Go |
| E08-REQ-69 | faux serveur qui altère le contenu reçu | envoi en échec, aucun fichier sous la clé, Version non validée | test Go |
| E08-REQ-70 | 15 Versions de plus de 31 jours, horloge du Service simulée | les 10 dernières et la Tête restent ; les autres fichiers sont supprimés ; un refus est retenté au passage suivant | test d'intégration |
| E08-REQ-65 (débit) | réponse 429 avec, puis sans `Retry-After` | attente respectée, envoi repris, stockage non marqué en erreur | test Go |

Verify: Dans GitHub Actions, faux serveur OAuth et faux serveur de l'API Dropbox v2 : le client passe la suite de conformité de `BlobStore`, une sauvegarde passe d'un Démon simulé à l'autre sans navigateur sur le second, et un accès retiré met le stockage en erreur jusqu'à la reconnexion. Contrôle humain différé, sans bloquer la construction : le même essai avec l'application Dropbox de l'éditeur.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/epic-stockage-du-joueur.md, section Requirements (Seconde vague)
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-12, AD-13 ; Monorepo)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-11) ; EXPERIENCE.md#web-e01-e07 (ECR-06)
- code — internal/server/blob/blob.go (interface `Store`) ; internal/server/blob/blobtest/blobtest.go (`Run`)
- api — https://docs.dropboxapi.com/dropbox-api/docs/oauth (code, PKCE, accès hors ligne, dossier d'application, adresses de retour)
- api — https://dropbox.tech/developers/using-oauth-2-0-with-offline-access (jeton de rafraîchissement réutilisable, sans expiration automatique)
- api — https://raw.githubusercontent.com/dropbox/dropbox-api-spec/main/files.stone (`WriteMode`, `content_hash`, limite de 150 Mio, portées, erreurs)
- api — https://docs.dropboxapi.com/dropbox-api/docs/error-handling (409, 429 et `Retry-After`)
- api — https://docs.dropboxapi.com/dropbox-api/docs/developer-resources/developer-guide (limites avant production)

## Notes

- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Story née de la coupe de la 8.2. Dropbox passe en second : le chemin OAuth est déjà construit, et son API pose moins de risques que celle de Google Drive.
- Assumption: Application de type « Scoped access », « App folder », cliente confidentielle avec secret et PKCE. `[HYPOTHÈSE : la documentation présente PKCE surtout pour les clients publics ; si Dropbox refuse le secret joint à PKCE, garder PKCE seul]`
- Assumption: Un blob supprimé reste récupérable un temps par le joueur dans les fichiers supprimés de Dropbox ; la suppression définitive par l'API est réservée aux comptes Business. `[HYPOTHÈSE acceptée]`
- Assumption: Les noms des erreurs 401 et 429 n'ont pas été confirmés sur la page des erreurs ; le client décide sur le statut HTTP. `[HYPOTHÈSE]`
- Limite du fournisseur : une application en développement accepte 500 utilisateurs au plus ; au 50e, l'éditeur a deux semaines pour obtenir le statut de production, sinon les nouvelles connexions sont gelées.

### À créer chez Dropbox (par l'utilisateur, quand il veut l'essai réel)

1. Aller sur https://www.dropbox.com/developers/apps, puis « Create app ».
2. Choisir « Scoped access », puis « App folder » (pas « Full Dropbox »), et un nom sans le mot « Dropbox ». Ce nom ne change plus après le passage en production.
3. Onglet « Permissions » : cocher `account_info.read`, `files.content.write`, `files.content.read`, `files.metadata.read`, puis enregistrer.
4. Onglet « Settings », « Redirect URIs » : ajouter `https://<adresse publique du Service>/oauth/dropbox/callback`.
5. Activer « Development users » pour essayer avec d'autres comptes que le sien.
6. Mettre « App key » dans `SYNCSAVE_DROPBOX_CLIENT_ID` et « App secret » dans le fichier de secret sur roketlab, jamais dans Git ni dans une conversation.
7. Avant 50 joueurs reliés : ajouter une icône (onglet « Branding ») et demander le statut de production.
