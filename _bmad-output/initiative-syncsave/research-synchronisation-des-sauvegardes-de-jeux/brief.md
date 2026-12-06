---
title: 'Plan de recherche : SyncSave (synchronisation des sauvegardes de jeux émulés et recompilés)'
type: 'competitive'
shape: 'explore'
mode: 'run (headless)'
created: '2026-12-06'
---

# Plan de recherche (approuvé en mode headless, plan-and-proceed)

## Décision servie

Construire ou non, et comment, un produit payant à bas prix (nom de travail « SyncSave ») qui synchronise **uniquement les sauvegardes** des jeux émulés (consoles rétro et récentes) et des portages recompilés ou natifs (Ship of Harkinian, Zelda64Recomp, portages de sm64…) entre les appareils d'un même joueur (PC fixe, PC portable, Steam Deck, consoles portables Android comme Retroid ou AYN Odin, consoles portables Linux comme Anbernic ou Miyoo avec firmware alternatif), avec une expérience proche de Steam Cloud. Modèle économique non tranché : achat unique ou petit abonnement.

## Type et forme

- Type : `competitive` (pack `types/competitive.md`). Les questions de marché, de voix des utilisateurs, de prix et de risques sont couvertes comme dimensions, avec l'artisanat des packs `market` et `user-voice` en appui.
- Forme de décision : **explore**.

## Dimensions (ordre du plan)

| Code | Dimension | Questions |
|---|---|---|
| D1 | Solutions existantes côté PC, Steam Deck et auto-hébergé | RetroArch Cloud Sync (WebDAV), EmuDeck CloudSync (et sa réservation Patreon), RetroDECK, plugins Decky Loader de sauvegarde cloud, Ludusavi, GameSave Manager, RomM (fonctions de sauvegarde), plugins Playnite, ES-DE côté PC. Pour chacun : plateformes, émulateurs couverts, automatique ou manuel, gestion des conflits, prix et modèle, signaux d'adoption, plaintes principales. |
| D2 | Solutions existantes côté consoles portables Android et Linux, mobile, et nouveaux entrants | Syncthing (Syncthing-Fork sur Android, intégration dans Knulli, Batocera, muOS, ROCKNIX, Onion, MinUI), synchronisation intégrée des émulateurs Android (Lemuroid, RetroArch Android, Daijishō, ES-DE Android, autres), Delta sur iOS, et applications dédiées récentes (1Retro, SyncBoy, autres lancements 2025-2026). Mêmes critères que D1. Identifier le créneau qu'un nouveau produit peut occuper. |
| D3 | Voix des utilisateurs | Plaintes et demandes sur la synchronisation des sauvegardes entre appareils (Reddit r/SteamDeck, r/SBCGaming, r/EmulationOnAndroid, r/emulation, r/RetroArch, forums, issues GitHub des concurrents). Fréquence et intensité de la douleur, contournements, ce qui ferait payer. |
| D4 | Taille du marché et segments cibles | Ventes de Steam Deck et autres PC portables, volumes Retroid, AYN, Anbernic, Miyoo, taille des communautés (subreddits), nombre d'utilisateurs d'EmuDeck, RetroDECK, RetroArch. Dire honnêtement où les données sont minces. |
| D5 | Prix et disposition à payer | Paliers Patreon d'EmuDeck, prix de 1Retro et des nouveaux entrants, Delta et AltStore, Daijishō, émulateurs Android payants, Resilio Sync, utilitaires adossés au stockage cloud. Normes achat unique contre abonnement dans cette communauté, et coût réel d'hébergement de sauvegardes (Ko à Mo). |
| D6 | Risques juridiques et de plateforme | Climat juridique de l'émulation (Nintendo contre Yuzu en 2024, arrêt de Ryujinx, autres retraits), exposition d'un outil qui ne touche jamais aux ROM ni aux BIOS, règles des magasins (Google Play, App Store depuis 2024, Steam et Valve), risque des processeurs de paiement, risque de marque dans le nom et le marketing (usage de noms de jeux Nintendo). |

## Topologie et réglages

- Topologie : **breadth-first**. Les sous-questions sont indépendantes : chaque assistant possède une dimension par manche.
- Préréglage `standard` (valeur de `customize.toml`, rien dans la demande ne le change) : 3 assistants en parallèle (vagues de 3), 8 sources lues par dimension et par manche, 2 manches au plus par dimension.
- Validation `normal` (défaut) : contrôle ponctuel des affirmations porteuses de chaque dimension, une vérification indépendante chacune, à l'arrivée, par un assistant vérificateur en contexte neuf.
- Red team : `off` (défaut). Orchestration en workflow : non (headless et `use_workflows = "offer"`, donc seulement si `"on"`).
- Sortie : `output_format = "auto"`, donc pas de page de briefing en headless.

## Surfaces de recherche

- Recherche web du harnais (WebSearch) pour la découverte, WebFetch pour lire les pages (une affirmation cite une page lue, jamais le résumé du moteur).
- `gh api` (CLI GitHub authentifiée) pour les signaux d'adoption des projets open source (étoiles, dernière activité, issues).
- Aucune source externe configurée (`external_sources` vide), aucune source préférée ou bannie.

## Estimation

Environ 30 à 45 minutes, deux vagues de 3 assistants pour la manche 1, une manche 2 ciblée si nécessaire, deux vérificateurs, un contrôle sémantique des citations, puis la relecture `bmad-review` (structure, prose).

## Langue

Tous les artefacts sont rédigés en français (consigne de l'appelant). Les citations d'utilisateurs restent dans leur langue d'origine avec une traduction française, pour garder la valeur de preuve.
