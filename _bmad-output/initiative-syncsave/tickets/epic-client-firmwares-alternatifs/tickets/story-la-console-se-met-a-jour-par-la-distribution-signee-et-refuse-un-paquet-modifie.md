---
id: 4
type: story
title: "La console se met à jour par la distribution signée et refuse un paquet modifié"
parent: epic-client-firmwares-alternatifs
covers: [E06-REQ-67, E06-REQ-68, E06-REQ-69, E06-REQ-70, E06-REQ-71, E06-REQ-72]
invariants: [INV-9]
context:
  - _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md
  - internal/buildinfo/buildinfo.go
  - .github/workflows/ci.yml
after: [1, "4.1"]
refined: true
hitl: false
risk: medium
---

# La console se met à jour par la distribution signée et refuse un paquet modifié

## Description

Le paquet muOS de la console entre dans le manifeste signé des clients que publie le Service ; le Démon de la console y trouve une version plus récente, vérifie la signature et l'empreinte, puis remplace ses fichiers sans toucher à l'état local ni aux sauvegardes, jamais pendant un jeu ; un manifeste ou un paquet modifié est refusé, et l'échec se voit (AD-24). Le manifeste signé et sa clé viennent de l'application de bureau (E04) ; cette story y branche la console.

## Requirements

- **E06-REQ-67 — Paquet publié :** La publication des clients doit ajouter le paquet muOS arm64 et son empreinte au manifeste signé que publie le Service.
- **E06-REQ-68 — Mise à jour vérifiée :** WHEN le Démon de la console trouve dans le manifeste une version plus récente, il doit vérifier la signature Ed25519 du manifeste et l'empreinte du paquet avant de l'installer.
- **E06-REQ-69 — Mise à jour refusée :** IF la signature ou l'empreinte est invalide, THEN le Démon doit refuser la mise à jour, garder la version installée et signaler l'échec.
- **E06-REQ-70 — Remplacement sûr :** WHEN le Démon installe une mise à jour, il doit remplacer ses fichiers par renommage atomique, sans toucher à l'état local ni aux sauvegardes.
- **E06-REQ-71 — Jamais pendant un jeu :** WHILE un jeu tourne, le Démon ne doit installer aucune mise à jour.
- **E06-REQ-72 — Clé distincte :** Le Démon doit vérifier le manifeste avec une clé publique embarquée distincte de celle du catalogue.

Critères propres à la story :

- La comparaison des versions doit se fonder sur le numéro de version du manifeste, jamais sur une date de l'Appareil (INV-16).
- Sans clé publique de production dans le dépôt, le Démon doit refuser toute mise à jour distante et garder la version installée, comme pour le catalogue de la story 3.1.
- Une coupure pendant l'installation doit laisser l'ancienne version ou la nouvelle, entière, jamais un mélange.

## Invariants & Boundaries

- Binding invariants : `INV-9` (échec visible).
- Must not change : le format du manifeste et sa clé, définis par E04 ; l'état local, le coffre et les sauvegardes de la console ; le paquet installé à la main par la story 6.1 reste valable.
- Hors de cette story : signature de l'installateur Windows (E04, OQ-24) ; canal de Decky (E05) ; page de téléchargement du site.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E06-REQ-67 | publication en CI avec une paire de clés de test | manifeste qui liste le paquet muOS arm64 et son empreinte SHA-256, signature valide | test du pipeline de publication |
| E06-REQ-68, E06-REQ-70 | manifeste signé annonçant une version plus récente ; Démon arm64 sous qemu-user | paquet vérifié puis installé par renommage ; `state.json`, `vault/` et dossiers de sauvegardes inchangés | test d'intégration |
| E06-REQ-69 | signature fausse ; puis empreinte fausse | mise à jour refusée, version installée gardée, échec visible avec un code stable | test négatif |
| E06-REQ-71 | faux processus RetroArch actif pendant la vérification | installation reportée après la fermeture | test d'intégration |
| E06-REQ-72 | manifeste signé avec la clé du catalogue | refusé | test négatif |
| coupure | processus tué au milieu de l'installation, puis relancé | version précédente ou nouvelle, entière, qui démarre | test d'intégration |

Verify: Dans GitHub Actions, paire de clés de test : un manifeste signé annonce une version plus récente, le Démon arm64 sous qemu-user l'installe par renommage atomique et garde `state.json` et les sauvegardes ; un manifeste à signature fausse et un paquet à empreinte fausse sont refusés, la version installée reste, l'échec est visible. Contrôle manuel différé, par le fondateur, sur une vraie console sous muOS, après la publication d'une première version signée.

## References

- parent — _bmad-output/initiative-syncsave/tickets/epic-client-firmwares-alternatifs/epic-client-firmwares-alternatifs.md, section Requirements
- architecture — _bmad-output/initiative-syncsave/arch-spine-syncsave/arch-spine-syncsave.md (AD-07, AD-09, AD-24)

## Notes

- Decision: 2026-12-08 [DÉCISION DÉLÉGUÉE] — Story neuve, seule de E06 à attendre E04 : le manifeste signé et sa clé (AD-24) viennent de l'application de bureau. Si E04 les place dans une autre story que la 4.1, repointer `after`.
- Assumption: La clé privée de signature des clients reste, comme celle du catalogue, hors de roketlab, sur le poste du fondateur ; la CI signe avec une paire de test. `[HYPOTHÈSE]`
- Assumption: Le Démon de la console consulte le manifeste au plus une fois par jour, et seulement avec du réseau. `[HYPOTHÈSE]`
