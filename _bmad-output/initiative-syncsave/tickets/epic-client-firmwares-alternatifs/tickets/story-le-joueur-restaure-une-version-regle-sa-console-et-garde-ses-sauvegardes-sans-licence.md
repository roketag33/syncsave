---
id: 3
type: story
title: "Le joueur restaure une version, règle sa console et garde ses sauvegardes sans licence"
parent: epic-client-firmwares-alternatifs
covers: [E06-REQ-54, E06-REQ-55, E06-REQ-56, E06-REQ-57, E06-REQ-58, E06-REQ-59, E06-REQ-60, E06-REQ-61, E06-REQ-62, E06-REQ-63, E06-REQ-64, E06-REQ-65, E06-REQ-66]
invariants: [INV-7, INV-13, INV-15, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - contracts/localapi/localapi-v1.yaml
  - i18n/i18n.go
after: [2, "7.2", "7.3"]
refined: true
hitl: false
risk: medium
---

# Le joueur restaure une version, règle sa console et garde ses sauvegardes sans licence

## Description

Sur la console, le joueur ouvre un jeu, parcourt ses versions gardées et en restaure une par maintien de A ; dans les réglages, il change la langue, la disposition des boutons ou l'appui simple, se désappaire, voit la version du catalogue, ouvre l'espace compte web par un QR code et lit comment désactiver le save state automatique de muOS ; quand la licence suspend l'envoi, la console le dit avec un QR code vers la page d'achat et garde la porte, la restauration et la récupération (ECR-44, ECR-46, ECR-27, PARC-08, PARC-10). La story consomme le jeton de licence et sa cause de suspension (7.2) et le lien d'accès à l'espace compte (7.3).

## Requirements

- **E06-REQ-54 — Historique d'un jeu :** WHEN le joueur ouvre un jeu, l'application doit lister ses Versions gardées avec origine, durée de session et état d'envoi, dans l'ordre des heures du Service.
- **E06-REQ-55 — Restauration :** WHEN le joueur maintient A sur une Version de l'historique, le Démon doit archiver la Version locale au coffre puis restaurer cette Version.
- **E06-REQ-56 — Langue :** WHEN le joueur choisit une langue dans les réglages, l'application doit afficher tous ses textes dans cette langue.
- **E06-REQ-57 — Disposition des boutons :** WHEN le joueur change la disposition des boutons dans les réglages, l'application doit suivre cette disposition et ses glyphes.
- **E06-REQ-58 — Appui simple :** WHERE le joueur a choisi l'appui simple, un appui sur A doit suffire pour choisir une version ou en restaurer une.
- **E06-REQ-59 — Désappairer :** WHEN le joueur désappaire la console, le Démon doit demander au Service de retirer cet Appareil, puis oublier son jeton, sans toucher aux sauvegardes des dossiers.
- **E06-REQ-60 — Version du catalogue :** Les réglages doivent afficher la version du catalogue utilisée par le Démon.
- **E06-REQ-61 — Accès à l'espace compte :** WHEN le joueur ouvre l'accès à l'espace compte, l'application doit afficher en QR code le lien d'accès à usage unique émis par le Démon.
- **E06-REQ-62 — Aide sur le save state automatique :** L'aide doit expliquer où désactiver le chargement automatique du save state de muOS, sans modifier ce réglage.
- **E06-REQ-63 — Licence suspendue :** WHILE le Démon expose une cause de licence suspendue, l'application doit afficher la variante console d'ECR-27, avec l'adresse et un QR code de la page d'achat.
- **E06-REQ-64 — Récupération gardée :** WHILE l'envoi est suspendu pour la licence, l'application doit garder la porte avant le jeu, la restauration et « Récupérer mes sauvegardes ».
- **E06-REQ-65 — Silence pendant la validité hors ligne :** WHILE le jeton de licence reste valide hors ligne, l'application ne doit afficher aucun message de licence.
- **E06-REQ-66 — Essai restant :** WHILE la licence est en essai, les réglages doivent afficher les jours d'essai restants, comptés par le Service.

Critères propres à la story :

- Le désappairage et la restauration demandent un maintien de A (ou l'appui simple choisi), jamais un appui unique par défaut (CONF-6, Interdits partout).
- Aucun écran ne doit proposer de saisir une clé de licence ni d'acheter à la manette (Modèles de composants, OQ-3, OQ-26).
- Les réglages doivent être gardés dans l'état local de la console et survivre à un redémarrage.
- Les textes des variantes d'ECR-27 suivent les clés de `i18n/` existantes (`licence.paused`, `hosting.ended`) ; une clé neuve existe dans les trois langues.

## Invariants & Boundaries

- Binding invariants : `INV-7` (copie avant écriture), `INV-13` (trois langues), `INV-15` (licence jamais otage), `INV-16` (aucune horloge d'appareil : ordre de l'historique et jours d'essai posés par le Service).
- Must not change : la porte, le rattrapage et l'écran de conflit des stories 6.1 et 6.2 ; les règles de licence de la story 7.2 (la console affiche, elle ne décide pas) ; aucun réglage de muOS ni de RetroArch n'est modifié.
- Hors de cette story : saisie de la clé de licence et achat (espace compte web et page d'achat, E07) ; connexion du stockage du joueur (E08) ; mise à jour signée (6.4).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E06-REQ-54 | jeu à 12 Versions gardées, dates d'appareil en désordre | ECR-44 liste dans l'ordre des heures du Service, origine, session, état d'envoi | test de rendu |
| E06-REQ-55, E06-REQ-58 | maintien de A sur une ancienne Version ; puis appui simple activé et un appui | Version locale archivée au coffre, Version restaurée ; avec l'appui simple, un appui suffit | test de bout en bout |
| E06-REQ-56, E06-REQ-57 | langue `es`, disposition Xbox, redémarrage simulé | tous les écrans en espagnol, glyphes Xbox, réglages gardés | test de rendu et contrôle i18n |
| E06-REQ-59 | désappairage par maintien de A | Appareil retiré au Service, jeton oublié, dossiers de RetroArch intacts, retour à ECR-40 | test d'intégration |
| E06-REQ-60, E06-REQ-62 | ouverture d'ECR-46 | version du catalogue affichée ; aide sur le save state automatique ; fichiers de configuration de muOS inchangés | test de rendu et comparaison des fichiers |
| E06-REQ-61 | « Espace compte » | QR code décodé égal au lien d'accès émis par le Démon (E07-REQ-61) | test d'intégration |
| E06-REQ-63, E06-REQ-64 | essai terminé à l'horloge du Service simulée | variante console d'ECR-27, QR code de la page d'achat ; `prepare`, restauration et « Récupérer mes sauvegardes » réussissent ; aucune Sauvegarde supprimée | test de bout en bout |
| E06-REQ-65 | jeton valide hors ligne depuis 20 jours | aucun message de licence | test de rendu |
| E06-REQ-66 | essai à 9 jours restants selon le Service, heure système fausse | « 9 jours » affichés | test d'intégration |

Verify: Dans GitHub Actions, horloge du Service simulée et événements de manette simulés : une Version de l'historique est restaurée par maintien de A après archivage de la locale ; les écrans rendus en mémoire existent en anglais, français et espagnol ; un essai terminé affiche la variante console d'ECR-27 avec un QR code, tandis que `syncsave prepare` et la restauration réussissent ; le désappairage laisse les dossiers de sauvegardes intacts. Contrôle manuel différé, par le fondateur, sur une vraie console sous muOS : restaurer une version, changer la langue, scanner le QR code de l'espace compte.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/epic-client-firmwares-alternatifs.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07, AD-14, AD-15, AD-16, AD-22)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#console-à-firmware-alternatif-e06
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-de-licence
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-08--revenir-à-une-version-précédente
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-10--essai-terminé--récupérer-ses-sauvegardes
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/DESIGN.md
- prd — _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md, section Invariants (INV-15) ; Noms partagés et coutures (états d'une licence)
- contract — contracts/localapi/localapi-v1.yaml

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve : l'historique, les réglages d'ECR-46 et la licence sur la console quittent l'ancienne story 2, parce qu'ils attendent la 7.2 et la 7.3.
- Assumption: Langue par défaut : celle que déclare le firmware, sinon l'anglais. `[HYPOTHÈSE]`
- Assumption: Le désappairage depuis la console retire l'Appareil au Service par la route de retrait de la story 7.1, appelée avec son propre jeton. `[HYPOTHÈSE]`
- Assumption: Texte de la variante console d'ECR-27 et de l'aide sur le save state automatique : écrits par le builder dans les trois langues, à relire par Sally (`ux-epic` E06) si elle est lancée. `[HYPOTHÈSE]`
