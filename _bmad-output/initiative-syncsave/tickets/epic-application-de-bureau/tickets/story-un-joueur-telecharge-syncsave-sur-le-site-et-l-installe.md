---
id: 7
type: story
title: "Un joueur télécharge SyncSave sur le site et l'installe"
parent: epic-application-de-bureau
covers: [E04-REQ-108, E04-REQ-109, E04-REQ-110, E04-REQ-111, E04-REQ-112, E04-REQ-113, E04-REQ-114, E04-REQ-115, E04-REQ-116, E04-REQ-117, E04-REQ-118, E04-REQ-119, E04-REQ-120, E04-REQ-121, E04-REQ-122, E04-REQ-123, E04-REQ-124]
invariants: [INV-9, INV-13, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - contracts/distribution/manifest.md
  - contracts/openapi/syncsave-v1.yaml
  - deploy/roketlab/compose.yaml
after: []
refined: true
hitl: false
risk: high
---

# Un joueur télécharge SyncSave sur le site et l'installe

## Description

Un joueur ouvre la page de téléchargement du site, choisit sa plateforme et installe SyncSave : application de bureau sur Windows ou Linux, plugin Decky sur Steam Deck, paquet muOS sur console. La page ne montre que ce qu'un manifeste à la signature valide nomme. Elle existe à son adresse sans être annoncée, jusqu'à l'ouverture publique que décide l'utilisateur. La story fixe aussi, avant toute publication, un manifeste que les Démons installés sauront encore lire quand un nouveau genre de fichier apparaîtra.

## Requirements

- **E04-REQ-108 — Page de téléchargement :** Le Service doit servir une page de téléchargement en anglais, en français et en espagnol, sans JavaScript.
- **E04-REQ-109 — Version publiée :** WHEN un manifeste signé par une clé embarquée dans le Service est publié, la page doit afficher la version du manifeste.
- **E04-REQ-110 — Fichier par plateforme :** La page doit montrer, pour Windows, Linux, Steam Deck et muOS, le lien, la taille lisible et le SHA-256 du fichier publié.
- **E04-REQ-111 — Étapes d'installation :** La page doit donner les étapes d'installation de chaque plateforme proposée.
- **E04-REQ-112 — Plateforme absente :** IF le manifeste ne nomme aucun fichier pour une plateforme, THEN la page ne doit pas proposer cette plateforme.
- **E04-REQ-113 — Fichier manquant :** IF un fichier nommé manque dans le dossier publié ou n'a pas la taille du manifeste, THEN la page ne doit pas le proposer.
- **E04-REQ-114 — Aucune version :** IF aucun manifeste n'a de signature valide pour les clés du Service, THEN la page doit dire qu'aucune version n'est disponible, avec un lien vers la liste d'attente.
- **E04-REQ-115 — Première version :** La page doit conseiller au joueur de garder une copie de ses sauvegardes avant d'installer cette première version.
- **E04-REQ-116 — Alerte SmartScreen :** WHERE l'installateur Windows n'est pas signé par un certificat, la page doit expliquer l'alerte SmartScreen de Windows.
- **E04-REQ-117 — Page non indexée :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` ne vaut pas `true`, la page doit porter `noindex`.
- **E04-REQ-118 — Page non annoncée :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` ne vaut pas `true`, aucune autre page du site ne doit mener à la page de téléchargement.
- **E04-REQ-119 — Lien d'accueil :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` vaut `true`, l'accueil doit mener à la page de téléchargement.
- **E04-REQ-120 — Page indexable :** WHERE `SYNCSAVE_DOWNLOAD_PUBLIC` vaut `true`, la page ne doit pas porter `noindex`.
- **E04-REQ-121 — Plugin Decky au manifeste :** Le manifeste des binaires doit accepter le genre `decky` pour la cible `linux-amd64`.
- **E04-REQ-122 — Genre ou cible inconnu :** WHEN un manifeste signé nomme un genre ou une cible inconnus de forme valide, le Démon doit ignorer ce fichier sans refuser le manifeste.
- **E04-REQ-123 — Forme invalide :** IF un genre ou une cible du manifeste n'a pas la forme valide, THEN le Démon doit refuser le manifeste.
- **E04-REQ-124 — Signature stricte :** IF un genre ou une cible est inconnu de l'outil de publication, THEN l'outil doit refuser de signer.

Critères propres à la story :

- Adresse : `/{lang}/download` pour `en`, `fr` et `es`, avec les mêmes gabarits, la même politique de sécurité du contenu et les mêmes règles d'accessibilité que les autres pages ; `/download` mène à la langue du visiteur, comme `/buy`.
- Plateformes et fichiers : Windows = `desktop` `windows-amd64` ; Linux = `desktop` `linux-amd64` ; Steam Deck = `decky` `linux-amd64` ; muOS = `muos` `linux-arm64`. Le genre `daemon` n'est pas proposé sur la page `[HYPOTHÈSE : il sert les mises à jour, pas une première installation]`.
- Forme valide d'un genre ou d'une cible : 1 à 32 lettres minuscules ASCII, chiffres ou `-`, en commençant par une lettre `[HYPOTHÈSE]`. Les autres règles (nom, taille, SHA-256, doublons, 64 fichiers au plus) valent aussi pour un fichier ignoré.
- Le contrat `contracts/distribution/manifest.md` doit décrire le genre `decky`, la tolérance du lecteur et la rigueur de l'outil de publication.
- Le Service doit pouvoir servir un fichier de genre `decky` par la route publique existante.
- `SYNCSAVE_DOWNLOAD_PUBLIC` doit figurer dans la pile de production, vide par défaut ; une valeur autre que `true`, `false` ou vide empêche le démarrage `[HYPOTHÈSE]`.
- La page ne doit afficher ni comparer aucune date (E04-REQ-109, INV-16).

## Invariants & Boundaries

- Binding invariants : `INV-9` (une mise à jour refusée reste signalée ; un genre inconnu n'est pas un refus), `INV-13` (page en trois langues), `INV-16` (aucune date).
- Must not change : l'enveloppe signée, son préfixe et l'ordre des contrôles ; rien du manifeste n'est lu par le Démon ni par la page avant la vérification de la signature ; les deux routes publiques `/v1/releases` restent servies à l'octet près ; un champ JSON inconnu reste refusé.
- La page suit les règles de la page publique : aucune marque Nintendo et aucun émulateur Switch nommé.
- Hors de cette story : la chaîne de publication et les clés de production (4.8) ; la boutique Decky ; la mise à jour du plugin Decky par le Démon ; la signature de code Windows (OQ-24) ; l'annonce publique, qui attend les mentions légales (OQ-31).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E04-REQ-108 | `/en/download`, `/fr/download`, `/es/download` | 200, texte complet dans la langue, aucun script | test d'intégration web ; contrôle de complétude des langues |
| E04-REQ-109, E04-REQ-110, E04-REQ-111 | manifeste signé par la clé de test, quatre plateformes | version, quatre liens qui rendent les octets annoncés, tailles lisibles, SHA-256, étapes | test d'intégration web |
| E04-REQ-112 | manifeste sans fichier `muos` | aucune mention d'un fichier muOS ; les autres plateformes restent | test d'intégration web |
| E04-REQ-113 | fichier absent du dossier, puis tronqué | plateforme non proposée, page à 200 | test négatif |
| E04-REQ-114 | dossier vide ; signature fausse ; clé inconnue ; aucune clé embarquée | « aucune version disponible », lien vers la liste d'attente, aucun lien de fichier | test négatif |
| E04-REQ-115, E04-REQ-116 | version publiée, installateur non signé | conseil de copie et explication SmartScreen dans les trois langues | test d'intégration web |
| E04-REQ-117, E04-REQ-118 | variable absente | `noindex` présent ; aucun lien vers la page dans l'accueil ni le pied de page | test d'intégration web |
| E04-REQ-119, E04-REQ-120 | `SYNCSAVE_DOWNLOAD_PUBLIC=true` | lien dans l'accueil ; `noindex` absent | test d'intégration web |
| E04-REQ-121 | signature d'un fichier `decky:linux-amd64` | manifeste signé, vérifié, fichier servi | test de l'outil et du Service |
| E04-REQ-122 | manifeste signé plus récent, avec en plus `android` / `android-arm64` | mise à jour proposée et installée pour la plateforme du Démon | test unitaire et test du Démon |
| E04-REQ-123 | genre vide, en majuscules ou de 33 caractères | refus `update_invalid_manifest` | test négatif |
| E04-REQ-124 | `sign` avec un genre inconnu | sortie en erreur, aucun manifeste écrit | test négatif de l'outil |

Verify: Dans GitHub Actions, un Service de test qui publie un manifeste signé par une clé de test montre, dans les trois langues, la version, les quatre plateformes, leurs tailles et leurs SHA-256, et chaque lien rend le fichier annoncé ; avec une signature fausse, la page ne propose rien et renvoie à la liste d'attente ; un Démon accepte un manifeste signé qui porte aussi un fichier de genre inconnu. Contrôle manuel différé : installer depuis la page sur un Windows, un Linux, un Steam Deck et une console muOS réels.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-application-de-bureau/epic-application-de-bureau.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-19, AD-22, AD-24)
- contract — contracts/distribution/manifest.md ; contracts/openapi/syncsave-v1.yaml
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#page-de-présentation-e01 (règles de la page) ; _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#voix-et-ton ; _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- notes — _bmad-output/initiative-syncsave/decisions-deleguees-2026-12-07.md, section Le 2026-12-22 : décision de l'utilisateur

## Notes

- Decision: 2026-12-22 — L'utilisateur a accepté (« Vas-y ») la page de téléchargement et la publication d'une première version.
- Decision: 2026-12-22 — E04-REQ-122 se construit avant la première publication : le lecteur du manifeste est figé chez les joueurs dès cette version, et ajouter un fichier Android bloquerait sinon toutes leurs mises à jour.
- Assumption: Le lecteur garde le refus des champs JSON inconnus ; un futur champ demandera donc un nouveau format, servi à côté de l'actuel. `[HYPOTHÈSE]`
- Assumption: Le texte SmartScreen est retiré du site quand un certificat signe l'installateur ; le Service n'inspecte pas l'installateur. `[HYPOTHÈSE]`
- Assumption: Aucun écran de l'UX ne décrit cette page ; elle reprend les composants des pages existantes, et ses textes attendent une relecture (Sally). Ne bloque pas. `[HYPOTHÈSE]`
- Assumption: Le plugin Decky s'installe à la main depuis le fichier zip, par le mode développeur de Decky. `[HYPOTHÈSE : non essayé sur un vrai Deck]`
- Assumption: `after` est vide : la 4.1 et la 6.4, dont cette story prolonge le manifeste, sont construites et sur `main`. La 4.8 se construit en parallèle ; cette story possède seule le lecteur et l'outil du manifeste, et fusionne la première.
- Risque élevé : le lecteur de manifeste livré ici ne pourra plus être corrigé chez un joueur dont il bloque les mises à jour. Contrôle en plus : un manifeste qui ne nomme que des genres inconnus donne `update_no_file`, sans planter ni installer.
