---
title: "Contexte : serveur de l'utilisateur et usage réel du fondateur"
date: 2026-12-06
source: relevé en lecture seule par Claude (MCP SSH, MCP Portainer, dossiers locaux), à la demande de l'utilisateur
---

# Contexte : serveur et usage réel

## Le serveur qui hébergera la partie serveur (« roketlab »)

L'utilisateur a demandé d'utiliser son propre serveur, et d'en relever les caractéristiques avec les MCP SSH et Portainer. Relevé du 2026-12-06, en lecture seule :

| Élément | Valeur |
|---|---|
| Système | Ubuntu 22.04.5 LTS, noyau 6.8, x86_64 |
| Processeur | 12 cœurs logiques |
| Mémoire | 62 Gio, environ 24 Gio disponibles |
| Disque | 3,7 To en ext4, 2,8 To libres |
| GPU | NVIDIA, inutile ici |
| Docker | 28.5.1, 64 conteneurs actifs, piloté par Portainer CE (environnement « local ») |
| Exposition web | Traefik v3 sur les ports 80 et 443, bouclier CrowdSec devant Traefik |
| Accès privé | Tailscale installé |
| Suivi d'erreurs | GlitchTip déjà déployé, réutilisable pour les erreurs de SyncSave |
| Habitude de déploiement | une pile par projet : Postgres, Redis, MinIO (par ex. `hugeworkout-*`, `transcriptmax-*`) |
| Disponibilité | allumé depuis 16 semaines sans redémarrage |

**Points d'attention pour l'architecture :**
- **Le processeur est déjà très chargé.** Au relevé, il tournait à 97 %, avec une charge d'environ 7,4 sur 12 cœurs. Les principales causes : une machine virtuelle Windows, des compilations Rust, un service de stockage et cAdvisor. La pile SyncSave doit avoir des limites de ressources et rester légère.
- **C'est un serveur à domicile,** sur le réseau local et exposé par Traefik. La disponibilité et le débit montant dépendent de la connexion de la maison. C'est un point de panne unique : il faut une copie de sauvegarde hors de la machine (question ouverte : aucune seconde machine n'est connue).
- **Le domaine et le sous-domaine** à utiliser ne sont pas encore choisis (question ouverte).
- **Le second serveur configuré (« takehome ») n'a pas été utilisé.** Sa clé d'hôte SSH a changé ou n'est pas reconnue. Je ne l'ai pas contournée, c'est à l'utilisateur de vérifier.

## L'usage réel du fondateur (réponse à la question Q-4)

L'utilisateur n'a qu'**un seul PC, sous Windows**. Il joue à des **jeux Switch 1 et Switch 2** émulés. Les émulateurs trouvés sur ce PC :

| Émulateur | Dossier | Disposition des sauvegardes |
|---|---|---|
| Eden (Switch) | `%APPDATA%\eden` | `nand/user/save/0000000000000000/<UUID du profil>/<TitleID>/` |
| Lichii (dérivé d'Eden, avec des réglages Switch 2 dans `nx2_switches.txt`) | `%APPDATA%\lichii`, plus `lichii.migration` | même disposition qu'Eden |
| Dolphin (GameCube et Wii) | `%APPDATA%\Dolphin Emulator` | `GC/`, `Wii/`, `StateSaves/` |

**Ce que montrent ces dossiers :**
- Eden et Lichii utilisent **le même UUID de profil** et **les mêmes TitleID**. Lichii est issu d'une migration depuis Eden. Il y a deux titres sauvegardés, dont les TitleID commencent par `04…`, ce qui ressemble à des titres Switch 2.
- **Les sauvegardes Switch pèsent peu :** 2,7 Mo dans Eden, 3,8 Mo dans Lichii, 25 fichiers en tout.
- **Un cas d'usage inattendu :** garder la même sauvegarde entre **deux émulateurs sur la même machine** (Eden et Lichii), en plus du cas entre plusieurs appareils.
- **Le fondateur n'a qu'un appareil.** Il faut donc prévoir comment tester la synchro entre appareils : une machine virtuelle, un second compte Windows, la VM Windows du serveur, ou une console portable empruntée.

## Décisions de l'utilisateur prises le 2026-12-06

- **Prix :** reporté.
- **Nom :** reporté. On en cherchera un autre, « SyncSave » reste un nom de travail.
- **Code :** fermé.
- **Langues :** anglais, français et espagnol. Les canaux de vente restent ouverts.
- **Porte de validation et seuils proposés :** acceptés.
