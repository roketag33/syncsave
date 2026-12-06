# Prompt de reprise

## Avant de coller le prompt

1. Dans un terminal, sur le nouveau PC, clone le dépôt :
   ```powershell
   git clone git@github.com:roketag33/syncsave.git
   ```
2. Ouvre une session Claude Code **dans le dossier `syncsave` que tu viens de cloner**. Sinon les skills BMad du dépôt ne se chargent pas.
3. Colle le prompt ci-dessous.

## Le prompt

```text
On reprend le projet SyncSave, commencé hier sur un autre PC. Ce dossier est le clone du dépôt privé roketag33/syncsave.

1. Lis d'abord NOTES-REPRISE.md en entier. On y trouve l'état du projet, mes décisions, les questions ouvertes, ma façon de travailler et les prochaines étapes.
2. Remets le projet en route sur ce PC en suivant la section 2 des notes :
   - vérifie git, Node, uv et gh ;
   - recrée _bmad/custom/config.user.toml avec active_initiative = "initiative-syncsave" ;
   - vérifie l'installation BMad avec « bmad status ».
3. Reprends à l'étape suivante, le PRD avec John. Puis enchaîne :
   - l'architecture (Winston) et l'expérience utilisateur (Sally), en parallèle ;
   - le découpage en epics et stories (Sofia) ;
   - le fichier AGENTS.md.

Fais le plus de choses possible sans moi. Lance chaque spécialiste BMad en mode headless, dans un sous-agent, avec un budget de temps. Marque comme hypothèses les décisions prises à ma place, et garde mes questions pour la fin. Donne-moi des points d'étape courts. Commite et pousse sur main après chaque phase. Écris les documents en français.
```
