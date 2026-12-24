# Protocole v1 entre radios et serveur

Référence dans le code : `server/internal/proto` et, pour l'app, `VoiceProtocol.kt`. Des tests vérifient des deux côtés les mêmes paquets chiffrés.

Une radio garde une WebSocket sécurisée (`wss://hôte/v1/radio`) pour le contrôle. La voix passe en UDP chiffré, ou par la WebSocket si l'UDP est bloqué.

## Contrôle

Messages JSON, en texte. JSON remplace le Protobuf prévu au départ : ces messages sont petits et rares, et JSON se lit et se modifie sans outil. La voix, elle, est en binaire.

### Connexion

1. La radio envoie, dans les 5 secondes : `{"type":"auth","device":"NUMERO","token":"JETON","version":74,"version_name":"0.1.74"}`. `version` est le numéro de version Android de l'app (versionCode) ; une app plus ancienne ne l'envoie pas.
2. Le serveur répond `welcome` avec `session`, `label` (nom de la radio dans la console), `voice_key` (clé AES-128 en base64), `udp_port`, `groups`, `locate`, `texts` (réponses rapides proposées sur la radio), `lone_worker` (minutes entre deux appuis demandés au travailleur isolé, absent sinon) et `update` si une version plus récente de l'app est publiée pour elle, ou `error` avec le code `auth` puis ferme.

Une seule connexion par radio : la nouvelle remplace l'ancienne, qui reçoit `error` / `replaced`.

`welcome` contient aussi `keepalive` : la radio envoie `keepalive` toutes les `keepalive` secondes (60), et le serveur répond `keepalive`. Sans réponse en 10 secondes, la radio se reconnecte. Le serveur ne pingue pas les radios, pour ne pas réveiller leur 4G en plus de leurs propres envois : une radio dont il n'a aucune nouvelle (message, voix, hello UDP ou ping WebSocket) pendant 3 minutes est déconnectée. Les apps jusqu'à 0.1.95 envoient un ping WebSocket toutes les 20 secondes, ce qui suffit. Les consoles reçoivent toujours un ping toutes les 30 secondes.

Au repos, une radio n'envoie pas de hello UDP : le serveur lui envoie donc la voix par la WebSocket jusqu'à son prochain hello. La radio en envoie un dès `floor_taken`, `call_started` ou un appui sur le PTT, puis toutes les 8 secondes pendant la conversation et les 2 minutes qui suivent. La position et la batterie partent avec le `keepalive` suivant, sauf en SOS.

Quand un administrateur modifie une radio ou ses groupes, le serveur envoie `error` / `updated` puis ferme : la radio se reconnecte et reçoit ses nouveaux réglages. Une radio désactivée, supprimée ou dont le jeton est renouvelé reçoit `error` / `auth`.

### Radio vers serveur

| Type | Champs | Effet |
|---|---|---|
| `join` | `group` | rejoint un groupe et quitte le précédent |
| `floor_request` | | demande la parole dans le groupe courant |
| `floor_release` | | rend la parole |
| `missed` | `group`, `talk` ou `offline` | après une reconnexion : demande ce qui a été dit dans le groupe après la prise de parole `talk`, la dernière entendue en entier ; sans `talk`, pendant les `offline` dernières secondes passées sans réseau (plus 30 s de marge) |
| `contacts` | | demande qui peut être appelé |
| `call` | `session` | appelle une personne de la liste `contacts` |
| `call_end` | | raccroche |
| `sos` | `key`, `reason` éventuel | déclenche une alerte SOS ; `reason` vaut `lone_worker` quand le travailleur isolé n'a pas répondu |
| `text` | `key`, `text` | envoie un message écrit |
| `text_received`, `text_read` | `text.id` | signale qu'un message est arrivé, puis lu |
| `position` | `position` | dernière position, seulement si le dernier `welcome` ou `locate` avait `locate` à vrai |
| `scan` | `scan` | Wi-Fi et antennes captés quand le GPS échoue, seulement si le dernier `welcome` ou `locate` avait `nearby` à vrai |
| `duty` | `off` | l'agent se met hors service (`off` à vrai) ou reprend le service ; envoyé au changement et après `welcome` si la radio est hors service |
| `battery` | `battery` | niveau de la batterie : `level` en pourcentage et `charging` ; envoyé à la connexion, puis avec le `keepalive` qui suit un changement |
| `keepalive` | | signe de vie, toutes les `keepalive` secondes de `welcome` ; le serveur répond `keepalive` |
| `update_status` | `update_status` | avancement d'une mise à jour : `state` vaut `download`, `install`, `confirm` (Android attend une confirmation sur la radio) ou `failed`, avec `reason` |

### Serveur vers radio

| Type | Champs | Sens |
|---|---|---|
| `joined` | `group`, `speaker` éventuel | groupe rejoint |
| `presence` | `group`, `online` | radios présentes, à chaque changement |
| `floor_granted` | `group` | vous avez la parole |
| `floor_denied` | `group`, `speaker` | parole refusée, quelqu'un parle |
| `floor_revoked` | `group`, `reason` | parole retirée : `priority` ou `timeout` |
| `floor_taken` | `group`, `speaker`, `all`, `talk` | quelqu'un prend la parole ; `all` à vrai pour une annonce générale de la console ; `talk` numérote la prise de parole |
| `floor_idle` | `group`, `talk`, `frames` | la parole est libre ; `frames` : trames relayées pendant la prise de parole `talk` |
| `missed` | `group`, `missed` | réponse à `missed` : au plus 5 prises de parole de moins de 10 minutes, de la plus ancienne à la plus récente, chacune avec `talk`, `label`, `age` (secondes), `ms` (durée) et `audio` (enregistrée) |
| `contacts` | `contacts` | personnes connectées que vous pouvez appeler : `session` et `label`. La console vient en tête, une seule fois ; absente (aucun onglet de console ouvert), elle a la `session` 0 et son appel échoue (`offline`) |
| `call_started` | `group`, `speaker`, `caller` | appel privé ouvert avec `speaker` ; `caller` vaut vrai si vous appelez |
| `call_ended` | `reason` | appel fini : `ended` ou `idle` ; `joined` suit si vous aviez un groupe |
| `call_failed` | `reason` | appel impossible : `busy` ou `offline` |
| `text` | `text` | message écrit pour vous |
| `text_sent` | `key` | votre message est enregistré |
| `text_failed` | `key` | message refusé, ne pas le renvoyer |
| `sos` | `alarm` | une autre radio est en détresse |
| `sos_received` | `alarm`, `key` | le serveur a enregistré votre SOS |
| `sos_cleared` | `alarm`, `by`, `key` pour la radio en détresse | un responsable a pris l'alerte en charge |
| `update` | `update` | nouvelle version de l'app à installer : `version`, `name`, `size` et `sha256` ; envoyé à la publication |
| `locate` | `locate`, `nearby` | la localisation reprend (`locate` à vrai) ou s'arrête : hors service, hors des heures de service, début ou fin d'un SOS |
| `error` | `code` | `auth`, `group`, `bad_message`, `replaced`, `updated` |

### Règles de parole

- Une seule personne parle par groupe.
- Une priorité strictement supérieure prend la parole à l'orateur en cours.
- La parole est retirée après 60 secondes, ou après 3 secondes sans voix.
- `floor_idle` peut arriver avant les derniers paquets voix : la radio finit de jouer sa réserve.

## Mise à jour de l'app

La radio télécharge la version proposée par `GET /v1/app?version=N`, avec les en-têtes `X-Device: NUMERO` et `Authorization: Bearer JETON`. Le serveur accepte `Range` pour reprendre un téléchargement coupé, et répond 404 si cette version n'est plus publiée pour la radio. La radio vérifie la taille et l'empreinte SHA-256, puis installe quand personne ne parle, sans appel ni SOS. Android refuse un APK signé par une autre clé que l'app installée.

L'installation se fait sans confirmation quand l'app est propriétaire de l'appareil, réglé une fois par USB. Une fois installée, l'app redémarre et se reconnecte avec sa nouvelle `version`.

## Appel privé

- Un appel s'ouvre tout de suite, sans décrocher. `call_started` donne dans `group` un canal réservé aux deux personnes, de numéro 32768 ou plus. On y parle avec les mêmes messages et les mêmes règles que dans un groupe. La personne appelée entend une sonnerie toutes les 5 secondes jusqu'à ce qu'elle prenne la parole.
- Une radio peut appeler celles qui ont un groupe en commun avec elle, et la console quand elle écoute un de ses groupes. La console peut appeler toutes les radios.
- L'appel est refusé si l'une des deux est déjà en appel, en SOS, ou si la personne appelée est en train de parler.
- Pendant l'appel, les deux n'entendent plus leur groupe, mais reçoivent toujours les alertes SOS.
- L'appel finit quand l'un raccroche, change de groupe, se déconnecte ou déclenche un SOS, ou après 30 secondes sans parole. Chacun retrouve son groupe.

## Alerte SOS

- La radio choisit une `key` au hasard, l'enregistre, puis renvoie `sos` toutes les 3 secondes jusqu'à `sos_received`, et à chaque reconnexion jusqu'à `sos_cleared`. Le serveur ne crée qu'une alerte par `key`, et une seule alerte en cours par radio.
- `alarm` contient `id`, `label` (la radio en détresse) et `group`. Le serveur prévient toutes les radios autorisées dans ce groupe, même si elles en écoutent un autre, et celles qui se connectent plus tard tant que l'alerte est en cours.
- Tant que l'alerte est en cours, la radio en détresse passe avant toutes les priorités de parole.
- Seule la console met fin à une alerte. Les alertes sont enregistrées et survivent au redémarrage du serveur.

## Message écrit

- Reçu, `text` contient `id`, `label` (l'expéditeur), `group` (absent pour un message privé), `text` et `age`, le nombre de secondes depuis l'envoi.
- Envoyé, il contient `text` et soit `group`, soit `reply` : le numéro d'un message reçu, à l'expéditeur duquel on répond en privé. 200 caractères au plus.
- La radio choisit une `key` au hasard et renvoie le message jusqu'à `text_sent` ou `text_failed`. Le serveur ne garde qu'un message par `key`.
- À chaque connexion, le serveur renvoie les 20 derniers messages non lus de moins de 7 jours : la radio reconnaît à leur `id` ceux qu'elle a déjà.
- Le serveur garde les 500 derniers messages. La console les voit tous, même ceux envoyés entre deux radios.

## Messages manqués

Une coupure courte du réseau peut faire perdre la voix sans que personne le sache : le serveur l'envoie en UDP tant qu'il a reçu un paquet de la radio depuis moins de 40 secondes. Pour la retrouver, sans rien changer à la voix en direct :

- Le hub numérote chaque prise de parole. Les numéros partent de l'heure en millisecondes au démarrage du serveur, donc restent croissants après un redémarrage.
- La radio compte les trames reçues entre `floor_taken` et `floor_idle`. Moins de 70 % de `frames` : le message est manqué. Ces deux messages passent par la WebSocket, donc arrivent même en retard.
- Après une reconnexion, une fois son groupe rejoint, la radio envoie `missed` avec le dernier message entendu en entier, gardé même après un redémarrage, et la durée passée sans réseau. Si elle n'a encore rien entendu en entier, le serveur se sert de cette durée. Le serveur répond avec ce qui a suivi, sauf ce que la radio a dit elle-même et les appels privés.
- La radio garde au plus 5 messages manqués, 10 minutes. OK les rejoue, du plus ancien au plus récent ; la voix vient de `GET /v1/talk?talk=NUMERO`, avec les mêmes en-têtes `X-Device` et `Authorization` que `/v1/app`. La réponse donne chaque paquet Opus précédé de sa longueur sur 2 octets (gros-boutiste). Un groupe non enregistré répond 404 : le message est seulement signalé.
- Une prise de parole en direct, ou le PTT, coupe le rejeu. Coupé par le direct, il reprend une seconde après sa fin.

## Position

`position` contient `lat` et `lon` en degrés, `accuracy` en mètres, `age`, le nombre de secondes depuis la mesure, et `speed` en km/h si la radio la connaît. L'heure affichée dans la console est calculée par le serveur, car l'horloge d'une radio peut être fausse.

La radio envoie sa position chaque minute, toutes les 10 secondes pendant son SOS, et à chaque reconnexion. Le serveur garde la dernière, et toutes dans le trajet de la radio pour la durée de conservation de l'historique. Quand un administrateur coupe le suivi d'une radio, sa dernière position est effacée et n'est plus demandée, même pendant un SOS.

Si `nearby` est à vrai, une radio dont le GPS n'a rien trouvé envoie `scan` avec le `keepalive` suivant, ou tout de suite pendant son SOS : `wifi`, 15 au plus, chacun avec `mac` et `dbm` ; `cells`, 7 au plus, l'antenne utilisée d'abord, chacune avec `radio` (`gsm`, `umts`, `lte`), `mcc`, `mnc`, `lac` (TAC en LTE), `cid` et `dbm` ; et `age` en secondes. Toutes les 15 minutes au plus, elle en envoie aussi un avec la `position` que son GPS vient de trouver : le serveur apprend ainsi où sont ces Wi-Fi. Le serveur ignore les adresses Wi-Fi tirées au hasard, celles des téléphones, et un Wi-Fi seul. La suite est dans API_CONSOLE.md.

Hors service, l'agent n'est plus localisé : la radio éteint son GPS et le serveur ignore ses positions et efface la dernière. Il en est de même en dehors des heures de service si l'organisation l'a choisi (`locate_on_duty` des alertes automatiques). Dans les deux cas, un SOS en cours est localisé : le serveur envoie `locate` à vrai, puis à faux une fois l'alerte prise en charge (au plus 30 secondes après).

## Voix

Trame de 60 ms d'Opus, entiers en gros-boutiste :

| Octets | Champ |
|---|---|
| 1 | nature : 0 = hello, 1 = voix |
| 2 | groupe |
| 4 | session de l'orateur, remplie par le serveur |
| 4 | numéro de trame, depuis 0 à chaque prise de parole |
| reste | Opus, 1000 octets au plus |

Sur la WebSocket, la trame est envoyée telle quelle en message binaire. En UDP, elle est chiffrée :

| Octets | Champ |
|---|---|
| 1 | version : 1 |
| 4 | session |
| 8 | compteur |
| reste | trame chiffrée en AES-128-GCM et son étiquette de 16 octets |

- Les 13 octets d'en-tête sont authentifiés (données associées).
- Nonce de 12 octets : sens (1 = vers le serveur, 2 = vers la radio), trois zéros, puis le compteur.
- Chaque côté incrémente son compteur, à partir de 1. Un compteur ne sert jamais deux fois.
- Un paquet déjà vu, ou en retard de 64 paquets ou plus, est refusé.

### Choix entre UDP et WebSocket

La radio envoie un hello UDP toutes les 500 ms jusqu'à la réponse du serveur, puis toutes les 15 secondes. Elle en envoie aussi toutes les 40 ms entre l'appui sur le PTT et la première trame de voix, pour que la 4G soit prête. Le serveur lui envoie la voix en UDP tant qu'il a reçu un paquet valide depuis moins de 40 secondes, sinon par la WebSocket. Il suit les changements d'adresse de la radio.
