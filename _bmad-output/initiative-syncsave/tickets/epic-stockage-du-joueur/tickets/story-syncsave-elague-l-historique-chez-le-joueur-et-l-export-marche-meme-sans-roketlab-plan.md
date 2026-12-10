---
title: "8.3 — SyncSave élague l'historique chez le joueur et l'export marche même sans roketlab"
type: feature
ticket: 3
created: '2026-12-10'
status: built
baseline_revision: '43e0949f4388c79b361c0e603edd28acd9d93d27'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/tickets/story-syncsave-elague-l-historique-chez-le-joueur-et-l-export-marche-meme-sans-roketlab.md
  - AGENTS.md
  - internal/server/api/prune.go
  - internal/server/store/history.go
  - internal/client/blobtargets/webdav/webdav.go
  - internal/client/daemon/export.go
  - internal/client/daemon/storage.go
  - contracts/localapi/localapi-v1.yaml
warnings: [oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** E08-REQ-27, E08-REQ-28, E08-REQ-29, E08-REQ-30, E08-REQ-31, E08-REQ-32, E08-REQ-33, E08-REQ-34, E08-REQ-35 ; INV-8, INV-9, INV-15, INV-16

**Problem:** En mode stockage du joueur, `PruneHistory` marque déjà les blobs des Versions élaguées (`unreferenced_since`), mais `SweepBlobs` ignore `location = 'player'` : rien n'est jamais supprimé chez le joueur. L'export du Démon s'arrête à la première Tête illisible et exige le Service ; une restauration d'une Version dont le blob manque chez le joueur déplace la Tête du Service vers un blob absent.

**Approach:** Le passage horaire du pruner gagne un volet « stockage du joueur » : pour chaque blob `player` marqué depuis plus de `BlobGrace`, le Service verrouille sa ligne, supprime la clé chez le joueur avec l'identifiant qu'il garde (client WebDAV gardé contre les adresses internes), puis efface la ligne ; un échec garde la ligne. Le Démon garde la dernière Tête connue de chaque Sauvegarde, exporte en continuant après une Tête illisible, exporte hors ligne depuis le stockage du joueur, et refuse une restauration dont le blob manque chez le joueur.

## Boundaries & Constraints

**Always:** INV-8 (10 dernières Versions, Versions de moins de 30 jours à l'horloge du Service, Tête, Versions d'un Conflit ouvert : jamais supprimées, ni en base ni chez le joueur ; la règle reste celle de `pruneSave`, inchangée) ; INV-9 (Version gardée absente, export partiel, suppression échouée : visibles avec un code stable) ; INV-15 (l'export ne dépend ni de la licence ni du Service quand le stockage du joueur est connu localement) ; INV-16 (âge et délai lus à l'horloge du Service ; le Démon ne choisit aucune Tête par une date). La ligne `blobs` d'un blob `player` n'est retirée qu'après une suppression réussie ou un 404. Le Service ne supprime que `version.BlobKey(player, version)` d'une ligne `blobs` de ce Joueur sans ligne `versions`. Journaux : comptes, `version_id`, code stable ; jamais URL, identifiant, mot de passe ni chemin. Ne jamais lancer `go test` ni un binaire compilé (Defender) ; écrire les tests pour la CI.

**Never:** modifier la règle de rétention d'AD-04, `PruneHistory`/`pruneSave`, ni le balayage hébergé (`SweepBlobs`, `Prune`) au-delà de l'ajout ; déplacer des blobs entre stockages ; panneau Stockage web et test de connexion côté Service (8.4) ; export web (7.3) ; Google Drive/Dropbox (8.2) ; suppression à 90 jours (E09) ; aucune migration (la ligne `blobs` marquée sert de trace) ; aucun changement d'i18n ni de l'application de bureau ; ne pas suivre un proxy d'environnement dans le client gardé.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| E08-REQ-27 | élagage chez le joueur | 15 Versions `player` d'une Sauvegarde, reçues 31 j plus tôt ; passage 1, puis passage 2 un jour (+1 s) plus tard | passage 1 : 5 lignes `versions` retirées, aucun blob supprimé ; passage 2 : les 5 blobs supprimés du WebDAV et leurs lignes `blobs` retirées ; restent les blobs des 10 dernières (dont la Tête) | aucune erreur |
| E08-REQ-28 | Versions gardées | Versions d'un Conflit ouvert et Versions de 29 j au-delà des 10 dernières ; test de propriété sur historiques aléatoires | leurs blobs restent ; aucune clé supprimée n'appartient aux 10 dernières, aux < 30 j, à la Tête ni à un Conflit ouvert | aucune erreur |
| E08-REQ-29 | stockage en panne | WebDAV `Down()` pendant le passage, puis `Up()` | passage sans panique, erreur rendue et journalisée avec code `storage_unavailable` ; la ligne `blobs` reste ; le passage suivant supprime | trace gardée |
| E08-REQ-30 | seuls ses blobs | fichier étranger et blob d'un autre Joueur dans le même WebDAV | ni l'un ni l'autre supprimé | — |
| E08-REQ-31 | adresses internes | résolveur injecté qui rend `127.0.0.1`, `10.0.0.5`, `169.254.169.254` (et une IP littérale privée) | aucune connexion ; erreur `errors.Is(err, webdav.ErrAddressForbidden)`, `webdav.Code(err) == "storage_address_forbidden"` ; avec `AllowLoopback` (tests seulement) le bouclage passe, pas `10.0.0.5` | refus |
| E08-REQ-32 | Version gardée absente | blob d'une Version `player` de l'historique retiré du WebDAV, puis `Restore` | `OpError` code `storage_blob_missing` (410 à l'API locale) ; aucun commit au Service ; fichiers de l'Appareil inchangés | refus |
| E08-REQ-33 | export, Service en marche | `Export(out)` | Tête de chaque Sauvegarde lue chez le joueur (409 `blob_in_player_storage`), écrite ; `offline` faux | — |
| E08-REQ-34 | export sans Service | Service arrêté, `st.Storage` connu | dernière Tête connue de chaque Sauvegarde lue chez le joueur, écrite ; `offline: true` ; sans stockage local : `service_unreachable`, rien créé (comportement 7.2) | — |
| E08-REQ-35 | export partiel | blob d'une Tête retiré, puis export | les autres Sauvegardes écrites ; `missing` nomme la clé, la Version et le code `storage_blob_missing` ; CLI : liste et code de sortie 1 | continue |

</intent-contract>

## Code Map

- `internal/server/store/history.go` — `pruneSave` marque déjà `blobs.unreferenced_since` pour toutes les locations ; `SweepBlobs` (location `service`) : ne pas changer. Ajouter `SweepPlayerBlobs`. `foreignKeyViolation`, `s.now()` (horloge du Service ; `store.SetClock` dans `export_test.go` pour les tests du paquet).
- `internal/server/store/sync.go` — `Commit` : `INSERT INTO versions` prend un verrou de clé sur la ligne `blobs` (FK), donc un `SELECT … FOR UPDATE` sur cette ligne sérialise suppression et nouveau commit ; `UPDATE blobs SET unreferenced_since = NULL`.
- `internal/server/store/storage.go` — `StorageConnection(ctx, player)`, `ErrStorageNotConnected`.
- `internal/server/api/prune.go` — `Prune`, `RunPruner`, `BlobGrace`, `errorWithoutPath`. `internal/server/api/storage.go` — `storageAAD(player, kind, url, username)` pour `Sealer.Open`. `internal/server/credentials` — `*Sealer`.
- `cmd/syncsave-server/main.go` (partagé) — l. ~275 lance `api.RunPruner` si `blobs != nil` ; `sealer` déjà construit.
- `internal/client/blobtargets/webdav/webdav.go` — `Store.Delete` (404 = succès), `Code`, `unavailable`, `newHTTPClient` (modèle des délais). `webdavtest/webdavtest.go` (partagé) — `Files`, `Tamper`, `Down/Up` ; ajouter `Remove`, `Place`.
- `internal/client/daemon/export.go` — `Export`, `exportHead`, `playerBlobError` (ErrNotFound → aujourd'hui `service_error`). `storage.go` — `playerBlob` (redemande l'identifiant au Service), `readPlayerBlob`, `storageStore`, `storageError`, `errStorageBlocked`. `conflicts.go` — `Restore` (commit sans vérifier le blob). `sync.go` — `refresh` (flux des changements, `out.Full`). `daemon.go` — codes (`CodeVersionGone`…).
- `internal/client/state/state.go` — `State`, `SaveState.ServiceHead` (seulement les Sauvegardes suivies ici), `StorageState`.
- `internal/client/localapi/localapi.go` l. ~636 — correspondance code → statut HTTP.
- `cmd/syncsave/export.go` — `printExport`, `runExport`.
- `contracts/localapi/localapi-v1.yaml` — en-tête des codes, `/v1/exports`, `ExportResult`, 410 de la restauration.
- Tests existants à garder verts : `internal/client/daemon/exportsaves_test.go` (export hors ligne sans stockage → `service_unreachable`, rien créé ; l'export n'écrit rien dans l'état), `internal/e2e/storage_review_test.go`, `internal/server/api/history_test.go` (`fakePruneStore`, signatures `Prune`/`RunPruner` inchangées).

## Tasks & Acceptance

**Execution:**
- [x] `internal/client/blobtargets/webdav/guard.go` (nouveau) -- `ErrAddressForbidden`, `CodeAddressForbidden = "storage_address_forbidden"`, `Resolver` (interface `LookupIPAddr`), `GuardOptions{Resolver; AllowLoopback (tests seulement); TLSConfig}`, `NewGuardedHTTPClient(GuardOptions) *http.Client`, `ForbiddenIP(net.IP) bool` (bouclage, privé, lien local unicast/multicast, non spécifié, multicast) ; le `DialContext` résout l'hôte, refuse si une seule adresse est interdite, puis compose l'adresse IP résolue (pas de second DNS) ; `Proxy: nil`, pas de redirection suivie, délais de `newHTTPClient`. `webdav.go` : `Code` teste `ErrAddressForbidden` en premier -- E08-REQ-31.
- [x] `internal/client/blobtargets/webdav/guard_test.go` -- résolveur injecté, IP littérales, `AllowLoopback`, aucun appel au serveur refusé ; contre `webdavtest` avec `TLSConfig` de son client -- E08-REQ-31.
- [x] `internal/client/blobtargets/webdav/webdavtest/webdavtest.go` -- ajouter `Remove(p)` et `Place(p, data)` (crée les dossiers parents), sous `turn` -- outils des tests.
- [x] `internal/server/store/history.go` -- `SweepPlayerBlobs(ctx, grace, del func(context.Context, SweptBlob) error) (PlayerSweepStats{Deleted, Failed int}, error)` : candidats `location='player'`, `unreferenced_since < now-grace`, sans ligne `versions` ; pour chacun une transaction `SELECT … FOR UPDATE SKIP LOCKED` aux mêmes conditions, `del`, puis `DELETE` de la ligne ; `del` en erreur → rollback, ligne gardée, erreur jointe ; FK 23503 → ligne gardée sans erreur -- E08-REQ-27, E08-REQ-29, E08-REQ-30.
- [x] `internal/server/store/history_test.go` (ou nouveau `playersweep_test.go`) -- délai d'un jour, échec gardé puis réussi, ligne `service` jamais rendue, test de propriété (historiques aléatoires, horloge simulée, graine journalisée) -- E08-REQ-27, E08-REQ-28.
- [x] `internal/server/api/prune.go` -- `PlayerStorage{Store PlayerPruneStore; Sealer *credentials.Sealer; HTTPClient *http.Client (nil : NewGuardedHTTPClient({}))}`, `PlayerPruneStore` (`SweepPlayerBlobs`, `StorageConnection`), `PrunePlayerStorage(ctx, PlayerStorage, log) error` (un `webdav.Store` par Joueur et par passage, ouvert depuis l'identifiant descellé ; après une erreur de stockage d'un Joueur, ses autres blobs échouent sans requête dans ce passage ; délai par suppression), `RunPrunerWith(ctx, st, blobs, player *PlayerStorage, log, every)` ; `RunPruner` l'appelle avec nil. Journal : `player_archives_deleted`, `player_archives_failed`, `version_id` et `code` des échecs -- E08-REQ-27, E08-REQ-29, E08-REQ-30, E08-REQ-31.
- [x] `internal/server/api/playerprune_test.go` (nouveau) -- Service réel (pgtest) + `webdavtest`, client gardé `AllowLoopback` avec la racine TLS du serveur, horloge simulée par décalage SQL des dates (comme `TestPruneDeletesSweptBlobFiles`) : cas 15 Versions, Conflit ouvert et 29 j, panne puis reprise, fichier étranger et autre Joueur, aucun secret dans le journal -- E08-REQ-27 à E08-REQ-30.
- [x] `cmd/syncsave-server/main.go` -- si `sealer != nil`, `api.RunPrunerWith(..., &api.PlayerStorage{Store: st, Sealer: sealer}, ...)` ; sinon inchangé.
- [x] `internal/client/state/state.go` -- `KnownHead{Key, VersionID}`, champ `KnownHeads []KnownHead \`json:"known_heads,omitempty"\``, méthodes `SetKnownHead(key, *string)` (nil retire), `KnownHeadOf`; test dans `state_test.go` -- E08-REQ-34.
- [x] `internal/client/daemon/sync.go` -- dans `refresh`, après une réponse : `SetKnownHead` pour chaque `SaveInfo` ; si `out.Full`, retirer les clés absentes -- E08-REQ-34.
- [x] `internal/client/daemon/daemon.go` -- `CodeStorageBlobMissing = "storage_blob_missing"`.
- [x] `internal/client/daemon/export.go` -- `ExportResult` gagne `Offline bool \`json:"offline"\`` et `Missing []ExportMissing \`json:"missing"\`` (jamais nil) ; `ExportMissing{Key, VersionID, Code, Message}` ; une Tête illisible (OpError autre que `invalid_path`) va dans `Missing` et l'export continue ; `invalid_path` (écriture locale) et un contexte terminé arrêtent comme avant ; Service injoignable (`service_unreachable` sur `Saves`) avec `st.Storage` non nil → export hors ligne des Têtes connues (`SaveState.ServiceHead` d'abord, puis `KnownHeads`), lues par `readPlayerBlob` sans appel au Service, `Offline: true` ; sans `st.Storage` → erreur 7.2 inchangée ; `storage_auth_failed` mémorisé → chaque Tête manquante avec ce code, aucune requête ; `playerBlobError` : ErrNotFound → `storage_blob_missing` -- E08-REQ-33, E08-REQ-34, E08-REQ-35, INV-15.
- [x] `internal/client/daemon/conflicts.go` + `storage.go` -- avant le commit de `Restore`, si la Version a `BlobLocation == player`, vérifier sa présence (`Stat`, même relecture de l'identifiant que `playerBlob`) : absente → `storage_blob_missing`, rien commis ; stockage en erreur → `storageError` -- E08-REQ-32.
- [x] `internal/client/localapi/localapi.go` -- `storage_blob_missing` → 410.
- [x] `cmd/syncsave/export.go` + test -- `printExport` dit hors ligne (« dernières Têtes connues de cet appareil, lues dans votre stockage ; le compte peut en avoir de plus récentes ») et liste les manquantes ; code de sortie 1 si `Missing` non vide -- E08-REQ-34, E08-REQ-35.
- [x] `contracts/localapi/localapi-v1.yaml` -- code `storage_blob_missing` (410) depuis 8.3 dans l'en-tête et la restauration ; `/v1/exports` : partiel, hors ligne ; `ExportResult.offline`, `ExportResult.missing`, schéma `ExportMissing` -- contrat.
- [x] `internal/client/daemon/*_test.go`, `internal/e2e/storage_prune_test.go` (nouveau) -- export partiel, hors ligne (Service arrêté), restauration d'un blob absent (fichiers inchangés, Tête du Service inchangée), Têtes connues tenues par le flux -- E08-REQ-32 à E08-REQ-35.

**Acceptance Criteria:**
- E08-REQ-27: WHEN the second pruning pass runs one day and one second after the rows were pruned, the Service shall leave in the WebDAV test server only the blobs of the 10 latest Versions, the Head among them.
- E08-REQ-29: WHILE the WebDAV server is down, the pruning pass shall return an error without panicking and keep every `blobs` row it could not delete.
- E08-REQ-31: WHEN the storage address resolves to a loopback, private or link-local address, the Service's WebDAV client shall refuse the connection with code `storage_address_forbidden`.
- E08-REQ-34: WHEN the Service is stopped and the Device keeps the storage credential, `syncsave export --out <dir>` shall write the last known Head of every Save of the account and say the export ran offline.
- E08-REQ-35: IF one Head cannot be read, THEN `syncsave export` shall write the others, name the missing Save in its output and in `missing` of the local API, and exit 1.
- INV-16: The Daemon shall choose an offline Head only from Heads the Service gave, never by a date of the Device.

## Implementation Notes

- Les Têtes connues ne viennent que du flux des changements (`refresh`), lu avant l'envoi de la file : les commits de l'Appareil lui-même passent par `SaveState.ServiceHead`, que l'export hors ligne lit en premier. Un Appareil mis à jour depuis une version antérieure ne connaît les Sauvegardes qu'il ne suit pas qu'après un changement de celles-ci ou une liste complète.
- Hors ligne, une Tête rangée au Service (pas chez le joueur) ne peut pas être lue : elle sort dans `missing` avec `storage_blob_missing` et un message qui le dit.
- `npm run generate` a aussi régénéré `apps/desktop/src-tauri/local-api-routes.json`, en retard sur le contrat depuis la 7.4 (route `/v1/purchases`).
- Aucun test lancé localement (Defender) : `gofmt`, `go vet` (linux et windows), `go mod verify`, `go mod tidy -diff`, les compilations CGO_ENABLED=0 et `npm run typecheck` passent ; les tests sont pour la CI.

## Plan Change Log

- 2026-12-10 : fin de construction reprise par l'orchestrateur (le constructeur a rendu la main avant de commiter) ; vérifications relancées sur tout le module.

## Review Triage Log

Revue légère, 6 constats :
- corrigé : Têtes connues d'un Appareil mis à jour depuis une version antérieure (indicateur `known_heads_complete`, liste complète demandée une fois) ;
- corrigé : erreurs de base de l'élagage chez le joueur toujours journalisées ;
- corrigé : liste des codes de `ExportMissing.code` marquée non exhaustive ; hors ligne, `storage_blob_missing` peut désigner une Tête gardée au Service ;
- accepté sans code : ce même point, documenté dans le contrat ;
- rejeté : test de propriété en partie tautologique (ses contrôles utiles existent dans le même test) ;
- reporté (moyen, décision d'architecture) : un même contenu revenu pendant la suppression chez le joueur recrée la ligne du blob au commit, la Tête pointe vers un fichier absent ; même course que le balayage hébergé (AD-20) ; demande une tombe ou une vérification au commit.

## Design Notes

- Verrou plutôt que « supprimer la ligne puis le fichier » (choix du balayage hébergé) : chez le joueur, un Appareil peut renvoyer le même blob pendant la suppression ; tenir `FOR UPDATE` sur la ligne `blobs` pendant le `DELETE` WebDAV force tout `Commit` concurrent à attendre, puis à échouer sur la FK et à renvoyer le blob. `SKIP LOCKED` évite d'attendre un commit en cours.
- Pas de migration : la ligne `blobs` marquée est la trace (E08-REQ-29). `[HYPOTHÈSE : une ligne `player` d'un Joueur sans stockage connecté reste et se retente à chaque passage, journalisée en compte.]`
- `[HYPOTHÈSE : export partiel → code de sortie 1, pour qu'un script le remarque.]` `[HYPOTHÈSE : hors ligne, sans identifiant de stockage local, l'export garde le refus `service_unreachable` de la 7.2 (rien à lire chez le joueur).]` `[HYPOTHÈSE : une adresse qui se résout en plusieurs IP est refusée dès qu'une seule est interne.]`
- Les Têtes connues viennent du flux des changements (`refresh`), jamais d'une date : l'export en ligne n'écrit toujours rien dans le dossier d'état (test 7.2).

## Verification

**Commands:**
- `gofmt -l $(git ls-files '*.go') internal/client/blobtargets/webdav/guard.go` -- expected: aucune sortie (ajouter les nouveaux fichiers à la liste)
- `go vet ./...` puis `GOOS=windows go vet ./...` -- expected: succès
- `go mod tidy -diff` -- expected: aucune différence
- `CGO_ENABLED=0 go build ./...` -- expected: succès

**Manual checks (if no CLI):**
- Ne jamais lancer `go test` (Defender) : relire chaque test écrit contre la matrice ; la CI les lance.

## Auto Run Result

Status: built (en attente de la CI ; aucun test lancé sur ce poste, règle Defender).
Contrôles locaux : gofmt vide, go vet (linux, windows), go mod tidy -diff, CGO_ENABLED=0 go build ./....
Contrat changé : contracts/localapi/localapi-v1.yaml (storage_blob_missing, ExportResult.offline et missing, ExportMissing) ; client de bureau régénéré.
followup_review_recommended: true

## Revue de suivi (2026-12-10)

Revue critique de suivi, après fusion sur `main` (base `856d005`). Aucun test lancé sur ce poste (règle Defender) : les tests écrits sont pour la CI.

### Constats

Vérifié sans défaut :

- **Versions gardées (AD-04, INV-8)** : `pruneSave` est inchangé ; `SweepPlayerBlobs` ne prend qu'une ligne `player` marquée depuis plus d'un jour et qu'aucune ligne `versions` du Joueur ne nomme, condition reprise sous verrou. La Tête et les Versions d'un Conflit ouvert gardent leur ligne `versions`, donc leur blob. Une ligne `blobs` n'a qu'un emplacement : la seule copie d'une Version gardée n'est jamais visée.
- **Verrous** : `FOR UPDATE SKIP LOCKED` n'attend jamais. Un commit en cours (verrou `KEY SHARE` de la clé étrangère) fait sauter la ligne. Un commit validé entre la liste des candidats et le verrou efface la marque (`UPDATE blobs`), et le `SELECT … FOR UPDATE` relit la ligne modifiée : elle est sautée. Pas de cycle de verrous avec `Commit` (save puis blob d'un côté, blob seul de l'autre).
- **Isolation entre Joueurs** : la liste des candidats est globale, mais chaque suppression passe par le `webdav.Store` ouvert avec l'identifiant du Joueur de la ligne (AAD liée au Joueur) et vise `version.BlobKey(joueur, version)`. Un fichier d'un autre Joueur ou un fichier étranger n'est jamais visé.
- **Garde SSRF** : le client résout le nom, refuse dès qu'une seule adresse est interdite, puis se connecte à l'adresse résolue (pas de second DNS, donc pas de rebinding). Il ne suit ni proxy d'environnement ni redirection : un 3xx sur DELETE est une erreur et la ligne reste. Les IPv4 mappées sont jugées comme IPv4, les zones IPv6 passent par le résolveur.
- **Export** : chaque Tête est vérifiée contre son id ; `version.Extract` ne laisse rien en cas d'échec ; rien n'est écrit dans l'état ; les Têtes hors ligne viennent du Service seul (INV-16).

Défauts relevés :

| # | Gravité | Constat |
|---|---|---|
| R1 | moyenne | Course reportée par la construction : l'archive d'une Version élaguée est supprimée chez le joueur alors qu'un Appareil renvoie le même contenu. Le Démon la trouve présente (`Upload`, puis `Stat`) juste avant la suppression, puis son commit arrive juste après : `recordPlayerBlob` recrée la ligne, et la Tête nomme un fichier absent. |
| R2 | moyenne | Garde SSRF incomplète : l'espace partagé CGNAT `100.64.0.0/10` n'est pas refusé, ni `0.0.0.0/8`, `192.0.0.0/24`, `198.18.0.0/15`, `240.0.0.0/4` (diffusion comprise), `fec0::/10`, `100::/64`, Teredo, ni une IPv4 interne cachée dans une IPv6 par NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`), 6to4 (`2002::/16`) ou la forme compatible (`::a.b.c.d`). |
| R3 | moyenne | Adresse du stockage dans le journal : l'erreur jointe que rend le passage, journalisée par « player archive sweep failed », recopie le texte des erreurs de transport. Une erreur TLS (« certificate is valid for …, not `<hôte>` ») y met l'hôte du stockage. |
| R4 | moyenne | Export « même sans roketlab » : le repli hors ligne ne joue que pour une erreur de transport. Derrière Traefik (déploiement prévu), un Service arrêté répond 502 ou 504, ou 404 quand le conteneur a disparu : l'export échoue alors en `service_error` au lieu de lire le stockage du joueur. |
| R5 | basse | Changement de Joueur (`adopt`) : `KnownHeads` et `KnownHeadsComplete` restent, contrairement aux autres données du Joueur précédent. |
| R6 | basse | Violation de clé étrangère sur la suppression de la ligne après la suppression WebDAV : la ligne restait, sans erreur, alors que l'archive était déjà partie. Le cas est inatteignable grâce au verrou, mais il était tu. |

### Corrections

- **R1** (`internal/client/daemon/storage.go` `recheckPlayerBlob`, appelé par `send` dans `sync.go`) : après un commit accepté, ou un 409 `head_changed` où la Version est gardée dans un Conflit, le Démon vérifie l'archive (`Stat`) et la réécrit depuis son archive locale si elle manque. Une fois le commit fait, une ligne `versions` nomme l'archive et aucune suppression du Service n'est en attente : une vérification suffit. Coût : un PROPFIND par commit. Pas de migration ni de changement de contrat. Test : `internal/e2e/storage_prune_test.go` `TestE2EStorageArchiveWrittenAgainAfterCommit` (archive retirée juste avant que le Service valide le commit).
- **R2** (`internal/client/blobtargets/webdav/guard.go` `ForbiddenIP`) : plages ci-dessus refusées ; IPv4 incluse dans une IPv6 jugée comme IPv4. Tests : `TestForbiddenIP` (bornes CGNAT, plages, NAT64, 6to4, forme compatible) et `TestGuardedClientRefusesInternalAddresses` (noms résolus en `100.64.0.1` et `64:ff9b::a00:5`, IP littérale `100.100.100.100`).
- **R3** (`internal/server/api/prune.go` `pruneError`) : l'erreur d'une suppression n'a plus pour texte que son code stable ; la cause reste lisible par `errors.Is` (le code `webdav.Code` est inchangé). Test : `internal/server/api/playerprune_test.go` `TestPrunePlayerStorageHidesHostOfTransportError` (certificat valide pour d'autres noms : ni le journal ni l'erreur ne nomment l'hôte).
- **R4** (`internal/client/daemon/export.go` `serviceDown`) : repli hors ligne aussi pour une réponse 5xx et pour un 404 dont le corps n'est pas un problème du Service. Sans identifiant de stockage local, le comportement de la 7.2 est inchangé. `[HYPOTHÈSE : une réponse 5xx, Service dont la base est tombée compris, vaut un Service qui ne répond pas ; l'export lit alors les dernières Têtes connues et le dit (offline: true).]` Tests : `prunereview_internal_test.go` `TestServiceDown` et `TestE2EStorageExportOfflineBehindProxy` (502 et 404 de proxy). Description de `POST /v1/exports` complétée dans `contracts/localapi/localapi-v1.yaml`, sans changement de schéma ; `apps/desktop/src/api/generated/schema.ts` reporté à la main, ligne pour ligne : `node_modules` absent du worktree, `npm run generate` non lancé. Le job `desktop` de la CI le vérifiera.
- **R5** (`internal/client/daemon/daemon.go` `adopt`) : les Têtes connues du Joueur précédent sont oubliées. Test : `TestAdoptForgetsKnownHeadsOfFormerPlayer`.
- **R6** (`internal/server/store/history.go`) : ce cas est rendu en erreur, donc journalisé. Test de la course voisine : `playersweep_test.go` `TestSweepPlayerBlobsSkipsAnArchiveCommittedDuringThePass` (un candidat recommis pendant le passage n'est pas donné à `del`, sa ligne reste et sa marque est effacée).

Pas de migration ; pas de changement de schéma de contrat. Seule une description du contrat local change (R4).

### Restes

- **Course résiduelle (basse)** : un DELETE WebDAV dont le client abandonne l'attente (délai d'une minute) alors que le serveur supprime plus tard garde la ligne marquée. Un commit du même contenu peut alors passer, et sa revérification arriver avant la suppression tardive. Si la revérification de R1 échoue (stockage injoignable juste après le commit), le Démon journalise sans réessayer. Recommandation, si un cas est observé : une tombe des suppressions chez le joueur (migration 0012) que `recordPlayerBlob` consulte pour exiger un nouvel envoi, ou une liste de « blobs à revérifier » dans l'état du Démon.
- **Stockage sur réseau local (question ouverte)** : la garde refuse un Nextcloud joint par une adresse privée, par exemple hébergé sur le réseau de roketlab ou résolu en adresse privée par un DNS local. Pour ce Joueur, l'élagage n'aboutit jamais : les lignes `player` s'accumulent, avec une erreur par blob et par passage dans le journal. `[HYPOTHÈSE : pas de liste d'autorisation tant que l'utilisateur n'a pas tranché ; faut-il une option d'exploitation, par exemple une liste d'hôtes ou de réseaux admis, pour un stockage sur le réseau de roketlab ?]`
- **Durée du verrou (basse)** : la ligne reste verrouillée pendant la suppression WebDAV, jusqu'à `PlayerDeleteTimeout` (une minute). Un commit du même contenu attend jusque-là en tenant le verrou de sa Sauvegarde, puis échoue en 500 ; le Démon réessaie. À abaisser à 30 s si c'est observé.
- **Divers (bas)** : un 404 sur DELETE vaut succès, donc une adresse de base devenue fausse laisse des fichiers orphelins, sans perte. Le SSRF reste possible vers tout port d'un hôte public. Nextcloud met les fichiers supprimés à la corbeille : le quota ne se libère qu'à son expiration. Le journal compte une erreur par blob d'un Joueur dont le stockage est en panne.

### Journal

- 2026-12-10 : `_bmad/custom/config.user.toml` recréé ; story, plan, code de la 8.3 relus (`guard.go`, `SweepPlayerBlobs`, `prune.go`, `Commit`/`recordPlayerBlob`, flux d'envoi du Démon, export, `adopt`).
- Corrections R1 à R6 et leurs tests ; `gofmt -l .` vide, `go vet ./...`, `GOOS=windows go vet ./...`, `go mod tidy -diff`, `CGO_ENABLED=0 go build ./...` : succès. Tests non lancés (Defender), pour la CI (Postgres embarqué, serveur WebDAV de test).
