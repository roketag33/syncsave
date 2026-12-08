---
id: 3
type: story
title: "SyncSave élague l'historique chez le joueur et l'export marche même sans roketlab"
parent: epic-stockage-du-joueur
covers: [E08-REQ-27, E08-REQ-28, E08-REQ-29, E08-REQ-30, E08-REQ-31, E08-REQ-32, E08-REQ-33, E08-REQ-34, E08-REQ-35]
okrs: []
invariants: [INV-8, INV-9, INV-15, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
  - internal/server/api/prune.go
  - internal/server/store/history.go
after: [1, "7.2"]
refined: true
hitl: false
risk: high
---

# SyncSave élague l'historique chez le joueur et l'export marche même sans roketlab

## Description

En mode stockage du joueur, SyncSave tient la liste des Versions gardées et élague lui-même (INV-8, précision v1.6) : le Service, avec l'identifiant qu'il garde, supprime du WebDAV du joueur les blobs des Versions qu'il a élaguées, au plus tôt un jour après leur ligne, sans jamais toucher aux 10 dernières Versions, à celles de moins de 30 jours à son horloge, à la Tête ni à un Conflit ouvert (OQ-14, AD-04, AD-16). Une suppression qui échoue est retentée ; une Version gardée absente se signale. L'export du Démon lit les Têtes dans le stockage du joueur et marche même quand roketlab ne répond pas : c'est la promesse d'OQ-25. Personne n'intervient.

## Requirements

- **E08-REQ-27 — Élagage chez le joueur :** WHEN le Service élague une Version dont le blob est dans le stockage du joueur, il doit supprimer ce blob de ce stockage, au plus tôt un jour après la ligne de la Version.
- **E08-REQ-28 — Versions gardées :** Le Service ne doit supprimer du stockage du joueur aucun blob des 10 dernières Versions, des Versions reçues depuis moins de 30 jours à son horloge, de la Tête ni d'un Conflit ouvert.
- **E08-REQ-29 — Suppression retentée :** IF le stockage du joueur refuse ou ne répond pas pendant l'élagage, THEN le Service doit garder la trace du blob à supprimer et réessayer au passage suivant.
- **E08-REQ-30 — Seuls ses blobs :** Le Service ne doit supprimer du stockage du joueur que les clés de blob de ce Joueur qui nomment une Version élaguée.
- **E08-REQ-31 — Adresses joignables :** IF l'adresse d'un stockage du joueur se résout vers une adresse de bouclage, privée ou locale au lien, THEN le Service doit refuser de la joindre.
- **E08-REQ-32 — Version gardée absente :** IF le blob d'une Version gardée manque dans le stockage du joueur, THEN le Démon doit signaler l'échec avec un code stable, sans rien écrire sur l'Appareil.
- **E08-REQ-33 — Export par le stockage :** WHEN le joueur lance l'export sur un Appareil, le Démon doit lire dans le stockage du joueur le blob de chaque Tête qui y est rangée.
- **E08-REQ-34 — Export sans roketlab :** IF le Service ne répond pas pendant l'export, THEN le Démon doit exporter la dernière Tête connue de chaque Sauvegarde, lue dans le stockage du joueur avec l'identifiant de son état local.
- **E08-REQ-35 — Export partiel signalé :** IF une Tête ne peut pas être lue pendant l'export, THEN le Démon doit poursuivre avec les autres et nommer les Sauvegardes manquantes.

Critères propres à la story :

- L'élagage chez le joueur réutilise le passage de `internal/server/api/prune.go` (`PruneHistory`, `SweepBlobs`, `BlobGrace`) et oriente chaque suppression vers le stockage où vit le blob, selon l'emplacement enregistré par la 8.1 ; pour un blob chez le joueur, la trace en base n'est retirée qu'après une suppression réussie ou une réponse 404.
- Le Démon garde dans son état local la dernière Tête connue de chaque Sauvegarde, pour l'export sans Service ; aucune date d'Appareil ne sert à la choisir (INV-16).
- La garde contre les adresses internes (E08-REQ-31) vit dans le client WebDAV utilisé par le Service et sert aussi au test de connexion de la 8.4 ; les tests l'éprouvent avec un résolveur injecté, et le serveur WebDAV de test sur bouclage est admis par une option réservée aux tests.
- Les journaux de l'élagage donnent des comptes et des identifiants de Version, jamais une adresse de stockage ni un identifiant (Conventions de cohérence, Journaux).

## Invariants & Boundaries

- Binding invariants : `INV-8` (10 dernières Versions et Versions de moins de 30 jours gardées, aussi chez le joueur), `INV-9` (Version gardée absente et export partiel visibles), `INV-15` (l'export reste possible, même sans Service et quelle que soit la licence), `INV-16` (l'âge d'une Version se lit à l'heure de réception du Service).
- Must not change : la règle de rétention d'AD-04 et l'élagage du mode hébergé ; la Tête et les Versions d'un Conflit ouvert ne sont jamais élaguées ; SyncSave ne garantit pas une Version que le joueur ou son fournisseur supprime (PRD, INV-8 précision v1.6).
- Hors de cette story : connexion du stockage et synchro (8.1) ; panneau Stockage de l'espace compte (8.4) ; export depuis l'espace compte web (7.3) ; suppression à 90 jours de l'option hébergée (E09).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E08-REQ-27, E08-REQ-28 | 15 Versions d'une Sauvegarde chez le joueur, horloge du Service avancée de 31 jours, puis deux passages d'élagage à un jour d'écart | après le second passage, seuls les blobs des 10 dernières Versions et de la Tête restent dans le serveur WebDAV de test ; rien n'est supprimé au premier passage | test d'intégration, horloge du Service simulée |
| E08-REQ-28 (Conflit, 30 jours) | Versions d'un Conflit ouvert et Versions de 29 jours au-delà des 10 dernières | leurs blobs restent | test d'intégration |
| E08-REQ-29 | serveur WebDAV arrêté pendant l'élagage, puis relancé | aucune erreur fatale ; la trace du blob reste ; suppression faite au passage suivant | test d'intégration |
| E08-REQ-30 | fichier étranger et blob d'un autre Joueur placés dans le même stockage | aucun des deux n'est supprimé | test d'intégration |
| E08-REQ-31 | adresse de stockage qui se résout en `127.0.0.1`, `10.0.0.5`, `169.254.169.254` | le Service refuse de la joindre avec un code stable | test Go, résolveur injecté |
| E08-REQ-32 | blob d'une Version gardée retiré à la main du serveur WebDAV, puis `syncsave restore` de cette Version | échec avec un code stable ; fichiers de l'Appareil inchangés | test de bout en bout |
| E08-REQ-33 | `syncsave export --out <dossier>`, Service en marche | la Tête de chaque Sauvegarde, lue chez le joueur, écrite dans le dossier | test de bout en bout |
| E08-REQ-34 | Service arrêté, puis `syncsave export --out <dossier>` | la dernière Tête connue de chaque Sauvegarde écrite, lue chez le joueur | test de bout en bout |
| E08-REQ-35 | blob d'une Tête retiré, puis export | les autres Sauvegardes exportées ; la manquante nommée dans la sortie et par l'API locale | test de bout en bout |

Verify: Dans GitHub Actions, horloge du Service simulée et serveur WebDAV de test : après 15 Versions d'une Sauvegarde vieilles de 31 jours, l'élagage laisse dans le stockage du joueur les blobs des 10 dernières Versions et de la Tête, et un serveur WebDAV en panne retarde la suppression sans rien perdre ; Service arrêté, `syncsave export --out <dossier>` écrit la dernière Tête connue de chaque Sauvegarde, lue chez le joueur.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-stockage-du-joueur/epic-stockage-du-joueur.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-04 rétention ; AD-13 ; AD-16 ; AD-20 délai d'un jour)
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Invariants (INV-8 précision v1.6, INV-15) ; Périmètre (Ce que promet le stockage du joueur)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-globaux
- code — internal/server/api/prune.go ; internal/server/store/history.go

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve, née du redécoupage : la suppression chez le joueur est un domaine d'échec à part ; elle attend la 7.2, propriétaire de l'export par le Démon (E07-REQ-39).
- Assumption: Le Service exécute l'élagage chez le joueur, sur le passage horaire existant, parce qu'il garde l'identifiant et tourne même quand aucun Appareil n'est en ligne. `[HYPOTHÈSE]`
- Assumption: Le délai d'un jour entre l'élagage d'une ligne et la suppression du blob (`BlobGrace`, AD-20) vaut aussi chez le joueur. `[HYPOTHÈSE]`
- Assumption: Garde contre les requêtes forgées côté serveur : le Service ne joint ni bouclage, ni adresse privée, ni adresse locale au lien. `[HYPOTHÈSE]`
- Assumption: L'export sans Service écrit la dernière Tête connue de l'Appareil, pas forcément la Tête du compte ; la sortie le dit. `[HYPOTHÈSE]`
- Contrôle en plus (risque élevé) : un test de propriété génère des historiques au hasard et vérifie qu'aucun blob des 10 dernières Versions, de moins de 30 jours, de la Tête ou d'un Conflit ouvert n'est jamais supprimé.
