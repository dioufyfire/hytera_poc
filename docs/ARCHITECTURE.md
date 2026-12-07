# Plateforme PoC TENEZIS — Architecture

> Statut : **proposition v0.1** (à valider). Aucune ligne de code serveur n'est écrite tant que les questions de la section 11 ne sont pas tranchées.

## 1. Objectif

Offrir un service **Push-to-Talk over Cellular (PoC)** auto-hébergé, vendu par TENEZIS à des organisations clientes, utilisable avec les radios PoC Android en stock (Hytera PNC360S en premier) et toute radio PoC Android compatible.

Fonctions de base :

| Domaine | Fonction |
|---|---|
| Voix | Appels de groupe (half-duplex, « qui parle » unique), appels privés 1-à-1 |
| Données | Messagerie texte (groupe et privé), accusés de réception |
| Localisation | Remontée GPS périodique, carte temps réel, historique de trajets |
| Sécurité | Alarme SOS (touche d'urgence), acquittement par un superviseur |
| Administration org. | Historique des appels (avec réécoute), activation/désactivation des radios, carte GPS |
| Administration TENEZIS | Création/activation des organisations, attribution des radios, durée de validité (abonnement), fonctionnalités activées |

Hypothèse de simplification retenue : **une instance serveur = une organisation**.

## 2. Vue d'ensemble

```
                         ┌────────────────────────────────────┐
                         │  Console TENEZIS (super-admin)     │
                         │  tenezis-admin : API + SPA + PgSQL │
                         │  - organisations, radios, abonnts  │
                         │  - émet des LICENCES signées       │
                         └───────────────┬────────────────────┘
                                         │ HTTPS (licence signée Ed25519,
                                         │ inventaire radios, métriques)
          ┌──────────────────────────────┼──────────────────────────────┐
          │ Instance Organisation A      │        Instance Organisation B │
          │ (VPS / conteneurs)           ▼                         ...    │
          │  ┌───────────┐   ┌──────────────────────────────┐            │
          │  │  Caddy    │──▶│ ptt-server (binaire Go)      │            │
          │  │ TLS auto  │   │ - API REST + WebSocket       │            │
          │  └───────────┘   │ - relais voix UDP (Opus)     │            │
          │       ▲          │ - contrôle de parole (floor) │            │
          │       │          │ - messagerie, GPS, alarmes   │            │
          │       │          │ - enregistrement des appels  │            │
          │       │          │ - sert la console web org.   │            │
          │       │          └───────┬───────────┬──────────┘            │
          │       │                  │           │                       │
          │       │           PostgreSQL     Disque/MinIO                │
          │       │          (métier, GPS)  (enregistrements .ogg)       │
          └───────┼──────────────────────────────────────────────────────┘
                  │ WSS (contrôle) + UDP (voix, repli sur WSS)
      ┌───────────┴───────────┐            ┌──────────────────────┐
      │ Radios PoC Android    │            │ Navigateur superviseur│
      │ app « TENEZIS PTT »   │            │ console web org.      │
      └───────────────────────┘            └──────────────────────┘
```

## 3. Choix du protocole voix : pourquoi un serveur sur mesure léger

| Option | Avantages | Inconvénients pour notre cas | Verdict |
|---|---|---|---|
| **3GPP MCPTT** | Standard officiel | Exige IMS/SIP complexe, aucun client open source mûr pour ces radios | ❌ trop lourd |
| **SIP + Asterisk/FreeSWITCH** | Mature, open source | Pensé pour le full-duplex ; contrôle de parole (BFCP) quasi absent côté clients ; latence d'établissement | ❌ |
| **Mumble (murmur)** | Open source (BSD), Opus, faible latence, canaux = groupes | Pas de contrôle de parole natif, pas de GPS/SOS/historique ; clients Android (Mumla/Humla) en **GPL v3** ; on devrait de toute façon construire tout le plan de contrôle autour | ⚠️ utile pour un prototype jetable, pas comme socle |
| **WebRTC (LiveKit, mediasoup)** | Excellent pour le navigateur | Pile native lourde pour une radio 1 Go RAM sous Android 7 ; ICE/DTLS superflus pour du half-duplex relayé | ⚠️ à réserver au **poste dispatcher web** (phase 4) |
| **Serveur sur mesure (recommandé)** | Contrôle de parole, priorités, SOS, enregistrement par prise de parole, licences : tout est natif ; très faible conso data/batterie | Plus de code à écrire et à maintenir | ✅ |

Le PoC half-duplex est simple sur le plan média : **un seul flux actif par groupe**, que le serveur relaie à N auditeurs. Pas de mixage, pas de transcodage. C'est ce qui rend un serveur maison raisonnable.

### 3.1 Plan de contrôle — WebSocket TLS
- Une connexion **WSS persistante** par radio (les radios n'ont généralement pas de Google Play Services : pas de FCM, donc la connexion persistante sert aussi de canal de notification).
- Messages en **Protobuf** (compact sur réseau cellulaire ; JSON accepté en debug).
- Heartbeat 30 s (ajustable) ; reprise de session rapide après changement de cellule ou bascule Wi-Fi/4G.

Exemples de messages : `Auth`, `Presence`, `JoinGroup`, `FloorRequest` / `FloorGranted` / `FloorDenied` / `FloorReleased` / `FloorTaken(by)`, `PrivateCallInvite`, `TextMessage` / `Ack`, `GpsReport` (lot), `SosRaise` / `SosAck`, `DeviceDisabled`, `ConfigUpdate`.

### 3.2 Plan média — UDP + Opus
- **Codec Opus**, mono, 16 kHz (wideband), **12–16 kbit/s** par défaut (paramétrable de 6 à 24 kbit/s selon la couverture). Résistant aux pertes (FEC intégré), libre de droits.
- Trames de 20 ms regroupées par **3 par paquet (60 ms)** : divise par 3 le surcoût IP/UDP sur cellulaire, latence ajoutée acceptable pour du PTT.
- En-tête minimal : `session_id | stream_id | seq | timestamp`, charge utile chiffrée **AES-128-GCM** avec une clé de session négociée via le WSS.
- **Repli sur WSS** (trames binaires) quand l'UDP est bloqué par l'opérateur/le NAT.
- Tampon de gigue côté client : 60–120 ms adaptatif.
- Objectif de latence bouche-oreille : **< 400 ms** sur 4G, temps d'obtention de la parole **< 300 ms**.

Débit indicatif : 16 kbit/s × nombre d'auditeurs actifs. 200 radios écoutant un même groupe ≈ 3,2 Mbit/s sortants : un petit VPS suffit.

### 3.3 Contrôle de parole (floor control)
- Un seul orateur par groupe, arbitré **par le serveur**.
- Priorités : `SOS` > `dispatcher` > `utilisateur prioritaire` > `utilisateur`. Une priorité supérieure **préempte** la parole.
- Durée maximale de prise de parole configurable (ex. 60 s), tonalités de début/fin/refus.
- Appel privé : même mécanisme sur un « groupe éphémère » de 2 membres (half-duplex, réponse automatique comme sur les radios PoC classiques ; full-duplex en option plus tard).

## 4. Serveur d'organisation (`ptt-server`)

**Langage recommandé : Go** — un seul binaire statique, excellente gestion de milliers de connexions concurrentes et de l'UDP, faible mémoire, déploiement trivial. (Alternative si l'équipe préfère : Kotlin/Ktor, qui permettrait de partager du code avec l'app Android.)

Modules :
- `auth` — authentification des radios (jeton d'appareil lié au numéro de série/IMEI) et des admins (mot de passe + 2FA plus tard).
- `licence` — vérifie la licence signée par TENEZIS (expiration, nombre max de radios, liste des radios autorisées, fonctionnalités). Période de grâce hors-ligne (ex. 7 jours) si la console TENEZIS est injoignable.
- `session` — WebSocket, présence, routage des messages.
- `media` — relais UDP, floor control, enregistrement.
- `messaging` — stockage et distribution différée (store-and-forward) des messages texte.
- `location` — ingestion GPS, diffusion temps réel vers la console.
- `alarm` — cycle de vie SOS : levée → notification console + membres du groupe → ouverture micro automatique optionnelle (10 s) → acquittement → clôture.
- `history` — journal des appels : chaque prise de parole est enregistrée en un fichier **Ogg/Opus** (aucun transcodage nécessaire), avec orateur, groupe, début, durée.
- `api` — REST pour la console web, WebSocket pour les mises à jour temps réel.

### 4.1 Modèle de données (simplifié)

```
devices(id, serial, imei, model, label, user_name, status[active|disabled], priority, last_seen, app_version)
groups(id, name, is_default)
group_members(group_id, device_id)
admins(id, email, password_hash, role[org_admin|supervisor|viewer])
talk_bursts(id, group_id | peer_device_id, device_id, started_at, duration_ms, recording_path)
messages(id, from_device, to_group | to_device, body, created_at, delivered_at, read_at)
positions(device_id, ts, lat, lon, accuracy, speed, battery)     -- table partitionnée par mois
alarms(id, device_id, type[sos], raised_at, lat, lon, acked_by, acked_at, closed_at)
audit_log(id, actor, action, target, ts)
licence(raw_token, expires_at, features jsonb, max_devices)
```

### 4.2 Console web de l'organisation
SPA **React + Vite + TypeScript**, carte **Leaflet + OpenStreetMap** (aucun coût de licence de carte), servie par `ptt-server`.

Écrans MVP : tableau de bord (radios en ligne, alarmes actives) · radios (activer/désactiver, renommer, affecter aux groupes) · groupes · historique des appels (filtre, réécoute) · messages · carte temps réel + trajet d'une radio · alarmes (son + pop-up, acquittement).

## 5. Console TENEZIS (`tenezis-admin`)

Service séparé (Go + React + PostgreSQL), hébergé chez TENEZIS.

- **Organisations** : création, coordonnées, état (essai/actif/suspendu/expiré), URL de l'instance.
- **Abonnements** : formule, date de début/fin, nombre de radios, fonctionnalités activées (`group_call`, `private_call`, `messaging`, `gps`, `sos`, `recording`, `dispatcher`…).
- **Radios** : inventaire du stock (n° de série, IMEI, modèle, SIM/ICCID), affectation à une organisation.
- **Licences** : génère un jeton signé **Ed25519** contenant `org_id`, `expires_at`, `max_devices`, `features`, `devices[]`. L'instance le récupère périodiquement (pull HTTPS) ; il peut aussi être collé manuellement (instance isolée).
- **Supervision** : état des instances (version, radios en ligne, dernière synchro).
- **Provisionnement** (phase 3+) : création automatisée d'une instance (script Ansible / Docker Compose sur un VPS, sous-domaine `org.ptt.<domaine>`).

Ce découpage permet de garder « une instance = une organisation » maintenant, tout en ouvrant la voie à une instance multi-organisations plus tard (le `org_id` est déjà présent partout).

## 6. Application Android « TENEZIS PTT »

**Contraintes des Hytera PNC360S** (fiche technique / manuel) : Android **7.0** (API 24), écran **1,77" 160×128 non tactile**, 1 Go RAM / 8 Go ROM, LTE + Wi-Fi 2,4 GHz + BT 4.2, GPS/Galileo/AGPS, batterie 4000 mAh, **touche PTT**, **touche d'urgence**, touche programmable, installation d'APK via **ADB** (`adb install -r app.apk`).

Choix :
- **Kotlin**, `minSdk 24`, aucune dépendance Google Play Services.
- **Service au premier plan** permanent (connexion WSS, audio, GPS), démarrage au boot, exclusion de l'optimisation batterie, éventuellement mode *launcher* (l'app remplace l'écran d'accueil, comme les apps PoC constructeur).
- **UI navigable au pavé directionnel** (pas de tactile) : liste de groupes, contacts, messages ; police lisible sur 160×128 ; retours sonores et LED plutôt que visuels.
- **Audio** : `AudioRecord`/`AudioTrack` en basse latence, **libopus via NDK** (le codec Opus de `MediaCodec` n'existe qu'à partir d'Android 10), annulation d'écho/suppression de bruit matérielles si disponibles.
- **Touches matérielles** : les radios PoC exposent la touche PTT soit comme un `KeyEvent` (code propriétaire), soit comme une **diffusion `Intent`** spécifique au constructeur (`...PTT_DOWN` / `...PTT_UP`). La couche `HardwareKeys` sera **configurable par modèle** (table de correspondance) et un mode « apprentissage » permettra de capturer le code d'une nouvelle radio. À valider dès la phase 0 avec `adb shell getevent -l` et `adb logcat` sur une PNC360S.
- **Conflit avec l'app PoC préinstallée** : l'app Hytera d'origine peut intercepter la touche PTT ; il faudra la désactiver (`adb shell pm disable-user ...`) si le firmware le permet.
- **Provisionnement** : script ADB (installation APK, permissions, APN de la SIM — cf. `tools/`, réglage de l'adresse serveur et enregistrement de la radio par n° de série). Mises à jour de l'app **OTA** depuis le serveur d'organisation (phase 4).
- **GPS** : intervalle piloté par le serveur (ex. 30 s en mouvement, 5 min à l'arrêt), positions mises en tampon hors couverture puis envoyées par lot.

## 7. Déploiement et exploitation

- **Docker Compose** par instance : `caddy` (TLS Let's Encrypt automatique), `ptt-server`, `postgres`. Port UDP voix exposé (ex. 50000/udp).
- Dimensionnement d'une instance jusqu'à ~300 radios : **2 vCPU / 4 Go RAM / 40 Go SSD** (Linux Debian/Ubuntu).
- Sauvegardes quotidiennes PostgreSQL + enregistrements (rétention configurable, ex. 90 jours).
- Observabilité : métriques Prometheus exposées (radios connectées, latence d'obtention de parole, pertes UDP), logs structurés.
- CI GitHub Actions : tests, build du binaire, image Docker, APK signé.

## 8. Sécurité

- TLS partout (WSS/HTTPS), voix chiffrée AES-GCM, clé par session.
- Radio inconnue ou désactivée → connexion refusée ; désactivation effective immédiatement (déconnexion forcée).
- Licence signée : une instance ne peut pas dépasser son abonnement même si le client a accès au serveur.
- Journal d'audit des actions d'administration.
- Données de localisation et enregistrements = données personnelles : rétention et accès à cadrer (RGPD / législation locale).

## 9. Organisation du dépôt (monorepo proposé)

```
hytera_poc/
├── docs/                 architecture, roadmap, protocole
├── proto/                définitions Protobuf partagées (serveur ↔ app)
├── server/               ptt-server (Go)
├── console-web/          console organisation (React)
├── tenezis-admin/        console TENEZIS (Go + React)
├── android/              app Kotlin
├── deploy/               docker-compose, Caddyfile, scripts Ansible
└── tools/                scripts ADB (installation, APN, provisionnement)
```

## 10. Feuille de route

Voir [ROADMAP.md](ROADMAP.md).

## 11. Questions ouvertes (à trancher avant de coder)

1. **Modèles exacts en stock** : uniquement PNC360S ou d'autres (PNC370, PNC380, PNC460, autres marques) ? Version Android de chacun et quantités.
2. **Accès ADB** : peut-on installer un APK et désactiver l'app PoC Hytera préinstallée sur vos unités ?
3. **Hébergement** : fournisseur et caractéristiques du serveur (OS, CPU/RAM, IP publique, ports UDP ouverts), nom de domaine disponible.
4. **Stack** : Go (serveur) + React (consoles) + Kotlin (Android) vous convient-il, ou avez-vous une préférence (Node.js, Java/Kotlin, PHP/Laravel…) ?
5. **Taille** : nombre de radios par organisation et nombre d'organisations visés la 1re année.
6. **Enregistrement des appels** : souhaité dès le MVP ? Durée de conservation ?
7. **Poste dispatcher** : faut-il pouvoir parler depuis la console web (PTT navigateur) ?
8. **SIM / opérateur** : APN privé ? L'UDP sortant est-il autorisé ?
9. **Langues** de l'interface (français seul, français + anglais…).
