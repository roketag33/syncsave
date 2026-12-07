---
title: "SyncSave — Architecture spine de l'initiative"
template: arch-spine
label: "Architecture Spine"
version: 1.1.0
category: delivery
status: draft
created: 2026-12-07
updated: 2026-12-07
sources:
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
- [Invariants et décisions](#invariants-et-décisions) : AD-01 à AD-24, réponses à OQ-16…OQ-23, vérification contre les OKR et les INV.
- [Conventions de cohérence](#conventions-de-cohérence) : noms, formats, erreurs, chemins locaux.
- [Pile technique](#pile-technique) : langages, bibliothèques et versions à épingler.
- [Socle structurel et exploitation](#socle-structurel-et-exploitation) : déploiement sur roketlab, limites, copie hors machine, observabilité, monorepo, modèle de données.
- [Index des contrats](#index-des-contrats) : les contrats partagés, leur epic propriétaire et leur chemin.
- [Carte des capacités](#carte-des-capacités) : E01 à E10 vers modules et décisions.
- [Décisions explicitement reportées](#décisions-explicitement-reportées) : ce qui attend un `arch-epic` ou un spike.
- [Questions ouvertes](#questions-ouvertes) : nouvelles questions, avec qui tranche.
- [Écarts relevés dans le PRD](#écarts-relevés-dans-le-prd) : points relevés en v1.0, repris par le PRD v1.6.0 ; un nouveau point pour John.
- [Hypothèses](#hypothèses) : les choix faits sans l'utilisateur, à valider.

## Contexte et invariants hérités

**Lecteurs.** Le fondateur, la Product Owner (découpage en stories), l'UX et les agents de code. Ce document fixe ce que deux epics construits séparément pourraient faire de façon incompatible. Le reste descend dans les `arch-epic`.

**Sources.** [L'initiative](../initiative-syncsave.md), [le PRD](../prd-syncsave/prd-syncsave.md) (source du périmètre), [la recherche technique](../research-architecture-synchronisation-sauvegardes/research-architecture-synchronisation-sauvegardes.md), [le contexte de roketlab](../contexte-infra-et-usage.md), [le brief](../brief-syncsave/brief-syncsave.md) et [les notes de reprise](../../../NOTES-REPRISE.md) (section 3 = exigences). Aucune `arch-enterprise` parente n'existe. Aucun code n'existe : le projet part de zéro, sans convention à ratifier.

**Rédaction.** Ce document a été écrit sans l'utilisateur. Chaque choix fait à sa place porte la marque `[HYPOTHÈSE : …]`. Les décisions reprises des notes de reprise ou de l'infra existante portent `[ADOPTÉ]`. Les versions de logiciels n'ont pas été vérifiées sur le web : elles sont à épingler au début de E01 et E02.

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
| Pile Postgres, Redis, MinIO ; GlitchTip | E01, E02, E09 | AD-18, AD-21 |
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
| MinIO (privé) | blobs des Versions de l'option hébergée | contenu des Versions hébergées | E02, E09 |
| Stockage du joueur | blobs des Versions du mode stockage du joueur | contenu des Versions du joueur | E08 |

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
  S -->|interface BlobStore| M[(MinIO privé)]
  S -->|erreurs| GT[GlitchTip]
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
- **Rule :** Le Cœur, le Démon et le Service sont écrits en Go, dans un seul module Go. Chaque binaire se compile avec `CGO_ENABLED=0`. Les cibles du Démon sont `windows/amd64`, `linux/amd64`, `linux/arm64` et `linux/arm` (v7). Les interfaces utilisent TypeScript (bureau, Decky) et Kotlin (Android).
- **Why :** Grout prouve Go sur 17 firmwares ; un langage commun au client et au Service partage les types du protocole ; sans cgo, la compilation croisée reste triviale. Rust gagnerait en empreinte et en intégration mobile, au prix d'un second écosystème pour un développeur seul. Le PRD (E02) dit « cœur Go » : la décision le confirme.
- **Conséquences :** rcheevos (C) n'est pas lié ; le Cœur réimplémente en Go les règles de hachage dont le MVP a besoin (AD-08). SQLite passe par un pilote pur Go `[HYPOTHÈSE : modernc.org/sqlite ; spike E02 sur linux/arm v7, repli sur bbolt]`.

### AD-03 — Le Démon, seule autorité locale ; API locale
- **Binds :** E02, E04, E05, E06 ; E10 si le Cœur est réutilisé.
- **Prevents :** une interface qui écrit une sauvegarde, ou deux processus qui synchronisent le même dossier en même temps.
- **Rule :** Sur un Appareil, seul le Démon lit et écrit les Sauvegardes et l'état local. Les interfaces et les accroches appellent l'API locale du Démon. L'API locale écoute en HTTP sur `127.0.0.1`, avec un jeton lu dans un fichier réservé à l'utilisateur. Chaque opération de l'API locale existe aussi en sous-commande de la ligne de commande `syncsave`. Le Démon refuse une seconde instance sur le même état local (verrou de fichier).
- **Why :** le plugin Decky (backend Python), les scripts des firmwares et l'application de bureau ont tous un client HTTP ; la ligne de commande sert les accroches sans démon permanent sur les consoles.

### AD-04 — Modèle de Version
- **Binds :** E02, E03, E06, E08, E09, E10.
- **Prevents :** deux formats de Version incompatibles entre le mode hébergé et le mode stockage du joueur, ou entre clients.
- **Rule :**
  - Une Version contient tous les fichiers d'une Sauvegarde, décrits par un manifeste : chemin relatif normalisé, taille, empreinte SHA-256 de chaque fichier.
  - L'identifiant d'une Version est `sha256:` suivi de l'empreinte du manifeste canonique (convention de cohérence « Manifeste »).
  - Le blob d'une Version est une archive tar compressée en zstd, rangée sous une clé dérivée de l'identifiant.
  - Chaque Version nomme sa Version parente. Une Version est immuable.
  - Le Service garde au moins les 10 dernières Versions de chaque Sauvegarde, la Tête et toute Version d'un Conflit ouvert (INV-8). Le nombre exact reste à fixer (OQ-14).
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
  participant B as Stockage (MinIO via Service, ou stockage du joueur)
  participant S as Service
  D->>D: empreinte locale ≠ base, Tête connue = base
  D->>B: écrire le blob de la Version (clé = identifiant)
  D->>S: valider(Version, base attendue)
  alt Tête = base attendue
    S-->>D: 200, nouvelle Tête
  else Tête ≠ base attendue
    S-->>D: 409, Conflit ouvert, Tête courante
    D->>D: état « En conflit », le joueur choisira (INV-5)
  end
```

### AD-07 — Écriture locale sûre
- **Binds :** E02, E04, E05, E06, E10.
- **Prevents :** une perte pendant l'écriture d'une Version reçue, et la propagation d'une suppression accidentelle.
- **Rule :**
  - Le Démon copie la Version locale dans le coffre local avant toute écriture d'une Version reçue (INV-7).
  - Le Démon écrit dans un fichier ou un dossier temporaire voisin, puis renomme ; pour un dossier, il échange l'ancien et le nouveau par renommage.
  - Le Démon n'écrit jamais pendant que le processus de l'émulateur déclaré par l'Adaptateur tourne, sauf si l'Adaptateur déclare l'écriture sûre (spike, OQ-17).
  - Le Démon attend qu'une Sauvegarde soit stable (durée déclarée par l'Adaptateur) avant de l'envoyer.
  - Le Démon refuse d'envoyer une Version vide, ou plus petite que la moitié de sa base, sans confirmation du joueur `[HYPOTHÈSE : seuil de 50 %, réglable par Adaptateur]`.
  - À la première liaison (INV-17), SI l'Appareil et le Service ont chacun une Version et que leurs identifiants diffèrent, ALORS le Démon ouvre un Conflit, même si la version locale semble neuve. SI les identifiants sont égaux (même contenu), ALORS la Liaison prend cette Version pour base, sans Conflit.
  - Le Démon ne propage jamais seul une suppression. Une Sauvegarde absente localement passe à l'état « absente » ; seule une action du joueur crée une pierre tombale `[HYPOTHÈSE : pas de suppression automatique au MVP]`.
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
  - Le Démon vérifie la signature Ed25519 du catalogue avant de l'utiliser. La clé privée de signature reste hors de roketlab, sur le poste du fondateur.
- **Why :** l'écosystème Switch bouge (R-1) ; un catalogue mis à jour sans nouvelle version tient OKR-6 et INV-14.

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
  - Le Service refuse une Version au-delà d'un plafond de taille `[HYPOTHÈSE : 512 Mio par Version, plafond par compte selon OQ-14]`.
- **Why :** deux filets indépendants ; la liste de refus protège même contre un Adaptateur mal écrit.

### AD-12 — Stockage du Service : interface BlobStore, MinIO privé
- **Binds :** E02, E09.
- **Prevents :** un code du Service lié à un fournisseur, ou un MinIO exposé sur Internet.
- **Rule :** Le Service accède aux blobs par l'interface Go `BlobStore`. Elle a deux pilotes : S3 (MinIO sur roketlab, ou tout service compatible S3) et fichiers (tests, repli). MinIO écoute seulement sur le réseau Docker interne. Les blobs de l'option hébergée passent par l'API du Service, en flux, sans tampon complet en mémoire. `[ADOPTÉ : MinIO, habitude de roketlab]`
- **Why :** INV-11 ; les sauvegardes pèsent peu, donc le passage par l'API coûte peu, et ne pas exposer MinIO réduit la surface d'attaque. MinIO a réduit son édition communautaire en 2025 (de mémoire, non vérifié) : le pilote S3 garde Garage ou SeaweedFS comme remplaçants, et le pilote fichiers comme repli.

### AD-13 — Mode stockage du joueur (réponse à OQ-16)
- **Binds :** E06, E07, E08 ; E02 pour les interfaces.
- **Prevents :** trois moteurs de concurrence différents, un par fournisseur, ou un client qui embarque rclone.
- **Rule :**
  - **Métadonnées** : le Service garde les métadonnées dans Postgres, comme en mode hébergé : Sauvegardes, Versions, Têtes, Conflits.
  - **Base de chaque Appareil** : le Démon la garde dans l'état local SQLite de l'Appareil.
  - **Blobs** : le Démon écrit le blob directement dans le stockage du joueur, sous une clé dérivée de l'identifiant de Version, avant la validation (AD-06). Un blob est immuable : deux écritures de la même clé portent le même contenu.
  - **Refus d'une écriture concurrente** : le Service refuse d'avancer la Tête par la validation conditionnelle d'AD-06. Aucun verrou ni écriture conditionnelle n'est demandé au fournisseur.
  - **Connexion au stockage** : le joueur connecte son stockage une fois, sur la page web de son compte ou dans l'application de bureau. Le Service est le client OAuth (Google Drive, portée `drive.file` ; Dropbox, dossier d'application) `[HYPOTHÈSE : portées à confirmer par E08]`. Pour WebDAV, le joueur donne l'URL et un mot de passe d'application.
  - **Accès d'une console** : le Service garde les jetons de rafraîchissement chiffrés au repos. Un Appareil appairé demande au Service un jeton d'accès court (Google, Dropbox) ou l'identifiant WebDAV. Une console n'a jamais besoin d'un navigateur.
  - Le Démon parle à chaque fournisseur par un client HTTP Go minimal, sans rclone.
- **Why :** les blobs immuables n'ont pas besoin de concurrence ; seule la Tête en a besoin, et le Service la tient déjà. Les écritures conditionnelles diffèrent d'un fournisseur à l'autre, et certains serveurs WebDAV ne les gèrent pas.
- **Conséquence à porter au produit :** en mode stockage du joueur, la synchro dépend aussi de la disponibilité de roketlab. Si le Service s'arrête, le joueur garde ses blobs et l'export, mais plus la synchro automatique (voir [Écarts relevés dans le PRD](#écarts-relevés-dans-le-prd)).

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
- **Si OQ-26 retient la connexion par code envoyé par e-mail** (proposition de l'UX, ECR-10). L'identifiant AD-14 reste ; seule la récupération change :
  - Le Joueur gagne une adresse e-mail vérifiée. C'est une donnée personnelle de plus (OQ-15) ; elle reste hors des journaux et de la télémétrie (AD-21).
  - Un code à usage unique part par e-mail. Il suit les règles du Code d'appairage : court, 10 minutes, une fois, empreinte seule gardée, essais limités. Il s'échange contre un jeton d'Appareil ou une session web. INV-20 tient toujours : un code n'est pas un mot de passe.
  - Le Service gagne un module `mail` derrière une interface `Mailer`, avec un pilote SMTP vers un relais transactionnel. C'est un service tiers, à confirmer par l'utilisateur au regard d'INV-10. Ses identifiants vont dans les secrets Docker ; l'envoi des codes porte une limite de débit, au Service et à Traefik (AD-19).
  - Le même relais sert la double confirmation de la liste d'attente (E01, UX ECR-02).
  - La clé de licence reste un second moyen de récupération ; R-10 disparaît.
  - Epics touchés : E01 (confirmation), E07 (connexion et récupération), E04, E05, E06 et E10 (écran de connexion), E09 (exploitation du relais).
- **Why :** une console sans navigateur s'appaire avec un code (QT-7) ; envoyer des e-mails depuis une connexion domestique est peu fiable et demande un relais tiers. Le PRD v1.6.0 retient ce choix à titre provisoire (Périmètre, « Connexion et récupération du compte » ; INV-20).

### AD-15 — Licence vérifiable hors ligne (réponse à OQ-22)
- **Binds :** E01, E07 ; tous les clients.
- **Prevents :** une sauvegarde prise en otage par une vérification de licence impossible (INV-15).
- **Rule :**
  - Le Service émet pour chaque Appareil un jeton de licence signé en Ed25519 : Joueur, Appareil, droits, fin de validité.
  - Le Démon vérifie le jeton hors ligne, avec la clé publique embarquée, et le renouvelle à chaque synchro en ligne.
  - La validité hors ligne dure 30 jours `[HYPOTHÈSE]`.
  - SI le jeton a expiré ou ne peut pas être vérifié, ALORS le Démon suspend l'envoi automatique et garde la récupération, la restauration de l'historique et l'export.
  - Le Démon ne supprime jamais une Sauvegarde ni une Version pour une raison de licence.
  - Le module `billing` du Service isole le fournisseur de paiement ; il vérifie la signature de chaque webhook.
- **Why :** une console sans Wi-Fi doit continuer de jouer ; la signature hors ligne évite un appel réseau à chaque lancement.

### AD-16 — Le temps : aucune horloge d'Appareil
- **Binds :** E02, E04, E05, E06, E10, E07 (jetons).
- **Prevents :** une décision, un ordre de présentation, un conseil ou une mesure fondés sur une horloge d'Appareil fausse (INV-6, INV-16).
- **Rule :**
  - Aucune horloge d'Appareil ne sert à décider, à trier, à conseiller ou à mesurer.
  - Les heures présentées comme sûres pour une Version sont les heures de réception du Service. Elles seules fixent l'ordre de présentation des Versions.
  - **Date de l'Appareil, simple information** : le Démon joint à chaque Version la date donnée par l'Appareil et un indicateur « horloge douteuse ». Un client peut afficher cette date au joueur comme métadonnée (UX, CONF-3), signalée si l'horloge est douteuse (UX, CONF-4). Elle ne sert jamais de critère de tri, de choix par défaut ni de conseil. Dans l'API, elle porte le préfixe `device_` (convention « Dates dans l'API ») `[HYPOTHÈSE : le Démon calcule l'indicateur en comparant l'heure système à l'heure du Service vue au dernier contact ; seuil de l'UX, 5 min ; E02 fixe les champs]`.
  - Le Démon mesure les durées en horloge monotone : délai d'envoi (OKR-4), première synchro (OKR-5), porte avant le jeu, durée de session. SI l'Appareil redémarre pendant une mesure, ALORS le Démon marque la mesure « interrompue » et ne la complète jamais par l'heure système `[HYPOTHÈSE : une mesure interrompue sort du calcul du palier et reste comptée à part]`.
  - **Seule exception, hors du moteur de synchro** : valider un certificat TLS ou un jeton de licence demande une heure murale. Le Démon prend alors la plus grande de trois heures : l'heure système, la date de construction du binaire, la dernière heure du Service vue. Cette heure ne décide, ne trie et ne mesure aucune Sauvegarde `[HYPOTHÈSE : exception compatible avec INV-16 ; voir l'écart 7]`.
- **Why :** une console sans horloge temps réel démarre parfois en 1970 ; sans ce plancher, TLS échoue et la synchro s'arrête. Le PRD v1.6.0 étend INV-6 aux affichages et aux mesures (INV-16) ; la date de l'Appareil reste utile au joueur pour reconnaître sa partie, à condition de ne jamais trancher à sa place.

### AD-17 — Déclencheurs et flux de changements
- **Binds :** E02, E04, E05, E06, E08, E09, E10.
- **Prevents :** un client qui sonde le stockage, ou un canal temps réel qui charge roketlab.
- **Rule :**
  - **Porte avant le jeu** : l'opération `prepare` récupère la Version, et bloque au plus 10 secondes `[HYPOTHÈSE]`. Ensuite, le jeu démarre avec l'état « non vérifiée », signalé au joueur (INV-9).
  - **Envoi à la sortie** : l'opération `finish` envoie la nouvelle Version.
  - **Rattrapage** : le Démon reprend la file au démarrage, au réveil et au retour du réseau.
  - **Synchroniser maintenant** : le joueur le déclenche à la main.
  - Le Démon apprend les nouvelles Têtes par le flux de changements du Service (curseur), au plus une fois toutes les 15 minutes hors accroche `[HYPOTHÈSE]`.
  - Aucun client ne liste le stockage. Le MVP n'a pas de canal temps réel.
- **Why :** OKR-4 mesure la disponibilité sur le Service, pas l'arrivée sur les autres Appareils ; la récupération au lancement suffit (recherche, §4 et §6).

### AD-18 — Pile du Service : un binaire, Postgres, MinIO, sans Redis
- **Binds :** E01, E02, E07, E09.
- **Prevents :** une pile qui grossit service par service sur un serveur déjà chargé.
- **Rule :**
  - Le binaire `syncsave-server` porte la page (E01), l'API, le compte web, les licences, le catalogue et le relais de télémétrie.
  - Le Service tourne en une seule réplique.
  - Les tâches planifiées (élagage de l'historique, expiration des codes) tournent dans le binaire, sous verrou consultatif Postgres.
  - La pile n'a pas de Redis au MVP `[HYPOTHÈSE]`. Redis entre seulement si une file ou un cache mesuré le demande.
  - La page de E01 est servie par le même binaire, sans runtime Node en production.
  - La pile naît avec E01 : le Service, Postgres et la liste d'attente. E02 ajoute l'API de synchro et MinIO.
- **Why :** CM-3 et R-3 ; Postgres reste conforme à l'habitude de roketlab `[ADOPTÉ]`. SQLite côté Service retirerait un conteneur, mais sortirait des outils habituels de sauvegarde et d'exploitation.

### AD-19 — Déploiement sur roketlab
- **Binds :** E01, E02, E09.
- **Prevents :** un conteneur sans limite, un port exposé hors Traefik, ou une interface d'administration publique.
- **Rule :**
  - La pile `syncsave` est un fichier Docker Compose, déployé comme stack Portainer.
  - Seul `syncsave-server` rejoint le réseau Traefik. Les autres conteneurs restent sur le réseau interne `syncsave-internal`.
  - Chaque conteneur déclare une limite de processeur et de mémoire (INV-12). La somme des limites de processeur vaut 1 cœur (voir [le socle](#socle-structurel-et-exploitation)), donc CM-3 tient par construction.
  - Traefik sert un seul nom d'hôte en HTTPS, avec le middleware CrowdSec existant et une limite de débit sur l'appairage `[HYPOTHÈSE : un seul nom d'hôte, chemins /, /v1, /account]`.
  - L'administration passe par la ligne de commande du binaire (`docker exec`), jamais par une route publique.
- **Why :** le processeur tournait à 97 % au relevé ; la limite totale protège les 64 autres conteneurs.

### AD-20 — Copie hors machine
- **Binds :** E02, E09.
- **Prevents :** une perte définitive si le disque de roketlab ou la maison tombe.
- **Rule :**
  - Un conteneur de sauvegarde lance chaque nuit un `pg_dump` et une copie des blobs par l'API S3.
  - Il pousse le tout dans un dépôt restic chiffré, sur la machine hors site, par Tailscale `[HYPOTHÈSE : restic par SFTP ; machine à choisir, OQ-5]`.
  - Rétention : 7 copies quotidiennes, 4 hebdomadaires, 6 mensuelles `[HYPOTHÈSE]`.
  - Objectifs : perte de données du Service au plus 24 h, remise en service en moins de 4 h `[HYPOTHÈSE]`. Une Version récente perdue sur le Service existe encore sur l'Appareil qui l'a créée (coffre local, AD-07).
  - Tant qu'OQ-5 reste ouverte, la copie va sur un autre volume de roketlab, et le Service ne garde que les sauvegardes du fondateur.
  - L'option hébergée (E09) n'ouvre qu'après une restauration réussie à l'essai.
- **Why :** R-2 ; restic chiffre, déduplique et accepte SFTP, S3 ou rest-server, donc la cible peut changer sans changer la tâche.

### AD-21 — Erreurs, télémétrie et observabilité légère
- **Binds :** E02, E04, E05, E06, E09, E10.
- **Prevents :** un GlitchTip exposé aux clients, une donnée personnelle dans un rapport, ou une pile de supervision lourde.
- **Rule :**
  - Le Service envoie ses erreurs à GlitchTip par le SDK Sentry pour Go `[ADOPTÉ : GlitchTip existant]`.
  - Les clients envoient erreurs et événements au relais du Service (`/v1/telemetry`), seulement après l'accord explicite du joueur (INV-19, OQ-11). Aucun client ne joint GlitchTip directement. Le relais retire les chemins personnels et transmet les erreurs à GlitchTip sur le réseau interne.
  - Le Service range les événements anonymes dans des tables d'agrégats, qui mesurent OKR-3, OKR-4, OKR-5, OKR-6, CM-2 et CM-4. Les durées d'OKR-4 et d'OKR-5 arrivent déjà mesurées par le client en horloge monotone (AD-16).
  - Le Service écrit ses journaux en JSON sur la sortie standard, avec rotation Docker (10 Mo, 3 fichiers).
  - Le Service expose `/healthz`, `/readyz` et `/metrics` (format Prometheus) sur le réseau interne seulement.
- **Why :** GlitchTip parle le protocole Sentry ; le relais garde un seul point d'entrée public.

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
- **Binds :** E04, E05, E06.
- **Prevents :** un binaire modifié en route, ou une distribution qui dépend du dépôt privé.
- **Rule :**
  - Le Service publie les binaires des clients et leur manifeste signé en Ed25519, avec une clé distincte de celle du catalogue.
  - Le Démon vérifie la signature avant toute mise à jour.
  - Le plugin Decky suit le canal de Decky ou une installation manuelle `[HYPOTHÈSE : à trancher par E05]`.
- **Why :** les versions publiées d'un dépôt GitHub privé ne sont pas téléchargeables par les joueurs.

### Réponses aux questions techniques du PRD

| Question | Réponse | Statut |
|---|---|---|
| **OQ-16 — Mode stockage du joueur** | métadonnées au Service (Postgres) ; base de chaque Appareil dans l'état local SQLite ; blobs immuables écrits par le Démon chez le fournisseur ; refus d'une écriture concurrente par la validation conditionnelle du Service (AD-06), sans rien demander au fournisseur ; la console reçoit un jeton d'accès court ou l'identifiant WebDAV par le Service, après appairage (AD-13, AD-14) | décidé `[HYPOTHÈSE]` ; spike E08 : portées Google et Dropbox, durée des jetons |
| **OQ-17 — Accroche au lancement sur le bureau** | toutes les accroches appellent `prepare` et `finish` (AD-17). Penchant : surveillance des processus des émulateurs du catalogue, plus un raccourci `syncsave run -- <commande>` pour une porte bloquante. Eden et Lichii affichent une liste de jeux avant de lire la sauvegarde : la récupération au démarrage de l'émulateur arrive peut-être à temps | reporté à E04 ; spike : écrire pendant que l'émulateur affiche sa liste |
| **OQ-18 — Écriture de l'index imkvdb** | au MVP, le Démon n'écrit que dans un SaveDataId déjà présent ; il ne crée jamais d'entrée imkvdb. Si le jeu n'a pas de sauvegarde sur l'Appareil, le joueur lance le jeu une fois, puis la première liaison ouvre un Conflit (AD-07). Seconde disposition d'Eden : l'Adaptateur gère les deux, choisies par existence | décidé `[HYPOTHÈSE]` ; spike E03 : lire l'écriture imkvdb de Lichii et d'Eden avant toute création |
| **OQ-19 — Switch 2** | même famille `switch-save-fs` si la disposition est la même ; réglages `nx2` de Lichii à lire. Aucun travail avant qu'un émulateur gère la Switch 2. Les deux titres `04…` du fondateur servent de premier test | reporté à E03 |
| **OQ-20 — API Decky** | le plugin appelle `prepare` à `RegisterForGameActionStart` et `finish` à `RegisterForAppLifetimeNotifications` ; le Démon tourne en service systemd utilisateur, hors Flatpak ; rattrapage au réveil par l'événement de reprise de Steam, s'il existe, sinon par le Démon au retour du réseau | reporté à E05 ; spike sur Steam Deck : sortie par le bouton Steam, événement de reprise |
| **OQ-21 — Accès Android** | Kotlin pour SAF et DocumentsProvider ; le Cœur accède aux fichiers par une interface, pour accepter un pilote SAF ; gomobile ou réécriture partielle se décide au prototype | reporté à E10 ; spike : `ACTION_OPEN_DOCUMENT_TREE` sur Dolphin, Eden, RetroArch |
| **OQ-22 — Licence hors ligne** | jeton signé vérifié hors ligne, 30 jours de validité, renouvelé en ligne ; à l'expiration, envoi automatique suspendu, récupération et export toujours permis (AD-15) | décidé `[HYPOTHÈSE]` ; durée à confirmer par l'utilisateur avec OQ-1 |
| **OQ-23 — Compatibilité entre versions et forks** | synchro seulement entre Liaisons de même famille de format, ou de familles déclarées compatibles ; aucune conversion (AD-10) | décidé `[HYPOTHÈSE]` ; spike E02 : une sauvegarde Eden v0.2.x relue par Lichii, puis par un fork de Ryujinx |

### Vérification contre les OKR et les invariants

| Exigence | Décisions | Verdict |
|---|---|---|
| INV-1, INV-2 | AD-11 | tenu : deux filets, plus le plafond de taille |
| INV-3 | AD-05, AD-06, AD-07 | tenu : empreinte complète avant écriture ; la Tête n'avance que sur la base attendue |
| INV-4, INV-5 | AD-06 | tenu : la Version perdante reste ; le joueur tranche |
| INV-6 | AD-05, AD-16 | tenu : aucune date dans une décision ; affichage à l'heure du Service |
| INV-7 | AD-07 | tenu : coffre local avant écriture |
| INV-8 | AD-04 | tenu pour l'option hébergée ; en mode stockage du joueur, l'élagage des blobs revient à E08 |
| INV-9 | AD-17, AD-21 | tenu : état « non vérifiée » et échec affiché |
| INV-10, INV-12 | AD-18, AD-19 | tenu : Docker sur roketlab, limites partout |
| INV-11 | AD-12 | tenu : interface `BlobStore` |
| INV-13 | AD-22 | tenu : contrôle en intégration continue |
| INV-14 | AD-08, AD-09 | tenu si le catalogue couvre les chemins par défaut |
| INV-15 | AD-15 | tenu |
| INV-16 | AD-05, AD-16, AD-21 | tenu : aucune date d'Appareil dans une décision, un tri ou une mesure ; date de l'Appareil affichée comme information seulement ; exception bornée pour TLS et jetons (écart 7) |
| INV-17 | AD-07 | tenu : identifiants différents à la première liaison, Conflit ; même identifiant, rapprochement sans Conflit |
| INV-18 | AD-06 | tenu : jeu lancé sur la Version de l'Appareil, Conflit gardé ouvert, Tête inchangée ; détail à E02 |
| INV-19 | AD-21 | tenu : relais `/v1/telemetry` après accord explicite ; aucun accès direct à GlitchTip |
| INV-20 | AD-14 | tenu : jeton d'Appareil, Code d'appairage, clé de licence ; tient aussi si OQ-26 retient le code par e-mail |
| OKR-3 (95 % / 99 %) | AD-17, AD-19, AD-20 | Passable plausible ; Bon dépend de la disponibilité de roketlab (serveur domestique) et de l'accroche du bureau (OQ-17) |
| OKR-4 (60 s / 15 s au p95) | AD-06, AD-16, AD-17 | tenu : une écriture de blob et une validation ; quelques Mo sur le débit montant de la maison ; durée monotone mesurée par le client |
| OKR-5 (10 min / 5 min, médiane) | AD-09, AD-13, AD-14, AD-16 | Passable tenu sur le chemin hébergé et en WebDAV : détection seule, compte créé sans saisie, appairage par code. Bon serré : aucune étape de licence ni de connexion avant la première synchro en essai ; la connexion OAuth (Google, Dropbox) et l'alerte SmartScreen sans signature (OQ-24) pèsent sur les 5 min |
| OKR-6 (85 % / 95 %) | AD-09 | dépend de la qualité du catalogue (E03) |
| CM-3 (< 1 cœur au p95) | AD-18, AD-19 | tenu par construction : somme des limites = 1 cœur |

## Conventions de cohérence

| Sujet | Convention |
|---|---|
| Langue du code | code, identifiants et commentaires en anglais ; documents en français ; textes du joueur par `i18n/` (AD-22) |
| Identifiants d'entité | UUIDv7, en texte, côté Service |
| Identifiant de Version | `sha256:<64 hex minuscules>` du manifeste canonique |
| Manifeste | JSON canonique : fichiers triés par chemin ; chemins relatifs en `/`, normalisés en Unicode NFC ; pas de champ date |
| Clé de blob | `syncsave/<uuid du Joueur>/v/<2 premiers hex>/<64 hex>.tar.zst`, identique dans MinIO et dans le stockage du joueur |
| Dates dans l'API | RFC 3339 en UTC, posées par le Service ; elles seules ordonnent les Versions. Une date venue d'un Appareil reste informative, porte le préfixe `device_` et ne sert jamais à trier (AD-16, INV-16) |
| Durées mesurées | millisecondes entières, horloge monotone (AD-16) |
| Erreurs | RFC 9457 avec `code` en `snake_case` stable ; jamais de texte traduit dans l'API (AD-23) |
| Noms d'Adaptateur | `<émulateur>-<variante>` en minuscules, par exemple `eden`, `lichii`, `ryujinx-family`, `retroarch` |
| Familles de format | `<système>-<format>` en minuscules, par exemple `switch-save-fs`, `gc-gci`, `retroarch-<cœur>` |
| Codes de système | codes courts en minuscules, par exemple `switch`, `gc`, `wii`, `ps2`, `psp`, `gba` |
| États de Sauvegarde | `up_to_date`, `local_changes`, `behind`, `conflict`, `unverified`, `absent` ; libellés traduits par `i18n/` |
| État local du Démon | Windows `%LOCALAPPDATA%\SyncSave\` ; Linux et SteamOS `$XDG_STATE_HOME/syncsave` ; firmware : dossier de l'application sur la carte SD. Coffre dans `vault/` |
| Configuration du Service | variables d'environnement préfixées `SYNCSAVE_` ; secrets en secrets Docker ou fichiers montés, jamais dans l'image ni dans Git |
| Journaux | JSON, champs `ts`, `level`, `msg`, `component`, `request_id` ; jamais de jeton, de chemin personnel complet ni de contenu de sauvegarde |
| Migrations du Service | fichiers SQL numérotés, appliqués au démarrage par le binaire ; uniquement additives au sein d'une version mineure |
| Mutations | toute écriture de Tête passe par la validation conditionnelle (AD-06) ; aucune mise à jour directe de Tête ailleurs |

## Pile technique

Versions non vérifiées sur le web pendant cette rédaction : chaque ligne marquée « à épingler » se fixe au premier commit de l'epic indiqué.

| Nom | Version | Usage |
|---|---|---|
| Go | dernière stable au début de E01, à épingler dans `go.mod` (de mémoire : ligne 1.2x) | Cœur, Démon, Service (AD-02) |
| Postgres | majeure courante, image alpine, à épingler (E01) | base du Service (AD-18) |
| MinIO | même image et même étiquette que les piles `hugeworkout-*` et `transcriptmax-*` `[ADOPTÉ]` | blobs hébergés (AD-12) |
| SQLite, pilote pur Go | `modernc.org/sqlite`, à épingler (E02) | état local du Démon (AD-02) |
| zstd pur Go | `github.com/klauspost/compress`, à épingler (E02) | archives de Version (AD-04) |
| SDK Sentry pour Go | `github.com/getsentry/sentry-go`, à épingler (E02) | erreurs vers GlitchTip (AD-21) |
| restic | dernière stable, à épingler (E02) | copie hors machine (AD-20) |
| Traefik | v3, déjà en place `[ADOPTÉ]` | exposition HTTPS (AD-19) |
| CrowdSec | déjà en place `[ADOPTÉ]` | bouclier devant Traefik |
| GlitchTip | déjà en place `[ADOPTÉ]` | suivi d'erreurs |
| TypeScript + React | à épingler (E04, E05) | interfaces bureau et Decky |
| Decky Loader | version courante sur SteamOS, à épingler (E05) | plugin du mode Jeu |
| Kotlin | à épingler (E10) | application Android |
| Shell du bureau | à choisir par E04 (penchant : Tauri v2, vue système) | application de bureau |

## Socle structurel et exploitation

### Environnements

| Environnement | Où | Données |
|---|---|---|
| Développement | PC Windows du fondateur ; `compose.dev.yaml` avec Postgres et pilote fichiers | données de test |
| Production | roketlab, stack Portainer `syncsave` | réelles |
| Recette entre Appareils | dépend d'OQ-7 (VM, second compte Windows, VM Windows de roketlab, console empruntée) | données de test |

Il n'y a pas d'environnement de préproduction séparé au MVP `[HYPOTHÈSE : un serveur chargé, un développeur seul]`. Les migrations restent additives pour permettre un retour arrière par image.

### Déploiement sur roketlab

```mermaid
flowchart LR
  NET((Internet)) --> CS[CrowdSec] --> TR[Traefik v3 : 443]
  TR -->|réseau traefik| SRV[syncsave-server]
  subgraph syncsave-internal
    SRV --> PG[(syncsave-postgres)]
    SRV --> MIN[(syncsave-minio)]
    BK[syncsave-backup, nocturne] --> PG
    BK --> MIN
  end
  SRV -->|réseau interne| GT[GlitchTip existant]
  BK -->|Tailscale, restic| OFF[(Machine hors site, OQ-5)]
```

| Conteneur | Image | Limite CPU | Limite mémoire | Volumes |
|---|---|---|---|---|
| `syncsave-server` | image maison, binaire statique sur base distroless | 0,40 | 256 Mo | aucun (sans état) |
| `syncsave-postgres` | Postgres alpine | 0,30 | 512 Mo | `syncsave-pgdata` |
| `syncsave-minio` | MinIO | 0,20 | 512 Mo | `syncsave-minio-data` |
| `syncsave-backup` | restic + client Postgres + client S3 | 0,10 | 256 Mo | cache restic |
| **Total** | | **1,00** | **1,5 Go** | |

`[HYPOTHÈSE : répartition des limites ; à mesurer au p95 après E02, en gardant la somme à 1 cœur]`. Postgres tourne avec `shared_buffers` de 128 Mo et 20 connexions au plus. Les limites passent par `deploy.resources.limits` du fichier Compose. Chaque conteneur porte un `healthcheck` et la rotation des journaux.

### Enveloppe d'exploitation

| Sujet | Décision |
|---|---|
| Mise à l'échelle | une réplique ; montée verticale dans la limite de 1 cœur ; aucune machinerie distribuée |
| Disponibilité visée | celle de roketlab et de la connexion de la maison ; pas de SLO contractuel au MVP |
| Copie | AD-20 : nocturne, hors machine, restauration testée avant E09 |
| Coût | aucun service facturé à l'usage ; coût fixe = roketlab, électricité, machine de copie |
| Plafonds | plafond par Version (AD-11) ; plafond par compte de l'option hébergée (OQ-14) ; limite de débit de l'appairage à Traefik |
| Secrets | clé de signature des jetons de licence et clé de chiffrement des jetons de stockage dans des secrets Docker ; clés du catalogue et des binaires hors de roketlab |
| Portes avant livraison | tests du moteur sur un jeu de cas fixes (conflit, rétrécissement, première liaison, hors réseau, deux Liaisons sur un PC) ; contrôle `i18n` ; aucune livraison si un test de non-écrasement échoue (CM-1) |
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
│   ├── client/                # daemon, localapi, blobtargets/{hosted,webdav,gdrive,dropbox}, hooks
│   ├── server/                # api, store (Postgres), blob (s3, fs), billing, catalog, web, telemetry
│   └── protocol/              # types partagés client-Service
├── catalog/                   # Adaptateurs déclaratifs + schéma (E03)
├── contracts/                 # openapi/, localapi/, catalog/, archive/ (voir l'index)
├── i18n/                      # en/, fr/, es/ (AD-22)
├── apps/
│   ├── desktop/               # E04
│   ├── decky/                 # E05 (TypeScript + backend Python)
│   └── android/               # E10
├── web/landing/               # sources de la page, embarquées dans le Service (E01)
├── packaging/                 # windows/, linux/, steamos/, cfw/<firmware>/ (E04 à E06)
├── deploy/roketlab/           # compose.yaml, compose.dev.yaml, .env.example, backup/
└── .github/workflows/         # intégration continue : tests, compilation croisée, contrôle i18n
```

L'intégration continue tourne sur GitHub Actions hébergé `[HYPOTHÈSE : pas de runner sur roketlab, pour ne pas charger le processeur]`.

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

Tous les chemins sont prévus et n'existent pas encore.

| Contrat | Statut | Epic propriétaire | Chemin prévu |
|---|---|---|---|
| API du Service `/v1` | à créer | E02 (E01 crée la partie liste d'attente ; E07, E08, E09 étendent) | `contracts/openapi/syncsave-v1.yaml` |
| API locale du Démon | à créer | E02 (E04, E05, E06 consomment) | `contracts/localapi/localapi-v1.yaml` |
| Schéma des Adaptateurs et du catalogue | à créer | E02 crée la v0 ; E03 en devient propriétaire | `contracts/catalog/adapter.schema.json` |
| Format de Version (manifeste, archive, clé de blob) | à créer | E02 | `contracts/archive/version-format.md` |
| Jeton de licence | à créer | E07 | `contracts/licence/licence-token.md` |
| Événements de télémétrie | à créer | E02 crée ; E04 complète | `contracts/telemetry/events.schema.json` |
| Catalogue de messages | à créer | E01 crée ; chaque epic à interface ajoute ses clés | `i18n/{en,fr,es}/` |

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
| E08 Stockage du joueur | `internal/client/blobtargets/{webdav,gdrive,dropbox}`, compte web | AD-04, AD-06, AD-13 |
| E09 Option hébergée | `internal/server/blob`, `deploy/roketlab/backup` | AD-12, AD-18, AD-19, AD-20, AD-21 |
| E10 Application Android | `apps/android` (+ Cœur par gomobile, si retenu) | AD-02, AD-03, AD-08, AD-16 ; reste mince jusqu'à son lancement |

## Décisions explicitement reportées

| Décision | Epic | Déclencheur pour y revenir |
|---|---|---|
| Colonnes, index et migrations des tables du Service | E01, E02, E07, E08, E09 (chacun pour ses tables) | ouverture de l'`arch-epic` |
| Charges utiles des routes `/v1` et de l'API locale | E02 | ouverture de l'`arch-epic` E02 |
| Mécanisme d'accroche du bureau (OQ-17) et shell du bureau | E04 | spike d'écriture pendant la liste de jeux d'Eden |
| Détails Decky : événements, installation, service systemd (OQ-20) | E05 | test sur Steam Deck |
| Firmwares, paquets, accroches, interface de conflit sur console (OQ-12) | E06 | choix des firmwares par l'utilisateur |
| Neutraliser le save state automatique de muOS | E06 | si muOS est retenu |
| Création d'entrées imkvdb (OQ-18) | E03 | lecture du code d'écriture de Lichii et d'Eden |
| Adaptateur Switch 2 (OQ-19) | E03 | un émulateur gère la Switch 2 |
| Hachage des systèmes à disque (CHD, BIN/CUE) | E03 | un système à disque entre dans le catalogue |
| Élagage des blobs dans le stockage du joueur | E08 | ouverture de E08 |
| Portées OAuth et durée des jetons d'accès | E08 | spike E08 |
| Choix du fournisseur de paiement et format de clé de licence | E01, E07 | porte 1 (deux accords obtenus) |
| Méthode de connexion et de récupération du compte (OQ-26) ; durée de la session web | E07 | réponse de l'utilisateur ; si le code par e-mail est retenu, appliquer le bloc « Si OQ-26 retient… » d'AD-14 |
| Champs de la date de l'Appareil et de l'indicateur d'horloge douteuse ; Conflit à choix reporté | E02 | ouverture de l'`arch-epic` E02 |
| Chiffrement de bout en bout des Versions | E09 | réponse à OQ-15 ; aucun chiffrement de bout en bout au MVP, car une clé perdue ferait perdre les sauvegardes `[HYPOTHÈSE]` |
| Réutilisation du Cœur sur Android (gomobile ou réécriture) | E10 | prototype d'accès (OQ-21) |
| Endpoint WebDAV compatible RetroArch | après E10 | décision produit « plus tard » |
| Profils Switch multiples par Appareil | E03 | demande de joueurs |
| Redis, préproduction, canal temps réel | E09 ou plus tard | mesure de charge au-delà de la limite de 1 cœur |

## Questions ouvertes

Questions de l'utilisateur déjà au PRD, qui bloquent ce document : domaine (OQ-4, avant E01), machine de copie (OQ-5, avant de garder les sauvegardes d'autres joueurs), moyen de test entre appareils (OQ-7, avant la fin de E02), télémétrie (OQ-11, avant E04), plafond et historique (OQ-14), protection des données (OQ-15).

Nouvelles questions de la v1.0, reprises telles quelles par le PRD v1.6.0 (section « Décisions reportées et risques ») :

| ID | Question | Qui tranche | Pour quand |
|---|---|---|---|
| OQ-24 | **Signature de code Windows** : acheter un certificat pour éviter l'alerte SmartScreen, ou livrer sans signature au MVP | utilisateur (coût) | avant E04 |
| OQ-25 | **Dépendance au Service en mode stockage du joueur** : accepter que la synchro s'arrête si roketlab s'arrête (AD-13) | utilisateur (promesse produit) | avant E08 |
| OQ-26 | **Connexion et récupération du compte** : la clé de licence du marchand suffit-elle (choix provisoire du PRD v1.6.0), ou faut-il un code par e-mail (proposition de l'UX), donc un relais d'e-mail tiers ; ce qui change dans ce cas est écrit dans AD-14 | utilisateur | avant E04 et E07 |
| OQ-27 | **Supervision existante sur roketlab** : Prometheus, Grafana ou une sonde de disponibilité extérieure existent-ils, pour lire `/metrics` et alerter | utilisateur | avant E02 en production |
| OQ-28 | **GlitchTip** : nom d'hôte interne, projets à créer (Service, clients) | utilisateur | avant E02 |
| OQ-29 | **Statut de MinIO** : l'édition communautaire reste-t-elle maintenue pour une pile neuve en 2027, ou faut-il passer au pilote fichiers ou à Garage | architecte, vérification web au début de E02 | avant E02 |
| OQ-30 | **Durée de validité hors ligne de la licence** (30 jours proposés) | utilisateur, avec OQ-1 | avant E07 |

## Écarts relevés dans le PRD

Ce document ne modifie pas le PRD. Les six points relevés en v1.0 sont repris par le PRD v1.6.0 ; seules les décisions de l'utilisateur qu'ils ont fait naître restent ouvertes.

| # | Écart relevé en v1.0 | Statut au PRD v1.6.0 | Reste ouvert |
|---|---|---|---|
| 1 | **E01 crée la pile, pas E02** : la page a besoin du Service dès la liste d'attente (AD-18) | résolu : E01 fait naître le Service, sa base et la liste d'attente | — |
| 2 | **Mesure d'OKR-4** par différence entre l'heure du client et celle du Service, fausse sans horloge temps réel | résolu : OKR-4 et OKR-5 deviennent des durées monotones mesurées par le client (INV-16) | — |
| 3 | **Le mode stockage du joueur dépend de roketlab** (AD-13) | résolu : promesse dite honnêtement au Périmètre, risque R-9 | promesse à trancher par l'utilisateur (OQ-25) |
| 4 | **INV-8 en mode stockage du joueur** : qui élague, qui garantit | résolu : précision v1.6 d'INV-8, SyncSave tient la liste et n'élague aucune des 10 dernières Versions | qui exécute l'élagage : E08 |
| 5 | **GlitchTip pour les clients** sans chemin d'accès | résolu : relais du Service, seulement avec accord (INV-19) | télémétrie elle-même (OQ-11) |
| 6 | **Connexion du joueur** non décrite | résolu à titre provisoire : bloc « Connexion et récupération du compte », INV-20, R-10, « Fait quand » de E07 | méthode finale (OQ-26) ; voir AD-14 |

Nouveau point à reprendre par John :

7. **INV-16 et l'heure murale.** INV-16 interdit toute décision fondée sur l'horloge d'un Appareil. Or valider un certificat TLS ou un jeton de licence hors ligne demande une heure murale. AD-16 borne cet usage par un plancher (plus grande de trois heures) et l'exclut de toute décision sur une Sauvegarde. Proposition : préciser qu'INV-16 vise la synchro, la présentation et les mesures, et nommer cette exception `[HYPOTHÈSE]`.

## Hypothèses

Les choix les plus lourds faits sans l'utilisateur, avec les décisions touchées :

- **Métadonnées au Service en mode stockage du joueur**, blobs chez le fournisseur, refus concurrent par le Service (AD-13, OQ-16).
- **Le Service est client OAuth** et garde les jetons de rafraîchissement chiffrés ; les consoles reçoivent des jetons courts (AD-13).
- **Une archive tar+zstd par Version**, identifiée par l'empreinte du manifeste (AD-04).
- **Pas de suppression automatique propagée** ; seule une action du joueur crée une pierre tombale (AD-07).
- **Seuil de rétrécissement à 50 %** et **plafond de 512 Mio par Version** (AD-07, AD-11).
- **Porte avant le jeu de 10 s au plus**, **flux de changements au plus toutes les 15 min** (AD-17).
- **Pas de Redis, une réplique, pas de préproduction** (AD-18) ; **somme des limites à 1 cœur** et sa répartition (AD-19).
- **Un seul nom d'hôte** pour la page, l'API et le compte (AD-19).
- **restic par SFTP sur Tailscale**, rétention 7/4/6, perte au plus 24 h, remise en service sous 4 h (AD-20).
- **Pas d'e-mail au MVP** ; la clé de licence retrouve le compte ; code d'appairage de 10 minutes ; session web ouverte comme un Appareil de type « web », hors du compte d'Appareils de la licence (AD-14). L'absence de mot de passe est désormais un invariant du PRD (INV-20).
- **Choix reporté** : la Version jouée sur l'Appareil remplace la Version locale d'origine dans le Conflit ouvert, sans avancer la Tête (AD-06, INV-18).
- **Date de l'Appareil et horloge douteuse** jointes à chaque Version, calculées contre l'heure du Service vue ; **mesure interrompue** par un redémarrage écartée, jamais complétée par l'heure système ; **exception TLS et jetons** à INV-16 (AD-16, écart 7).
- **Validité hors ligne de la licence : 30 jours** (AD-15).
- **SQLite pur Go** sur les consoles ARM v7, à prouver par spike (AD-02).
- **Famille `switch-save-fs` commune** à Eden, Lichii et aux forks de Ryujinx (AD-10).
- **Un profil Switch par Liaison** au MVP (AD-08).
- **Aucun chiffrement de bout en bout au MVP** (reporté, OQ-15).
- **GitHub Actions hébergé** pour l'intégration continue (Monorepo).
- **Versions de la pile non vérifiées sur le web**, à épingler au début de E01 et E02 (Pile technique).
