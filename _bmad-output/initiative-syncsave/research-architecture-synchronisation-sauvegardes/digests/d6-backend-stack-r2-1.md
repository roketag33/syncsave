---
dimension: d6-backend-stack
round: 2
assistant: 1
accessed: 2026-12-06
sources_read: 8
tool_calls: 17
---
# Digest d6-backend-stack — round 2

> Comptage : 8 sources lues avec WebFetch ou gh. Le billet Backblaze a été lu deux fois, en HTML puis en JSON WordPress pour obtenir sa date ; il compte pour une seule source. Les 17 appels d'outils incluent 1 ToolSearch de chargement et l'écriture de ce fichier. Un constat marqué « extrait de recherche » repose sur le résumé d'une WebSearch, pas sur une page lue : il est donc en confiance basse.

## Constats

### Q1 — Coût des requêtes et du stockage

- **C1.** Cloudflare R2, classe Standard : le stockage coûte 0,015 $/Go-mois, les opérations Class A 4,50 $/million et les Class B 0,36 $/million. Le free tier mensuel comprend 10 Go-mois, 1 million de Class A et 10 millions de Class B, uniquement en Standard. En Infrequent Access : 0,01 $/Go-mois, Class A à 9,00 $/million, Class B à 0,90 $/million, récupération à 0,01 $/Go, sans free tier et avec 30 jours minimum facturés.
  - source: https://developers.cloudflare.com/r2/pricing/
  - éditeur: Cloudflare (documentation développeurs)
  - date_pub: 2026-10-30 (date de modification dans les métadonnées de la page)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: tableau des prix ; le free tier « only applies to Standard storage ».

- **C2.** Sur R2, ListObjects est une opération Class A, comme PutObject, CopyObject, CreateMultipartUpload, UploadPart, CompleteMultipartUpload, ListBuckets, ListMultipartUploads et ListParts. HeadObject, GetObject, HeadBucket et UsageSummary sont Class B. DeleteObject, DeleteBucket et AbortMultipartUpload sont gratuites. La page ne nomme pas ListObjectsV2. Calcul à partir de C1 pour un sondage toutes les 5 min (8 640 requêtes/mois/appareil) : ≈ 0,039 $/appareil/mois avec ListObjects, ≈ 0,0031 $ avec un HeadObject/GetObject sur un objet manifeste, soit 12,5 fois moins. Le free tier couvre ≈ 115 appareils avec ListObjects (1 M Class A) ou ≈ 1 157 avec HeadObject (10 M Class B).
  - source: https://developers.cloudflare.com/r2/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-10-30
  - consulté: 2026-12-06
  - confiance: haute pour la classification ; le classement de ListObjectsV2 reste une inférence non confirmée
  - classe: pricing
  - appui: Class A « ListBuckets, PutBucket, ListObjects, PutObject, CopyObject… » ; Class B « HeadBucket, HeadObject, GetObject… » ; gratuites « DeleteObject, DeleteBucket and AbortMultipartUpload ».

- **C3.** R2 ne facture pas la sortie de données (egress), quelle que soit la classe de stockage. L'usage est arrondi à l'unité de facturation supérieure : 1 000 001 opérations sont facturées comme 2 millions. Une requête qui échoue à l'authentification ou à l'autorisation (401, 403 AccessDenied) n'est pas facturée. Une requête qui passe l'autorisation puis échoue l'est : un PutObject en 412 ou en 400 BadDigest compte comme Class A.
  - source: https://developers.cloudflare.com/r2/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-10-30
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: « There are no charges for egress bandwidth for any storage class » ; exemple d'arrondi de 1 000 001 à 2 millions.

- **C4.** La page des transactions B2 affiche les classes A, B et C comme gratuites (« Free »). Seule la Class D est payante : 2 500 appels gratuits par jour, puis 0,004 $ par 10 000 appels. Elle ne contient qu'un élément, « Outbound Calls: Event Notification ». La page n'a pas de date de mise à jour, porte un pied de page « © 2024 » et affiche un prix de stockage périmé (voir C7).
  - source: https://www.backblaze.com/cloud-storage/transaction-pricing
  - éditeur: Backblaze
  - date_pub: non datée (pied de page « Backblaze © 2024 ») ; page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: moyenne (page officielle mais non datée et en partie incohérente ; corroborée par C6)
  - classe: pricing
  - appui: Class D « first 2,500 calls each day are free, then $0.004 per 10,000 calls ».

- **C5.** Classement B2 de l'API compatible S3 : PutObject, DeleteObject, DeleteObjects, CreateMultipartUpload, UploadPart, CompleteMultipartUpload et AbortMultipartUpload sont en Class A. GetObject et HeadObject sont en Class B. ListObjectsV2, ListObjectVersions, ListBuckets, HeadBucket et CopyObject sont en Class C. Dans l'API native, b2_upload_file est en Class A, b2_download_file_by_name et b2_get_file_info en Class B, b2_list_file_names et b2_set_bucket_notification_rules en Class C. Puisque A, B et C sont gratuites (C4, C6), un sondage par LIST ou HEAD ne coûte rien en requêtes sur B2.
  - source: https://www.backblaze.com/cloud-storage/transaction-pricing
  - éditeur: Backblaze
  - date_pub: non datée ; page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: moyenne
  - classe: pricing
  - appui: listes « Class A / B / C » pour l'API native B2 et l'API compatible S3.

- **C6.** Le 2026-03-17, Backblaze a annoncé qu'à partir du 1er mai 2026 (année déduite de la date du billet), les appels d'API deviendraient gratuits pour tous les clients B2 Cloud Storage. Seule exception : les transactions liées à un produit ou une fonction ayant son propre prix, c'est-à-dire, à la date du billet, les seules Event Notifications. À la même date, le stockage pay-as-you-go passe de 6 $/To à 6,95 $/To. La sortie gratuite jusqu'à 3× et les prix de B2 Overdrive et B2 Reserve ne changent pas, et la FAQ précise qu'il n'y a pas de frais de durée minimale de stockage. Ce billet date le changement que le round 1 avait vu sans date : depuis le 2026-05-01, les classes A, B et C sont gratuites et seule la Class D (Event Notifications) reste payante. Le billet n'emploie pas l'expression « Class D ».
  - source: https://www.backblaze.com/blog/backblaze-pricing-and-product-updates/ (date lue dans https://www.backblaze.com/blog/wp-json/wp/v2/posts/112830)
  - éditeur: Backblaze (blog officiel)
  - date_pub: 2026-03-17 (champ « date » ; champ « modified » au 2026-03-16)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: « Effective May 1, we're making API calls free for all B2 Cloud Storage customers. » ; « the only transactions in this category are related to our Event Notifications feature ».

- **C7.** Sur B2, la sortie est gratuite jusqu'à 3× le stockage moyen mensuel, puis facturée 0,01 $/Go. Ce prix de dépassement ne figure que sur la page des transactions, pas dans le billet. Cette page affiche aussi un stockage à « $0.005/GB/month » au-delà de 10 Go gratuits, ce qui contredit le billet du 2026-03-17 (6,95 $/To, soit ≈ 0,00695 $/Go, depuis mai 2026). Par la règle de récence, ce chiffre est périmé, et la franchise de 10 Go n'est pas confirmée.
  - source: https://www.backblaze.com/cloud-storage/transaction-pricing
  - éditeur: Backblaze
  - date_pub: non datée (© 2024) ; page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: moyenne pour le dépassement à 0,01 $/Go ; basse pour la franchise de 10 Go
  - classe: pricing
  - appui: « free egress up to 3x your monthly average storage », puis « $0.01/GB ».

- **C8.** Sur la page tarifaire AWS S3, les tableaux de prix sont chargés dynamiquement et n'apparaissent pas dans le texte récupéré. La page indique en revanche que les 100 premiers Go/mois de sortie vers Internet ne sont pas facturés, cumulés sur tous les services et régions AWS hors Chine et GovCloud. Depuis le 15 juillet 2025, les nouveaux clients AWS reçoivent jusqu'à 200 $ de crédits Free Tier, utilisables notamment sur S3. Le plan gratuit dure 6 mois et les crédits doivent être consommés dans les 12 mois qui suivent la création du compte.
  - source: https://aws.amazon.com/s3/pricing/
  - éditeur: Amazon Web Services
  - date_pub: non datée (© 2026) ; page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute pour ces énoncés ; les prix unitaires n'ont pas pu être lus sur la page
  - classe: pricing / policy
  - appui: « As of July 15, 2025, new AWS customers will receive up to $200 in AWS Free Tier credits ».

- **C9.** Prix S3 Standard (us-east-1) d'après un extrait de recherche limité à aws.amazon.com : ≈ 0,023 $/Go-mois pour les 50 premiers To, 0,005 $ par 1 000 requêtes PUT/COPY/POST/LIST, 0,0004 $ par 1 000 requêtes GET/SELECT. Le résumé attribue les prix des requêtes à une page de coût d'une solution AWS, pas à la page tarifaire. Calcul à partir de ces prix pour un sondage à 5 min : ≈ 0,043 $/appareil/mois en LIST, ≈ 0,0035 $ en GET. Le prix de sortie au Go n'a pas été trouvé.
  - source: extrait de recherche ; pages citées https://aws.amazon.com/s3/pricing/ et https://docs.aws.amazon.com/solutions/latest/automated-security-response-on-aws/cost.html
  - éditeur: Amazon Web Services (via le résumé du moteur)
  - date_pub: non visible (extrait de recherche)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pricing
  - appui: « $0.005 per 1,000 PUT, COPY, POST, LIST requests. $0.0004 per 1,000 GET, SELECT… »

- **C10.** Hetzner Object Storage coûte 6,49 €/mois HT de base, facturés 0,0104 €/heure dans la limite de ce plafond. La base inclut 1 To de stockage (744 To-heures) et 1 To de trafic sortant. Le stockage supplémentaire coûte 0,0087 €/To-heure HT, soit ≈ 6,35 €/To-mois sur 730 h (calcul). Pour le trafic sortant supplémentaire, le libellé est ambigu : « € 1.0000 per hour, excl. VAT per TB ». Sont gratuits le trafic entrant, le trafic interne à la zone eu-central et les appels d'API S3 ; la page cite PUT, GET et DELETE mais ne nomme pas LIST. Trois sites sont proposés : Falkenstein (FSN1), Helsinki (HEL1) et Nuremberg (NBG1).
  - source: https://www.hetzner.com/storage/object-storage/
  - éditeur: Hetzner Online GmbH
  - date_pub: non datée (© 2026) ; page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute pour la base, les inclusions et la gratuité des appels API ; moyenne pour le prix du trafic supplémentaire (libellé ambigu)
  - classe: pricing
  - appui: base à 6,49 € incluant 1 TB de stockage et 1 TB de trafic sortant ; appels API S3 (PUT, GET, DELETE) gratuits.

- **C11.** Limites de Hetzner Object Storage : 100 buckets au maximum, chacun jusqu'à 100 To et 50 millions d'objets. Chaque objet est facturé au minimum 64 Ko : une sauvegarde EEPROM de 512 octets compte donc pour 64 Ko. Le quota inclus non utilisé n'est pas reporté. L'implémentation est dite compatible S3, mais « not ideal for all scenarios ». La page n'indique aucune limite de débit de requêtes.
  - source: https://www.hetzner.com/storage/object-storage/
  - éditeur: Hetzner Online GmbH
  - date_pub: non datée (© 2026) ; page en ligne consultée le 2026-12-06
  - consulté: 2026-12-06
  - confiance: haute
  - classe: policy
  - appui: facturation minimale de 64 Ko par objet ; « not ideal for all scenarios ».

### Q2 — API serverless pour notifier les changements

- **C12.** L'offre Workers Paid coûte 5 $/mois au minimum par compte. Elle inclut 10 millions de requêtes par mois, puis 0,30 $/million, et 30 millions de ms CPU, puis 0,02 $/million de ms CPU. Les requêtes vers les assets statiques sont gratuites et illimitées. L'offre Free donne 100 000 requêtes/jour et 10 ms CPU par invocation. Calcul : une API de métadonnées sondée toutes les 5 min coûte ≈ 0,0026 $/appareil/mois en requêtes au-delà de l'inclus, et les 10 M de requêtes incluses couvrent ≈ 1 157 appareils à ce rythme. Le temps CPU par requête n'a pas été mesuré.
  - source: https://developers.cloudflare.com/workers/platform/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-12-03 (dateModified des données structurées de la page)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: « 10 million included per month; +$0.30 per additional million » ; « $5 USD per month per account ».

- **C13.** Durable Objects, offre Paid : 1 M de requêtes/mois incluses, puis 0,15 $/million ; 400 000 Go-s de durée par mois inclus, puis 12,50 $/million de Go-s. Les messages WebSocket entrants sont facturés au ratio 20:1 (100 messages comptent pour 5 requêtes). Un DO inactif éligible à l'hibernation n'est pas facturé en durée, même avant d'être mis en hibernation. Le stockage SQLite des DO inclut 25 milliards de lignes lues par mois (puis 0,001 $/million), 50 M de lignes écrites (puis 1,00 $/million) et 5 Go-mois (puis 0,20 $/Go-mois). L'offre Free donne 100 000 requêtes et 13 000 Go-s par jour.
  - source: https://developers.cloudflare.com/workers/platform/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-12-03
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: ratio WebSocket « 20:1 » ; un objet inactif éligible à l'hibernation n'est pas facturé en durée.

- **C14.** D1, offre Paid : 25 milliards de lignes lues par mois incluses, puis 0,001 $/million ; 50 M de lignes écrites incluses, puis 1,00 $/million ; 5 Go inclus, puis 0,75 $/Go-mois. Workers KV, offre Paid : 10 M de lectures par mois incluses, puis 0,50 $/million ; 1 M d'écritures, 1 M de suppressions et 1 M de listes inclus, puis 5,00 $/million pour chacune ; 1 Go inclus, puis 0,50 $/Go-mois.
  - source: https://developers.cloudflare.com/workers/platform/pricing/
  - éditeur: Cloudflare
  - date_pub: 2026-12-03
  - consulté: 2026-12-06
  - confiance: haute
  - classe: pricing
  - appui: tableaux D1 et KV de la page.

### Q3 — Tailles de sauvegarde

- **C15.** Les cartouches N64 utilisent quatre types de sauvegarde : EEPROM 4 Kbit (512 octets), EEPROM 16 Kbit (2 048 octets), SRAM 256 Kbit (32 Kio) et FlashRAM 1 Mbit (128 Kio). Une SRAM 768 Kbit en banques (96 Kio) n'équipe qu'une seule cartouche sous licence, Dezaemon 3D, et aucune cartouche sous licence n'utilise les variantes SRAM 1 Mbit. Une même cartouche ne peut pas combiner SRAM et FlashRAM. Les extraits de n64brew donnent les mêmes tailles (FlashRAM « 1 Mebibit (= 128 kibibyte) »).
  - source: https://github.com/meeq/SaveTest-N64 (README lu via gh)
  - éditeur: Christopher Bonhage (meeq), ROM de test homebrew
  - date_pub: 2023-05 (dernier push le 2023-05-07)
  - consulté: 2026-12-06
  - confiance: moyenne (source technique non officielle ; faits matériels stables, corroborés par un extrait de n64brew)
  - classe: pattern
  - appui: « EEPROM 4Kbit (512 bytes) … FlashRAM 1Mbit (128 KiB) … SRAM 256Kbit (32 KiB) ».

- **C16.** Le Controller Pak N64 offre 32 768 octets (256 Kbit), soit autant qu'une cartouche à SRAM.
  - source: extrait de recherche (requête « N64 save types EEPROM SRAM FlashRAM sizes ») ; page d'origine non identifiée entre https://n64brew.dev/wiki/Flash et https://en.wikipedia.org/wiki/Nintendo_64_Game_Pak
  - éditeur: non identifié
  - date_pub: non visible (extrait de recherche)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: « Cartridges with SRAM have the same storage capacity as the Controller Pak (32,768 bytes) ».

- **C17.** Une carte mémoire PlayStation stocke 128 Ko et une carte mémoire PlayStation 2 officielle 8 Mo, soit 64 fois plus. Des cartes non officielles de 64 Mo et 128 Mo sont aussi vendues.
  - source: extrait de recherche ; légende Wikipédia citée https://wikipedia.com/wiki/Portal:Video_games/Picture/61, plus des fiches de revendeurs
  - éditeur: Wikipédia (via le résumé du moteur)
  - date_pub: non visible (extrait de recherche)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: pattern
  - appui: « the PlayStation cards can store 128 KB of data, while the PlayStation 2 cards can store 8MB ».

### Q4 — Pile client

- **C18.** Grout (rommapp/grout) est écrit en Go (≈ 97,6 % des octets de code) sous licence MIT. Le dépôt a 260 étoiles ; il a été créé le 2025-11-15 et son dernier push date du 2026-12-04. La release v5.4.1.0 du 2026-10-28 contient 17 assets, un paquet par CFW ou OS : Allium, Anbernic, ArkOS, Batocera (amd64, arm64 et x86), Knulli, Koriki, Leaf, MinUI, Onion, ROCKNIX, Trimui, muOS (.muxapp), un .pak.zip et spruce. La plupart des paquets pèsent 24,8 à 24,9 Mo (24 823 698 à 24 864 033 octets). Onion, Allium et Koriki pèsent ≈ 36,5 Mo, MinUI 61,4 Mo et spruce 62,2 Mo. Un asset nu nommé « grout » pèse 48,4 Mo (48 375 224 octets) ; son contenu n'a pas été inspecté.
  - source: https://github.com/rommapp/grout (API GitHub : repos, languages, releases)
  - éditeur: projet RomM (rommapp)
  - date_pub: 2026-10-28 (release v5.4.1.0)
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: sortie de `gh api repos/rommapp/grout/releases/latest` (noms et tailles des assets).

- **C19.** Grout a publié 6 releases entre le 2026-09-28 (v5.3.1.1) et le 2026-10-28 (v5.4.1.0), soit environ une par semaine. Le nombre d'assets est passé de 16 à 17 avec la v5.4.0.0 (2026-10-18) : le projet est actif et ajoute des CFW cibles.
  - source: https://github.com/rommapp/grout/releases
  - éditeur: projet RomM (rommapp)
  - date_pub: 2026-09-28 à 2026-10-28
  - consulté: 2026-12-06
  - confiance: haute
  - classe: ecosystem
  - appui: `published_at` et nombre d'assets des 6 dernières releases.

- **C20.** Tauri 2 cible cinq plateformes : Linux, macOS, Windows, Android et iOS. Il faut au minimum macOS 10.15 ou Windows 7, et le développement iOS exige Xcode sur macOS. Aucun extrait ne confirme explicitement le support de Linux ARM64.
  - source: extrait de recherche limité à v2.tauri.app ; pages citées https://v2.tauri.app/ et https://v2.tauri.app/start/prerequisites/
  - éditeur: Tauri (via le résumé du moteur)
  - date_pub: non visible (extrait de recherche)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: « The currently available platforms are linux, windows, macos, android, and ios. »

- **C21.** D'après la documentation Flutter, la taille d'une application minimale en release vient surtout du moteur et du framework. Le moteur ajoute quelques mégaoctets compressés, selon la plateforme et l'architecture. Un app bundle Android contient le code Dart et le runtime pour armeabi-v7a, arm64-v8a et x86-64, et la documentation recommande de produire des APK séparés par ABI. Aucun chiffre précis n'a été obtenu.
  - source: extrait de recherche limité à docs.flutter.dev ; page citée https://docs.flutter.dev/perf/app-size
  - éditeur: Flutter (via le résumé du moteur)
  - date_pub: non visible (extrait de recherche)
  - consulté: 2026-12-06
  - confiance: basse
  - classe: compat
  - appui: paraphrase du résumé : le moteur ajoute « a few megabytes » compressés, variable selon la plateforme.

## Tableau récapitulatif

### 1. Postes de coût du stockage objet

| Poste de coût | R2 (Standard) | B2 | S3 Standard | Option UE : Hetzner |
|---|---|---|---|---|
| Stockage | 0,015 $/Go-mois (C1) | 6,95 $/To depuis le 2026-05-01 (C6) ; la page des transactions affiche encore 0,005 $/Go, chiffre périmé (C7) | ≈ 0,023 $/Go-mois (C9, basse) | 6,49 €/mois HT avec 1 To inclus, puis 0,0087 €/To-h (C10) |
| Free tier / inclus | 10 Go-mois, 1 M Class A, 10 M Class B (C1) | 10 Go (C7, basse, non confirmé) | jusqu'à 200 $ de crédits pour les nouveaux clients depuis le 2025-07-15 ; 100 Go/mois de sortie (C8) | pas de free tier ; 1 To de stockage et 1 To de trafic dans la base (C10) |
| Écriture (PUT) | Class A, 4,50 $/M (C1, C2) | gratuit (C5, C6) | ≈ 0,005 $/1 000 (C9, basse) | gratuit (C10) |
| LIST | Class A, 4,50 $/M ; ListObjects nommé, V2 non nommé (C2) | gratuit, Class C (C5, C6) | ≈ 0,005 $/1 000 (C9, basse) | appels API gratuits, LIST non nommé (C10) |
| GET / HEAD | Class B, 0,36 $/M (C2) | gratuit, Class B (C5, C6) | ≈ 0,0004 $/1 000 (C9, basse) | gratuit (C10) |
| DELETE | gratuit (C2) | gratuit (C5, C6) | non trouvé | gratuit (C10) |
| Notifications d'événements | non trouvé | Class D : 2 500/jour gratuites, puis 0,004 $/10 000 (C4) | non trouvé | non trouvé |
| Sortie (egress) | gratuite (C3) | gratuite jusqu'à 3× le stockage moyen, puis 0,01 $/Go (C7) | 100 Go/mois gratuits ; prix au Go non trouvé (C8) | 1 To inclus, puis « 1 €/To » au libellé ambigu (C10) |
| Minimum facturé par objet | non trouvé en Standard ; 30 jours en Infrequent Access (C1) | pas de durée minimale (C6) ; taille minimale non trouvée | non trouvé | 64 Ko (C11) |
| Sondage toutes les 5 min (8 640 req/appareil/mois, calculé) | LIST ≈ 0,039 $ ; HEAD d'un manifeste ≈ 0,0031 $ (C2) | 0 $ (C5, C6) | LIST ≈ 0,043 $ ; GET ≈ 0,0035 $ (C9, basse) | 0 $ en requêtes, mais base fixe de 6,49 €/mois (C10) |
| API de métadonnées en frontal (Cloudflare Workers, utilisable devant n'importe quel stockage) | ≈ 0,0026 $/appareil/mois au-delà des 10 M de requêtes incluses, minimum 5 $/mois (C12) ; DO à 0,15 $/M de requêtes, WebSocket 20:1, pas de durée facturée si éligible à l'hibernation (C13) ; D1 et KV (C14) | idem | idem | idem |

### 2. Tailles de sauvegarde

| Système | Taille typique de sauvegarde en jeu | Taille typique de save state |
|---|---|---|
| NES / SNES / GB / GBA | non trouvé | non trouvé |
| NDS | non trouvé | non trouvé |
| N64 | 512 o (EEPROM 4 Kbit), 2 Kio (EEPROM 16 Kbit), 32 Kio (SRAM 256 Kbit), 128 Kio (FlashRAM 1 Mbit) ; 96 Kio pour un seul jeu (C15) ; Controller Pak 32 768 o (C16, basse) | non trouvé |
| PS1 | carte mémoire de 128 Ko (C17, basse) | non trouvé |
| PS2 | carte mémoire de 8 Mo (C17, basse) | non trouvé |
| PSP | non trouvé | non trouvé |
| 3DS | non trouvé | non trouvé |
| Switch | non trouvé | non trouvé |
| PS3 | non trouvé | non trouvé |

## Pistes à suivre
- R2 : confirmer la classe de facturation de ListObjectsV2, que la page de prix ne nomme pas. La doc de compatibilité S3 de R2 est un bon point de départ.
- R2 : chiffrer les notifications d'événements (R2 event notifications → Queues → Worker) comme alternative au sondage.
- Conception par manifeste : sur R2, un HEAD ou GET conditionnel sur un objet manifeste par utilisateur (Class B) coûte 12,5 fois moins qu'un LIST (Class A). Reste à valider côté conception : ETag, If-None-Match, cohérence.
- B2 : relire la page tarifaire principale (backblaze.com/cloud-storage/pricing) pour confirmer 6,95 $/To-mois, la franchise de 10 Go et le dépassement de sortie à 0,01 $/Go, puisque la page des transactions est en partie périmée.
- B2 : chiffrer les Event Notifications (Class D) comme mécanisme de push, par exemple un webhook vers un Worker.
- B2 : lire les « standard platform usage rules » citées par le billet pour savoir si un sondage intensif gratuit est encadré.
- Durable Objects : vérifier le coût de l'ouverture d'une connexion WebSocket et des messages sortants. Il faut ces chiffres pour comparer un push par DO-par-utilisateur en hibernation à un sondage via Worker.
- AWS S3 : obtenir les tableaux officiels (Price List API ou JSON de prix) pour sortir C9 de la confiance basse, et trouver le prix de sortie au Go.
- Hetzner : clarifier l'unité du dépassement de trafic, vérifier si LIST est gratuit et si le prix de base a changé récemment. Évaluer Scaleway comme seconde option UE.
- Tailles de sauvegarde à chercher : GBATEK (types GBA et NDS), Pan Docs (RAM des cartouches GB), snes.nesdev.org (SRAM SNES). Pour PSP, 3DS, Switch et PS3, passer par les données d'émulateurs ou des communautés ; la variance par jeu est forte.
- Tailles de save states : chercher émulateur par émulateur (cores RetroArch, DuckStation, PCSX2, PPSSPP).
- Pile client : tailles des assets d'Argosy (rommapp/argosy-launcher) et de Syncthing linux-arm64/arm via gh ; chiffre officiel de taille minimale Flutter (FAQ « How big is the Flutter engine? ») ; support de Linux ARM64 par Tauri 2 ; taille de référence d'Electron.
- Grout : expliquer l'écart entre l'asset nu « grout » (48 Mo) et les zips de ≈ 25 Mo. Regarder go.mod via gh pour voir si le projet dépend de cgo (SDL par exemple), ce qui compte pour la portabilité CFW et pour un démon headless léger.
- Q5 non traitée : règles des dossiers d'application et de l'approbation en production chez Dropbox ; approot de Microsoft Graph sur comptes personnels et professionnels.

## Cherché sans trouver
- Le classement explicite de ListObjectsV2 sur la page de tarification R2.
- Une date de mise à jour sur la page des transactions B2. Elle ne porte que « © 2024 » et affiche un prix de stockage (0,005 $/Go) incompatible avec le billet du 2026-03-17.
- L'expression « Class D » dans le billet Backblaze, qui ne cite que les Event Notifications comme exception payante.
- Le prix de dépassement de sortie B2 dans le billet ; il ne figure que sur la page des transactions.
- Les tableaux de prix S3 Standard sur la page officielle, chargés dynamiquement, ainsi que le prix de sortie S3 au Go.
- Chez Hetzner : une unité claire pour le dépassement de trafic, une mention explicite de la gratuité des LIST et une éventuelle limite de débit de requêtes.
- Les tailles de sauvegarde GB, GBA, NES, SNES, NDS, PSP, 3DS, Switch et PS3, ainsi que toutes les tailles de save state : budget insuffisant.
- Un chiffre concret de taille minimale pour une application Flutter : l'extrait ne parle que de « quelques mégaoctets ».
- Un énoncé explicite du support de Linux ARM64 par Tauri 2.
- Argosy, Syncthing et Electron : non interrogés, le budget de sources étant épuisé (8/8).
