---
title: "SyncSave — Architecture spine de l'initiative"
template: arch-spine
label: "Architecture Spine"
version: 1.2.1
category: delivery
status: draft
created: 2026-12-07
updated: 2026-12-22
sources:
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - _bmad-output/initiative-syncsave/initiative-syncsave.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/research-architecture-synchronisation-sauvegardes/research-architecture-synchronisation-sauvegardes.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - _bmad-output/initiative-syncsave/brief-syncsave/brief-syncsave.md
  - NOTES-REPRISE.md
---

# SyncSave — Architecture spine de l'initiative

## Table des matières

- [Contexte et invariants hérités](#contexte-et-invariants-hérités) : sources, OKR et invariants à tenir, contraintes fixées par l'utilisateur.
- [Radar de couplage](#radar-de-couplage) : les signaux des notes « Saved for this epic » qui touchent plusieurs epics.
- [Paradigme et frontières](#paradigme-et-frontières) : composants, propriété des données, sens des dépendances.
- [Invariants et décisions](#invariants-et-décisions) : AD-01 à AD-27, réponses retenues à OQ-16…OQ-23, vérification contre les OKR et les INV.
- [Conventions de cohérence](#conventions-de-cohérence) : noms, formats, erreurs, chemins locaux ; les sept états d'une Sauvegarde et leurs transitions.
- [Pile technique](#pile-technique) : langages, bibliothèques et versions à épingler ; pilote fichiers à la place de MinIO.
- [Socle structurel et exploitation](#socle-structurel-et-exploitation) : déploiement sur roketlab, limites (0,80 cœur attribué), copie hors machine, recette entre Appareils, monorepo, modèle de données.
- [Index des contrats](#index-des-contrats) : les contrats partagés, leur epic propriétaire et leur chemin.
- [Carte des capacités](#carte-des-capacités) : E01 à E10 vers modules et décisions.
- [Décisions explicitement reportées](#décisions-explicitement-reportées) : ce qui attend un `arch-epic` ou un spike.
- [Questions ouvertes](#questions-ouvertes) : ce qui reste à l'utilisateur ; statut des questions tranchées par délégation.
- [Écarts relevés dans le PRD](#écarts-relevés-dans-le-prd) : points 1 à 6 repris par le PRD v1.6.0 ; point 7 tranché par délégation ; points 8 et 9 de la v1.2.0.
- [Hypothèses](#hypothèses) : les choix faits sans l'utilisateur, à valider.

## Contexte et invariants hérités

**Lecteurs.** Le fondateur, la Product Owner (découpage en stories), l'UX et les agents de code. Ce document fixe ce que deux epics construits séparément pourraient faire de façon incompatible. Le reste descend dans les `arch-epic`.

**Sources.** [L'initiative](../initiative-syncsave.md), [le PRD](../prd-syncsave/prd-syncsave.md) (source du périmètre), [la recherche technique](../research-architecture-synchronisation-sauvegardes/research-architecture-synchronisation-sauvegardes.md), [le contexte de roketlab](../contexte-infra-et-usage.md), [le brief](../brief-syncsave/brief-syncsave.md) et [les notes de reprise](../../../NOTES-REPRISE.md) (section 3 = exigences), plus [le registre des décisions déléguées](../decisions-deleguees-2026-12-07.md). Aucune `arch-enterprise` parente n'existe. Le premier code vient de la story 1.1 (`cmd/syncsave-server`, `internal/server/`, `i18n/`, `web/`, `deploy/roketlab/`), aux emplacements de la section [Monorepo](#monorepo).

**Rédaction.** Ce document a été écrit sans l'utilisateur. Chaque choix fait à sa place porte la marque `[HYPOTHÈSE : …]`. Les décisions reprises des notes de reprise ou de l'infra existante portent `[ADOPTÉ]`. Le 2026-12-07, l'utilisateur a demandé « tranche tout toi-même » : les décisions prises sur cette délégation portent `[DÉCISION DÉLÉGUÉE 2026-12-07]`, renvoient au registre, et l'utilisateur peut les reprendre à tout moment. Go et Postgres sont épinglés par le code de la story 1.1 ; les autres versions n'ont pas été vérifiées sur le web et s'épinglent au début de leur epic.

**Version 1.2.0 (2026-12-07).** Report des décisions déléguées du 2026-12-07 qui touchent l'architecture. Changements :
- **Pas de MinIO** (OQ-29) : AD-12 passe au pilote fichiers de `BlobStore`, sur un volume Docker sauvegardé par restic, avec écriture atomique et une suite de conformité commune. AD-18, AD-19, AD-20, la pile, le schéma de déploiement, les limites (0,80 cœur attribué sur trois conteneurs, 0,20 en réserve), le réseau interne et l'index des contrats suivent.
- **Sept états de Sauvegarde**, ceux du PRD, avec leurs transitions ; `absent` disparaît (AD-07, conventions).
- **Exception bornée d'INV-16** écrite explicitement : TLS et licence hors ligne de 30 jours (AD-16, OQ-30).
- **Recette entre Appareils** (OQ-7) ; **supervision** par GlitchTip et les healthchecks Docker (OQ-27) ; **deux projets GlitchTip** et DSN facultatif (OQ-28, AD-21).
- **Réponses à OQ-16…OQ-23 retenues** ; **WebDAV seul au MVP** pour le stockage du joueur (OQ-9, AD-13).
- Autres décisions du registre reportées là où elles touchent une AD : OQ-11 (AD-21), OQ-14 et OQ-15 (AD-04, AD-11), OQ-25 (AD-13), OQ-26 (AD-14), paiement et OQ-30 (AD-15), inscriptions scriptées (AD-19), UXQ-7 (AD-09), OQ-12 et OQ-24 (reports, vérification).
- Go 1.27.4 et Postgres 19.0 ratifiés depuis le code de la story 1.1.
- Aucun identifiant AD n'a changé, aucun n'a été ajouté. Aucun emplacement du monorepo n'a bougé.

**Version 1.1.0.** Ce document est aligné sur le PRD v1.6.0 (liste « Suites à reporter dans les autres documents » du PRD). Changements : nouveaux paliers d'OKR-5 (10 / 5 / 3 min) ; AD-16 accordé avec INV-16 et la date de l'Appareil affichée comme simple information (UX, CONF-3) ; AD-14 accordé avec INV-20, avec ce qui change si OQ-26 retient le code par e-mail ; AD-06 et AD-07 précisés pour INV-18 et INV-17 ; AD-21 mesure aussi OKR-5 ; INV-16 à INV-20 ajoutés à la vérification ; écarts 1 à 6 marqués comme repris par le PRD. Aucun identifiant AD n'a changé, aucun n'a été ajouté.

**OKR à tenir** (seuils dans [le PRD v1.6.0, section OKR](../prd-syncsave/prd-syncsave.md#okr)).

| OKR | Passable | Bon | Ce que l'architecture doit garantir |
|---|---|---|---|
| Sessions sans intervention (OKR-3) | 95 % | 99 % | porte avant le jeu, envoi après, rattrapage, service disponible |
| Délai d'envoi (OKR-4), p95 | 60 s | 15 s | envoi dès la sortie, une seule requête de validation, pas de file d'attente côté service ; durée mesurée par le client en horloge monotone (AD-16) |
| Première synchro (OKR-5), médiane | 10 min | 5 min | détection seule, appairage par code, aucun chemin saisi, aucune saisie avant la première synchro en essai (AD-14) ; durée mesurée par le client en horloge monotone (AD-16). Excellent : 3 min |
| Détection seule (OKR-6) | 85 % | 95 % | catalogue d'adaptateurs mis à jour à distance |
| Contre-mesures | CM-1 zéro perte ; CM-2 conflits < 1 % ; CM-3 pile < 1 cœur au p95 ; CM-4 liaisons fausses < 0,5 % | | |

**Invariants hérités** (texte dans [le PRD, section Invariants](../prd-syncsave/prd-syncsave.md#invariants)) : sauvegardes seulement (INV-1), aucun contenu protégé (INV-2), jamais d'écrasement non envoyé (INV-3), conflit à deux versions (INV-4), choix du joueur (INV-5), jamais l'horloge (INV-6), copie avant écriture (INV-7), historique de 10 versions (INV-8), échec visible (INV-9), auto-hébergé (INV-10), stockage portable (INV-11), ressources bornées (INV-12), trois langues (INV-13), aucun chemin à saisir (INV-14), licence jamais otage (INV-15), aucune horloge d'appareil (INV-16), premier rapprochement (INV-17), choix reporté (INV-18), rapports consentis (INV-19), aucun mot de passe SyncSave (INV-20).

**Contraintes fixées par l'utilisateur** `[ADOPTÉ]` : service auto-hébergé sur roketlab en Docker, sans Cloudflare ni cloud tiers ; Traefik v3 et CrowdSec devant ; GlitchTip réutilisé ; une pile par projet ; processeur déjà chargé (97 % au relevé) ; copie hors machine à prévoir ; code fermé, monorepo, dépôt GitHub privé ; Switch au cœur du MVP avec traduction d'identifiants ; deux émulateurs sur un même PC ; EN, FR, ES.

**Noms partagés.** Ce document reprend les noms du PRD tels quels : Joueur, Appareil, Code d'appairage, Licence, Option hébergée, Stockage, Adaptateur, Catalogue, Jeu, Sauvegarde, Version, Liaison locale, Conflit, Précommande. Il ajoute quatre noms techniques :

- **Cœur** : la bibliothèque Go qui porte le moteur de synchro, les adaptateurs, l'identité et l'état local.
- **Démon** : le binaire client `syncsave` (démon et ligne de commande), construit sur le Cœur.
- **Service** : le binaire serveur `syncsave-server`, déployé sur roketlab.
- **Tête** : la Version courante d'une Sauvegarde, tenue par le Service.

## Radar de couplage

Signaux extraits des notes « Saved for this epic » du PRD qui touchent plus d'un epic. Chaque signal pointe vers la décision qui le tient.

| Signal | Epics touchés | Tenu par |
|---|---|---|
| Comparaison à trois points par empreinte, refus 409 | E02, E04, E05, E06, E08, E10 | AD-05, AD-06 |
| Pierres tombales contre la résurrection | E02, E08 | AD-07 |
| Fichier temporaire, renommage atomique, fichier stable, fichier encore ouvert | E02, E04, E05, E06, E10 | AD-07 |
| Jamais de fichier vide ou rétréci | E02, tous les clients | AD-07 |
| Pas de sondage par liste, synchro sur événements | E02, E08, E09 | AD-17 |
| Identité à trois niveaux, quatre familles de clés, dossiers de profil énumérés | E02, E03, E10 | AD-08, AD-10 |
| Catalogue versionné face à l'instabilité Switch (R-1) | E02, E03, tous les clients | AD-09 |
| Pas d'horloge temps réel sur les consoles | E02, E05, E06 | AD-16 |
| Date de l'Appareil affichée comme simple information, durées monotones (INV-16) | E02, E04, E05, E06, E10 | AD-16, AD-21 |
| Choix d'un conflit reporté, jeu lancé sur la version de l'Appareil (INV-18) | E02, E04, E05, E06, E10 | AD-06 |
| rclone trop lourd pour les consoles | E06, E08 | AD-13 |
| Connexion d'un compte de stockage sur une console sans navigateur | E06, E07, E08 | AD-13, AD-14 |
| Appairage par code | E04, E05, E06, E07, E10 | AD-14 |
| Paddle ou Polar, clés de licence chez le marchand | E01, E07 | AD-15 |
| Pile Postgres, Redis, MinIO ; GlitchTip (signal du PRD ; retenu : Postgres et pilote fichiers, sans Redis ni MinIO, `[DÉCISION DÉLÉGUÉE 2026-12-07]`) | E01, E02, E09 | AD-12, AD-18, AD-21 |
| Réutiliser le Cœur sur Android (gomobile) | E02, E10 | AD-02, AD-03 |
| Steam reaper, gameID 64 bits, Flatpak et `~/.var/app` | E05 (seul) | reporté à E05 |
| Autosave et save state automatique de muOS | E06 (seul) | reporté à E06 |

## Paradigme et frontières

**Paradigme : médiateur, agents et adaptateurs** (AD-01). Le Service arbitre la Tête de chaque Sauvegarde. Le Démon agit sur chaque Appareil. Les Adaptateurs décrivent chaque émulateur sous forme de données. Le Service est un monolithe modulaire : un seul binaire, des modules internes séparés par paquet Go.

| Composant | Rôle | Données dont il est propriétaire | Epics |
|---|---|---|---|
| Cœur (`internal/core`) | moteur à trois points, identité, adaptateurs, écriture sûre | aucune donnée persistante en propre | E02, E03 |
| Démon `syncsave` | accroches, file d'envoi, API locale, état local | état local de l'Appareil : bases, Liaisons locales, file d'attente, coffre | E02, E04, E05, E06 |
| Application de bureau | interface de la zone de notification | aucune (cliente de l'API locale) | E04 |
| Plugin Decky | porte et sortie en mode Jeu, interface manette | aucune (cliente de l'API locale) | E05 |
| Client firmware | Démon ARM + scripts d'accroche + interface minimale | aucune hors état local | E06 |
| Application Android | Kotlin, accès SAF et DocumentsProvider | état local Android | E10 |
| Service `syncsave-server` | API, page, compte web, licences, catalogue, télémétrie | Joueur, Appareil, Licence, Sauvegarde, Version (métadonnées), Conflit, Catalogue | E01, E02, E07, E09 |
| Postgres | base du Service | toutes les métadonnées du Service | E01, E02 |
| Volume des blobs `syncsave-blobs` (privé) | blobs des Versions de l'option hébergée, écrits par le Service seul, par le pilote fichiers de `BlobStore` (AD-12) `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29]` | contenu des Versions hébergées | E02, E09 |
| Stockage du joueur | blobs des Versions du mode stockage du joueur ; WebDAV (Nextcloud) seul au MVP (AD-13) | contenu des Versions du joueur | E08 |

**Colonne vertébrale transverse.**
- **Authentification** : jeton d'Appareil porteur, émis par l'appairage (AD-14).
- **Locataire** : chaque ligne du Service porte l'identifiant du Joueur ; chaque requête filtre sur le Joueur du jeton (AD-14).
- **Audit** : le Service garde le journal des Versions et des Conflits ; il ne garde pas de journal d'actions séparé au MVP `[HYPOTHÈSE : l'historique des Versions suffit comme audit]`.
- **Mesure des OKR** : événements anonymes à accord explicite, relayés par le Service (AD-21).

```mermaid
flowchart TD
  subgraph Appareil
    UI[Interfaces : bureau, Decky, firmware] -->|API locale| D[Démon syncsave]
    D --> C[Cœur : moteur, identité, adaptateurs]
    C --> FS[Dossiers des émulateurs]
    D --> ST[(État local SQLite + coffre)]
  end
  D -->|HTTPS /v1| S[Service syncsave-server]
  D -->|blobs, mode stockage du joueur| BYO[(Stockage du joueur)]
  S --> PG[(Postgres)]
  S -->|interface BlobStore, pilote fichiers| M[(Volume des blobs privé)]
  S -->|erreurs, DSN facultatif| GT[GlitchTip]
  S -->|webhooks| PAY[Fournisseur de paiement]
  CAT[catalog/ dans le monorepo] -->|signé, publié| S
```

Les flèches suivent le sens des dépendances. Une Interface ne parle jamais au Service ni au Cœur directement : elle passe par le Démon (AD-03). Le Cœur ne connaît ni le réseau ni le Service : le Démon lui fournit les états à comparer.

## Invariants et décisions

### AD-01 — Topologie médiateur, agents, adaptateurs
- **Binds :** all.
- **Prevents :** un client qui synchronise en pair-à-pair, ou par miroir de dossiers, à côté du moteur commun.
- **Rule :** Le Service tient la Tête de chaque Sauvegarde, dans les deux modes de stockage. Le Démon décide localement par AD-05 et valide chaque changement de Tête auprès du Service. Aucun composant ne synchronise par miroir de dossier ni en pair-à-pair.
- **Why :** RetroArch, RomM, Tender et Steam convergent vers ce modèle (recherche, §4).

### AD-02 — Go pour le Cœur, le Démon et le Service, sans cgo
- **Binds :** E02, E03, E04, E05, E06, E07, E09 ; E10 pour la réutilisation du Cœur.
- **Prevents :** deux langages pour le même moteur, ou un binaire ARM impossible à compiler en croisé.
- **Rule :** Le Cœur, le Démon et le Service sont écrits en Go, dans un seul module Go. Chaque binaire se compile avec `CGO_ENABLED=0`. Les cibles du Démon sont `windows/amd64`, `linux/amd64`, `linux/arm64`, `linux/arm` (v7) et, depuis le 2027-01-01, `darwin/arm64` et `darwin/amd64`, réunies dans un seul fichier ; sous macOS, le Démon lit les processus, le volume et les horloges par des appels système, sans cgo. Les interfaces utilisent TypeScript (bureau, Decky) et Kotlin (Android). Exception bornée, confirmée par le spike 10.1 le 2026-12-22 : la bibliothèque Android (AAR) se lie par `gomobile bind`, qui exige cgo et le NDK. Elle ne change aucun autre binaire, qui reste en `CGO_ENABLED=0`. `gomobile` et `gobind` sont épinglés comme outils dans `go.mod`.
- **Why :** Grout prouve Go sur 17 firmwares ; un langage commun au client et au Service partage les types du protocole ; sans cgo, la compilation croisée reste triviale. Rust gagnerait en empreinte et en intégration mobile, au prix d'un second écosystème pour un développeur seul. Le PRD (E02) dit « cœur Go » : la décision le confirme.
- **Conséquences :** rcheevos (C) n'est pas lié ; le Cœur réimplémente en Go les règles de hachage dont le MVP a besoin (AD-08). SQLite passe par un pilote pur Go `[HYPOTHÈSE : modernc.org/sqlite ; spike E02 sur linux/arm v7, repli sur bbolt]`.

### AD-03 — Le Démon, seule autorité locale ; API locale
- **Binds :** E02, E04, E05, E06 ; E10 si le Cœur est réutilisé.
- **Prevents :** une interface qui écrit une sauvegarde, ou deux processus qui synchronisent le même dossier en même temps.
- **Rule :** Sur un Appareil, seul le Démon lit et écrit les Sauvegardes et l'état local. Les interfaces et les accroches appellent l'API locale du Démon. L'API locale écoute en HTTP sur `127.0.0.1`, avec un jeton lu dans un fichier réservé à l'utilisateur. Chaque opération de l'API locale existe aussi en sous-commande de la ligne de commande `syncsave`. Le Démon refuse une seconde instance sur le même état local (verrou de fichier). Sur Android, le Démon n'est pas un processus séparé : l'application exécute ses opérations dans son propre processus par la façade gomobile, sans API locale en écoute. Le Cœur reste seul à lire, écrire et décider : Kotlin n'exécute que six opérations sur des documents (lister, ouvrir, créer un fichier, créer un dossier, renommer, supprimer), sans décision. L'accès par SAF est confirmé par le spike 10.1 ; l'exécution des opérations du Démon dans l'application reste `[HYPOTHÈSE 2026-12-22]` jusqu'à la 10.3.
- **Why :** le plugin Decky (backend Python), les scripts des firmwares et l'application de bureau ont tous un client HTTP ; la ligne de commande sert les accroches sans démon permanent sur les consoles.

### AD-04 — Modèle de Version
- **Binds :** E02, E03, E06, E08, E09, E10.
- **Prevents :** deux formats de Version incompatibles entre le mode hébergé et le mode stockage du joueur, ou entre clients.
- **Rule :**
  - Une Version contient tous les fichiers d'une Sauvegarde, décrits par un manifeste : chemin relatif normalisé, taille, empreinte SHA-256 de chaque fichier.
  - L'identifiant d'une Version est `sha256:` suivi de l'empreinte du manifeste canonique (convention de cohérence « Manifeste »).
  - Le blob d'une Version est une archive tar compressée en zstd, rangée sous une clé dérivée de l'identifiant.
  - Chaque Version nomme sa Version parente. Une Version est immuable.
  - Le Service garde les 10 dernières Versions de chaque Sauvegarde, toutes celles reçues depuis moins de 30 jours (heure de réception du Service, AD-16), la Tête et toute Version d'un Conflit ouvert (INV-8) `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-14]`.
  - À la fin de l'option hébergée, le Service supprime les Versions hébergées du Joueur 90 jours plus tard, à l'heure du Service ; E09 exécute cette règle `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-15 ; à faire relire avant l'ouverture publique]`.
- **Why :** une sauvegarde Switch compte plusieurs fichiers (25 fichiers sur le PC du fondateur) ; une archive par Version donne une écriture atomique et une seule requête chez Google Drive ou Dropbox. Les sauvegardes sont petites : la déduplication par fichier ne vaut pas sa complexité.

### AD-05 — Décision à trois points, sur empreintes seulement
- **Binds :** E02 ; tous les clients.
- **Prevents :** une décision prise sur une date de modification, ou une écriture fondée sur une empreinte périmée.
- **Rule :**
  - Pour chaque Liaison locale, le Cœur compare la base (dernière Version synchronisée par cette Liaison), l'état local et la Tête connue.
  - Local seul changé : envoi. Tête seule changée : récupération. Les deux changés : Conflit. Rien de changé : rien.
  - Le Cœur calcule l'empreinte complète des fichiers locaux juste avant toute écriture d'une Version reçue. Aucun cache (taille, date) ne sert pour une Sauvegarde ; le cache par date reste permis pour le hachage des ROM (AD-08).
  - Aucune date ne participe à une décision.
- **Why :** une empreinte en cache, fondée sur une date fausse, ferait passer une modification non envoyée pour inchangée, puis l'écraserait (INV-3). Hacher quelques Mo coûte moins qu'une perte.

### AD-06 — Concurrence optimiste au Service ; les deux versions gardées
- **Binds :** E02, E04, E05, E06, E08, E09, E10.
- **Prevents :** un verrou global, ou un envoi concurrent qui remplace la Tête sans conflit.
- **Rule :**
  - Le Démon valide une Version en envoyant au Service l'identifiant de la Version et sa base attendue.
  - SI la Tête égale la base attendue, ALORS le Service fait de la Version la nouvelle Tête.
  - SI la Tête diffère de la base attendue, ALORS le Service garde la Version, ouvre un Conflit et répond 409 avec la Tête courante.
  - Le Service ne supprime jamais une Version d'un Conflit ouvert.
  - Le joueur tranche un Conflit sur un Appareil ; le Démon valide alors la Version choisie comme nouvelle Tête, avec la Tête courante pour base. L'autre Version reste dans l'historique.
  - **Choix reporté (INV-18)** : SI le joueur reporte son choix, ALORS `prepare` n'écrit rien et le jeu démarre sur la Version de cet Appareil. Le Conflit reste ouvert. À la sortie, `finish` envoie la nouvelle Version locale au Service, rattachée au Conflit ouvert, sans avancer la Tête ; le Conflit oppose alors la Tête et la dernière Version de cet Appareil `[HYPOTHÈSE : la Version jouée remplace la Version locale d'origine dans le Conflit ; les deux restent dans l'historique ; E02 fixe le détail]`.
  - La création concurrente d'une même Sauvegarde par deux Appareils aboutit à une seule Sauvegarde et à un Conflit (contrainte d'unicité sur la clé canonique).
- **Why :** c'est le refus 409 de RomM, étendu pour garder les deux versions (INV-4). Le même mécanisme sert le mode stockage du joueur (AD-13).

```mermaid
sequenceDiagram
  participant D as Démon
  participant B as Stockage (volume des blobs via le Service, ou stockage du joueur)
  participant S as Service
  D->>D: empreinte locale ≠ base, Tête connue = base
  D->>B: écrire le blob de la Version (clé = identifiant)
  D->>S: valider(Version, base attendue)
  alt Tête = base attendue
    S-->>D: 200, nouvelle Tête
  else Tête ≠ base attendue
    S-->>D: 409, Conflit ouvert, Tête courante
    D->>D: état « En conflit » (conflict), le joueur choisira (INV-5)
  end
```

### AD-07 — Écriture locale sûre
- **Binds :** E02, E04, E05, E06, E10.
- **Prevents :** une perte pendant l'écriture d'une Version reçue, et la propagation d'une suppression accidentelle.
- **Rule :**
  - Le Démon copie la Version locale dans le coffre local avant toute écriture d'une Version reçue (INV-7).
  - Le Démon écrit dans un fichier ou un dossier temporaire voisin, puis renomme ; pour un dossier, il échange l'ancien et le nouveau par renommage.
  - Contre une coupure de courant, l'écriture suit un ordre de points de durabilité : le coffre et son dossier ; puis le voisin temporaire, ses dossiers et le dossier qui le contient ; puis ce dernier après chacun des deux renommages ; alors seulement l'ancien contenu est supprimé et l'état local enregistre la Version écrite. Un système de fichiers qui ne sait pas vider un dossier sur le disque n'empêche pas l'écriture ; un disque en erreur l'arrête sans rien supprimer (`internal/core/fsx/fsx.go`).
  - Le Démon n'écrit jamais pendant que le processus de l'émulateur déclaré par l'Adaptateur tourne, sauf si l'Adaptateur déclare l'écriture sûre (spike, OQ-17).
  - Le Démon attend qu'une Sauvegarde soit stable (durée déclarée par l'Adaptateur) avant de l'envoyer.
  - Le Démon refuse d'envoyer une Version vide, ou plus petite que la moitié de sa base, sans confirmation du joueur `[HYPOTHÈSE : seuil de 50 %, réglable par Adaptateur]`.
  - À la première liaison (INV-17), SI l'Appareil et le Service ont chacun une Version et que leurs identifiants diffèrent, ALORS le Démon ouvre un Conflit, même si la version locale semble neuve. SI les identifiants sont égaux (même contenu), ALORS la Liaison prend cette Version pour base, sans Conflit.
  - Le Démon ne propage jamais seul une suppression : des fichiers disparus localement ne sont jamais un changement local à envoyer. Seule une action du joueur crée une pierre tombale `[HYPOTHÈSE : pas de suppression automatique au MVP]`.
  - Une Sauvegarde absente localement n'a pas d'état propre parmi les sept du PRD `[DÉCISION DÉLÉGUÉE 2026-12-07 : alignement sur le PRD]`. SI une Tête existe et que le dossier de la Liaison existe encore, ALORS elle s'affiche « En retard » et la récupération la restaure. SI le dossier de la Liaison a disparu, ALORS elle s'affiche « Échec » et le Démon ne recrée pas le dossier (AD-08) `[HYPOTHÈSE : la raison affichée et son code sont fixés par E02]`.
  - Sur Android, le Cœur écrit à travers un pilote SAF, avec le même coffre, le même voisin temporaire et le même échange (spike 10.1). Il relit ce qu'il a écrit avant l'échange, et garde l'ancien contenu jusqu'à ce que le nouveau soit vu en place. Le voisin d'un fichier seul est un fichier. Il refuse d'écrire un dossier de sauvegarde qui contient un fichier de la liste de refus. Il n'écrit que si la fermeture de l'émulateur est établie, lue avant tout accès au dossier, car une lecture par SAF efface `FLAG_STOPPED` ; sinon il demande au joueur de le fermer. Aucune Version reçue n'est écrite en arrière-plan `[HYPOTHÈSE 2026-12-22]`.
  - Construit par la story 10.2, sur Android :
    - La fermeture tient par `FLAG_STOPPED` ou, avec l'accès à l'usage, par l'ordre des écrans de l'émulateur depuis le démarrage : aucun écran, ou une liste de jeux qui suit directement un jeu. Les noms viennent du catalogue (`left_screens`, `game_screens`) ; un écran inconnu compte comme un jeu ouvert. Tous les paquets installés de l'émulateur sont regardés.
    - La preuve ne vaut que tant que SyncSave est l'application au premier plan (`onTopResumedActivityChanged`). Le Cœur la redemande avant l'écriture, avant la dernière mesure et juste après elle.
    - Si le processus de l'émulateur peut encore tourner, le Cœur attend une durée de stabilité avant d'écrire, puis mesure de nouveau.
    - Le pilote refuse toute opération qui ne porte pas sur la sauvegarde visée ou ses voisins temporaires (`mobile/writes.go`), quoi que le Cœur demande.
    - Une écriture commencée finit, même si le joueur quitte l'écran ; la limite de 10 s ne compte que l'attente du Service.
    - Un dossier remplacé par un autre oublie les bases de ses Liaisons : un contenu différent ouvre un Conflit. Les Versions en attente de l'ancien dossier partent quand même.
    - Une écriture coupée se répare à l'ouverture suivante, sans preuve de fermeture : la réparation remet seulement en place un fichier absent `[HYPOTHÈSE 2026-12-28]`.
- **Why :** un chemin mal détecté ressemble à une suppression ; la propager effacerait la progression sur tous les Appareils.

### AD-08 — Identité canonique et Liaisons locales
- **Binds :** E02, E03, E04, E05, E06, E10.
- **Prevents :** deux clients qui nomment différemment la même Sauvegarde, ou un Démon qui fabrique un dossier de profil.
- **Rule :**
  - La clé canonique d'une Sauvegarde est (système, identité du Jeu, famille de format, emplacement). Le Service attribue l'identifiant de la Sauvegarde à la première validation.
  - L'identité du Jeu suit trois niveaux : identifiant interne lu dans le chemin (TitleID, serial), empreinte normalisée de la ROM, liaison confirmée par le joueur. Le Service garde les liaisons confirmées.
  - La traduction vers l'Appareil passe par des stratégies compilées dans le Cœur (par exemple `eden_profile_uuid`, `ryujinx_imkvdb`), choisies par l'Adaptateur.
  - Le Démon énumère les dossiers de profil existants et ne les construit jamais.
  - Au MVP, une Liaison Switch relie un seul profil local `[HYPOTHÈSE : profils multiples reportés]`. S'il existe plusieurs profils, le joueur choisit une fois par Appareil.
  - Deux Liaisons du même Appareil (Eden et Lichii) suivent les mêmes règles que deux Appareils. Le Démon compare chaque Liaison à la Tête connue de l'Appareil : la Tête du Service, ou une Version locale encore en attente d'envoi. Hors réseau, la Version passe d'Eden à Lichii sur le même PC, puis part au retour du réseau.
  - Le hachage des ROM réimplémente en Go les règles rcheevos des systèmes à cartouche du MVP. Les systèmes à disque passent par leur serial (E03).
- **Why :** la traduction est le cœur de la valeur (recherche, §3) ; le cas Eden et Lichii du fondateur est le premier test (E02).

### AD-09 — Catalogue déclaratif, signé, mis à jour à distance
- **Binds :** E02 (format v0), E03 (propriétaire), tous les clients.
- **Prevents :** du code exécutable livré à distance, ou un catalogue modifié en route.
- **Rule :**
  - Un Adaptateur est une donnée : chemins par OS, motifs de fichiers, famille de clé, stratégie de traduction, famille de format, processus de l'émulateur, durée de stabilité.
  - Une nouvelle stratégie demande une nouvelle version du Démon ; un nouveau chemin ou un nouvel émulateur qui réutilise une stratégie n'en demande pas.
  - Le catalogue porte une version de format et une version minimale du Démon.
  - Le Démon embarque un catalogue de base, pour un premier lancement hors réseau.
  - Le catalogue embarqué donne aussi le nom des Jeux à partir du TitleID ; sans nom connu, le client montre le TitleID et le joueur confirme `[DÉCISION DÉLÉGUÉE 2026-12-07, UXQ-7]`.
  - Le Démon vérifie la signature Ed25519 du catalogue avant de l'utiliser. La clé privée de signature reste hors de roketlab, dans un environnement GitHub protégé décrit par AD-24 `[DÉCISION DE L'UTILISATEUR 2026-12-22, remplace « sur le poste du fondateur »]`.
- **Why :** l'écosystème Switch bouge (R-1) ; un catalogue mis à jour sans nouvelle version tient OKR-6 et INV-14.

- **macOS (2027-01-01).** Les fiches ont des chemins et des processus `darwin`, pris dans le code source de chaque émulateur (sources : registre, section Mac). Deux écarts restent dans le Démon et non dans le catalogue, pour que les versions installées ne voient ni champ ni fiche en double : le dossier `SRAMs` de Snes9x (`macLayouts`) et les réglages de RetroArch, rangés hors de ses sauvegardes (`settingsRoot`). Sans nom de processus `darwin`, un émulateur n'est jamais jugé fermé : rien n'est écrit sous lui (INV-3). Un dossier que macOS refuse de montrer donne la cause `folder_access_denied`, jamais `save_removed`.

### AD-10 — Familles de format et compatibilité entre forks (OQ-23)
- **Binds :** E02, E03, E10.
- **Prevents :** une Version d'un format écrite dans un émulateur qui lit un autre format.
- **Rule :** Le Démon synchronise deux Liaisons seulement si elles ont la même famille de format, ou si le catalogue déclare leurs familles compatibles. Le MVP ne convertit aucun format. La famille `switch-save-fs` couvre la famille Eden, Lichii et les forks de Ryujinx `[HYPOTHÈSE : contenu identique, seule la disposition diffère ; à confirmer par le spike E02]`. Pour RetroArch, la famille est celle du cœur ; le catalogue déclare les cœurs compatibles.
- **Why :** HORS-6 du brief : pas de conversion au MVP.

### AD-11 — Périmètre des fichiers : liste d'autorisation et liste de refus
- **Binds :** E02, E03, tous les clients, E09.
- **Prevents :** l'envoi d'une ROM, d'un BIOS, d'une clé, d'un firmware ou d'un save state (INV-1, INV-2).
- **Rule :**
  - Le Démon inclut un fichier seulement s'il correspond aux motifs de sauvegarde de l'Adaptateur.
  - Le Démon exclut toujours les fichiers de la liste de refus globale du Cœur : extensions de ROM et d'images disque, `prod.keys`, `title.keys`, dossiers système (`nand/system`), firmwares, BIOS, save states.
  - La racine d'un Adaptateur ne contient jamais un dossier système ou de clés.
  - Le Service refuse une Version au-delà d'un plafond de taille `[HYPOTHÈSE : 512 Mio par Version]`. L'option hébergée est plafonnée à 1 Gio par compte `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-14]`.
- **Why :** deux filets indépendants ; la liste de refus protège même contre un Adaptateur mal écrit.

### AD-12 — Stockage du Service : interface BlobStore, pilote fichiers au MVP
- **Binds :** E02, E09.
- **Prevents :** un code du Service lié à un fournisseur, un blob partiel ou réécrit, un pilote futur qui se comporte autrement que le premier, ou un service de stockage exposé sur un réseau.
- **Remplace** la règle de la v1.1.0, « S3 sur MinIO privé, `[ADOPTÉ : MinIO, habitude de roketlab]` ». MinIO n'est plus utilisé `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29]`.
- **Rule :**
  - Le Service accède aux blobs seulement par l'interface Go `BlobStore` (INV-11).
  - **Pilote du MVP : fichiers.** Les blobs vivent sur le volume Docker `syncsave-blobs`. Le volume est monté en lecture-écriture dans `syncsave-server` seul, et en lecture seule dans `syncsave-backup` pour la copie (AD-20). Aucun conteneur ni port de stockage n'existe.
  - **Clé** : la disposition commune, `syncsave/<uuid du Joueur>/v/<2 premiers hex>/<64 hex>.tar.zst`, relative à la racine du volume (convention « Clé de blob »). C'est la même clé que dans le stockage du joueur.
  - **Écriture atomique** : le pilote écrit dans un fichier temporaire sur le même volume, appelle `fsync`, renomme vers la clé, puis appelle `fsync` sur le dossier. Jamais dans `/tmp` : la racine du conteneur est en lecture seule, et le renommage doit rester sur un seul système de fichiers. Un lecteur voit le blob entier ou rien.
  - **Immuabilité** : une clé déjà présente n'est jamais réécrite. Une seconde écriture de la même clé est abandonnée et réussit (même Version, AD-13).
  - Les blobs de l'option hébergée passent par l'API du Service, en flux, sans tampon complet en mémoire.
  - **Suite de conformité commune** : elle vit avec l'interface dans `internal/server/blob` et tourne en intégration continue sur chaque pilote. Elle vérifie au moins : lecture identique à l'écriture, en flux ; aucun blob partiel visible après une écriture interrompue ; immuabilité d'une clé ; erreur dédiée pour une clé absente ; suppression pour l'élagage. Tout pilote futur doit la passer avant d'être branché.
  - **Plus tard** : un pilote S3 reste possible derrière la même interface, avec Garage pour cible. Il n'entre que si le volume local ne suffit plus (voir [Décisions explicitement reportées](#décisions-explicitement-reportées)).
- **Why :** selon le registre, MinIO Community Edition est archivé depuis février 2026 et ne publie plus d'images officielles (constat non revérifié ici). Les sauvegardes pèsent quelques Mo et le Service tourne en une réplique (AD-18) : un seul écrivain, donc aucune concurrence sur le volume. Le pilote fichiers retire un conteneur d'un processeur déjà chargé, et restic copie des fichiers simples. INV-11 tient par l'interface et par la suite de conformité, pas par le protocole S3.

### AD-13 — Mode stockage du joueur (réponse à OQ-16)
- **Binds :** E06, E07, E08 ; E02 pour les interfaces.
- **Prevents :** trois moteurs de concurrence différents, un par fournisseur, ou un client qui embarque rclone.
- **Rule :**
  - **Métadonnées** : le Service garde les métadonnées dans Postgres, comme en mode hébergé : Sauvegardes, Versions, Têtes, Conflits.
  - **Base de chaque Appareil** : le Démon la garde dans l'état local SQLite de l'Appareil.
  - **Blobs** : le Démon écrit le blob directement dans le stockage du joueur, sous une clé dérivée de l'identifiant de Version, avant la validation (AD-06). Un blob est immuable : deux écritures de la même clé portent le même contenu.
  - **Refus d'une écriture concurrente** : le Service refuse d'avancer la Tête par la validation conditionnelle d'AD-06. Aucun verrou ni écriture conditionnelle n'est demandé au fournisseur.
  - **Fournisseurs du MVP : WebDAV seulement, donc Nextcloud** `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-9]`. Google Drive et Dropbox viennent dans une seconde vague de E08.
  - **Connexion au stockage** : le joueur connecte son stockage une fois, sur la page web de son compte ou dans l'application de bureau. Pour WebDAV, il donne l'URL et un mot de passe d'application. En seconde vague, le Service est le client OAuth (Google Drive, portée `drive.file` ; Dropbox, dossier d'application), par code avec PKCE, depuis l'espace compte web seulement ; portées confirmées par le spike du 2026-12-22 (E08). Google Drive n'a pas de nom unique : le client tolère les doublons d'une même clé et lit toujours le même.
  - **Un stockage, un compte** : avant toute écriture, l'espace compte web lit dans le stockage les comptes SyncSave qu'il sert (`syncsave/<joueur>/`) et refuse un stockage qui ne sert que d'autres comptes (story 8.6). Chaque client de stockage porte ce contrôle.
  - **Accès d'une console** : le Service garde l'identifiant WebDAV, puis les jetons de rafraîchissement de la seconde vague, chiffrés au repos. Un Appareil appairé demande au Service l'identifiant WebDAV, ou un jeton d'accès court (Google, Dropbox). Une console n'a jamais besoin d'un navigateur.
  - Le Démon parle à chaque fournisseur par un client HTTP Go minimal, sans rclone.
- **Why :** les blobs immuables n'ont pas besoin de concurrence ; seule la Tête en a besoin, et le Service la tient déjà. Les écritures conditionnelles diffèrent d'un fournisseur à l'autre, et certains serveurs WebDAV ne les gèrent pas. WebDAV seul réduit E08, l'epic au plus gros risque d'intégration.
- **Conséquence acceptée** `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-25]` : en mode stockage du joueur, la synchro dépend aussi de la disponibilité de roketlab. Si le Service s'arrête, le joueur garde ses blobs et l'export, mais plus la synchro automatique. La promesse devient « vos sauvegardes restent chez vous, et l'export marche toujours ».

### AD-14 — Comptes, Appareils et appairage
- **Binds :** E01, E04, E05, E06, E07, E08, E10.
- **Prevents :** deux modèles d'authentification entre clients, un mot de passe SyncSave sous une forme ou une autre (INV-20), ou un client qui suppose un e-mail que le MVP n'a pas.
- **Rule :**
  - Un Joueur est identifié par un UUID interne. Le premier Appareil crée le compte, sans aucune saisie (état essai).
  - Chaque Appareil s'authentifie par un jeton porteur opaque. Le Service garde seulement l'empreinte du jeton.
  - Un nouvel Appareil affiche un Code d'appairage court ; le joueur le saisit sur un Appareil déjà appairé ou dans l'espace compte web (flux du type RFC 8628). Le code expire après 10 minutes et sert une fois `[HYPOTHÈSE]`.
  - **Aucun mot de passe SyncSave (INV-20)**, ni à la connexion, ni à l'ajout d'un Appareil. Le mot de passe d'application WebDAV appartient au stockage du joueur (AD-13) ; il n'authentifie jamais le joueur auprès du Service.
  - **Clé de licence** : la clé envoyée par le marchand à l'acheteur retrouve le compte sur un Appareil neuf et convertit une précommande. Le Service la vérifie par le module `billing` (AD-15), puis émet un jeton d'Appareil comme pour un appairage.
  - **Espace compte web** : le navigateur ouvre une session comme un nouvel Appareil, par un code approuvé depuis un Appareil relié ou par la clé de licence `[HYPOTHÈSE : session web rangée comme un Appareil de type « web », qui ne compte pas dans les Appareils de la licence ; durée fixée par E07]`.
  - **Aucun e-mail envoyé par SyncSave au MVP.** Le seul e-mail est celui du marchand, qui porte la clé de licence. Le Service ne stocke aucune adresse e-mail liée au Joueur, hors liste d'attente (E01).
  - Un compte en essai se retrouve seulement par un Appareil encore relié (R-10 du PRD).
  - Chaque requête du Service filtre sur le Joueur du jeton.
  - **OQ-26 tranchée** `[DÉCISION DÉLÉGUÉE 2026-12-07]` : clé de licence et Code d'appairage, sans mot de passe ni e-mail au MVP. La liste d'attente garde une inscription simple avec consentement, sans double confirmation : ECR-02 est abandonnée sur ce point. L'annonce du lancement demandera un relais d'e-mail, à choisir au lancement.
- **Non retenu au MVP : connexion par code envoyé par e-mail** (proposition de l'UX, ECR-10). Ce bloc reste comme trace de ce qui changerait si l'utilisateur reprenait OQ-26. L'identifiant AD-14 resterait ; seule la récupération changerait :
  - Le Joueur gagne une adresse e-mail vérifiée. C'est une donnée personnelle de plus (OQ-15) ; elle reste hors des journaux et de la télémétrie (AD-21).
  - Un code à usage unique part par e-mail. Il suit les règles du Code d'appairage : court, 10 minutes, une fois, empreinte seule gardée, essais limités. Il s'échange contre un jeton d'Appareil ou une session web. INV-20 tient toujours : un code n'est pas un mot de passe.
  - Le Service gagne un module `mail` derrière une interface `Mailer`, avec un pilote SMTP vers un relais transactionnel. C'est un service tiers, à confirmer par l'utilisateur au regard d'INV-10. Ses identifiants vont dans les secrets Docker ; l'envoi des codes porte une limite de débit, au Service et à Traefik (AD-19).
  - Le même relais sert la double confirmation de la liste d'attente (E01, UX ECR-02).
  - La clé de licence reste un second moyen de récupération ; R-10 disparaît.
  - Epics touchés : E01 (confirmation), E07 (connexion et récupération), E04, E05, E06 et E10 (écran de connexion), E09 (exploitation du relais).
- **Why :** une console sans navigateur s'appaire avec un code (QT-7) ; envoyer des e-mails depuis une connexion domestique est peu fiable et demande un relais tiers. Le PRD v1.6.0 retenait ce choix à titre provisoire (Périmètre, « Connexion et récupération du compte » ; INV-20) ; la délégation du 2026-12-07 le confirme.

### AD-15 — Licence vérifiable hors ligne (réponse à OQ-22)
- **Binds :** E01, E07 ; tous les clients.
- **Prevents :** une sauvegarde prise en otage par une vérification de licence impossible (INV-15).
- **Rule :**
  - Le Service émet pour chaque Appareil un jeton de licence signé en Ed25519 : Joueur, Appareil, droits, fin de validité.
  - Le Démon vérifie le jeton hors ligne, avec la clé publique embarquée, et le renouvelle à chaque synchro en ligne.
  - La validité hors ligne dure 30 jours `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-30]`. Le Démon lit la fin de validité avec l'heure murale bornée d'AD-16, seule exception admise à INV-16 avec TLS.
  - SI le jeton a expiré ou ne peut pas être vérifié, ALORS le Démon suspend l'envoi automatique et garde la récupération, la restauration de l'historique et l'export.
  - Le Démon ne supprime jamais une Sauvegarde ni une Version pour une raison de licence.
  - Le module `billing` du Service isole le fournisseur de paiement ; il vérifie la signature de chaque webhook. Fournisseurs : Paddle en principal, Polar en secours, derrière le même module `[DÉCISION DÉLÉGUÉE 2026-12-07, porte 1 ; les comptes restent à ouvrir par l'utilisateur]`.
- **Why :** une console sans Wi-Fi doit continuer de jouer ; la signature hors ligne évite un appel réseau à chaque lancement.

### AD-16 — Le temps : aucune horloge d'Appareil
- **Binds :** E02, E04, E05, E06, E10, E07 (jetons).
- **Prevents :** une décision, un ordre de présentation, un conseil ou une mesure fondés sur une horloge d'Appareil fausse (INV-6, INV-16).
- **Rule :**
  - Aucune horloge d'Appareil ne sert à décider, à trier, à conseiller ou à mesurer.
  - Les heures présentées comme sûres pour une Version sont les heures de réception du Service. Elles seules fixent l'ordre de présentation des Versions.
  - **Date de l'Appareil, simple information** : le Démon joint à chaque Version la date donnée par l'Appareil et un indicateur « horloge douteuse ». Un client peut afficher cette date au joueur comme métadonnée (UX, CONF-3), signalée si l'horloge est douteuse (UX, CONF-4). Elle ne sert jamais de critère de tri, de choix par défaut ni de conseil. Dans l'API, elle porte le préfixe `device_` (convention « Dates dans l'API ») `[HYPOTHÈSE : le Démon calcule l'indicateur en comparant l'heure système à l'heure du Service vue au dernier contact ; seuil de l'UX, 5 min ; E02 fixe les champs]`.
  - Le Démon mesure les durées en horloge monotone : délai d'envoi (OKR-4), première synchro (OKR-5), porte avant le jeu, durée de session. SI l'Appareil redémarre pendant une mesure, ALORS le Démon marque la mesure « interrompue » et ne la complète jamais par l'heure système `[HYPOTHÈSE : une mesure interrompue sort du calcul du palier et reste comptée à part]`.
  - **Exception bornée, admise par INV-16** `[DÉCISION DÉLÉGUÉE 2026-12-07]`. Deux usages, et deux seulement, lisent une heure murale sur un Appareil, hors du moteur de synchro :
    - valider un certificat TLS ;
    - vérifier la fin de validité du jeton de licence hors ligne, 30 jours (AD-15, OQ-30).
  - Pour ces deux usages, le Démon prend la plus grande de trois heures : l'heure système, la date de construction du binaire, la dernière heure du Service vue. Cette heure ne décide, ne trie, ne présente et ne mesure aucune Sauvegarde ni aucune Version. SI elle fait expirer le jeton de licence, ALORS seule la règle d'AD-15 s'applique : envoi automatique suspendu ; récupération, restauration et export gardés ; aucune Sauvegarde touchée. Toute autre lecture de l'heure murale d'un Appareil viole INV-16.
- **Why :** une console sans horloge temps réel démarre parfois en 1970 ; sans ce plancher, TLS échoue et la synchro s'arrête. Le PRD v1.6.0 étend INV-6 aux affichages et aux mesures (INV-16) ; la date de l'Appareil reste utile au joueur pour reconnaître sa partie, à condition de ne jamais trancher à sa place.

### AD-17 — Déclencheurs et flux de changements
- **Binds :** E02, E04, E05, E06, E08, E09, E10.
- **Prevents :** un client qui sonde le stockage, ou un canal temps réel qui charge roketlab.
- **Rule :**
  - **Porte avant le jeu** : l'opération `prepare` récupère la Version, et bloque au plus 10 secondes `[HYPOTHÈSE]`. Ensuite, le jeu démarre avec l'état « Non vérifiée » (`unverified`), signalé au joueur (INV-9).
  - Sans réseau à la sortie, la Sauvegarde passe à « Envoi en attente » (`upload_pending`) jusqu'au rattrapage ([États d'une Sauvegarde](#états-dune-sauvegarde-sur-un-appareil)).
  - **Envoi à la sortie** : l'opération `finish` envoie la nouvelle Version.
  - **Envoi pendant le jeu** `[HYPOTHÈSE, demandé par l'utilisateur le 2027-01-01 ; une minute et dix minutes à confirmer]` : sur PC et Steam Deck, une sauvegarde faite en jeu part quand elle n'a plus bougé depuis une minute, au plus une fois toutes les dix minutes par émulateur. Noms, tailles et dates disent seulement quand regarder ; l'envoi se décide sur l'empreinte. Rien n'est écrit tant que l'émulateur tourne.
  - **Rattrapage** : le Démon reprend la file au démarrage, au réveil et au retour du réseau.
  - **Synchroniser maintenant** : le joueur le déclenche à la main.
  - Le Démon apprend les nouvelles Têtes par le flux de changements du Service (curseur), au plus une fois toutes les 15 minutes hors accroche `[HYPOTHÈSE]`. L'application de bureau demande chaque minute, hors jeu, s'il y a du nouveau, et ne synchronise que si oui `[HYPOTHÈSE, 2026-12-31 : vu en vrai, une partie finie sur la console n'était pas sur le PC quand on s'y assoit]`.
  - Aucun client ne liste le stockage. Le MVP n'a pas de canal temps réel.
- **Why :** OKR-4 mesure la disponibilité sur le Service, pas l'arrivée sur les autres Appareils ; la récupération au lancement suffit (recherche, §4 et §6).

### AD-18 — Pile du Service : un binaire et Postgres, sans Redis ni MinIO
- **Binds :** E01, E02, E07, E09.
- **Prevents :** une pile qui grossit service par service sur un serveur déjà chargé.
- **Remplace** le titre et la règle de la v1.1.0, « un binaire, Postgres, MinIO, sans Redis » `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29]`.
- **Rule :**
  - Le binaire `syncsave-server` porte la page (E01), l'API, le compte web, les licences, le catalogue et le relais de télémétrie.
  - Le Service tourne en une seule réplique.
  - Les tâches planifiées (élagage de l'historique, expiration des codes) tournent dans le binaire, sous verrou consultatif Postgres.
  - La pile n'a pas de Redis au MVP `[HYPOTHÈSE]`. Redis entre seulement si une file ou un cache mesuré le demande.
  - La page de E01 est servie par le même binaire, sans runtime Node en production.
  - La pile naît avec E01 : le Service, Postgres et la liste d'attente. E02 ajoute l'API de synchro, le volume des blobs (AD-12) et le conteneur de copie (AD-20). Aucun conteneur de stockage objet.
- **Why :** CM-3 et R-3 ; Postgres reste conforme à l'habitude de roketlab `[ADOPTÉ]`. SQLite côté Service retirerait un conteneur, mais sortirait des outils habituels de sauvegarde et d'exploitation.

### AD-19 — Déploiement sur roketlab
- **Binds :** E01, E02, E09.
- **Prevents :** un conteneur sans limite, un port exposé hors Traefik, ou une interface d'administration publique.
- **Rule :**
  - La pile `syncsave` est un fichier Docker Compose, déployé comme stack Portainer.
  - La pile compte trois conteneurs : `syncsave-server`, `syncsave-postgres`, `syncsave-backup` `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29 : un conteneur de moins]`.
  - Seul `syncsave-server` rejoint le réseau Traefik. `syncsave-postgres` et `syncsave-backup` restent sur le réseau interne `syncsave-internal`. Le volume des blobs n'est pas un service réseau : il est monté dans `syncsave-server` (lecture-écriture) et `syncsave-backup` (lecture seule), et nulle part ailleurs.
  - Chaque conteneur déclare une limite de processeur et de mémoire (INV-12). La somme des limites de processeur ne dépasse jamais 1 cœur. Au MVP, elle vaut 0,80 cœur, avec 0,20 cœur de réserve non attribuée (voir [le socle](#socle-structurel-et-exploitation)). CM-3 tient par construction.
  - Traefik sert un seul nom d'hôte en HTTPS, avec le middleware CrowdSec existant et une limite de débit sur l'appairage `[HYPOTHÈSE : un seul nom d'hôte, chemins /, /v1, /account]`. Le nom d'hôte attend le domaine de l'utilisateur (OQ-4) ; l'adresse publique passe par `SYNCSAVE_PUBLIC_URL`.
  - La liste d'attente porte un champ piège invisible et une limite d'inscriptions par adresse IP, dans le Service. Aucun CAPTCHA tiers `[DÉCISION DÉLÉGUÉE 2026-12-07]`.
  - L'administration passe par la ligne de commande du binaire (`docker exec`), jamais par une route publique.
- **Why :** le processeur tournait à 97 % au relevé ; la limite totale protège les 64 autres conteneurs.

### AD-20 — Copie hors machine
- **Binds :** E02, E09.
- **Prevents :** une perte définitive si le disque de roketlab ou la maison tombe.
- **Rule :**
  - Le conteneur `syncsave-backup` lance chaque nuit un `pg_dump`, puis une copie du volume des blobs, monté en lecture seule `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29 : plus de copie par l'API S3]`.
  - **Cohérence** : le dump passe toujours avant les blobs. Un blob est écrit avant la validation de sa Version (AD-06), et l'élagage supprime un blob au plus tôt un jour après la ligne de sa Version `[HYPOTHÈSE : délai d'un jour]`. Chaque Version du dump a donc son blob dans la même copie. Les blobs sont immuables et écrits de façon atomique (AD-12) : restic ne copie jamais un blob à moitié écrit.
  - Il pousse le tout dans un dépôt restic chiffré, sur la machine hors site, par Tailscale `[HYPOTHÈSE : restic par SFTP]`. La machine reste à choisir par l'utilisateur (OQ-5). Proposition du registre : takehome, une fois sa clé d'hôte SSH vérifiée par l'utilisateur (OQ-6).
  - Rétention : 7 copies quotidiennes, 4 hebdomadaires, 6 mensuelles `[HYPOTHÈSE]`.
  - Objectifs : perte de données du Service au plus 24 h, remise en service en moins de 4 h `[HYPOTHÈSE]`. Une Version récente perdue sur le Service existe encore sur l'Appareil qui l'a créée (coffre local, AD-07).
  - Tant qu'OQ-5 reste ouverte, la copie va sur un autre volume de roketlab, et le Service ne garde que les sauvegardes du fondateur.
  - L'option hébergée (E09) n'ouvre qu'après une restauration réussie à l'essai : le dump et le volume sont remis, puis chaque Version de la base doit retrouver son blob.
- **Why :** R-2 ; restic chiffre, déduplique et accepte SFTP, S3 ou rest-server, donc la cible peut changer sans changer la tâche. Copier un dossier de fichiers immuables est le cas le plus simple pour restic.

### AD-21 — Erreurs, télémétrie et observabilité légère
- **Binds :** E02, E04, E05, E06, E09, E10.
- **Prevents :** un GlitchTip exposé aux clients, une donnée personnelle dans un rapport, ou une pile de supervision lourde.
- **Rule :**
  - Le Service envoie ses erreurs à GlitchTip par le SDK Sentry pour Go `[ADOPTÉ : GlitchTip existant]`.
  - **Deux projets GlitchTip** `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-28]` : `syncsave-server` reçoit les erreurs du Service ; `syncsave-clients` reçoit les erreurs des clients, transmises par le relais.
  - **DSN facultatif** : chaque DSN passe par une variable d'environnement facultative du Service `[HYPOTHÈSE : noms SYNCSAVE_GLITCHTIP_SERVER_DSN et SYNCSAVE_GLITCHTIP_CLIENTS_DSN]`. Sans la variable, rien n'est envoyé au projet concerné : le Service garde ses erreurs dans ses journaux, et le relais écarte les erreurs des clients. Aucun client ne reçoit de DSN. Le nom d'hôte de GlitchTip reste à l'utilisateur.
  - Les clients envoient erreurs et événements au relais du Service (`/v1/telemetry`), seulement après l'accord explicite du joueur (INV-19). Les rapports sont anonymes et désactivés par défaut `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-11]`. Aucun client ne joint GlitchTip directement. Le relais retire les chemins personnels et transmet les erreurs au projet `syncsave-clients`.
  - Le Service range les événements anonymes dans des tables d'agrégats, qui mesurent OKR-3, OKR-4, OKR-5, OKR-6, CM-2 et CM-4. Les durées d'OKR-4 et d'OKR-5 arrivent déjà mesurées par le client en horloge monotone (AD-16).
  - Le Service écrit ses journaux en JSON sur la sortie standard, avec rotation Docker (10 Mo, 3 fichiers).
  - **Supervision : aucune nouvelle pile** `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-27]`. GlitchTip et les healthchecks Docker suffisent au MVP. Chaque conteneur porte un healthcheck : `syncsave-server healthcheck` (sous-commande du binaire, l'image distroless n'a pas de shell), `pg_isready` pour Postgres, et pour `syncsave-backup` l'âge de la dernière copie réussie `[HYPOTHÈSE : en mauvaise santé au-delà de 26 h]`. L'état se lit dans Portainer ; aucune alerte poussée au MVP. À revoir si roketlab a déjà une supervision.
  - Le Service expose `/healthz`, `/readyz` et `/metrics` (format Prometheus) sur le réseau interne seulement. Aucun collecteur ne lit `/metrics` au MVP.
- **Why :** GlitchTip parle le protocole Sentry ; le relais garde un seul point d'entrée public. Une pile Prometheus et Grafana chargerait un processeur déjà à 97 %.

### AD-22 — Langues : un catalogue unique de messages
- **Binds :** E01, E04, E05, E06, E07, E10 ; le Service pour la page et les erreurs.
- **Prevents :** trois jeux de traductions qui divergent, ou un texte présenté dans une seule langue.
- **Rule :**
  - Les textes vivent dans `i18n/{en,fr,es}/*.json`, avec des clés stables et des messages au format ICU (variables, pluriels).
  - L'intégration continue échoue si une clé manque dans une des trois langues (INV-13).
  - Le Service renvoie des codes d'erreur stables, jamais du texte traduit, sauf sur la page et le compte web.
- **Why :** Go et TypeScript lisent tous deux des catalogues ICU en JSON ; une seule source évite la dérive.

### AD-23 — Contrat d'API versionné et enveloppe d'erreurs
- **Binds :** E01, E02, E07, E08, E09, tous les clients.
- **Prevents :** un client cassé par un changement du Service, ou deux formats d'erreur.
- **Rule :**
  - L'API du Service est en HTTP et JSON sous `/v1`, décrite par un fichier OpenAPI dans `contracts/`.
  - Une version `/v1` ne reçoit que des changements compatibles.
  - Chaque client envoie sa version ; le Service peut répondre 426 et nommer la version minimale.
  - Les erreurs suivent RFC 9457 (`application/problem+json`), avec un champ `code` stable.
- **Why :** des consoles restent des mois sans mise à jour.

### AD-24 — Distribution et mise à jour signées des clients
- **Binds :** E04, E05, E06, E10.
- **Prevents :** un binaire modifié en route, ou une distribution qui dépend du dépôt privé.
- **Rule :**
  - Le Service publie les binaires des clients et leur manifeste signé en Ed25519, avec une clé distincte de celle du catalogue.
  - Le Démon vérifie la signature avant toute mise à jour.
  - Un Démon ignore, dans un manifeste signé, un genre ou une cible inconnus de forme valide ; l'outil de publication, lui, refuse de les signer (story 4.7).
  - Les clés privées de distribution et du catalogue vivent dans deux environnements GitHub distincts, `release` et `catalog`, limités à `main` et ouverts seulement après l'approbation de l'utilisateur, à chaque usage `[DÉCISION DE L'UTILISATEUR 2026-12-22]`. Seul le job de signature reçoit la clé. Aucune clé privée n'entre dans le dépôt, sur roketlab, dans un journal, un artefact ni une image.
  - **Risque accepté :** qui prend la main sur le compte GitHub de l'utilisateur peut approuver à sa place et signer une fausse mise à jour, que les clients installeraient. **Ce qui le borne :** la double authentification du compte, et des clients qui refusent tout ce que cette clé n'a pas signé. Une prise de contrôle de roketlab, du Service ou de Portainer ne permet pas de signer ; elle permet encore de servir un faux installateur à une première installation, que rien ne vérifie tant que l'installateur Windows n'a pas de certificat (OQ-24).
  - Le plugin Decky s'installe à la main depuis le fichier publié par le Service (genre `decky`, story 4.7) ; la boutique Decky reste possible plus tard `[HYPOTHÈSE]`. Le Démon du Deck se met à jour depuis le panneau, sur un geste du joueur, ou par un plugin plus récent ; il n'est jamais remplacé par un plus ancien (story 5.4).
  - **macOS (2027-01-01) :** genre `desktop`, cible `darwin-universal`, une image disque. Le Démon copie la nouvelle application à côté de celle en place, la contrôle, puis une copie de lui-même arrête l'application, échange les deux dossiers d'un seul renommage et relance. Si la nouvelle ne démarre pas avec son Démon en 90 secondes, l'ancienne revient et cette version n'est plus proposée d'office (`internal/client/macapp`). Signature « ad hoc », sans compte Apple : voir `contracts/distribution/manifest.md`, « Application Mac ».
- **Why :** les versions publiées d'un dépôt GitHub privé ne sont pas téléchargeables par les joueurs.

### AD-25 — Profils et parties : un emplacement de plus par partie
- **Binds :** E02, E04, E07, E10. Demandé par l'utilisateur le 2026-12-31 (plusieurs sauvegardes par jeu et par profil), confié sans autre question `[DÉCISION DÉLÉGUÉE 2026-12-31]`.
- **Prevents :** une seconde partie rangée dans l'historique de la première, donc élaguée ou écrasée ; un changement de partie qui efface une progression non envoyée ; un choix à refaire sur chaque Appareil.
- **Mots :** un **Profil** est une personne du compte. Une **Partie** (*playthrough* dans le code) est une progression d'un Jeu, dans un Profil. Chaque Partie est une Sauvegarde à part entière au sens d'AD-08 : ses Versions, sa Tête, son historique, ses Conflits.
- **Rule :**
  - Le Profil et la Partie d'origine s'appellent `main`, existent sans être créés et gardent la clé d'avant : rien ne migre, et un client plus ancien continue sur eux.
  - Les autres ont un identifiant de 8 signes `[a-z2-7]`, tiré au hasard par le client, unique dans le compte, Profils et Parties confondus. L'emplacement de la clé devient `<emplacement>_<identifiant>` : celui de la Partie, ou celui du Profil pour la Partie `main` de ce Profil. Un Adaptateur n'a donc ni `_` dans son emplacement, ni plus de 23 signes.
  - Le Service garde la **Bibliothèque** du compte : Profils (nom, archivé), Parties (Profil, clé d'origine, nom, archivée) et, par Profil et par Jeu, la Partie active. Elle a une révision qui croît. Le client crée les identifiants : une écriture répétée ne crée rien de plus. La dernière écriture gagne, dans l'ordre du Service (INV-16). Archiver cache, sans supprimer aucune Version.
  - Une seule Partie est active par Profil et par Jeu, et ce choix suit le compte : la Partie reprise sur un Appareil est celle que les autres ouvrent. L'Appareil choisit seulement son Profil.
  - Chaque Liaison sait quelle Partie son dossier contient. Ce que l'émulateur y écrit va toujours à cette Partie-là, même si le compte en a activé une autre entre-temps.
  - **Changer de Partie** ne se fait que si l'émulateur est fermé, que le contenu local est la base de la Liaison (déjà envoyé, sans Conflit ouvert) et que la Tête visée est sur l'Appareil. Le contenu remplacé va au coffre (INV-7), puis la Tête visée est écrite par le même chemin qu'une réception (AD-07). Une Partie sans Version vide l'emplacement local, après le coffre : le jeu commence une nouvelle partie. Sinon la Liaison garde sa Partie, le dit, et réessaie à la synchro suivante (INV-3).
  - **Garder les deux**, dans un Conflit : la version choisie devient la Tête, l'autre devient la première Version d'une nouvelle Partie, inactive, nommée d'après son origine. Une Version entre dans la nouvelle Partie avant que le Conflit se ferme.
- **Simplicité, à l'écran** (demande de l'utilisateur, 2027-01-01) **:** le joueur, puis le jeu, puis la sauvegarde, dans cet ordre. Un Profil se dit « joueur », une Partie « sauvegarde » ; sans nom, « Joueur 1 » et « Sauvegarde 1 ». Les deux mots du code ne changent pas. « Qui joue ? » s'ouvre toujours en premier, même avec un seul Profil (décision de l'utilisateur, 2027-01-01) ; jamais devant un choix qui attend, pendant l'installation guidée, ni dans une fenêtre ouverte cachée. Parcourir ne change rien ; choisir le Profil déjà actif non plus, hors ligne compris. Une nouvelle Partie a un nom avant d'exister.
  - Chaque Partie dit quand et sur quel Appareil sa Tête a été faite. Le Service le donne avec la Tête (`head_info`, son heure, INV-16), dans `/v1/saves`, `/v1/changes` et la réponse à un envoi ; le Démon le garde avec les Têtes connues, sans requête de plus. C'est à lire, jamais à comparer.
  - La couleur d'un joueur suit son rang dans la liste du Service (`rank`, `main` en premier, les archivés comptés) : rouge, bleu, vert, violet, orange, rose, turquoise, gris. Ni un nom ni un archivage ne la change. Jamais jaune : c'est la sauvegarde.
- **Bornes** `[HYPOTHÈSE]` **:** 8 Profils par compte, 20 Parties par Jeu et par Profil, non archivés. Les Profils font partie de l'essai et de la licence : il n'existe pas de version gratuite dont les séparer.
- **Reporté :** un profil d'émulateur (utilisateur Eden) par Profil SyncSave ; le choix de la Partie à l'écran de lancement d'une console.
- **Why :** l'emplacement est déjà dans la clé, dans l'unicité du Service, dans l'historique et dans le flux : une Partie de plus n'ajoute ni table de Versions ni règle de Conflit.

### AD-26 — L'étagère : l'image d'un jeu et « Jouer »
- **Binds :** E04, et E10 pour la même idée sur Android. Demandé par l'utilisateur le 2027-01-01 : choisir le joueur, le jeu, la sauvegarde, puis ouvrir ce jeu-là et pas la liste de l'émulateur.
- **Prevents :** un jeu ouvert sur une autre sauvegarde que celle choisie ; un programme lancé parce qu'une page, un fichier ou le réseau l'a nommé ; une ROM ou une image qui quitte l'appareil.
- **Rule :**
  - **Images.** Lues sur l'appareil dans ce que le joueur a déjà (`internal/core/gameicon`, sources en tête du paquet) : ni téléchargées, ni envoyées, ni journalisées (INV-1, INV-2). Lecture à des places et de tailles fixes ; aucune allocation dictée par le fichier ; aucune clé : un jeu chiffré n'a pas d'image. Rien ne se lit pendant un jeu. Le cache `images/` du dossier d'état est borné (2000 images, 128 Mio) et se vide des jeux partis.
  - **Jaquettes d'abord** (demande de l'utilisateur, 2027-01-01) : celles que le joueur a déjà par un autre lanceur passent avant les icônes : à côté du jeu (`covers`, `Boxshelf Art`), puis ES-DE, puis les vignettes de RetroArch, par le nom du fichier du jeu. Aucun lien suivi ; 8 Mio, 4096 pixels de côté et 12 mégapixels au plus avant de décoder ; rendue en PNG de 512 pixels au plus. Une jaquette remplacée est relue, une jaquette retirée rend la place à l'icône. `image_kind` dit laquelle des deux l'écran reçoit.
  - **Fichier du jeu.** Trouvé par les réglages et les listes de l'émulateur, reconnu par ce que le fichier dit de lui-même, ou par l'identifiant de titre que son nom ou la liste de l'émulateur donne. Deux fichiers pour un jeu n'en donnent aucun.
  - **Recette.** Une par émulateur, dans le code (`internal/client/daemon/opengame.go`) et non au catalogue : les versions 0.3.0 et 0.4.0 refusent un catalogue avec un champ inconnu. Une recette n'existe que si le source de l'émulateur montre que le jeu ouvert ainsi passe par la même fonction que depuis sa liste, avec le même utilisateur. Sans recette, ou si l'exécutable connu n'utilise pas les données que SyncSave suit, `opens_game` est faux et l'émulateur s'ouvre sur sa liste.
  - **Programme.** Celui que l'appareil a vu tourner, ou l'exécutable du catalogue rangé à côté des données suivies. Arguments en liste, jamais par un shell. L'émulateur a sa propre session et survit à l'arrêt de SyncSave ; les unités systemd ont `KillMode=process` pour cela.
  - **Sauvegarde.** Aucune règle nouvelle : `POST /v1/games/open` enchaîne le `prepare`, le changement de Partie d'AD-25, puis un second `prepare`, et lit le résultat. Le choix, que tous les appareils suivent, n'est envoyé qu'une fois le contenu local au Service. Le jeu s'ouvre si le dossier contient la Partie demandée, à jour de ce que l'appareil peut savoir ; hors ligne, seulement si le joueur ne change rien. Un Conflit remis à plus tard n'empêche pas de jouer (INV-18).
  - Un programme ouvert compte comme lancé pendant 15 secondes, même si le système ne le liste pas encore : un second appui n'ouvre rien et rien n'est écrit sous lui. Rien ne s'ouvre quand un installateur va arrêter le Démon.
- **Why :** le joueur choisit une sauvegarde pour jouer à ce jeu ; arriver sur une liste où tout est mélangé défait son choix.

### AD-27 — Les jaquettes téléchargées
- **Binds :** E04 et le catalogue signé (AD-09). Décidé par l'utilisateur le 2027-01-01, qui connaît le risque : ces images appartiennent aux éditeurs des jeux.
- **Prevents :** une liste de jeux qui part sans accord, ou qui passe par notre Service ; la jaquette d'un autre jeu ; un site qui fait écrire ou décoder ce qu'il veut.
- **Rule :**
  - **Accord.** Rien ne part tant que le joueur n'a pas dit oui (`allowed`) et que l'étagère ne montre pas de jaquettes (`shown`), que l'écran envoie. Les deux sont faux au départ et gardés sur l'appareil. Un non arrête la demande en cours et efface les jaquettes téléchargées ; repasser aux cartouches n'efface rien.
  - **Chemin.** De l'appareil à la source, par un client HTTP à part, sans cookie ni jeton. Le Service n'en relaie, n'en garde et n'en journalise aucune ; les journaux du Démon n'en disent rien. Les jaquettes ne sont ni synchronisées, ni dans le dépôt.
  - **Ce qui part.** Une adresse avec le code d'un jeu, ou son nom nettoyé, et la langue ou la région de la boîte ; `User-Agent: SyncSave`, le même partout. Ni compte, ni appareil, ni chemin, ni empreinte de ROM. Une marque inconnue dans le nom d'un fichier (un patch, une note du joueur) : rien n'est demandé.
  - **Sources.** `cover_sources` du catalogue signé liste celles qui peuvent être appelées ; leurs adresses sont dans le code (`internal/client/covers`) : un catalogue ne peut envoyer une demande ailleurs. Une source absente n'est pas appelée, et rien ne part avant que le processus ait demandé le catalogue. Les 0.3.0 et 0.4.0 refusent ce champ : un catalogue qui le porte demande `min_daemon_version` 0.5.0 ; un catalogue sans lui va à toutes les versions et coupe tout.
  - **Rapprochement.** Par le code que le fabricant a donné au jeu, lu sur l'appareil ; sinon, pour une source par nom, le nom exact du dump et les régions qui partagent la boîte. Jamais d'approximation. Une jaquette retirée par le joueur ne revient pas.
  - **Rythme.** Une demande à la fois, une seconde entre deux pour un jeu, un jeu toutes les cinq secondes au plus ; aucune ne part pendant un jeu. Jeu sans jaquette : retenu, pas redemandé. Erreur du site : de 5 minutes à 6 heures d'attente ; sans réseau, 15 minutes au plus. 429 et 503 : le délai de `Retry-After`, une heure sans lui, sept jours au plus.
  - **Réponse non sûre.** HTTPS ; redirection hors de l'hôte de la source refusée ; 4 Mio au plus ; PNG ou JPEG annoncé et vérifié ; 64 à 4096 pixels de côté avant de décoder ; redessinée en PNG de 512 pixels au plus. Sur le disque, le nom est l'empreinte de ce PNG. Cache `covers/` : 2000 images, 256 Mio.
  - **Ordre.** La jaquette du joueur (AD-26), puis la téléchargée, puis l'icône. `cover_id` et `icon_id` donnent les deux images ; `cover_source` nomme le site d'une jaquette téléchargée.
  - **Attente.** `cover_coming` dit qu'une jaquette reste à demander maintenant : le Démon le calcule avec la règle qui choisit la demande suivante, l'écran ne devine rien.
- **Why :** un joueur reconnaît ses jeux à leur boîte ; son choix de les demander à un site reste le sien, et se défait.

### Réponses aux questions techniques du PRD

`[DÉCISION DÉLÉGUÉE 2026-12-07]` Les réponses ci-dessous sont retenues (registre : AD-13, AD-15, AD-10 et les spikes nommés). Les spikes restent à faire par leur epic.

| Question | Réponse | Statut |
|---|---|---|
| **OQ-16 — Mode stockage du joueur** | métadonnées au Service (Postgres) ; base de chaque Appareil dans l'état local SQLite ; blobs immuables écrits par le Démon chez le fournisseur ; refus d'une écriture concurrente par la validation conditionnelle du Service (AD-06), sans rien demander au fournisseur ; la console reçoit par le Service, après appairage, l'identifiant WebDAV au MVP, un jeton d'accès court en seconde vague (AD-13, AD-14) | retenu `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; WebDAV seul au MVP (OQ-9) ; spike de la seconde vague de E08 : portées Google et Dropbox, durée des jetons |
| **OQ-17 — Accroche au lancement sur le bureau** | toutes les accroches appellent `prepare` et `finish` (AD-17). Penchant : surveillance des processus des émulateurs du catalogue, plus un raccourci `syncsave run -- <commande>` pour une porte bloquante. Eden et Lichii affichent une liste de jeux avant de lire la sauvegarde : la récupération au démarrage de l'émulateur arrive peut-être à temps | penchant retenu `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; détail reporté à E04 ; spike : écrire pendant que l'émulateur affiche sa liste |
| **OQ-18 — Écriture de l'index imkvdb** | au MVP, le Démon n'écrit que dans un SaveDataId déjà présent ; il ne crée jamais d'entrée imkvdb. Si le jeu n'a pas de sauvegarde sur l'Appareil, le joueur lance le jeu une fois, puis la première liaison ouvre un Conflit (AD-07). Seconde disposition d'Eden : l'Adaptateur gère les deux, choisies par existence | retenu `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; spike E03 : lire l'écriture imkvdb de Lichii et d'Eden avant toute création |
| **OQ-19 — Switch 2** | même famille `switch-save-fs` si la disposition est la même ; réglages `nx2` de Lichii à lire. Aucun travail avant qu'un émulateur gère la Switch 2. Les deux titres `04…` du fondateur servent de premier test | retenu `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; reporté à E03 |
| **OQ-20 — API Decky** | le plugin appelle `prepare` à `RegisterForGameActionStart` et `finish` à `RegisterForAppLifetimeNotifications` ; le Démon tourne en service systemd utilisateur, hors Flatpak ; rattrapage au réveil par l'événement de reprise de Steam, s'il existe, sinon par le Démon au retour du réseau | retenu `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; reporté à E05 ; spike sur Steam Deck : sortie par le bouton Steam, événement de reprise |
| **OQ-21 — Accès Android** | Kotlin pour SAF et DocumentsProvider ; le Cœur accède aux fichiers par une interface, pour accepter un pilote SAF ; gomobile ou réécriture partielle se décide au prototype | tranché : gomobile et SAF seul, prouvé en CI par la story 10.1 le 2026-12-22 ; contrôle sur console différé |
| **OQ-22 — Licence hors ligne** | jeton signé vérifié hors ligne, 30 jours de validité, renouvelé en ligne ; à l'expiration, envoi automatique suspendu, récupération et export toujours permis (AD-15) | retenu `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; 30 jours (OQ-30) |
| **OQ-23 — Compatibilité entre versions et forks** | synchro seulement entre Liaisons de même famille de format, ou de familles déclarées compatibles ; aucune conversion (AD-10) | retenu `[DÉCISION DÉLÉGUÉE 2026-12-07]` ; spike E02 : une sauvegarde Eden v0.2.x relue par Lichii, puis par un fork de Ryujinx |

### Vérification contre les OKR et les invariants

| Exigence | Décisions | Verdict |
|---|---|---|
| INV-1, INV-2 | AD-11 | tenu : deux filets, plus le plafond de taille |
| INV-3 | AD-05, AD-06, AD-07 | tenu : empreinte complète avant écriture ; la Tête n'avance que sur la base attendue |
| INV-4, INV-5 | AD-06 | tenu : la Version perdante reste ; le joueur tranche |
| INV-6 | AD-05, AD-16 | tenu : aucune date dans une décision ; affichage à l'heure du Service |
| INV-7 | AD-07 | tenu : coffre local avant écriture |
| INV-8 | AD-04 | tenu pour l'option hébergée : 10 dernières Versions et toutes celles de moins de 30 jours (OQ-14) ; en mode stockage du joueur, l'élagage des blobs revient à E08 |
| INV-9 | AD-17, AD-21 | tenu : états « Non vérifiée », « Envoi en attente » et « Échec » affichés ; healthchecks Docker et GlitchTip côté Service |
| INV-10, INV-12 | AD-18, AD-19 | tenu : trois conteneurs Docker sur roketlab, aucun stockage tiers, limites partout |
| INV-11 | AD-12 | tenu : interface `BlobStore`, pilote fichiers au MVP, suite de conformité commune pour tout pilote futur |
| INV-13 | AD-22 | tenu : contrôle en intégration continue |
| INV-14 | AD-08, AD-09 | tenu si le catalogue couvre les chemins par défaut |
| INV-15 | AD-15 | tenu |
| INV-16 | AD-05, AD-16, AD-21 | tenu : aucune date d'Appareil dans une décision, un tri ou une mesure ; date de l'Appareil affichée comme information seulement ; exception bornée admise pour TLS et la licence hors ligne de 30 jours, sans effet sur une Sauvegarde (AD-16) `[DÉCISION DÉLÉGUÉE 2026-12-07]` |
| INV-17 | AD-07 | tenu : identifiants différents à la première liaison, Conflit ; même identifiant, rapprochement sans Conflit |
| INV-18 | AD-06 | tenu : jeu lancé sur la Version de l'Appareil, Conflit gardé ouvert, Tête inchangée ; détail à E02 |
| INV-19 | AD-21 | tenu : rapports désactivés par défaut, relais `/v1/telemetry` après accord explicite ; aucun accès direct à GlitchTip |
| INV-20 | AD-14 | tenu : jeton d'Appareil, Code d'appairage, clé de licence (OQ-26 tranchée) |
| OKR-3 (95 % / 99 %) | AD-17, AD-19, AD-20 | Passable plausible ; Bon dépend de la disponibilité de roketlab (serveur domestique) et de l'accroche du bureau (OQ-17) |
| OKR-4 (60 s / 15 s au p95) | AD-06, AD-16, AD-17 | tenu : une écriture de blob et une validation ; quelques Mo sur le débit montant de la maison ; durée monotone mesurée par le client |
| OKR-5 (10 min / 5 min, médiane) | AD-09, AD-13, AD-14, AD-16 | Passable tenu sur le chemin hébergé et en WebDAV : détection seule, compte créé sans saisie, appairage par code. Bon serré : aucune étape de licence ni de connexion avant la première synchro en essai ; pas de connexion OAuth au MVP (WebDAV seul, OQ-9) ; l'alerte SmartScreen pèse sur les 5 min tant que les binaires ne sont pas signés (pas de signature au prototype, signature avant la bêta publique de E04, OQ-24) |
| OKR-6 (85 % / 95 %) | AD-09 | dépend de la qualité du catalogue (E03) |
| CM-3 (< 1 cœur au p95) | AD-18, AD-19 | tenu par construction : somme des limites = 0,80 cœur, plafond 1 cœur |

## Conventions de cohérence

| Sujet | Convention |
|---|---|
| Langue du code | code, identifiants et commentaires en anglais ; documents en français ; textes du joueur par `i18n/` (AD-22) |
| Identifiants d'entité | UUIDv7, en texte, côté Service |
| Identifiant de Version | `sha256:<64 hex minuscules>` du manifeste canonique |
| Manifeste | JSON canonique : fichiers triés par chemin ; chemins relatifs en `/`, normalisés en Unicode NFC ; pas de champ date |
| Clé de blob | `syncsave/<uuid du Joueur>/v/<2 premiers hex>/<64 hex>.tar.zst`, identique sur le volume des blobs du Service (relative à sa racine, AD-12) et dans le stockage du joueur |
| Dates dans l'API | RFC 3339 en UTC, posées par le Service ; elles seules ordonnent les Versions. Une date venue d'un Appareil reste informative, porte le préfixe `device_` et ne sert jamais à trier (AD-16, INV-16) |
| Durées mesurées | millisecondes entières, horloge monotone (AD-16) |
| Erreurs | RFC 9457 avec `code` en `snake_case` stable ; jamais de texte traduit dans l'API (AD-23) |
| Noms d'Adaptateur | `<émulateur>-<variante>` en minuscules, par exemple `eden`, `lichii`, `ryujinx-family`, `retroarch` |
| Familles de format | `<système>-<format>` en minuscules, par exemple `switch-save-fs`, `gc-gci`, `retroarch-<cœur>` |
| Codes de système | codes courts en minuscules, par exemple `switch`, `gc`, `wii`, `ps2`, `psp`, `gba` |
| États de Sauvegarde | les sept du PRD : `up_to_date`, `local_changes`, `behind`, `conflict`, `unverified`, `upload_pending`, `failed` ; libellés traduits par `i18n/` ; transitions ci-dessous `[DÉCISION DÉLÉGUÉE 2026-12-07]` |
| État local du Démon | Windows `%LOCALAPPDATA%\SyncSave\` ; Linux et SteamOS `$XDG_STATE_HOME/syncsave` ; firmware : dossier de l'application sur la carte SD. Coffre dans `vault/` |
| Configuration du Service | variables d'environnement préfixées `SYNCSAVE_` ; secrets en secrets Docker ou fichiers montés, jamais dans l'image ni dans Git |
| Journaux | JSON, champs `ts`, `level`, `msg`, `component`, `request_id` ; jamais de jeton, de chemin personnel complet ni de contenu de sauvegarde |
| Migrations du Service | fichiers SQL numérotés, appliqués au démarrage par le binaire ; uniquement additives au sein d'une version mineure |
| Mutations | toute écriture de Tête passe par la validation conditionnelle (AD-06) ; aucune mise à jour directe de Tête ailleurs |

### États d'une Sauvegarde sur un Appareil

`[DÉCISION DÉLÉGUÉE 2026-12-07]` Le PRD fait foi : ces sept états et leurs transitions sont ceux de son diagramme ([PRD, Noms partagés et coutures](../prd-syncsave/prd-syncsave.md#noms-partagés-et-coutures)). Ils remplacent la liste à six états de la v1.1.0 : `absent` disparaît (AD-07), `upload_pending` et `failed` arrivent. AD-07 ajoute deux causes d'entrée pour une Sauvegarde absente localement, sans nouvel état ni nouvelle transition entre états.

- Le Démon tient un état par Liaison locale ; deux Liaisons du même Appareil (Eden et Lichii) ont chacune le leur. Le Service ne stocke pas ces états.
- Les codes sont communs à tous les clients et à l'API locale. E02 décide lesquels sont des états du moteur et lesquels sont dérivés pour l'affichage (PRD).

| État (PRD) | Code | On y entre quand (transitions du PRD) | On en sort vers | Décisions |
|---|---|---|---|---|
| À jour | `up_to_date` | première liaison, contenus identiques ou présents d'un seul côté ; envoi accepté ; récupération faite ; vérification faite sans changement ; le joueur choisit dans un Conflit | Modifiée localement, En retard, Non vérifiée | AD-05, AD-06, AD-07 |
| Modifiée localement | `local_changes` | le jeu écrit (depuis À jour ou Non vérifiée) ; retour du réseau (depuis Envoi en attente) ; nouvel essai (depuis Échec) | À jour, Envoi en attente, Échec, En conflit | AD-05, AD-07 |
| En retard | `behind` | une autre Version arrive ; vérification faite, une autre Version existe ; fichiers locaux absents avec une Tête (AD-07) | À jour, En conflit | AD-05, AD-17 |
| En conflit | `conflict` | premier rapprochement à contenus différents (INV-17) ; le Service a aussi changé (409) ; le jeu a aussi écrit pendant « En retard » ; le joueur reporte son choix (INV-18, reste dans l'état) | À jour | AD-06, AD-07 |
| Non vérifiée | `unverified` | lancement sans réponse du Service dans le délai de la porte | À jour, En retard, Modifiée localement | AD-17 |
| Envoi en attente | `upload_pending` | pas de réseau à la sortie | Modifiée localement (rattrapage) | AD-17 |
| Échec | `failed` | envoi refusé hors Conflit, ou stockage en erreur ; dossier de la Liaison disparu (AD-07) | Modifiée localement (nouvel essai) | AD-21 (INV-9) |

## Pile technique

Go et Postgres sont épinglés par le code de la story 1.1. Les autres versions n'ont pas été vérifiées sur le web pendant cette rédaction : chaque ligne marquée « à épingler » se fixe au premier commit de l'epic indiqué.

| Nom | Version | Usage |
|---|---|---|
| Go | 1.27.4, épinglé par la story 1.1 dans `go.mod` et l'image de construction | Cœur, Démon, Service (AD-02) |
| Postgres | 19.0, image `postgres:19.0-alpine3.24`, épinglée par la story 1.1 (`compose.dev.yaml`) | base du Service (AD-18) |
| Pilote fichiers de `BlobStore` | code du Service, bibliothèque standard de Go ; aucune image `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29]` | blobs hébergés sur le volume `syncsave-blobs` (AD-12) |
| MinIO | écarté : Community Edition archivée depuis février 2026, plus d'images officielles (registre, OQ-29) | aucun |
| Garage | non utilisé au MVP ; cible d'un futur pilote S3 de `BlobStore` | aucun au MVP (AD-12) |
| SQLite, pilote pur Go | `modernc.org/sqlite`, à épingler (E02) | état local du Démon (AD-02) |
| zstd pur Go | `github.com/klauspost/compress`, à épingler (E02) | archives de Version (AD-04) |
| SDK Sentry pour Go | `github.com/getsentry/sentry-go`, à épingler (E02) | erreurs vers GlitchTip (AD-21) |
| restic | dernière stable, à épingler (E02) | copie hors machine (AD-20) |
| Traefik | v3, déjà en place `[ADOPTÉ]` | exposition HTTPS (AD-19) |
| CrowdSec | déjà en place `[ADOPTÉ]` | bouclier devant Traefik |
| GlitchTip | déjà en place `[ADOPTÉ]` ; projets `syncsave-server` et `syncsave-clients` `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-28]` | suivi d'erreurs ; seule supervision avec les healthchecks Docker (AD-21) |
| TypeScript + React | à épingler (E04, E05) | interfaces bureau et Decky |
| Decky Loader | version courante sur SteamOS, à épingler (E05) | plugin du mode Jeu |
| Kotlin | celui du plugin Android de Gradle 9.5.3, avec Gradle 9.9.3, SDK 36 et NDK 29.0.14206865, épinglés par `apps/android` et `android.yml` | application Android (E10), en vues d'Android sans bibliothèque d'interface |
| Shell du bureau | à choisir par E04 (penchant : Tauri v2, vue système) | application de bureau |

## Socle structurel et exploitation

### Environnements

| Environnement | Où | Données |
|---|---|---|
| Développement | PC Windows du fondateur ; `compose.dev.yaml` avec Postgres et le Service sur le pilote fichiers (volume des blobs), sans MinIO | données de test |
| Production | roketlab, stack Portainer `syncsave` | réelles |
| Recette automatique entre Appareils | intégration continue : deux Démons simulés, chacun avec ses dossiers d'émulateur et son état local, face à un seul Service (Postgres et pilote fichiers) `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-7]` | données de test synthétiques |
| Recette manuelle entre Appareils | le PC de jeu du fondateur comme premier Appareil, la VM Windows de roketlab comme second `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-7]`. La VM est hors de la pile `syncsave` et de sa limite d'1 cœur ; elle tourne le temps de l'essai `[HYPOTHÈSE]` | sauvegardes du fondateur |

Il n'y a pas d'environnement de préproduction séparé au MVP `[HYPOTHÈSE : un serveur chargé, un développeur seul]`. Les migrations restent additives pour permettre un retour arrière par image.

### Déploiement sur roketlab

```mermaid
flowchart LR
  NET((Internet)) --> CS[CrowdSec] --> TR[Traefik v3 : 443]
  TR -->|réseau traefik| SRV[syncsave-server]
  subgraph syncsave-internal
    SRV --> PG[(syncsave-postgres)]
    BK[syncsave-backup, nocturne] --> PG
  end
  SRV -->|lecture-écriture| VOL[(volume syncsave-blobs)]
  BK -.->|lecture seule| VOL
  SRV -->|réseau interne, DSN facultatif| GT[GlitchTip existant]
  BK -->|Tailscale, restic| OFF[(Machine hors site, OQ-5)]
```

`[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29]` Trois conteneurs, un de moins qu'en v1.1.0 : `syncsave-minio` disparaît.

| Conteneur | Image | Limite CPU | Limite mémoire | Volumes |
|---|---|---|---|---|
| `syncsave-server` | image maison, binaire statique sur base distroless | 0,40 | 256 Mo | `syncsave-blobs` (lecture-écriture) |
| `syncsave-postgres` | Postgres alpine | 0,30 | 512 Mo | `syncsave-pgdata` |
| `syncsave-backup` | restic + client Postgres | 0,10 | 256 Mo | cache restic ; `syncsave-blobs` (lecture seule) |
| Réserve non attribuée | aucune | 0,20 | aucune | aucun |
| **Total** | | **0,80 attribué ; 1,00 au plus avec la réserve** | **1 Go** | |

`[HYPOTHÈSE : répartition des limites ; à mesurer au p95 après E02]`. La part de MinIO (0,20 cœur, 512 Mo) n'est pas redistribuée : elle reste en réserve. Le Service écrit maintenant les blobs lui-même, en flux ; si la mesure montre qu'il lui faut plus, il prend sur la réserve, et la somme ne dépasse jamais 1 cœur. E01 garde ainsi 0,70 cœur pour le Service et Postgres. Postgres tourne avec `shared_buffers` de 128 Mo et 20 connexions au plus. Les limites passent par `deploy.resources.limits` du fichier Compose. Chaque conteneur porte un `healthcheck` (AD-21) et la rotation des journaux.

### Enveloppe d'exploitation

| Sujet | Décision |
|---|---|
| Mise à l'échelle | une réplique ; montée verticale dans la limite de 1 cœur ; aucune machinerie distribuée |
| Disponibilité visée | celle de roketlab et de la connexion de la maison ; pas de SLO contractuel au MVP |
| Copie | AD-20 : nocturne, hors machine, restauration testée avant E09 |
| Coût | aucun service facturé à l'usage ; coût fixe = roketlab, électricité, machine de copie |
| Plafonds | plafond par Version (AD-11) ; 1 Gio par compte de l'option hébergée (OQ-14, AD-11) ; limite de débit de l'appairage à Traefik ; limite d'inscriptions par adresse IP sur la liste d'attente (AD-19) |
| Secrets | clé de signature des jetons de licence et clé de chiffrement des identifiants de stockage (WebDAV au MVP) dans des secrets Docker ; clés du catalogue et des binaires hors de roketlab |
| Portes avant livraison | tests du moteur sur un jeu de cas fixes (conflit, rétrécissement, première liaison, hors réseau, deux Liaisons sur un PC) ; deux Démons simulés face à un Service en intégration continue (OQ-7) ; suite de conformité `BlobStore` sur chaque pilote (AD-12) ; contrôle `i18n` ; aucune livraison si un test de non-écrasement échoue (CM-1) |
| Supervision | GlitchTip et healthchecks Docker, lus dans Portainer ; aucune pile de supervision ni alerte poussée au MVP (OQ-27, AD-21) |
| Gel | un cas de perte avéré gèle les nouvelles fonctions jusqu'à correction (CM-1) |

### Monorepo

```text
syncsave/
├── go.mod                     # un seul module Go (AD-02)
├── cmd/
│   ├── syncsave/              # Démon + ligne de commande (E02, E04, E05, E06)
│   ├── syncsave-server/       # Service (E01, E02, E07, E09)
│   └── catalog-tool/          # vérifier, signer, publier le catalogue (E03)
├── internal/
│   ├── core/                  # engine, identity, adapters, fsx (écriture sûre), state (SQLite)
│   ├── client/                # daemon, localapi, blobtargets/{hosted,webdav,gdrive,dropbox}, hooks ; gdrive et dropbox en seconde vague (OQ-9)
│   ├── server/                # api, store (Postgres), blob (interface BlobStore, fs = pilote fichiers du MVP, suite de conformité commune ; s3 plus tard), billing, catalog, web, telemetry
│   └── protocol/              # types partagés client-Service
├── catalog/                   # Adaptateurs déclaratifs + schéma (E03)
├── contracts/                 # openapi/, localapi/, catalog/, archive/ (voir l'index)
├── i18n/                      # en/, fr/, es/ (AD-22)
├── apps/
│   ├── desktop/               # E04
│   ├── decky/                 # E05 (TypeScript + backend Python)
│   └── android/               # E10
├── web/landing/               # sources de la page, embarquées dans le Service (E01)
├── packaging/                 # windows/, linux/, macos/, steamos/, cfw/<firmware>/ (E04 à E06)
├── deploy/roketlab/           # compose.yaml, compose.dev.yaml, .env.example, backup/
└── .github/workflows/         # intégration continue : tests, compilation croisée, contrôle i18n
```

L'intégration continue tourne sur GitHub Actions hébergé `[HYPOTHÈSE : pas de runner sur roketlab, pour ne pas charger le processeur]`. Elle porte aussi la recette automatique entre Appareils (deux Démons simulés, OQ-7) et la suite de conformité `BlobStore`.

### Modèle de données du Service

Noms et relations seulement ; les colonnes appartiennent aux `arch-epic`.

```mermaid
erDiagram
  JOUEUR ||--o{ APPAREIL : "appaire"
  JOUEUR ||--o{ CODE_APPAIRAGE : "émet"
  JOUEUR ||--o| LICENCE : "détient"
  JOUEUR ||--o| OPTION_HEBERGEE : "souscrit"
  JOUEUR ||--|| CONNEXION_STOCKAGE : "utilise"
  JOUEUR ||--o{ SAUVEGARDE : "possède"
  JOUEUR ||--o{ LIAISON_JEU_CONFIRMEE : "confirme"
  JOUEUR ||--o{ PROFIL : "distingue"
  PROFIL ||--o{ PARTIE : "joue"
  PARTIE ||--|| SAUVEGARDE : "est rangée dans"
  SAUVEGARDE ||--|{ VERSION : "garde"
  SAUVEGARDE ||--o| VERSION : "a pour Tête"
  VERSION ||--o| VERSION : "a pour parente"
  SAUVEGARDE ||--o{ CONFLIT : "ouvre"
  CONFLIT }o--|{ VERSION : "oppose"
  APPAREIL ||--o{ VERSION : "envoie"
  APPAREIL ||--o| JETON_LICENCE : "reçoit"
  CATALOGUE_PUBLIE ||--|{ ADAPTATEUR : "contient"
  JOUEUR ||--o{ EVENEMENT_TELEMETRIE : "produit, anonymisé"
  INSCRIPTION_ATTENTE }o--o| PRECOMMANDE : "devient"
```

La Liaison locale ne figure pas ici : elle vit dans l'état local de chaque Appareil (AD-13). L'inscription sur liste d'attente (E01) n'est pas liée à un Joueur avant l'achat.

## Index des contrats

Seul `i18n/` existe (story 1.1) ; les autres chemins sont prévus.

| Contrat | Statut | Epic propriétaire | Chemin prévu |
|---|---|---|---|
| API du Service `/v1` | à créer | E02 (E01 crée la partie liste d'attente ; E07, E08, E09 étendent) | `contracts/openapi/syncsave-v1.yaml` |
| API locale du Démon (dont les sept codes d'état d'une Sauvegarde) | à créer | E02 (E04, E05, E06 consomment) | `contracts/localapi/localapi-v1.yaml` |
| Schéma des Adaptateurs et du catalogue | à créer | E02 crée la v0 ; E03 en devient propriétaire | `contracts/catalog/adapter.schema.json` |
| Format de Version (manifeste, archive, clé de blob) | à créer | E02 | `contracts/archive/version-format.md` |
| Interface `BlobStore` et sa suite de conformité commune `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-29]` | à créer | E02 crée l'interface, le pilote fichiers et la suite ; tout pilote futur (S3, Garage pour cible) doit passer la suite | `internal/server/blob/` (contrat en code Go, AD-12) |
| Jeton de licence | à créer | E07 | `contracts/licence/licence-token.md` |
| Événements de télémétrie | à créer | E02 crée ; E04 complète | `contracts/telemetry/events.schema.json` |
| Catalogue de messages | créé par la story 1.1 | E01 crée ; chaque epic à interface ajoute ses clés | `i18n/{en,fr,es}/` |

## Carte des capacités

| Epic | Emplacement dans le monorepo | Décisions qui le gouvernent |
|---|---|---|
| E01 Page et précommandes | `internal/server/web`, `web/landing`, `deploy/roketlab` | AD-14, AD-15, AD-18, AD-19, AD-22, AD-23 |
| E02 Synchro de bout en bout Switch sur PC | `internal/core`, `internal/client`, `cmd/syncsave`, `internal/server/{api,store,blob}`, `contracts/` | AD-01 à AD-08, AD-10 à AD-12, AD-16, AD-17, AD-20, AD-21, AD-23 |
| E03 Catalogue et identité des jeux | `catalog/`, `internal/core/{adapters,identity}`, `cmd/catalog-tool` | AD-08, AD-09, AD-10, AD-11 |
| E04 Application de bureau | `apps/desktop`, `packaging/{windows,linux}` | AD-03, AD-14, AD-16, AD-17, AD-22, AD-24 |
| E05 Steam Deck en mode Jeu | `apps/decky`, `packaging/steamos` | AD-03, AD-14, AD-16, AD-17, AD-22, AD-24 |
| E06 Client des firmwares | `cmd/syncsave` (ARM), `packaging/cfw/` | AD-02, AD-03, AD-13, AD-14, AD-16, AD-17, AD-24 |
| E07 Comptes, appareils, licences | `internal/server/billing`, compte web, `contracts/licence` | AD-14, AD-15, AD-23 |
| E08 Stockage du joueur | `internal/client/blobtargets/{webdav,gdrive,dropbox}` (WebDAV seul au MVP ; gdrive et dropbox en seconde vague, OQ-9), compte web | AD-04, AD-06, AD-13 |
| E09 Option hébergée | `internal/server/blob`, `deploy/roketlab/backup` | AD-12, AD-18, AD-19, AD-20, AD-21 |
| E10 Application Android | `apps/android` (+ Cœur par gomobile, si retenu) | AD-02, AD-03, AD-08, AD-16 ; reste mince jusqu'à son lancement |

## Décisions explicitement reportées

| Décision | Epic | Déclencheur pour y revenir |
|---|---|---|
| Colonnes, index et migrations des tables du Service | E01, E02, E07, E08, E09 (chacun pour ses tables) | ouverture de l'`arch-epic` |
| Charges utiles des routes `/v1` et de l'API locale | E02 | ouverture de l'`arch-epic` E02 |
| Mécanisme d'accroche du bureau (OQ-17) et shell du bureau | E04 | spike d'écriture pendant la liste de jeux d'Eden |
| Détails Decky : événements, installation, service systemd (OQ-20) | E05 | test sur Steam Deck |
| Paquets, accroches, interface de conflit sur console ; firmwares : muOS d'abord, KNULLI ensuite, un seul au début de E06 `[DÉCISION DÉLÉGUÉE 2026-12-07, OQ-12, OQ-9]` | E06 | ouverture de E06 |
| Neutraliser le save state automatique de muOS | E06 | ouverture de E06 (muOS vient en premier) |
| Création d'entrées imkvdb (OQ-18) | E03 | lecture du code d'écriture de Lichii et d'Eden |
| Adaptateur Switch 2 (OQ-19) | E03 | un émulateur gère la Switch 2 |
| Hachage des systèmes à disque (CHD, BIN/CUE) | E03 | un système à disque entre dans le catalogue |
| Élagage des blobs dans le stockage du joueur | E08 | ouverture de E08 |
| Format de clé de licence ; intégration de Paddle (principal) et Polar (secours) | E01, E07 | porte 1 : accords des deux marchands, comptes ouverts par l'utilisateur |
| Durée de la session web (OQ-26 tranchée : clé de licence et Code d'appairage, AD-14) | E07 | ouverture de E07 |
| Relais d'e-mail de l'annonce du lancement | E01, au lancement | annonce du lancement ; service tiers à confirmer au regard d'INV-10 |
| Champs de la date de l'Appareil et de l'indicateur d'horloge douteuse ; Conflit à choix reporté | E02 | ouverture de l'`arch-epic` E02 |
| Chiffrement de bout en bout des Versions | E09 | aucun au MVP, car une clé perdue ferait perdre les sauvegardes `[HYPOTHÈSE]` ; OQ-15 tranchée sans le demander (aucun tiers, données sur roketlab) ; revenir si la relecture juridique d'OQ-15 le demande |
| Pilote S3 de `BlobStore` (Garage pour cible) | E09 ou plus tard | le volume local ne suffit plus : plusieurs répliques du Service, ou blobs à déplacer sur un autre disque ou une autre machine ; le pilote passe d'abord la suite de conformité (AD-12) |
| Supervision avec alertes poussées | E09 ou plus tard | une supervision existe déjà sur roketlab, ou une panne n'a pas été vue à temps (OQ-27) |
| Raison affichée pour une Sauvegarde absente localement, et son code | E02 | ouverture de l'`arch-epic` E02 (AD-07) |
| Réutilisation du Cœur sur Android (gomobile ou réécriture) | E10 | prototype d'accès (OQ-21) |
| Endpoint WebDAV compatible RetroArch | après E10 | décision produit « plus tard » |
| Profils Switch multiples par Appareil | E03 | demande de joueurs |
| Redis, préproduction, canal temps réel | E09 ou plus tard | mesure de charge au-delà de la limite de 1 cœur |

## Questions ouvertes

**Restent à l'utilisateur.** Ce sont des faits qu'il est seul à connaître ou des actes à son nom ([registre, « Ce qui reste à l'utilisateur »](../decisions-deleguees-2026-12-07.md#ce-qui-reste-à-lutilisateur)). Ce document ne les tranche pas.

| ID | Question | Pour quand | En attendant |
|---|---|---|---|
| OQ-4 | **Domaine** du Service | avant la mise en production de E01 (story 1.3) | adresse publique par `SYNCSAVE_PUBLIC_URL` ; proposition : `syncsave.<le domaine déjà servi par Traefik sur roketlab>` |
| OQ-5 | **Machine de copie hors site** | avant de garder les sauvegardes d'autres joueurs (AD-20) | copie sur un autre volume de roketlab ; proposition : takehome, par Tailscale |
| OQ-6 | **Clé d'hôte SSH de takehome**, qui a changé : à vérifier par l'utilisateur | avant d'utiliser takehome comme cible de copie | aucune copie vers takehome |
| OQ-28 (reste) | **Nom d'hôte de GlitchTip** | avant E02 en production | DSN facultatif : sans lui, rien n'est envoyé (AD-21) |

**Tranchées par délégation le 2026-12-07** `[DÉCISION DÉLÉGUÉE 2026-12-07]`. L'utilisateur peut reprendre chacune à tout moment.

| ID | Décision | Reportée dans |
|---|---|---|
| OQ-7 | recette automatique en intégration continue, deux Démons simulés face à un Service ; recette manuelle sur le PC de jeu du fondateur puis la VM Windows de roketlab | [Environnements](#environnements) |
| OQ-9 | stockage du joueur : WebDAV (Nextcloud) seul au MVP ; Google Drive et Dropbox en seconde vague | AD-13 |
| OQ-11 | rapports anonymes, désactivés par défaut, envoyés seulement avec l'accord explicite du joueur | AD-21 |
| OQ-14 | 10 dernières Versions et toutes celles de moins de 30 jours ; 1 Gio par compte hébergé | AD-04, AD-11 |
| OQ-15 | consentement, aucun tiers, données sur roketlab ; Versions hébergées supprimées 90 jours après la fin de l'option ; à faire relire avant l'ouverture publique | AD-04 |
| OQ-16 à OQ-23 | réponses de l'architecture retenues ; spikes à faire par leur epic | [Réponses aux questions techniques du PRD](#réponses-aux-questions-techniques-du-prd) |
| OQ-24 | pas de signature au prototype ; signature avant la bêta publique de E04 | vérification d'OKR-5 |
| OQ-25 | dépendance au Service acceptée en mode stockage du joueur | AD-13 |
| OQ-26 | clé de licence et Code d'appairage ; aucun mot de passe ni e-mail au MVP | AD-14 |
| OQ-27 | aucune nouvelle pile de supervision : GlitchTip et healthchecks Docker | AD-21 |
| OQ-28 (en partie) | projets `syncsave-server` et `syncsave-clients` ; DSN par variable facultative | AD-21 |
| OQ-29 | pas de MinIO : pilote fichiers de `BlobStore` sur un volume sauvegardé par restic | AD-12, AD-18, AD-19, AD-20 |
| OQ-30 | validité hors ligne de la licence : 30 jours | AD-15, AD-16 |

## Écarts relevés dans le PRD

Ce document ne modifie pas le PRD. Les six points relevés en v1.0 sont repris par le PRD v1.6.0 ; les décisions qu'ils ont fait naître sont tranchées par délégation le 2026-12-07, sauf l'élagage du point 4.

| # | Écart relevé en v1.0 | Statut au PRD v1.6.0 | Reste ouvert |
|---|---|---|---|
| 1 | **E01 crée la pile, pas E02** : la page a besoin du Service dès la liste d'attente (AD-18) | résolu : E01 fait naître le Service, sa base et la liste d'attente | — |
| 2 | **Mesure d'OKR-4** par différence entre l'heure du client et celle du Service, fausse sans horloge temps réel | résolu : OKR-4 et OKR-5 deviennent des durées monotones mesurées par le client (INV-16) | — |
| 3 | **Le mode stockage du joueur dépend de roketlab** (AD-13) | résolu : promesse dite honnêtement au Périmètre, risque R-9 | — (OQ-25 tranchée par délégation) |
| 4 | **INV-8 en mode stockage du joueur** : qui élague, qui garantit | résolu : précision v1.6 d'INV-8, SyncSave tient la liste et n'élague aucune des 10 dernières Versions | qui exécute l'élagage : E08 |
| 5 | **GlitchTip pour les clients** sans chemin d'accès | résolu : relais du Service, seulement avec accord (INV-19) | — (OQ-11 tranchée par délégation) |
| 6 | **Connexion du joueur** non décrite | résolu à titre provisoire : bloc « Connexion et récupération du compte », INV-20, R-10, « Fait quand » de E07 | — (OQ-26 tranchée par délégation ; AD-14) |

Points relevés après la v1.0 :

7. **INV-16 et l'heure murale** (relevé en v1.1.0). Valider un certificat TLS ou un jeton de licence hors ligne demande une heure murale. **Tranché** `[DÉCISION DÉLÉGUÉE 2026-12-07]` : INV-16 admet cette exception bornée, écrite dans AD-16 (deux usages seulement, plancher à trois heures, aucun effet sur une Sauvegarde). Reste à reporter dans le texte d'INV-16 du PRD (John).
8. **États d'une Sauvegarde** (relevé dans les notes de reprise). L'architecture en listait six, le PRD sept. **Résolu** en v1.2.0 `[DÉCISION DÉLÉGUÉE 2026-12-07]` : le PRD fait foi ; voir [États d'une Sauvegarde sur un Appareil](#états-dune-sauvegarde-sur-un-appareil). Rien à changer au PRD.
9. **INV-11 et S3** (nouveau, pour John). L'hypothèse d'INV-11, « compatible S3, comme MinIO sur roketlab », et la ligne « Interface de stockage compatible S3 » des suites du PRD sont dépassées par OQ-29. L'interface reste portable (`BlobStore`, suite de conformité commune) ; le pilote du MVP est le pilote fichiers, et S3 devient un pilote futur (AD-12).

## Hypothèses

Les choix les plus lourds faits sans l'utilisateur, avec les décisions touchées. Les décisions déléguées du 2026-12-07 n'y figurent pas : elles sont listées dans [Questions ouvertes](#questions-ouvertes) et dans le registre.

- **Métadonnées au Service en mode stockage du joueur**, blobs chez le fournisseur, refus concurrent par le Service (AD-13, OQ-16).
- **Le Service est client OAuth** pour la seconde vague (Google Drive, Dropbox) et garde les jetons de rafraîchissement chiffrés ; les consoles reçoivent des jetons courts (AD-13).
- **Une archive tar+zstd par Version**, identifiée par l'empreinte du manifeste (AD-04).
- **Pas de suppression automatique propagée** ; seule une action du joueur crée une pierre tombale ; une Sauvegarde absente localement s'affiche « En retard » ou « Échec » (AD-07).
- **Seuil de rétrécissement à 50 %** et **plafond de 512 Mio par Version** (AD-07, AD-11).
- **Porte avant le jeu de 10 s au plus**, **flux de changements au plus toutes les 15 min** (AD-17).
- **Pas de Redis, une réplique, pas de préproduction** (AD-18) ; **répartition des limites** : 0,80 cœur attribué, 0,20 en réserve, plafond 1 cœur (AD-19).
- **Un seul nom d'hôte** pour la page, l'API et le compte (AD-19).
- **restic par SFTP sur Tailscale**, rétention 7/4/6, perte au plus 24 h, remise en service sous 4 h ; **dump avant blobs** et **élagage d'un blob un jour après sa ligne** (AD-20).
- **Noms des variables DSN** `SYNCSAVE_GLITCHTIP_SERVER_DSN` et `SYNCSAVE_GLITCHTIP_CLIENTS_DSN` ; **healthcheck de la copie** en mauvaise santé au-delà de 26 h (AD-21).
- **Code d'appairage de 10 minutes** ; session web ouverte comme un Appareil de type « web », hors du compte d'Appareils de la licence (AD-14). L'absence de mot de passe est désormais un invariant du PRD (INV-20).
- **Choix reporté** : la Version jouée sur l'Appareil remplace la Version locale d'origine dans le Conflit ouvert, sans avancer la Tête (AD-06, INV-18).
- **Date de l'Appareil et horloge douteuse** jointes à chaque Version, calculées contre l'heure du Service vue ; **mesure interrompue** par un redémarrage écartée, jamais complétée par l'heure système (AD-16).
- **SQLite pur Go** sur les consoles ARM v7, à prouver par spike (AD-02).
- **Famille `switch-save-fs` commune** à Eden, Lichii et aux forks de Ryujinx (AD-10).
- **Un profil Switch par Liaison** au MVP (AD-08).
- **Aucun chiffrement de bout en bout au MVP** (reporté, OQ-15).
- **GitHub Actions hébergé** pour l'intégration continue (Monorepo).
- **Versions de la pile non vérifiées sur le web**, hors Go et Postgres épinglés par la story 1.1 ; à épingler au début de leur epic (Pile technique).
