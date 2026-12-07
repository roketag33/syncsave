---
title: "SyncSave — système UX de l'initiative"
template: ux-system
label: "System UX Design"
version: 1.0.0
status: draft
created: 2026-12-07
updated: 2026-12-07
companions: [DESIGN.md, EXPERIENCE.md]
sources:
  - _bmad-output/initiative-syncsave/prd-syncsave/prd-syncsave.md
  - _bmad-output/initiative-syncsave/brief-syncsave/brief-syncsave.md
  - _bmad-output/initiative-syncsave/research-synchronisation-des-sauvegardes-de-jeux/research-synchronisation-des-sauvegardes-de-jeux.md
  - _bmad-output/initiative-syncsave/contexte-infra-et-usage.md
  - NOTES-REPRISE.md
---

# SyncSave — système UX de l'initiative

Index du système UX. Les deux contrats font foi : [DESIGN.md](DESIGN.md) (jetons visuels) et [EXPERIENCE.md](EXPERIENCE.md) (comportement, écrans, parcours, textes). Rédigé par Sally sans l'utilisateur : chaque choix fait à sa place porte `[HYPOTHÈSE : …]` dans les contrats et figure dans [Hypothèses](#hypothèses). Les trois fichiers restent en brouillon tant que le nom (OQ-2), les prix (OQ-1) et les questions UXQ-1 à UXQ-3 ne sont pas tranchés par l'utilisateur.

## Table des matières

- [Brief et fondations](#brief-et-fondations) : surfaces, posture, sources.
- [Identité visuelle et jetons](#identité-visuelle-et-jetons) : palette sombre fonctionnelle, typographie par surface.
- [Architecture de l'information](#architecture-de-linformation) : écrans ECR-01 à ECR-46 par surface.
- [Composants et états](#composants-et-états) : vocabulaire des états, états globaux.
- [Interaction et accessibilité](#interaction-et-accessibilité) : manette, clavier, plancher de lisibilité, ton, trois langues.
- [Parcours système clés](#parcours-système-clés) : PARC-01 à PARC-11, résolution des conflits CONF-1 à CONF-10.
- [Artefacts et passations](#artefacts-et-passations) : ce qui est produit, ce qui revient aux `ux-epic`.
- [Écarts relevés dans le PRD](#écarts-relevés-dans-le-prd) : points à corriger par John.
- [Questions ouvertes](#questions-ouvertes) : à l'utilisateur et aux autres rôles.
- [Hypothèses](#hypothèses) : les choix les plus lourds faits sans l'utilisateur.

## Brief et fondations

- **Source de vérité :** le [PRD](../prd-syncsave/prd-syncsave.md) (périmètre, invariants INV-1 à INV-15, parcours UJ-1 à UJ-7, epics E01 à E10). Le brief, la recherche concurrentielle (voix des joueurs, D3) et les notes de reprise (section 3 : décisions de l'utilisateur) complètent.
- **Surfaces couvertes, par priorité :** résolution des conflits sur toutes les surfaces ; application de bureau Windows et Linux (E04) ; plugin Decky en mode Jeu (E05) ; client des consoles portables à firmware alternatif (E06) ; page de présentation avec précommandes (E01). Android (E10) a des identifiants réservés (ECR-50 et suivants).
- **Posture :** aucun design system existant (`design_system` vide) ; nouveau socle, croissance organique. Decky hérite des composants Steam ; la console dessine des écrans texte sans moteur web.
- **Modèle mental imposé :** le joueur pense en jeux ; une ligne = un jeu, quels que soient les émulateurs et les appareils ([EXPERIENCE.md#fondations](EXPERIENCE.md#fondations)).
- **Nom provisoire :** l'interface évite le nom ; les textes utilisent `{produit}` (OQ-2).

## Identité visuelle et jetons

Résumé de [DESIGN.md](DESIGN.md) : thème sombre par défaut (variantes claires pour le bureau), accent provisoire bleu calme en attendant la marque, cinq couleurs d'état. **Un conflit est ambre, jamais rouge** : rien n'est perdu. Contrastes calculés : texte principal 16:1, secondaire 7,7:1, toutes les couleurs d'état au-dessus de 4,5:1 sur les deux fonds. Police du système sur le bureau, police Steam sur Decky, police embarquée avec accents (Latin étendu) sur console, corps 24 px en 640 × 480.

## Architecture de l'information

Détail dans [EXPERIENCE.md#architecture-de-linformation](EXPERIENCE.md#architecture-de-linformation).

| Surface | Écrans | Epic |
|---|---|---|
| Page de présentation | ECR-01 à ECR-05 | E01 |
| Espace compte web | ECR-06 | E07 |
| Bureau | ECR-10 à ECR-27 | E04 |
| Decky | ECR-30 à ECR-35 | E05 |
| Console à firmware alternatif | ECR-40 à ECR-46 | E06 |
| Android | ECR-50 et suivants (réservés) | E10 |

## Composants et états

Vocabulaire commun : les quatre états du PRD (À jour, À envoyer, Nouvelle version à récupérer, À trancher) plus trois états d'affichage (Non vérifiée, Envoi en attente, Échec), chacun avec icône, mot et jeton de couleur ([EXPERIENCE.md#vocabulaire-des-états](EXPERIENCE.md#vocabulaire-des-états)). Composants partagés : pastille d'état, ligne de jeu, carte de version, porte de lancement, maintien pour confirmer, code d'appairage, sélecteur de dossier natif ([EXPERIENCE.md#modèles-de-composants](EXPERIENCE.md#modèles-de-composants)). Tous les états vides, de chargement, hors ligne, d'erreur et de licence sont réglés ([EXPERIENCE.md#états-globaux](EXPERIENCE.md#états-globaux)).

## Interaction et accessibilité

- **Commandes :** bureau entièrement au clavier ; Decky et console entièrement à la manette, barre d'aide des boutons toujours visible ([EXPERIENCE.md#primitives-dinteraction](EXPERIENCE.md#primitives-dinteraction)).
- **Plancher :** contraste mesuré, jamais la couleur seule, focus toujours visible, tailles minimales par surface, mouvement réduit, alternative au maintien ([EXPERIENCE.md#plancher-daccessibilité](EXPERIENCE.md#plancher-daccessibilité)).
- **Ton :** calme, factuel, rassurant par des faits, mots de joueur ; table de chaînes clés en anglais, français et espagnol (INV-13) ([EXPERIENCE.md#voix-et-ton](EXPERIENCE.md#voix-et-ton)).

## Parcours système clés

**La résolution des conflits** ([EXPERIENCE.md#résolution-des-conflits](EXPERIENCE.md#résolution-des-conflits)) tient en dix règles CONF-1 à CONF-10 : deux cartes de même poids, aucune présélection ; la date n'est qu'une information, signalée quand l'horloge est douteuse ; la durée de session mesurée et l'état d'envoi (heure de réception par le service) disent ce qui diffère ; maintien de A 800 ms à la manette, sélection puis bouton sur le bureau ; B ou Échap lance le jeu avec la version de l'appareil et laisse le conflit ouvert ; copie avant écriture puis toast ; un choix par sauvegarde, jamais par fichier ; tout choix réversible depuis l'historique.

| Parcours | Protagoniste | Parcours PRD | Epics |
|---|---|---|---|
| PARC-01 — Découvrir, s'inscrire, précommander | Sam | UJ-5 | E01 |
| PARC-02 — Première synchro sur PC | Malik | UJ-5, UJ-1 | E04, E03, E07, E08/E09 |
| PARC-03 — Même PC : Eden puis Lichii | le fondateur | UJ-2 | E02, E04 |
| PARC-04 — Second PC : rapprochement et reprise | Malik | UJ-1 | E02, E03, E04 |
| PARC-05 — Appairer une console, reprendre dans le train | Inès | UJ-3 | E06, E07 |
| PARC-06 — Steam Deck en mode Jeu | Diego | UJ-6 | E05 |
| PARC-07 — Trancher un conflit | Inès | UJ-4 | E02, E04, E05, E06 |
| PARC-08 — Revenir à une version précédente | Malik | — | E04, E05, E06 |
| PARC-09 — Échec visible et rattrapage | Malik | — | E04, E08 |
| PARC-10 — Essai terminé : récupérer ses sauvegardes | Sam | UJ-5 | E07, E04 |
| PARC-11 — Émulateur hors emplacement, jeu à confirmer | Malik | UJ-1 | E03, E04 |

Matrice complète écrans, invariants et OKR : [EXPERIENCE.md#traçabilité](EXPERIENCE.md#traçabilité).

## Artefacts et passations

- **Produits :** [DESIGN.md](DESIGN.md), [EXPERIENCE.md](EXPERIENCE.md), wireframes texte intégrés (ECR-01, ECR-16, ECR-18, ECR-30, ECR-40, ECR-43) et diagrammes Mermaid (carte des écrans, cycle d'un conflit).
- **Non produits, à dessein :** aucune maquette graphique, aucun outil externe (Stitch, Figma, Claude Design), sur demande de l'orchestrateur. DESIGN.md et EXPERIENCE.md l'emporteront sur toute maquette future.
- **Passations :** chaque epic à interface (E01, E04, E05, E06, E07, plus tard E10) ouvre un run `ux-epic` qui hérite de ces contrats et détaille champs, erreurs et textes complets. E01 peut aussi passer par un run `website-design`. Les points techniques vont à Winston (voir [Écarts](#écarts-relevés-dans-le-prd) et [Questions ouvertes](#questions-ouvertes)).

## Écarts relevés dans le PRD

À remonter à John ; le PRD n'a pas été modifié.

- **EC-1 — Seuil de première synchro incohérent :** OKR-5 place le palier Passable à 15 min et Bon à 10 min, mais le « Fait quand » de E04 et UJ-5 exigent « moins de 10 minutes ». Le design vise moins de 5 min d'effort du joueur pour tenir les deux.
- **EC-2 — États d'affichage absents du diagramme :** la boucle commune montre « sauvegarde non vérifiée » et « envoi en attente », et INV-9 exige un échec visible, mais le diagramme d'états n'a que quatre états. E02 doit définir Non vérifiée, Envoi en attente et Échec.
- **EC-3 — Premier rapprochement non couvert :** aucun parcours ne traite un appareil qui rejoint le compte avec des sauvegardes locales déjà présentes et sans base commune (PARC-04, ECR-14).
- **EC-4 — « Plus tard » non défini :** INV-5 oblige à demander, mais rien ne dit ce qui se passe si le joueur reporte son choix (CONF-7).
- **EC-5 — Date comme critère implicite :** UJ-4 liste « appareil d'origine, taille, date » ; sur une console sans horloge, la date ment. Le design ajoute la durée de session mesurée et l'heure de réception par le service, et rétrograde la date (CONF-3, CONF-4) ; E02 doit stocker ces métadonnées.
- **EC-6 — Pas de surface pour saisir un code d'appairage :** le code d'appairage est défini, mais pas l'endroit où le joueur le saisit, ni un espace compte web pour la licence et l'export. Le design ajoute ECR-06 et la saisie dans ECR-21 et ECR-31.
- **EC-7 — États de licence :** la Licence n'a pas d'état « essai » ni « expirée », alors qu'INV-15 parle d'une licence qui « a expiré » et que le Joueur a un état « essai ». À clarifier dans E07.
- **EC-8 — Propagation entre deux émulateurs du même PC :** UJ-2 suppose une accroche au lancement de Lichii (OQ-17). Le design propose une recopie immédiate vers les emplacements fermés et sans changement non envoyé, à confirmer par l'architecte.

## Questions ouvertes

**Réservées à l'utilisateur** (aucune n'est tranchée ici).

| Id | Question | Pour quand |
|---|---|---|
| OQ-2 (PRD) | Nom définitif : il fixe le mot-symbole, la couleur d'accent et les adresses de la page | avant E01 |
| OQ-1 (PRD) | Prix, essai, remboursement des précommandes : textes de ECR-01 section Prix, ECR-04 et FAQ | avant E01 |
| UXQ-1 | Registre : vouvoiement en français et tutoiement en espagnol neutre, à confirmer | avant E01 |
| UXQ-2 | Mention des émulateurs Switch dans la liste de compatibilité de la page (le PRD les veut hors vitrine, alors que la cible 1 est le joueur Switch) | avant E01 |
| UXQ-3 | Test de prix sur la page : un prix tiré au hasard par visiteur, ou deux ou trois formules affichées ensemble | avant E01 |

**Pour les autres rôles.**

| Id | Question | Qui | Pour quand |
|---|---|---|---|
| UXQ-4 | Le plugin Decky peut-il retarder le lancement d'un raccourci non-Steam (porte ECR-32) ? Sinon, mode de repli | E05, architecte (OQ-20) | avant E05 |
| UXQ-5 | Un second appareil reçoit-il l'accès au stockage du joueur par l'appairage, sans nouvelle saisie (ECR-11, ECR-40) ? | architecte (OQ-16) | avant E08 |
| UXQ-6 | Durée de session mesurée et heure de réception stockées avec chaque version (cartes de version) | E02, architecte | avant la fin de E02 |
| UXQ-7 | Correspondance TitleID vers nom de jeu : source et repli « Jeu Switch {TitleID} » | E03 | avant E03 |
| UXQ-8 | Méthode de connexion : code par e-mail sans mot de passe, ou autre | E07 | avant E04 |
| UXQ-9 | Action groupée sur plusieurs conflits : utile ou trop risquée | E04, à revoir après tests | avant E04 |

## Hypothèses

Les plus lourdes ; toutes les autres sont marquées en ligne dans les contrats.

- **Palette, typographie et accent** neutres et provisoires, en attendant le nom (DESIGN.md).
- **CONF-7 — « Plus tard »** lance le jeu avec la version de l'appareil et laisse le conflit ouvert.
- **CONF-6 — maintien de 800 ms** à la manette pour trancher ou restaurer, remplaçable par un appui simple.
- **CONF-4 — seuil de 5 min** de décalage d'horloge pour signaler une date douteuse.
- **Porte de lancement :** invisible sous 1 s, « Jouer sans attendre » après 10 s ; sur console, avertissement hors ligne de 3 s.
- **Espace compte web ECR-06** et saisie du code d'appairage sur le PC ou le web, code de 8 caractères valable 10 min.
- **Connexion par code e-mail** sans mot de passe ; essai démarré avec le compte ; précommande convertie par l'e-mail.
- **Propagation locale immédiate** entre Eden et Lichii (PARC-03).
- **Premier rapprochement** traité comme un conflit (ECR-14).
- **Pas de bouton de pause** de la synchro au MVP.
- **Page :** adresses `/en`, `/fr`, `/es`, titres A et B tirés au hasard, mesure d'audience sans cookie, double confirmation de l'e-mail.
- **Linux sans zone de notification :** fenêtre réduite en arrière-plan.
