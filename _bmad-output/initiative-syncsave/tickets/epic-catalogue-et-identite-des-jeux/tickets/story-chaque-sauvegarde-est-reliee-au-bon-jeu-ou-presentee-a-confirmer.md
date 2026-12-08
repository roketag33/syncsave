---
id: 3
type: story
title: "Chaque sauvegarde est reliée au bon jeu, ou présentée à confirmer"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-28, E03-REQ-29, E03-REQ-30, E03-REQ-31, E03-REQ-32, E03-REQ-33, E03-REQ-34, E03-REQ-35, E03-REQ-36]
okrs: [OKR-6]
invariants: [INV-1, INV-6]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
after: [1, "2.3"]
refined: true
hitl: false
risk: medium
---

# Chaque sauvegarde est reliée au bon jeu, ou présentée à confirmer

## Description

Le Démon identifie chaque Jeu à trois niveaux : identifiant interne, empreinte normalisée de la ROM, liaison confirmée par le joueur (AD-08). Les jeux Switch prennent leur nom dans le catalogue de noms par TitleID, porté par le catalogue signé ; un TitleID inconnu est montré au joueur, « à confirmer » `[DÉCISION DÉLÉGUÉE 2026-12-07 : UXQ-7]`. Une liaison confirmée est gardée par le Service et s'applique à tous les Appareils du joueur. Le second niveau (empreinte de ROM) est branché par la story 3.5 ; cette story pose le modèle et le flux de confirmation, sans écran (ECR-25 vient avec E04).

## Requirements

- **E03-REQ-28 — Trois niveaux :** Le Démon doit identifier un Jeu par son identifiant interne, sinon par l'empreinte normalisée de sa ROM, sinon par une liaison confirmée.
- **E03-REQ-29 — Nom par TitleID :** WHEN le Démon trouve une Sauvegarde Switch dont le TitleID figure au catalogue de noms, il doit exposer le nom du Jeu.
- **E03-REQ-30 — TitleID inconnu :** IF le TitleID d'une Sauvegarde Switch est absent du catalogue de noms, THEN le Démon doit exposer le TitleID et marquer le Jeu « à confirmer ».
- **E03-REQ-31 — Noms à distance :** Le Démon doit lire le catalogue de noms dans le catalogue signé en usage.
- **E03-REQ-32 — Identité proposée retenue :** IF l'identité d'un Jeu reste seulement proposée, THEN le Démon ne doit pas envoyer sa Sauvegarde avant la confirmation du joueur.
- **E03-REQ-33 — Confirmation :** WHEN le joueur confirme, choisit ou nomme le Jeu d'une Sauvegarde à confirmer, le Démon doit envoyer cette liaison confirmée au Service.
- **E03-REQ-34 — Liaisons gardées :** Le Service doit garder les liaisons confirmées de chaque Joueur, filtrées sur le Joueur du jeton d'Appareil.
- **E03-REQ-35 — Liaison partagée :** WHEN un autre Appareil du Joueur trouve une Sauvegarde déjà confirmée, son Démon doit appliquer la liaison confirmée sans redemander.
- **E03-REQ-36 — Ignorer :** WHEN le joueur ignore une Sauvegarde à confirmer, le Démon doit l'exclure de la synchro sur cet Appareil.

## Invariants & Boundaries

- Binding invariants : `INV-1` (sauvegardes seulement : une Sauvegarde ignorée ou à confirmer ne fait partir aucun fichier), `INV-6` (jamais l'horloge : l'identité vient du contenu et du chemin, jamais d'une date).
- Must not change : la clé canonique d'une Sauvegarde (système, identité du Jeu, famille de format, emplacement) et les Sauvegardes Switch existantes de E02 ; une Sauvegarde Switch dont seul le nom manque continue de se synchroniser.
- Must not change : aucun écran ici ; le Démon expose les données et l'action par son API locale et sa ligne de commande, pour ECR-13, ECR-16 et ECR-25 (E04). Les textes affichés au joueur passent par le catalogue de messages (`catalog.unknown_title`, AD-22).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E03-REQ-28 | Sauvegarde avec identifiant interne ; sans identifiant mais avec une empreinte simulée ; sans les deux mais confirmée | identité prise au premier niveau disponible, dans cet ordre | test du Cœur |
| E03-REQ-29 | Sauvegarde Eden d'un TitleID présent au catalogue de noms | API locale et `syncsave saves` montrent le nom du Jeu | test de l'API locale |
| E03-REQ-30 | Sauvegarde Eden d'un TitleID absent | TitleID montré, Jeu « à confirmer » ; la Sauvegarde se synchronise quand même | test de l'API locale |
| E03-REQ-31 | catalogue signé reçu (story 3.1) qui ajoute le nom d'un TitleID | le nom apparaît sans nouvelle version du Démon | test de bout en bout |
| E03-REQ-32 | Sauvegarde dont l'identité n'est que proposée (fixture) | aucun envoi au Service ; état exposé « à confirmer » | test du Démon |
| E03-REQ-33, E03-REQ-34 | le joueur confirme, puis nomme un autre Jeu, par l'API locale | liaison envoyée au Service ; gardée pour ce Joueur ; invisible pour un autre Joueur | test d'intégration API |
| E03-REQ-35 | second Démon simulé du même Joueur qui trouve la même Sauvegarde | liaison appliquée sans état « à confirmer » | test de bout en bout à deux Démons simulés |
| E03-REQ-36 | le joueur ignore une Sauvegarde à confirmer | aucune Version envoyée ni reçue pour elle sur cet Appareil ; elle reste listée comme ignorée | test du Démon |
| Service injoignable | confirmation faite hors réseau | liaison appliquée localement, envoyée au retour du réseau | test du Démon |

Verify: Dans GitHub Actions, sur deux Démons simulés du même Joueur : une Sauvegarde Eden d'un TitleID connu montre son nom ; une autre, d'un TitleID inconnu, montre son TitleID « à confirmer » ; le joueur la nomme sur le premier Démon, et le second l'affiche nommée sans rien demander.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/epic-catalogue-et-identite-des-jeux.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-08, AD-09, AD-22 ; Modèle de données du Service, LIAISON_JEU_CONFIRMEE)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#parc-11--émulateur-hors-emplacement-par-défaut-jeu-à-confirmer
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#bureau-e04 (ECR-13, ECR-16, ECR-25)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#voix-et-ton (`catalog.unknown_title`)

## Notes

- Assumption: [HYPOTHÈSE : le catalogue de noms par TitleID est construit à partir d'une base publique dont la licence permet la redistribution ; le constructeur note la source et sa licence dans le plan ; à défaut d'une telle base, la liste démarre avec les jeux du fondateur et grandit par le catalogue signé].
- Assumption: [HYPOTHÈSE : une Sauvegarde Switch dont seul le nom manque se synchronise, puisque son TitleID est son identité ; seule une identité proposée retient l'envoi (E03-REQ-32)].
- Assumption: [HYPOTHÈSE : « Ignorer » vaut pour cet Appareil seulement et se défait par l'API locale ; la liaison ignorée n'est pas envoyée au Service].
- Assumption: Le nom d'une sous-commande de confirmation ne doit pas réutiliser `syncsave confirm`, déjà pris par E02 ; le choix revient au constructeur.
