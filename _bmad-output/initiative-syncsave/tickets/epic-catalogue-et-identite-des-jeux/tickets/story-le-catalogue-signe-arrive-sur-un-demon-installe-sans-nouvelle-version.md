---
id: 1
type: story
title: "Le catalogue signé arrive sur un Démon installé sans nouvelle version"
parent: epic-catalogue-et-identite-des-jeux
covers: [E03-REQ-01, E03-REQ-02, E03-REQ-03, E03-REQ-04, E03-REQ-05, E03-REQ-06, E03-REQ-07, E03-REQ-08, E03-REQ-09, E03-REQ-10, E03-REQ-11, E03-REQ-12, E03-REQ-13, E03-REQ-14, E03-REQ-15, E03-REQ-16, E03-REQ-17, E03-REQ-18]
okrs: [OKR-6]
invariants: [INV-2, INV-14, INV-16]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md
  - contracts/catalog/adapter.schema.json
  - contracts/openapi/syncsave-v1.yaml
  - contracts/localapi/localapi-v1.yaml
after: ["2.1"]
refined: true
hitl: false
risk: high
---

# Le catalogue signé arrive sur un Démon installé sans nouvelle version

## Description

Le fondateur génère sa clé, signe le catalogue sur son poste avec `catalog-tool` et le publie au Service ; chaque Démon le récupère, vérifie sa signature Ed25519, l'applique sans redémarrer et le garde pour les démarrages hors réseau, le catalogue embarqué restant la base (AD-09). La story se construit et se teste sans le fondateur, avec une paire de clés générée par les tests ; sa clé réelle et la première publication sont des gestes d'exploitation, hors construction.

## Requirements

- **E03-REQ-01 — Clé de signature :** WHEN le fondateur lance `catalog-tool keygen`, l'outil doit écrire une clé privée Ed25519 au chemin choisi et afficher la clé publique.
- **E03-REQ-02 — Clé hors du dépôt :** IF le chemin de la clé privée est dans le dépôt Git, THEN `catalog-tool keygen` doit refuser de l'écrire.
- **E03-REQ-03 — Signature :** WHEN le fondateur lance `catalog-tool sign` avec sa clé privée, l'outil doit produire un catalogue signé en Ed25519.
- **E03-REQ-04 — Contrôle avant publication :** WHEN le fondateur lance `catalog-tool verify`, l'outil doit valider le catalogue contre son schéma et contre une clé publique de confiance.
- **E03-REQ-05 — Publication :** WHEN le fondateur publie un catalogue signé, le Service doit le garder et le servir aux Appareils, sans jamais détenir la clé privée.
- **E03-REQ-06 — Publication refusée :** IF la signature d'un catalogue publié est invalide, THEN le Service doit refuser la publication.
- **E03-REQ-07 — Récupération :** WHEN le Démon démarre, puis toutes les 24 heures en horloge monotone, il doit demander au Service le catalogue publié.
- **E03-REQ-08 — Signature vérifiée :** Le Démon doit vérifier la signature Ed25519 d'un catalogue reçu avant d'en lire le contenu.
- **E03-REQ-09 — Signature fausse :** IF la signature d'un catalogue reçu est invalide, THEN le Démon doit le refuser et garder son catalogue courant.
- **E03-REQ-10 — Version minimale :** IF un catalogue reçu exige une version du Démon plus récente, THEN le Démon doit le refuser et garder son catalogue courant.
- **E03-REQ-11 — Format inconnu :** IF un catalogue reçu porte une version de format que le Démon ne lit pas, THEN le Démon doit le refuser.
- **E03-REQ-12 — Jamais de retour en arrière :** IF un catalogue reçu porte une version inférieure ou égale au catalogue courant, THEN le Démon doit l'ignorer.
- **E03-REQ-13 — Application sans nouvelle version :** WHEN le Démon accepte un catalogue, il doit relancer la détection avec ce catalogue, sans redémarrer.
- **E03-REQ-14 — Catalogue gardé :** WHEN le Démon accepte un catalogue, il doit le garder dans son état local pour les démarrages hors réseau.
- **E03-REQ-15 — Catalogue en usage :** Le Démon doit utiliser le catalogue valide de plus haute version entre le catalogue embarqué et le catalogue gardé.
- **E03-REQ-16 — Version exposée :** Le Démon doit exposer par son API locale la version du catalogue en usage.
- **E03-REQ-17 — Nouvel émulateur signalé :** WHEN un catalogue accepté fait trouver un émulateur absent jusque-là, le Démon doit le signaler par son API locale.
- **E03-REQ-18 (OKR-6) — Mesure par catalogue :** WHEN la détection finit, le Démon doit enregistrer la version du catalogue avec chaque émulateur trouvé seul ou lié à la main.

## Invariants & Boundaries

- Binding invariants : `INV-2` (aucun contenu protégé : un Adaptateur reçu passe la même validation et la même liste de refus que l'embarqué), `INV-14` (aucun chemin à saisir), `INV-16` (aucune horloge d'appareil : le rythme de récupération et l'ordre des catalogues ne dépendent jamais de l'heure de l'Appareil).
- Must not change : un catalogue distant ne livre jamais de code exécutable ; une nouvelle stratégie de traduction demande une nouvelle version du Démon (AD-09). Les Liaisons existantes et leurs Sauvegardes restent intactes quand un catalogue est accepté ou refusé.
- Must not change : aucune clé privée, de test ou réelle, n'entre dans le dépôt ni dans un binaire ; les clés de test vivent seulement dans la mémoire des tests.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E03-REQ-01, E03-REQ-02 | `catalog-tool keygen` vers un dossier temporaire, puis vers un chemin du dépôt | clé privée écrite et clé publique affichée ; puis refus, aucun fichier écrit | test de la commande |
| E03-REQ-03, E03-REQ-04 | catalogue valide signé avec une clé de test ; puis catalogue modifié d'un octet après signature ; puis catalogue hors schéma | `verify` accepte le premier ; refuse les deux autres avec une erreur nommée | test de la commande |
| E03-REQ-05, E03-REQ-06 | publication au Service d'un catalogue bien signé, puis d'un catalogue mal signé | le premier est servi aux Appareils enrôlés ; le second est refusé avec une erreur RFC 9457 et un code stable ; le Service ne lit aucune clé privée | test d'intégration API |
| E03-REQ-07 | Démon lancé, horloge monotone simulée avancée de 24 heures ; horloge murale de l'Appareil reculée d'un an | une demande au démarrage, une autre après 24 heures ; l'horloge murale ne change rien | test du Démon |
| E03-REQ-08, E03-REQ-09 | Service qui sert un catalogue à la signature fausse | catalogue refusé, catalogue courant gardé, refus visible dans le journal et l'API locale | test de bout en bout |
| E03-REQ-10, E03-REQ-11 | catalogue signé qui exige un Démon plus récent ; puis catalogue d'un format inconnu | les deux refusés ; catalogue courant gardé | test du Démon |
| E03-REQ-12 | catalogue bien signé de version égale, puis inférieure, au catalogue courant | les deux ignorés | test du Démon |
| E03-REQ-13, E03-REQ-17 | Démon déjà lancé ; publication d'un catalogue qui ajoute un Adaptateur pour un émulateur présent dans une fixture | l'émulateur est trouvé sans redémarrage ni nouvelle version ; l'API locale le signale comme nouveau | test de bout en bout à Démon simulé |
| E03-REQ-14, E03-REQ-15 | Démon redémarré hors réseau après acceptation ; puis catalogue gardé altéré dans l'état local | le catalogue gardé est utilisé ; altéré, il est écarté au profit de l'embarqué | test du Démon |
| E03-REQ-16 | `syncsave status` ou l'API locale | version du catalogue en usage et son origine (embarqué ou reçu) | test de l'API locale |
| E03-REQ-18 (OKR-6) | détection après un nouveau catalogue | chaque émulateur enregistré avec sa méthode (seul ou à la main) et la version du catalogue | test du Démon |
| INV-2 | catalogue bien signé dont un Adaptateur vise un dossier de clés ou `nand/system` | catalogue refusé par `verify`, par le Service et par le Démon | test négatif |
| Sans clé de production | binaire construit sans clé publique de production | tout catalogue distant refusé ; catalogue embarqué utilisé | test du Démon |

Verify: Dans GitHub Actions, un test génère une paire de clés, signe un catalogue qui ajoute un Adaptateur, le publie au Service de test : un Démon déjà lancé trouve le nouvel émulateur sans redémarrer, puis refuse un second catalogue à la signature fausse. Geste humain, après la construction : le fondateur lance `catalog-tool keygen` sur son poste, ajoute la clé publique au dépôt, signe et publie le premier catalogue réel, et lit sa version dans `syncsave status`.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-catalogue-et-identite-des-jeux/epic-catalogue-et-identite-des-jeux.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-09, AD-16, AD-23, AD-24 ; Monorepo ; Index des contrats)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#états-globaux (« Catalogue mis à jour »)
- design — _bmad-output/initiative-syncsave/ux-system-syncsave/EXPERIENCE.md#console-à-firmware-alternatif-e06 (ECR-46, version du catalogue)
- contract — contracts/catalog/adapter.schema.json

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — `hitl: false` : la construction n'utilise qu'une paire de clés de test ; la clé réelle (AD-09) et la première publication sont listées dans le Done when de l'epic comme gestes du fondateur.
- Assumption: [HYPOTHÈSE : récupération au démarrage puis toutes les 24 heures, en horloge monotone] — à confirmer par l'utilisateur.
- Assumption: [HYPOTHÈSE : la publication passe par une commande d'administration du Service, comme l'enrôlement provisoire (E02-REQ-18) ; le catalogue est servi sous `/v1` aux Appareils enrôlés, avec le jeton d'Appareil].
- Assumption: [HYPOTHÈSE : le Service et le Démon lisent les mêmes clés publiques de confiance, embarquées dans les binaires ; plusieurs clés peuvent coexister pour permettre une rotation].
- Assumption: [HYPOTHÈSE : un catalogue qui exige un Démon plus récent est refusé en entier (AD-09) ; le Démon ne lit pas seulement les Adaptateurs qu'il comprend].
- Assumption: L'enveloppe signée (signature détachée ou enveloppe JSON) et le chemin des clés publiques sont un choix de construction, à décrire dans `contracts/catalog/` ; Winston (`arch-epic`) reste recommandé sans bloquer.
- Contrôle en plus (risque élevé) : rejouer au Démon un ancien catalogue bien signé, capturé avant une publication plus récente, et vérifier qu'il est ignoré (E03-REQ-12).
