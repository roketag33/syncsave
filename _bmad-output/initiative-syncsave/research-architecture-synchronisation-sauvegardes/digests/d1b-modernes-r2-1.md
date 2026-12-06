---
dimension: d1b-modernes
round: 2
assistant: 1
accessed: 2026-12-06
sources_read: 7
tool_calls: 16
---
# Digest d1b-modernes — round 2

> **Comment les sources sont comptées.** Une « source » est un dépôt (ou un document primaire) consulté à HEAD le 2026-12-06. Plusieurs fichiers d'un même dépôt comptent pour une seule source. Les 7 sources regroupent 13 documents distincts :
> 1. xenia-canary : `profile_manager.h` et `.cc`.
> 2. Cemu : `Account.h` et `.cpp`.
> 3. Hyjinx : copie de LibHac (`SaveDataIndexer.cs`, `ApplicationSaveDataManagement.cs`), `AccountManager.cs`, métadonnées et releases.
> 4. github/dmca : l'avis `2026-02-12-nintendo.md` et les listes mensuelles 2026.
> 5. Eden (git.eden-emu.dev) : `profile_manager.cpp` et l'API des releases.
> 6. Lichii : `ryujinx_compat.cpp` et les métadonnées du dépôt.
> 7. API REST GitHub : statut de 10 dépôts.
>
> Les éléments suivants relèvent de la recherche et ne sont pas comptés : fragments de la recherche de code GitHub, scan par mots-clés des 33 avis DMCA de 2026, extraits WebSearch. Leur confiance est basse sauf mention contraire.
>
> Pour le code, `date_pub` est la date du dernier commit du fichier quand elle est connue. Le contenu lu est celui de HEAD au 2026-12-06.

## Constats

- **C1.** Dans LibHac (copie intégrée au fork Ryujinx « Hyjinx »), `SaveDataIndexer.Publish` refuse une clé (SaveDataAttribute) déjà présente dans l'index. Sinon, il attribue `newSaveDataId = ++_lastPublishedId`. Ce compteur est conservé dans un fichier `lastPublishedId` de la sauvegarde d'index et vaut 0 quand le fichier vient d'être créé. Les SaveDataId valent donc 1, 2, 3… dans l'ordre où l'installation crée ses sauvegardes, et ne dépendent pas du jeu.
  - source: https://github.com/hyjinx-emu/Hyjinx/blob/HEAD/src/Hyjinx.LibHac/FsSrv/SaveDataIndexer.cs
  - éditeur: projet Hyjinx (copie de LibHac intégrée au dépôt)
  - date_pub: 2026-10-21 (dernier commit du fichier)
  - consulté: 2026-12-06
  - confiance: moyenne. Le code est primaire mais c'est une copie dans un fork : le dépôt LibHac d'origine répond 404 (C19) et le fork LibHac de Ryubing n'a pas été lu.
  - classe: compat
  - appui: « // Get the next save data ID … `_lastPublishedId++; ulong newSaveDataId = _lastPublishedId;` ». Ailleurs : `_lastPublishedId = 0;` quand le fichier `lastPublishedId` n'est pas lu.

- **C2.** Dans LibHac, `EnsureAndExtendSaveData` cherche la sauvegarde avec `FindSaveDataWithFilter` dans l'espace `SaveDataSpaceId.User`. Si le résultat est `TargetNotFound`, la fonction appelle `CreateSaveData`. Une sauvegarde sans entrée dans l'index est donc recréée, ce qui publie un nouvel ID.
  - source: https://github.com/hyjinx-emu/Hyjinx/blob/HEAD/src/Hyjinx.LibHac/Fs/ApplicationSaveDataManagement.cs
  - éditeur: projet Hyjinx (copie de LibHac)
  - date_pub: inconnue (HEAD au 2026-12-06)
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: compat
  - appui: lignes 132-138, `if (ResultFs.TargetNotFound.Includes(res)) { res = CreateSaveData(...)`.

- **C3.** *Inférence tirée de C1, C2 et C6, non testée.* Dans la lignée Ryujinx, copier `bis/user/save/<id>/0` de l'appareil A vers le même nom de dossier sur l'appareil B ne suffit pas. Le nom du dossier dépend de l'ordre de création propre à chaque installation, et c'est l'index `imkvdb.arc` de B qui relie (titre, utilisateur) à un ID. Il faut donc lire l'index de B pour trouver le dossier cible, ou laisser l'émulateur créer l'entrée puis y copier les fichiers. Je n'ai pas lu si Ryubing appelle cette création au lancement d'un jeu.
  - source: C1, C2, C6
  - éditeur: —
  - date_pub: —
  - consulté: 2026-12-06
  - confiance: moyenne (inférence)
  - classe: pattern
  - appui: `Publish` attribue l'ID suivant (C1). Lichii doit lire l'index pour « select the right Ryujinx save » (C6).

- **C4.** Le fork Ryujinx Hyjinx définit un identifiant de profil par défaut **constant**, `00000000000000010000000000000000`, créé sous le nom « RyuPlayer » s'il manque. Un profil ajouté sans identifiant reçoit un UUID aléatoire (`Guid.NewGuid()`). Avec le profil par défaut, la clé (programme, utilisateur) est donc la même partout : seul le SaveDataId change d'un appareil à l'autre.
  - source: https://github.com/hyjinx-emu/Hyjinx/blob/HEAD/src/Hyjinx.HLE/HOS/Services/Account/Acc/AccountManager.cs
  - éditeur: projet Hyjinx (fork de Ryujinx)
  - date_pub: 2025-05-21 (dernier commit du fichier, inchangé depuis à HEAD)
  - consulté: 2026-12-06
  - confiance: moyenne. C'est un fork : le code équivalent de Ryubing n'a pas été lu (forge inaccessible, C22).
  - classe: compat
  - appui: `DefaultUserId = new("00000000000000010000000000000000");` et `AddUser("RyuPlayer", defaultUserImage, DefaultUserId);`

- **C5.** Format de l'index Ryujinx tel que Lichii le lit :
  - fichier `bis/system/save/8000000000000000/0/imkvdb.arc`, avec un en-tête « IMKV » suivi d'entrées « IMEN » à clés de 0x40 octets ;
  - Lichii compare l'ID programme (octets 0-7 de la clé) et lit l'utilisateur sur les octets 0x08-0x17, en deux u64 little-endian ;
  - il ne garde que les entrées où `key[0x21] == 0` et `value[0x18] == 1` ;
  - il construit ensuite le chemin `bis/user/save/{id:016x}/0`, soit 16 chiffres hexadécimaux en minuscules.
  - source: https://github.com/zortos293/Lichii/blob/HEAD/src/common/fs/ryujinx_compat.cpp
  - éditeur: projet Lichii
  - date_pub: 2026-11-19 (dernier commit du fichier)
  - consulté: 2026-12-06
  - confiance: haute pour le code, primaire et récent. Le sens des octets 0x21 et 0x18 n'a pas été vérifié.
  - classe: compat
  - appui: `constexpr int key_size = 0x40;`, `starts_with("IMKV")`, `starts_with("IMEN")`, `root / "bis/user/save" / fmt::format("{:016x}", id) / "0"`.

- **C6.** Lichii (dépôt `zortos293/Lichii`, décrit comme « VERY experimental Nintendo Switch 2 emulator », dernier push le 2026-12-06) relie ses sauvegardes à celles de Ryujinx. Il le fait avec `ReadRyujinxSaves(root, program_id, lichii_user, …)` et `UpdateRyujinxSave(lichii, ryujinx, …)`. Le dernier commit s'intitule « qt: preserve saves and select the right Ryujinx save when linking (#2245) ». Retrouver le dossier Ryujinx d'un jeu à partir du titre et de l'utilisateur est donc faisable en lisant l'index.
  - source: https://github.com/zortos293/Lichii/blob/HEAD/src/common/fs/ryujinx_compat.cpp ; https://api.github.com/repos/zortos293/Lichii
  - éditeur: projet Lichii
  - date_pub: 2026-11-19
  - consulté: 2026-12-06
  - confiance: haute sur l'existence et l'approche. Je n'ai pas lu si `UpdateRyujinxSave` écrit dans l'index.
  - classe: landscape
  - appui: signatures de fonctions et message de commit cités ci-dessus.

- **C7.** La recherche de code repère d'autres lecteurs du format (fragments seulement) :
  - `minhnhattonthat/ryujinx-tool` (« A tool for better manage Ryujinx », dernier push 2026-04-05) contient `imkvdb.py` avec `IMKVDB_SUBPATH = os.path.join("bis", "system", "save", "8000000000000000", "0")` ;
  - Atmosphère (firmware modifié pour la vraie console) implémente le même stockage `imkvdb.arc` dans `libstratosphere/.../kvdb` ;
  - selon un extrait de recherche web, Switchbrew documente le format IMKV et la présence de `lastPublishedId` à côté de `imkvdb.arc`.
  - source: https://github.com/minhnhattonthat/ryujinx-tool ; https://github.com/Atmosphere-NX/Atmosphere ; https://switchbrew.org/wiki/IMKV
  - éditeur: auteurs respectifs
  - date_pub: ryujinx-tool 2026-04-05 (dernier push), autres inconnues
  - consulté: 2026-12-06
  - confiance: basse (fragments de recherche, fichiers non lus)
  - classe: landscape
  - appui: fragments cités ci-dessus.

- **C8.** S2Arm (`jhaizhou-ops/S2Arm`) se décrit ainsi : « Run your own Switch games natively on iPhone, iPad, Mac and Android (Beta): game code rewr… » (description tronquée). C'est un projet de réécriture de jeux Switch en natif, dernier push le 2026-12-06.
  - Son fichier `SaveTransferIndex.cs` ouvre un client Horizon privilégié de LibHac.
  - Sa documentation (en chinois) lie une sauvegarde à `game.id` (baseId sur 16 chiffres hexadécimaux), à `version` et à `contentIdentity`, avec des `saveEntries` par compte ou appareil.
  - La restauration exige que ces trois valeurs concordent, sans remappage automatique.
  - source: https://github.com/jhaizhou-ops/S2Arm (`services/S2A.Services/SaveTransferIndex.cs`, `docs/存档备份_G05.md`) ; https://api.github.com/repos/jhaizhou-ops/S2Arm
  - éditeur: projet S2Arm
  - date_pub: 2026-12-06 (dernier push)
  - consulté: 2026-12-06
  - confiance: basse (fragments de recherche de code)
  - classe: landscape
  - appui: « 恢复要求三者一致，不自动升级、降级或重映射 », soit « la restauration exige les trois concordants ; pas de mise à niveau, de rétrogradation ni de remappage automatique ».

- **C9.** S'il n'existe aucun profil, Eden crée un utilisateur « Eden » avec un **UUID aléatoire** : `CreateNewUser(UUID::MakeRandom(), "Eden")`. Les profils sont stockés dans `nand/system/save/8000000000000010/su/avators/profiles.dat`. L'utilisateur actif est l'index `Settings::values.current_user`, remis à 0 si cet index n'existe pas.
  - source: https://git.eden-emu.dev/eden-emu/eden/raw/branch/master/src/core/hle/service/acc/profile_manager.cpp
  - éditeur: projet Eden
  - date_pub: inconnue (branche master au 2026-12-06)
  - consulté: 2026-12-06
  - confiance: haute (code primaire courant, extraits restitués par WebFetch)
  - classe: compat
  - appui: « CreateNewUser(UUID::MakeRandom(), "Eden"); ». Message de journal : « Generating new user 'Eden' with random UUID. »

- **C10.** *Inférence tirée de C9 et du chemin relevé au round 1 (`nand/user/save/0000000000000000/<UUID>/<TitleID>/`), non revérifié ici.* Deux installations Eden ont par défaut des UUID différents. Une synchro doit donc soit traduire le segment UUID du chemin (en lisant `profiles.dat` et l'utilisateur actif de chaque appareil), soit aligner les profils entre appareils.
  - source: C9 + round 1
  - éditeur: —
  - date_pub: —
  - consulté: 2026-12-06
  - confiance: moyenne (inférence)
  - classe: pattern
  - appui: UUID tiré au hasard à la première création de profil (C9).

- **C11.** Dans Xenia Canary, `GenerateXuid()` renvoie `(0xE03 << 52) + (mt19937 initialisé par random_device) % 2^31`. Chaque profil créé reçoit donc un **XUID aléatoire**.
  - `CreateProfile(gamertag, autologin, default_xuid=false)` n'utilise le XUID fixe `0xB13EBABEBABEBABE` que si `default_xuid` est vrai.
  - La surcharge `CreateProfile(account_info, xuid)` garde le XUID fourni et n'en génère un que s'il vaut 0.
  - source: https://github.com/xenia-canary/xenia-canary/blob/HEAD/src/xenia/kernel/xam/profile_manager.h ; https://github.com/xenia-canary/xenia-canary/blob/HEAD/src/xenia/kernel/xam/profile_manager.cc
  - éditeur: projet Xenia Canary
  - date_pub: 2026-11-28 (dernier commit de `profile_manager.cc`)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: compat
  - appui: `return ((uint64_t)0xE03 << 52) + (gen() % (1 << 31));` et `const auto xuid = !default_xuid ? GenerateXuid() : 0xB13EBABEBABEBABE;`

- **C12.** *Inférence tirée de C11 et du chemin relevé au round 1 (`content/<XUID>/<TitleID>/…`).* Des profils créés séparément sur deux appareils ont des XUID différents, donc il faut traduire le segment XUID du chemin. L'exception serait de transporter le même profil, avec son XUID, d'un appareil à l'autre : la surcharge qui accepte un XUID imposé laisse penser qu'un import est possible, sans que je l'aie vérifié.
  - source: C11 + round 1
  - éditeur: —
  - date_pub: —
  - consulté: 2026-12-06
  - confiance: moyenne (inférence)
  - classe: pattern
  - appui: XUID aléatoire par profil créé (C11).

- **C13.** Dans Cemu, `kMinPersistendId = 0x80000001`. Au démarrage, s'il n'existe aucun compte valide, Cemu crée le compte `(kMinPersistendId, L"default")`. Pour les comptes suivants, `GetNextPersistentId()` part de `kMinPersistendId` et lit `<MLC>/usr/save/system/act/persisid.dat`. Le compte par défaut a donc l'identifiant 80000001 sur toutes les installations, et les comptes ajoutés reçoivent des identifiants séquentiels.
  - source: https://github.com/cemu-project/Cemu/blob/HEAD/src/Cafe/Account/Account.cpp ; https://github.com/cemu-project/Cemu/blob/HEAD/src/Cafe/Account/Account.h
  - éditeur: projet Cemu
  - date_pub: 2026-03-24 (dernier commit d'`Account.cpp`)
  - consulté: 2026-12-06
  - confiance: haute pour le défaut ; moyenne pour la logique d'incrément (lecture partielle)
  - classe: compat
  - appui: `static constexpr uint32 kMinPersistendId = 0x80000001;` et `result.emplace_back(kMinPersistendId, L"default");`

- **C14.** Dans shadPS4, `src/core/user_manager.cpp` définit des utilisateurs par défaut avec `.user_id = 1000`, `.user_name = "shadPS4"` et `.player_index = 1`. L'identifiant par défaut est donc constant. La présence d'un gestionnaire d'utilisateurs suggère que plusieurs utilisateurs peuvent être configurés (fichier non lu).
  - source: https://github.com/shadps4-emu/shadPS4/blob/HEAD/src/core/user_manager.cpp
  - éditeur: projet shadPS4
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (fragment de recherche de code)
  - classe: compat
  - appui: fragment `default_users.user = { { .user_id = 1000, .user_name = "shadPS4", …`.

- **C15.** Dans RPCS3, `rpcs3/Emu/System.h` initialise `std::string m_usr{"00000001"}; u32 m_usrid{1};`. L'utilisateur par défaut est donc constant : 00000001.
  - source: https://github.com/RPCS3/rpcs3/blob/HEAD/rpcs3/Emu/System.h
  - éditeur: projet RPCS3
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (fragment de recherche de code)
  - classe: compat
  - appui: fragment cité ci-dessus.

- **C16.** Dans Azahar, `src/core/hle/service/fs/archive.h` déclare `SYSTEM_ID` (« ID0 ») et `SDCARD_ID` (« ID1 ») comme constantes égales à `"00000000000000000000000000000000"`. `GetSaveDataContainerPath` les utilise (`"{}Nintendo 3DS/{}/{}/title/"`). Les dossiers id0/id1 sont donc constants : ils ne dérivent ni de movable.sed ni de données propres à la console.
  - source: https://github.com/azahar-emu/azahar/blob/HEAD/src/core/hle/service/fs/archive.h ; https://github.com/azahar-emu/azahar/blob/HEAD/src/core/file_sys/archive_source_sd_savedata.cpp
  - éditeur: projet Azahar
  - date_pub: inconnue
  - consulté: 2026-12-06
  - confiance: basse (fragments de recherche de code, même si les déclarations sont visibles en entier)
  - classe: compat
  - appui: « /// The unique system identifier hash, also known as ID0 » puis `SYSTEM_ID[]{"0000…0000"}`, et de même pour ID1.

- **C17.** L'avis DMCA de Nintendo daté du 2026-02-12 invoque le contournement de mesures techniques de protection (chiffrement par « prod.keys »). Il compte 354 lignes contenant une URL github.com. Parmi les cibles :
  - des miroirs ou forks de releases d'Eden (`*/eden-nightly`, `Chris421X/Eden-Emulator-Releases`…) ;
  - des dépôts `*/Citron-AppImage` ;
  - des forks de Sudachi et de Ryujinx ;
  - Kenji-NX (`Jixhuu/Kenji-NX`, `Kenji-NX/Android-Releases`).
  - source: https://github.com/github/dmca/blob/master/2026/02/2026-02-12-nintendo.md
  - éditeur: GitHub (dépôt public des avis) ; avis de Nintendo
  - date_pub: 2026-02-12
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: « encryption of video game files using certain proprietary cryptographic keys, such as those referred to as prod.keys ».

- **C18.** Le dépôt github/dmca contient 32 avis datés de 2026 dont le nom de fichier contient « nintendo », du 2026-02-12 au 2026-11-12. Le scan par mots-clés relève notamment :
  - 2026-06-30 : le paquet Flathub de Ryubing (`flathub/io.github.ryubing.Ryujinx` et ses forks) ;
  - 2026-07-10 (-2) : des forks du site `eden-emulator.github.io` ;
  - 2026-11-06 (-4) : `citron-neo/emulator` et ses forks ;
  - 2026-11-12 : `Ryubing/Compatibility`.
  - source: https://github.com/github/dmca/tree/master/2026 (listes mensuelles) et les avis cités
  - éditeur: GitHub / Nintendo
  - date_pub: 2026-02-12 → 2026-11-12
  - consulté: 2026-12-06
  - confiance: haute pour le décompte des fichiers. Moyenne pour les cibles (scan sans lecture intégrale), dont celles de Flathub et de Citron Neo sont confirmées par C19.
  - classe: ecosystem
  - appui: lignes d'URL extraites, par exemple `github.com/flathub/io.github.ryubing.Ryujinx` et `github.com/citron-neo/emulator`.

- **C19.** Statut des dépôts selon l'API GitHub au 2026-12-06 :
  - `eden-emulator/Releases` est bloqué (raison « dmca ») depuis le 2026-03-05T21:36:39Z ;
  - `Kenji-NX/Android-Releases` et `Jixhuu/Kenji-NX` sont bloqués depuis le 2026-02-17 ;
  - `flathub/io.github.ryubing.Ryujinx` est bloqué depuis le 2026-06-30T15:16:41Z ;
  - `Ryubing/Ryujinx`, `Ryubing/Compatibility`, `citron-neo/emulator` et `Thealexbarney/LibHac` répondent 404.
  - source: https://api.github.com/repos/{owner}/{repo} (10 dépôts interrogés)
  - éditeur: GitHub
  - date_pub: 2026-12-06 (observation) ; dates de blocage fournies par l'API
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: `{"message":"Repository access blocked","block":{"reason":"dmca","created_at":"2026-06-30T15:16:41Z"…` et « Not Found (HTTP 404) ».

- **C20.** Eden publie ses releases sur sa propre forge Forgejo. La dernière est v0.2.1 (2026-06-01, correctif de 0.2.0). Elle suit v0.2.0 (2026-05-13, premier anniversaire du projet) et v0.2.0-rc2 (2026-03-16). L'API ne renvoie aucune release plus récente, en supposant qu'elle trie de la plus récente à la plus ancienne. La dernière release date donc de six mois, alors que le code évolue encore (commit du 2026-11-09 relevé au round 1).
  - source: https://git.eden-emu.dev/api/v1/repos/eden-emu/eden/releases?limit=3
  - éditeur: projet Eden
  - date_pub: 2026-06-01
  - consulté: 2026-12-06
  - confiance: haute pour les dates ; moyenne pour « aucune plus récente »
  - classe: ecosystem
  - appui: « This is a hotfix release for 0.2.0, addressing some crashes and bugs… » (v0.2.1).

- **C21.** Hyjinx (`hyjinx-emu/Hyjinx`, « Nintendo Switch emulator written in C#, originally created by @gdkchan ») est un fork de Ryujinx **actif sur GitHub**. Son dernier push date du 2026-11-30, et les releases 0.5.0-preview.246 à .248 sont sorties entre le 2026-11-20 et le 2026-11-24. Le mot « hyjinx » n'apparaît dans aucun des 33 avis 2026 scannés.
  - source: https://api.github.com/repos/hyjinx-emu/Hyjinx ; https://api.github.com/repos/hyjinx-emu/Hyjinx/releases
  - éditeur: projet Hyjinx / GitHub
  - date_pub: 2026-11-24
  - consulté: 2026-12-06
  - confiance: haute pour l'activité ; moyenne pour l'absence de ciblage (scan par mots-clés)
  - classe: ecosystem
  - appui: `0.5.0-preview.248 2026-11-24T01:42:31Z`.

- **C22.** Je n'ai lu ni le code ni les releases de Ryubing en source primaire. Le dépôt GitHub `Ryubing/Ryujinx` répond 404, et la forge `git.ryujinx.app` renvoie à WebFetch une page « Access Denied » d'Anubis (protection anti-robots). Extraits secondaires :
  - le paquet AUR `ryujinx` est en 1.3.3-2 ;
  - `ryujinx-bin` pointe vers la canary 1.3.135 (mise à jour le 2026-04-26) ;
  - Flathub a publié un build stable le 2026-04-19, avant le blocage du 2026-06-30 ;
  - une archive Codeberg contient des commits jusqu'au 2026-07-17.
  - source: https://git.ryujinx.app/ (observation) ; https://aur.archlinux.org/packages/ryujinx-bin ; https://builds.flathub.org/status/io.github.ryubing.Ryujinx ; https://codeberg.org/Software_arch/Ryubing (extraits WebSearch)
  - éditeur: AUR, Flathub, Codeberg (tiers)
  - date_pub: 2026-04-19 à 2026-07-17 selon les extraits
  - consulté: 2026-12-06
  - confiance: basse
  - classe: ecosystem
  - appui: page Anubis « Access Denied » ; extrait AUR « Last Updated: 2026-04-26 ».

- **C23.** Citron Neo est une continuation communautaire de Citron (lignée yuzu). Des sites de suivi listent des releases GitHub de `citron-neo/emulator` le 2026-03-20 et le 2026-04-17. Ce dépôt répond aujourd'hui 404 (C19) et figure dans l'avis du 2026-11-06 (C18). Des paquets AUR (`citron-neo`, `citron-neo-nightly-bin`) et un miroir SourceForge existent. Je n'ai pas trouvé son nouveau dépôt officiel.
  - source: https://newreleases.io/project/github/citron-neo/emulator/release/2026-04-17 ; https://aur.archlinux.org/packages/citron-neo ; https://sourceforge.net/projects/citron-neo.mirror/ (extraits WebSearch)
  - éditeur: tiers (agrégateurs de releases, AUR, SourceForge)
  - date_pub: 2026-03-20 / 2026-04-17
  - consulté: 2026-12-06
  - confiance: basse, sauf le 404 et l'avis DMCA (haute, via C18 et C19)
  - classe: ecosystem
  - appui: titres « github citron-neo/emulator 2026-03-20 » et « … 2026-04-17 » (newreleases.io).

## Tableau récapitulatif

| émulateur | identifiant propre à l'appareil | constant ou aléatoire/séquentiel | conséquence pour une synchro | claims |
|---|---|---|---|---|
| Ryujinx (Ryubing, Hyjinx…) : profil | UUID du profil par défaut `00000000000000010000000000000000` (« RyuPlayer ») ; UUID des profils ajoutés via `Guid.NewGuid()` | constant pour le profil par défaut ; aléatoire pour les profils ajoutés | pas de traduction si tous les appareils utilisent le profil par défaut ; sinon il faut faire correspondre les UUID | C4 |
| Ryujinx : SaveDataId | `bis/user/save/<id 16 hex>/0`, ID publié par l'index `imkvdb.arc` | **séquentiel par installation** (compteur `lastPublishedId` : 1, 2, 3…) | **traduction obligatoire** : lire l'index (titre + utilisateur → ID) sur chaque appareil ; si l'entrée manque, la sauvegarde est recréée sous un nouvel ID | C1, C2, C3, C5, C6 |
| Eden (lignée yuzu) | UUID du premier profil (« Eden »), stocké dans `profiles.dat` | **aléatoire par installation** (`UUID::MakeRandom`) | traduire le segment UUID du chemin, ou aligner les profils | C9, C10 |
| Citron / Citron Neo | non vérifié | inconnu | à vérifier (probablement comme Eden, non prouvé) | C23 |
| Xenia Canary | XUID du profil | **aléatoire par profil créé** (préfixe 0xE03 + 31 bits aléatoires) ; XUID fixe `0xB13EBABEBABEBABE` seulement si `default_xuid` | traduire le segment XUID, ou transporter le profil avec son XUID | C11, C12 |
| Cemu | persistent ID du compte : 80000001 (« default ») | constant pour le compte par défaut ; séquentiel pour les comptes ajoutés | pas de traduction pour le compte par défaut | C13 |
| shadPS4 | `user_id` 1000 (« shadPS4 ») | constant par défaut ; plusieurs utilisateurs possibles | a priori pas de traduction (basse) | C14 |
| RPCS3 | utilisateur `00000001` | constant par défaut | pas de traduction pour l'utilisateur par défaut (basse) | C15 |
| Azahar | id0/id1 = 32 zéros | constant (constantes du code) | pas de traduction (basse) | C16 |
| Vita3K | utilisateur `00` (non vérifié) | inconnu | à vérifier | — |

## Pistes à suivre

- **Lire le code de Ryubing lui-même** : `AccountManager`, son fork de LibHac, l'appel à EnsureSaveData au lancement et l'action « ouvrir le dossier de sauvegarde ». Passer par l'archive Codeberg ou par un `git clone` (Anubis protège l'interface web). Cela confirmerait C3 et C4 pour le fork le plus utilisé.
- **Lire `UpdateRyujinxSave` de Lichii en entier** pour savoir s'il crée des entrées dans `imkvdb.arc` ou s'il copie seulement dans un ID existant. La réponse décide si SyncSave peut écrire dans l'index ou doit imposer « lancer le jeu une fois sur l'appareil cible ».
- **Tester le risque de collision d'ID** : une copie atterrit-elle dans le dossier d'un autre titre quand l'ID est déjà pris sur l'appareil cible ? (non testé, inféré de C1)
- **S2Arm** : étudier son format de sauvegarde pour les jeux Switch réécrits en natif (`game.id`, `version`, `contentIdentity`, `saveEntries` par compte ou appareil). C'est un précédent direct pour le périmètre « ports recompilés ».
- **Xenia** : trouver qui appelle `CreateProfile(..., default_xuid=true)`, et s'il existe un export/import de profil qui conserve le XUID.
- **Eden** : vérifier si la nouvelle disposition `user/save/account/<UUID>/…` (round 1) garde un UUID aléatoire lisible dans `profiles.dat`.
- **Citron Neo** : trouver son nouveau dépôt après le retrait de novembre 2026 et lire son code de profils.
- **Vita3K et shadPS4** : lire le code de l'utilisateur par défaut (Vita3K) et de la gestion multi-utilisateurs (`user_manager.cpp` de shadPS4).
- **LibHac** : le dépôt d'origine répond 404. Vérifier la licence et trouver une copie de référence si SyncSave veut l'utiliser pour lire les formats Switch.
- **Outils non cherchés faute de budget** : « SaveState » et les équivalents de JKSV pour émulateurs.

## Cherché sans trouver

- Le code de Ryubing (`AccountManager`, fork de LibHac) : `Ryubing/Ryujinx` répond 404 sur GitHub, et `git.ryujinx.app` renvoie une page Anubis « Access Denied » à WebFetch.
- Le dépôt LibHac d'origine (`Thealexbarney/LibHac`) répond 404. La recherche de code ne trouve que des copies (Hyjinx, SwitchForge, General-Rom-Manager, Zyujinx, RomForge).
- La date de la dernière release de Ryubing en source primaire.
- Le code de profils de Citron et de Citron Neo (dépôt en 404).
- L'utilisateur par défaut de Vita3K : la recherche de code (`user_id "00"` dans `vita3k/config`) n'a rien renvoyé de pertinent.
- Une page ou une issue décrivant le comportement de Ryujinx face à une sauvegarde copiée absente de l'index : la recherche « imkvdb.arc ryujinx save » n'a renvoyé que Switchbrew, des guides (RetroDECK, EmuDeck) et des forums.
