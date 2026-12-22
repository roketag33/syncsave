---
id: 2
type: story
title: "Un joueur synchronise par son Google Drive"
parent: epic-stockage-du-joueur
covers: [E08-REQ-43, E08-REQ-45, E08-REQ-46, E08-REQ-47, E08-REQ-48, E08-REQ-49, E08-REQ-50, E08-REQ-51, E08-REQ-52, E08-REQ-53, E08-REQ-54, E08-REQ-55, E08-REQ-56, E08-REQ-57, E08-REQ-58, E08-REQ-59, E08-REQ-60, E08-REQ-61, E08-REQ-62, E08-REQ-63, E08-REQ-64]
okrs: [OKR-3, OKR-5]
invariants: [INV-3, INV-8, INV-9, INV-11, INV-13, INV-15, INV-16, INV-20]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - internal/server/blob/blob.go
  - internal/server/blob/blobtest/blobtest.go
  - internal/client/blobtargets/webdav/webdav.go
  - internal/client/daemon/storage.go
  - internal/server/web/storage.go
  - internal/server/api/storage.go
  - internal/server/api/prune.go
after: [1, 3, 4]
refined: true
hitl: false
risk: high
---

# Un joueur synchronise par son Google Drive

## Description

Le joueur connecte Google Drive depuis l'espace compte web, ouvert au besoin par l'application de bureau. Le Service est le client OAuth : il garde le jeton de rafraîchissement chiffré et remet aux Appareils appairés, consoles comprises, un jeton d'accès court (AD-13). Une console n'a jamais besoin d'un navigateur. Les blobs gardent la même clé, la même validation conditionnelle et le même élagage qu'en WebDAV (8.1, 8.3).

Personne n'intervient pendant la construction : tout passe par un faux serveur OAuth et un faux serveur de l'API Google Drive v3, lancés par `httptest`. L'application OAuth de l'éditeur et l'essai avec un vrai compte sont un contrôle humain différé ; sans elle, Google Drive reste masqué. Dropbox suit dans la story 8.5, sur le même chemin OAuth.

## Requirements

- **E08-REQ-43 — Google Drive :** WHEN le joueur connecte Google Drive, le Service doit obtenir par OAuth un jeton de rafraîchissement de portée `drive.file` et le garder chiffré.
- **E08-REQ-45 — Jeton court :** WHEN un Appareil relié demande l'accès à un stockage OAuth, le Service doit lui remettre un jeton d'accès court, jamais le jeton de rafraîchissement.
- **E08-REQ-46 — Conformité Google Drive :** Le client Google Drive doit passer la suite de conformité commune de `BlobStore` contre un faux serveur de l'API Google Drive v3.
- **E08-REQ-47 — Fournisseurs masqués :** WHILE aucune application OAuth n'est configurée pour un fournisseur, le Service doit masquer ce fournisseur et garder WebDAV.
- **E08-REQ-48 — Retour lié à la session :** IF un retour OAuth porte un `state` inconnu, déjà servi, émis pour une autre session web ou vieux de plus de 20 minutes, THEN le Service doit le refuser sans rien enregistrer.
- **E08-REQ-49 — Code avec PKCE :** Le Service doit demander l'autorisation par code, avec un défi PKCE `S256` neuf à chaque demande.
- **E08-REQ-50 — Accord incomplet :** IF le joueur refuse l'accord, ou si la réponse n'a pas la portée demandée ou le jeton de rafraîchissement, THEN l'espace compte doit afficher la cause sans rien enregistrer.
- **E08-REQ-51 — Test avant enregistrement :** WHEN l'autorisation est obtenue, le Service doit écrire, relire et supprimer un fichier d'essai avant de garder la connexion.
- **E08-REQ-52 — Accès retiré :** IF le fournisseur répond `invalid_grant` à un rafraîchissement, THEN le Service doit mettre le stockage en erreur jusqu'à une reconnexion.
- **E08-REQ-53 — Fournisseur en panne :** IF le serveur de jetons ne répond pas ou répond une erreur passagère, THEN le Service doit rendre un code stable temporaire sans mettre le stockage en erreur.
- **E08-REQ-54 (OKR-3) — Jeton renouvelé seul :** WHEN le jeton d'accès est refusé ou expire dans moins de 5 minutes, le Démon doit en demander un autre au Service sans action du joueur.
- **E08-REQ-55 — Contenu vérifié :** IF la taille ou l'empreinte SHA-256 rendue par Google Drive diffère de celle envoyée, THEN le client doit supprimer ce fichier et rendre un échec.
- **E08-REQ-56 — Doublons :** IF plusieurs fichiers de Google Drive portent la même clé, THEN le client doit lire le plus ancien selon Google, départagé par le plus petit identifiant.
- **E08-REQ-57 — Doublons élagués :** WHEN le Service élague une Version rangée dans Google Drive, il doit supprimer chaque fichier qui porte sa clé, sous les règles E08-REQ-27 à E08-REQ-30.
- **E08-REQ-58 — Limite de débit :** IF le fournisseur répond une limite de débit ou une erreur 5xx, THEN le client doit réessayer après une attente croissante, puis rendre un échec temporaire.
- **E08-REQ-59 — Autre compte :** IF une reconnexion approuve un autre compte du fournisseur, THEN le Service doit appliquer les règles d'un autre stockage (E08-REQ-41).
- **E08-REQ-60 — Export sans jeton :** IF le Service ne répond pas et que le jeton d'accès n'est plus valable, THEN l'export doit nommer les Sauvegardes manquantes et le dossier où le joueur les trouve.
- **E08-REQ-61 — Stockage inconnu :** IF le Service annonce un genre de stockage que le Démon ne connaît pas, THEN le Démon doit garder la Version locale et signaler un code stable qui demande une mise à jour.
- **E08-REQ-62 (OKR-5) — Depuis le bureau :** WHEN le joueur choisit un fournisseur OAuth dans l'application de bureau, elle doit ouvrir l'espace compte web, puis afficher le stockage une fois connecté.
- **E08-REQ-63 — Jetons tenus secrets :** Le Service et le Démon ne doivent écrire aucun jeton, code d'autorisation ni secret client dans un journal, une réponse d'erreur ou un rapport.
- **E08-REQ-64 — Données expliquées :** La page de confidentialité doit dire en anglais, français et espagnol ce que SyncSave lit, garde et supprime dans le stockage OAuth du joueur.

Critères propres à la story :

*Client Google Drive*

- Il vit dans `internal/client/blobtargets/gdrive` (Monorepo) et respecte `blob.Store`. Le nom du fichier est la clé de blob entière ; les fichiers vont dans un dossier `SyncSave` créé par l'application. La recherche se fait par nom exact et `trashed = false`, sans dépendre du dossier : un dossier déplacé ou en double ne perd rien.
- Google Drive n'a pas d'unicité de nom. Avant d'écrire, le client cherche la clé et garde le fichier présent. Après l'écriture, il cherche de nouveau : si le fichier de référence (E08-REQ-56) n'est pas le sien, il supprime le sien. Il ne supprime jamais celui d'un autre pendant un envoi.
- La recherche suit `nextPageToken` jusqu'au bout. Une réponse `incompleteSearch` vaut un échec temporaire, jamais « absent ».
- L'envoi passe par une session `uploadType=resumable`. Une session coupée ne laisse aucun fichier. Un fichier mis à la corbeille par le joueur compte comme absent (E08-REQ-32).
- L'élagage supprime par `files.delete`, qui libère le quota du joueur sans passer par la corbeille.
- Les 403 se lisent par `reason` : `userRateLimitExceeded` et `rateLimitExceeded` sont temporaires ; `storageQuotaExceeded` est un refus visible du stockage.

*Service et API*

- `SYNCSAVE_GOOGLE_CLIENT_ID` et `SYNCSAVE_GOOGLE_CLIENT_SECRET_FILE` configurent le fournisseur. S'il en manque un, ou si la clé de chiffrement des identifiants manque, Google Drive est masqué. `compose.yaml`, `compose.dev.yaml` et `.env.example` nomment ces variables sans valeur.
- L'adresse de retour est `<SYNCSAVE_PUBLIC_URL>/oauth/google/callback`. La demande porte `access_type=offline` et `prompt=consent`, sans quoi Google ne rend pas toujours un jeton de rafraîchissement.
- Le cookie de l'espace compte est en `SameSite=Strict` : le navigateur ne l'envoie pas au retour depuis Google. L'adresse de retour rend donc une page de SyncSave qui mène, dans le même site, à l'étape liée à la session. Le cookie ne s'affaiblit pas. Le départ vers Google est un lien, comme pour le Login Flow, car la CSP (`form-action 'self'`) bloque une redirection de formulaire.
- Le Service garde l'identifiant stable du compte Google comme identité du stockage ; l'adresse e-mail ne sert qu'à l'affichage. Le jeton scellé est lié au Joueur, au genre et à cette identité, comme le mot de passe WebDAV.
- La réponse aux Appareils donne le genre, l'identité du stockage, le jeton d'accès et sa durée restante en secondes. Le Démon la compte en durée monotone, jamais avec l'heure de l'Appareil (INV-16). Il garde ce jeton protégé comme l'identifiant WebDAV (E08-REQ-11).
- Une erreur de configuration du client OAuth (`invalid_client`) est un échec temporaire journalisé pour l'exploitant ; elle ne met aucun stockage de joueur en erreur.
- Le Service ne révoque pas l'ancien jeton lors d'une reconnexion : chez Google, une révocation retire l'accord entier et couperait le jeton neuf.
- Les adresses des fournisseurs sont des constantes du Service et du Démon. Les tests les remplacent par injection ; aucune réponse du Service ne dicte au Démon une adresse d'API.
- Les migrations sont additives. Les contrats `/v1` et l'API locale changent, et le client de bureau est régénéré.

*Interface*

- Fournisseur configuré : carte active dans ECR-06 et ECR-11. Fournisseur construit mais non configuré : carte absente. Dropbox garde la mention `storage.later` jusqu'à la 8.5.
- Le bureau ouvre le lien d'accès à usage unique de la 7.3, puis suit l'état du stockage par l'API locale. La sous-commande `syncsave storage connect --google` affiche ce même lien.

## Invariants & Boundaries

- Binding invariants : `INV-3` (Version locale intacte tant que le stockage refuse), `INV-8` (Versions gardées jamais élaguées), `INV-9` (accès retiré, quota plein et panne visibles), `INV-11` (client conforme à `BlobStore`), `INV-13` (textes en trois langues), `INV-15` (l'export n'exige aucune licence), `INV-16` (durée du jeton sans horloge d'Appareil), `INV-20` (Google ne sert jamais à entrer dans SyncSave).
- Must not change : WebDAV et Nextcloud marchent comme avant ; la concurrence se règle au Service (AD-13) ; la clé de blob et la suite `blobtest` ne changent pas ; la copie nocturne de roketlab, qui utilise un autre accès Google, n'est pas touchée.
- Hors de cette story : Dropbox (8.5) ; toute portée plus large que `drive.file` ; sélecteur de fichiers Google ; déplacement de blobs d'un stockage à un autre ; déconnexion sans remplaçant ; textes de la page de présentation (« plus tard »).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E08-REQ-43, E08-REQ-49, E08-REQ-51 | connexion depuis l'espace compte face aux faux serveurs ; base lue directement | portée `drive.file` seule, PKCE `S256`, essai écrit, relu et supprimé ; aucun jeton en clair dans la base | test HTTP de l'espace compte |
| E08-REQ-48 | retour avec `state` faux, rejoué, d'une autre session, puis après 21 minutes ; retour sans cookie | refus à chaque fois, rien d'enregistré ; sans cookie, la page de passage mène à l'étape de la session | test HTTP de l'espace compte |
| E08-REQ-50 | `error=access_denied` ; portée absente ; jeton de rafraîchissement absent | cause affichée en `en`, `fr`, `es` ; rien d'enregistré | test HTTP de l'espace compte |
| E08-REQ-45, E08-REQ-63 | second Démon appairé ; réponses, journaux et rapports capturés | jeton court et durée reçus sans saisie ; aucun jeton de rafraîchissement ; aucun secret dans les traces | test de bout en bout |
| E08-REQ-46, E08-REQ-55 | `blobtest.Run` ; session coupée ; contenu altéré par le faux serveur | suite verte ; aucun fichier après la coupure ; envoi altéré en échec et supprimé | test Go |
| E08-REQ-56 | deux clients séparés écrivent la même clé ensemble ; puis deux doublons déjà présents ; liste rendue en plusieurs pages | au moins un fichier reste ; les deux clients lisent le même | test Go |
| E08-REQ-57 | 15 Versions de plus de 31 jours, dont une en double, horloge du Service simulée | les 10 dernières et la Tête restent ; tous les doublons élagués disparaissent ; un refus est retenté | test d'intégration |
| E08-REQ-47 | Service sans identifiants, puis avec identifiants mais sans clé de chiffrement | Google Drive absent du web, du bureau et des genres proposés ; WebDAV disponible | test HTTP ; test de l'interface du bureau |
| E08-REQ-52, E08-REQ-53 | rafraîchissement en `invalid_grant`, puis en 503, puis en `invalid_client` | erreur visible jusqu'à la reconnexion ; pour les deux autres, échec temporaire sans erreur de stockage | test d'intégration |
| E08-REQ-54, E08-REQ-58 | jeton expiré au milieu d'un envoi ; réponses 403 `userRateLimitExceeded`, 429, 500 | envoi repris seul, une seule Version validée ; attente simulée croissante et bornée | test de bout en bout ; test Go |
| E08-REQ-59 | reconnexion avec le même compte, puis un autre, avec et sans archives gardées | même compte accepté ; autre compte refusé si des archives restent, sinon confirmation demandée | test HTTP de l'espace compte |
| E08-REQ-60 | Service arrêté, jeton valable, puis expiré ; `syncsave export --out <dossier>` | export complet ; puis Sauvegardes manquantes nommées avec le dossier `SyncSave` de Google Drive | test de bout en bout |
| E08-REQ-61 | Service simulé qui annonce un genre inconnu | Version locale en place, code stable exposé, aucune requête vers un stockage | test Go du Démon |
| E08-REQ-62 | choix de Google Drive au bureau, connexion simulée sur le web | lien ouvert, puis état « connecté » sans saisie au bureau | test de l'interface du bureau |
| E08-REQ-64 | page de confidentialité en trois langues | données lues, gardées et supprimées, et façon de retirer l'accès | contrôle `i18n` ; test HTTP |

Verify: Dans GitHub Actions, faux serveur OAuth et faux serveur de l'API Google Drive v3 : le client passe la suite de conformité de `BlobStore`, une sauvegarde passe d'un Démon simulé à l'autre sans navigateur sur le second, deux envois concurrents ouvrent un Conflit, et un accès retiré met le stockage en erreur jusqu'à la reconnexion ; sans application configurée, Google Drive est masqué. Contrôle humain différé, sans bloquer la construction : le même essai avec l'application Google de l'éditeur et un vrai compte.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/epic-stockage-du-joueur.md, section Requirements (Seconde vague)
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-06, AD-12, AD-13, AD-14, AD-22, AD-23 ; Réponses aux questions techniques, OQ-16)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Carte des epics, E08 ; Périmètre
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-11) ; EXPERIENCE.md#web-e01-e07 (ECR-06) ; EXPERIENCE.md#états-globaux (Stockage en erreur)
- api — https://developers.google.com/workspace/drive/api/guides/api-specific-auth (`drive.file`, portée non sensible)
- api — https://developers.google.com/identity/protocols/oauth2 (fin de vie des jetons de rafraîchissement)
- api — https://developers.google.com/identity/protocols/oauth2/web-server (accès hors ligne, adresses de retour, accord par portée, révocation)
- api — https://accounts.google.com/.well-known/openid-configuration (adresses OAuth, PKCE `S256`)
- api — https://developers.google.com/identity/protocols/oauth2/production-readiness/overview ; https://developers.google.com/identity/protocols/oauth2/production-readiness/brand-verification (Testing, production, vérification de la marque)
- api — https://developers.google.com/workspace/drive/api/guides/manage-uploads (session de téléversement)
- api — https://developers.google.com/workspace/drive/api/reference/rest/v3/files ; https://developers.google.com/workspace/drive/api/reference/rest/v3/files/list (nom non unique, `sha256Checksum`, pagination)
- api — https://developers.google.com/workspace/drive/api/guides/handle-errors ; https://developers.google.com/workspace/drive/api/guides/limits (erreurs et quotas)

## Notes

- Decision: 2026-12-07 [DÉCISION DÉLÉGUÉE] — OQ-9 : Google Drive et Dropbox en seconde vague, hors MVP.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Seconde vague ouverte : l'utilisateur a demandé d'avancer sur plusieurs chantiers à la fois. La réserve « ne pas construire avant la fin du MVP » est levée. La story est coupée en deux : la 8.2 garde son id et prend Google Drive avec tout le chemin OAuth, la 8.5 prend Dropbox. `hitl` passe à false : les applications OAuth deviennent un contrôle humain différé.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — E08-REQ-46 ne vise plus que Google Drive ; la conformité de Dropbox devient E08-REQ-66.
- Decision: 2026-12-22 [DÉCISION DÉLÉGUÉE] — Le spike confirme `drive.file`, portée non sensible : aucune vérification de portée ni audit. Reste la vérification de la marque, pour afficher le nom et le logo.
- Source conflict: La 8.4 et ECR-11 montrent Google Drive et Dropbox « plus tard », alors qu'E08-REQ-47 les masque. ECR-11 vaut pour le MVP ; dès qu'un fournisseur est construit, E08-REQ-47 l'emporte.
- Assumption: Le mode « Testing » de Google fait expirer le jeton de rafraîchissement au bout de 7 jours ; l'application doit donc être « In production » pour de vrais joueurs. En production, il expire encore après 6 mois sans usage, ou si le joueur retire l'accès : le stockage passe en erreur et le joueur reconnecte. `[HYPOTHÈSE : aucune relance périodique pour garder le jeton en vie]`
- Assumption: Écriture unique par recherche avant et après, sans identifiant réservé au Service. Les identifiants pré-générés de Google évitent les doublons d'une même relance, pas ceux de deux Appareils. Un doublon ne perd rien : chaque fichier d'une clé porte la même Version, vérifiée à la lecture. `[HYPOTHÈSE]`
- Assumption: La date de création posée par Google sert seulement à départager deux fichiers de la même Version ; aucune horloge d'Appareil n'intervient (INV-16). `[HYPOTHÈSE]`
- Assumption: Tous les Appareils voient les fichiers créés par SyncSave, car ils passent par la même application OAuth. À confirmer à l'essai réel. `[HYPOTHÈSE]`
- Assumption: Connexion par le web seulement. Un départ depuis le Démon permettrait à quelqu'un d'envoyer son lien à une victime et de recevoir les accès de celle-ci ; le lien à la session web l'évite. `[HYPOTHÈSE]`
- Assumption: Un Appareil retiré garde son jeton court jusqu'à son expiration, environ une heure chez Google. `[HYPOTHÈSE acceptée]`
- Assumption: La promesse « l'export marche toujours » (OQ-25) a une limite ici : sans roketlab, un jeton court expiré ne se renouvelle pas. Le joueur garde ses archives dans son Drive, et SyncSave le lui dit. Donner le jeton de rafraîchissement aux Appareils lèverait la limite, contre E08-REQ-45. `[HYPOTHÈSE]`
- Assumption: Le texte de confidentialité est écrit par le builder et relu avec les mentions légales (OQ-31). `[HYPOTHÈSE]`
- Contrôle en plus (risque élevé) : un test cherche chaque secret du faux serveur OAuth dans tous les journaux, réponses et rapports de la suite de bout en bout, échecs compris.
- Open question: Applications OAuth au nom de l'éditeur et identité de l'éditeur (OQ-31). (utilisateur, ne bloque pas la construction ; le contrôle réel attend)

### À créer chez Google (par l'utilisateur, quand il veut l'essai réel)

1. Aller sur https://console.cloud.google.com, créer un projet « SyncSave » et activer « Google Drive API ».
2. Ouvrir « Google Auth Platform » (écran de consentement) : type d'utilisateurs « External », nom de l'application, adresse d'assistance, page d'accueil publique et page de confidentialité sur le même domaine.
3. Portées : ajouter seulement `https://www.googleapis.com/auth/drive.file`.
4. Clients : créer un client OAuth de type « Web application », avec pour seule adresse de retour `https://<adresse publique du Service>/oauth/google/callback`. Google exige HTTPS et un nom de domaine, pas une adresse IP.
5. Mettre l'identifiant client dans `SYNCSAVE_GOOGLE_CLIENT_ID` et le secret dans le fichier de secret sur roketlab, jamais dans Git ni dans une conversation.
6. Pour un premier essai, le mode « Testing » suffit : s'ajouter comme utilisateur de test. La connexion tombe au bout de 7 jours.
7. Avant de vrais joueurs : passer « In production », prouver la propriété du domaine dans Google Search Console et demander la vérification de la marque. Google annonce quelques minutes, ou 2 à 3 jours ouvrés si une personne relit.
