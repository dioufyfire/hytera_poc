# API de la console

Utilisée par `console-web`. Code côté serveur : `server/internal/admin`.

Toutes les demandes et réponses sont en JSON. Une erreur répond `{"error":"texte à afficher"}`. Sans connexion, toutes les adresses sauf `login` et `logout` répondent 401. Un opérateur reçoit 403 pour celles marquées « admin ».

| Demande | Corps | Effet |
|---|---|---|
| `POST /api/login` | `user`, `password`, `code` facultatif | ouvre une connexion de 12 heures, gardée dans un cookie ; sans ouvrir, répond `{"second_factor":true}` si le mot de passe est bon et qu'il manque le `code` de la double authentification |
| `POST /api/logout` | | ferme la connexion |
| `POST /api/password` | `current`, `new` | change le mot de passe et ferme les autres connexions |
| `POST /api/second-factor/setup` | | prépare la double authentification du compte : clé `secret` et adresse `uri` du QR code |
| `POST /api/second-factor` | `password`, `code` | l'active, renvoie les codes de secours `recovery` et ferme les autres connexions du compte |
| `POST /api/second-factor/disable` | `password`, `code` | la désactive ; `code` peut être un code de secours |
| `POST /api/second-factor/later` | | ne plus la proposer à la connexion |
| `GET /api/state` | | groupes, radios et leur activité en direct, alertes SOS en cours |
| `GET /api/voice?group={id}` | | WebSocket : écoute un groupe et y parle, voir plus bas |
| `GET /api/voice?call={id}` | | WebSocket : appelle une radio en privé |
| `GET /api/voice?all=1` | | WebSocket : annonce générale, parle à toutes les radios à la fois |
| `GET /api/voice?desk=1` | | WebSocket : console ouverte, attend qu'une radio l'appelle |
| `PUT /api/console` | `label`, `priority`, `texts` | nom et priorité de parole de la console dans les groupes, réponses rapides des radios (admin) |
| `GET /api/messages` | | messages écrits, du plus ancien au plus récent |
| `POST /api/messages` | `text` et soit `group`, soit `to` | écrit à un groupe ou à une radio |
| `GET /api/history` | `?group=`, `device=`, `before=`, tous facultatifs | 50 prises de parole et appels privés, du plus récent au plus ancien |
| `GET /api/history/{id}/audio` | | enregistrement, en Ogg Opus |
| `GET /api/devices/{id}/track` | `?from=` et `to=`, au format `2026-12-15T08:00:00Z` | trajet de la radio : `lat`, `lon`, `accuracy`, `speed` éventuelle et `at`, dans l'ordre ; 7 jours au plus, allégé au-delà de 50 000 points |
| `PUT /api/recording` | `days`, `groups`, `private` | durée de conservation en jours, de l'historique comme des trajets, voix des groupes et des appels privés enregistrées ou non (admin) |
| `GET /api/events` | | reste ouvert (Server-Sent Events) et envoie un message à chaque changement d'alerte SOS (`data: alarm`) ou d'alerte automatique (`data: alert`) |
| `GET /api/alarms` | | alertes SOS, en cours et traitées, de la plus récente à la plus ancienne ; les 500 dernières sont gardées |
| `POST /api/alarms/{id}/ack` | | prend une alerte SOS en charge, au nom de l'administrateur connecté |
| `POST /api/alerts/{id}/seen` | | marque une alerte automatique comme vue ; elle reste affichée jusqu'à ce que sa cause cesse |
| `GET /api/report` | `?from=` et `to=`, jours au format `2026-12-15`, `group=` facultatif | rapport d'activité des radios du groupe, ou de toutes, du premier au dernier jour compris (92 jours au plus) : par radio `talks`, `talk_ms`, `calls`, `sos`, `alerts` et `meters` (chemin parcouru), puis la liste des SOS (`alarms`) et des alertes automatiques (`alerts`, avec `ended` et `seen_at`) ; les jours sont en temps universel |
| `POST /api/pois` | `name`, `lat`, `lon` | ajoute un point d'intérêt et le renvoie avec son `id` (admin) ; tous sont dans `state.pois` |
| `PUT /api/pois/{id}` | les mêmes champs | renomme ou déplace un point d'intérêt (admin) |
| `DELETE /api/pois/{id}` | | supprime un point d'intérêt (admin) |
| `POST /api/zones` | `name`, `kind`, `points`, `all`, `groups` | ajoute une zone et la renvoie avec son `id` (admin), voir plus bas |
| `PUT /api/zones/{id}` | les mêmes champs | remplace une zone (admin) |
| `DELETE /api/zones/{id}` | | supprime une zone et ses alertes (admin) |
| `PUT /api/rules` | `battery`, `offline`, `stop`, `speed`, `start`, `end`, `locate_on_duty` | seuils des alertes automatiques et heures de service (admin), voir plus bas |
| `GET /api/nearby` | | localisation sans GPS : `enabled`, `monthly`, `reserve`, `has_key` et `has_map_key` (les clés ne sont jamais renvoyées), et `status` : demandes du mois `use` par radio, Wi-Fi appris `places`, heure `last` et erreur `error` de la dernière demande (admin) |
| `PUT /api/nearby` | `enabled`, `key`, `map_key`, `monthly`, `reserve` | change ces réglages ; une clé vide garde la précédente (admin), voir « Localisation sans GPS » |
| `POST /api/devices` | `id`, `label`, `priority`, `groups`, `disabled`, `no_location`, `lone_worker`, `usage` | ajoute une radio et renvoie son `token` (admin) ; `usage` choisit son icône sur la carte : vide (agent), `car`, `moto`, `truck`, `bus`, `boat` ou `post` |
| `PUT /api/devices/{id}` | les mêmes champs, `id` ignoré | remplace les réglages d'une radio (admin) |
| `POST /api/devices/{id}/token` | | renvoie un nouveau `token`, l'ancien est refusé (admin) |
| `DELETE /api/devices/{id}` | | supprime la radio (admin) |
| `PUT /api/devices/{id}/holder` | `employee`, ou `place` : `name`, `client`, `contact`, `poi` | affecte la radio à un employé ou à un emplacement fixe ; corps `{}` : à personne (admin), voir « Employés et affectation » |
| `POST /api/employees` | `name`, `role`, `phone`, `number` | ajoute un employé et le renvoie avec son `id` (admin) ; seul `name` est obligatoire, `number` (matricule) est unique |
| `PUT /api/employees/{id}` | les mêmes champs | modifie un employé (admin) |
| `DELETE /api/employees/{id}` | | supprime un employé et libère sa radio (admin) |
| `POST /api/groups` | `name` | ajoute un groupe (admin) |
| `PUT /api/groups/{id}` | `name` | renomme un groupe (admin) |
| `DELETE /api/groups/{id}` | | supprime le groupe et le retire des radios (admin) |
| `GET /api/app` | | version de l'app publiée (`release`, null sans version) et, pour chaque radio connectée depuis le démarrage du serveur, sa version et l'état de sa mise à jour (admin) |
| `PUT /api/app` | APK brut, 100 Mo au plus ; `?devices=A,B` facultatif | publie une version pour toutes les radios ou seulement celles-ci (admin) |
| `DELETE /api/app` | | retire la version publiée ; les radios qui ne l'ont pas encore gardent la leur (admin) |
| `GET /api/brand` | | nom `name`, couleur `color` et version `logo` du logo (vide sans logo), lisible sans connexion |
| `GET /api/brand/logo` | `?v=` facultatif | image du logo, lisible sans connexion |
| `PUT /api/brand` | `name`, `color` | nom de la société et couleur au format `#rrggbb` (admin) |
| `PUT /api/brand/logo` | image PNG, JPEG ou WebP de 512 Ko au plus | remplace le logo (admin) |
| `DELETE /api/brand/logo` | | retire le logo (admin) |
| `GET /api/audit` | `?from=&to=` (RFC 3339), `user`, `q` facultatifs | journal des accès : `entries` (`at`, `user`, `action`, `target`, `addr`), de la plus récente à la plus ancienne, 500 au plus ; `more` à vrai s'il y en a d'autres (admin) |
| `GET /api/logs` | `?after=`, facultatif | 2000 dernières lignes du journal au plus, après la ligne `after` ; les 5000 dernières sont gardées en mémoire (admin) |
| `GET /api/stats` | `?days=`, ou `from=` et `to=` (jours compris, `2026-12-15`), et `group=` facultatif | données et communications des derniers jours ou de la période, par jour et par radio et groupe, voir plus bas (admin) |
| `GET /api/users` | | comptes de la console : `user`, `operator` et `second_factor` (admin) |
| `POST /api/users` | `user`, `operator` | ajoute un compte et renvoie son `password` (admin) |
| `PUT /api/users/{user}` | `operator` | change les droits, tout de suite (admin) |
| `POST /api/users/{user}/password` | | renvoie un nouveau `password` et déconnecte le compte (admin) |
| `DELETE /api/users/{user}/second-factor` | | retire la double authentification d'un autre compte, qui a perdu son téléphone (admin) |
| `DELETE /api/users/{user}` | | supprime le compte (admin) |

Personne ne peut changer ses propres droits ni supprimer son compte, et il reste toujours un administrateur. `operator` dans `state` donne les droits du compte connecté.

## Double authentification

Facultative, par compte, pour les administrateurs comme pour les opérateurs. Dans `state`, `second_factor` dit si elle est active, `ask_second_factor` si elle reste à proposer (une seule fois par compte) et `recovery_left` combien de codes de secours restent.

- Codes TOTP (RFC 6238 : SHA-1, 6 chiffres, 30 secondes), acceptés avec une période d'écart et une seule fois chacun. Le serveur et les téléphones doivent être à l'heure.
- 10 codes de secours à usage unique ; seules leurs empreintes sont gardées.
- 10 codes faux en 5 minutes bloquent les essais de code sur ce compte, quelle que soit l'adresse.
- Activer ou désactiver demande le mot de passe. La clé est gardée dans `ptt.json`, avec les comptes.
- Tout est noté dans le journal des accès : activation, arrêt, code refusé, code de secours utilisé.
- Téléphone et codes de secours perdus : un autre administrateur la retire dans « Comptes ». Sans autre administrateur, la commande `ptt-server admin` donne un nouveau mot de passe et la retire.

Dans `state`, une radio dont la position est connue porte `position` : `lat`, `lon`, `accuracy` en mètres et `at`. Une position qui ne vient pas du GPS porte `source` : `wifi` (Wi-Fi situés par nos radios) ou `google`. `seen` est la dernière heure où la radio captait toujours la même chose, donc n'avait pas bougé. Une position `google` porte aussi `backup`, la dernière position d'une autre source : c'est elle que montre la console quand la carte Google n'est pas affichée. `no_location` coupe le suivi de la radio et efface sa dernière position ; son trajet déjà enregistré reste jusqu'à la fin de la durée de conservation. `battery` donne de même `level` en pourcentage, `charging` et `at` ; ce niveau est oublié au redémarrage du serveur et revient quand la radio se reconnecte.

La console redemande `state` toutes les 2 secondes, et tout de suite après un message de `events`. Un changement s'applique tout de suite : les radios concernées sont coupées et se reconnectent avec leurs nouveaux réglages.

## Employés et affectation

`state.employees` donne les employés, visibles aussi par les opérateurs. Une radio de `state` porte `employee` (un `id`) ou `place`, ou aucun des deux. Un employé n'a qu'une radio : lui en donner une autre libère la première. Une affectation ne coupe pas la radio, et ne change ni le nom affiché sur les radios ni ses réglages : `PUT /api/devices/{id}` la garde.

Le serveur note qui a eu chaque radio et quand, dans `ptt.json`, pendant un an après la fin de l'affectation. L'historique (`from_holder`, `to_holder`), les messages (`from_holder`) et les SOS (`holder`) donnent ainsi l'employé ou le lieu du moment, pas celui d'aujourd'hui. Changer le nom d'un employé corrige ces lignes ; le supprimer les laisse.

## Alertes automatiques

Le serveur les vérifie toutes les 15 secondes et les met dans `state.alerts`. Une alerte finie est ajoutée à `alerts.jsonl`, à côté des réglages, pour les rapports. Dans `state.alerts`, chaque alerte porte : `id`, `device`, `label`, `kind`, `value`, `since`, puis `seen_by` et `seen_at` une fois vue. Une alerte disparaît d'elle-même quand sa cause cesse ; celles en cours ne sont pas gardées au redémarrage.

| `kind` | Cause | `value` |
|---|---|---|
| `battery` | radio en ligne, hors charge, au seuil `battery` ou en dessous | pourcentage |
| `offline` | radio vue en ligne depuis le démarrage du serveur, absente depuis `offline` minutes | minutes |
| `stop` | radio restée dans un rayon de 100 m pendant `stop` minutes, avec une position de moins de 5 minutes | minutes |
| `speed` | vitesse annoncée par la radio au seuil `speed` ou au-dessus | km/h |
| `zone_in` | radio en ligne dans une zone interdite ; `zone` donne son nom | 0 |
| `zone_out` | radio en ligne hors d'un site ; `zone` donne son nom | 0 |

Les zones sont dans `state.zones` : `id`, `name`, `kind` (`forbidden` pour une zone interdite, `site` pour un site), `points`, la liste des coins `[latitude, longitude]` (de 3 à 50), et les radios surveillées, toutes si `all` est vrai, sinon celles autorisées dans un des `groups`. Une zone n'est vérifiée qu'avec une position de moins de 5 minutes, précise à 100 m ; sinon ses alertes restent comme elles sont. Sans GPS, la règle est plus stricte : voir la localisation sans GPS. Supprimer un groupe le retire des zones, qui peuvent alors ne plus surveiller personne.

`state.rules` donne les réglages. Un seuil à 0 coupe l'alerte. `start` et `end` (format `07:30`) limitent les alertes aux heures de service, et passent minuit si `end` est avant `start` ; vides, les alertes sont actives à toute heure. Par défaut, batterie à 15 % et hors ligne après 15 minutes. `locate_on_duty` à vrai coupe aussi la localisation en dehors des heures de service, sauf pendant un SOS.

Une radio de `state` porte aussi `off_duty`, vrai quand l'agent s'est mis hors service sur sa radio, et `locating`, vrai quand elle est localisée en ce moment. Sans localisation, `position` est absente.

Le journal des accès garde un an, un fichier par mois dans `audit/` à côté des données : connexions, mots de passe refusés, déconnexions, écoutes d'enregistrements, écoutes de groupe en direct, appels et annonces de la console, trajets consultés, rapports, consultations du journal lui-même et toute modification de réglage. Les messages texte sont effacés, comme l'historique et les trajets, après la durée de conservation de `recording.days`.

`lone_worker` d'une radio est un nombre de minutes, de 5 à 480, ou 0 pour ne pas suivre son porteur. La radio demande un appui à ce rythme, et part en SOS avec `reason` à `lone_worker` sans réponse dans la minute. `reason` apparaît alors dans l'alerte SOS.

## Voix

`/api/voice` place la console dans un groupe comme une radio de plus. Les messages sont ceux de [PROTOCOLE.md](PROTOCOLE.md), sans `auth` ni `welcome` : le serveur envoie `joined` dès l'ouverture, la console envoie `floor_request` et `floor_release`. La voix passe dans des messages binaires, en trames de 60 ms d'Opus. Avec `call`, le serveur répond `call_started` ou `call_failed` ; la console ferme la connexion à la fin de l'appel. Avec `all`, la console ne rejoint aucun groupe : `floor_request` prend la parole dans chaque groupe à la fois, sauf ceux où parle une radio plus prioritaire, en SOS ou en appel privé, et `floor_granted` porte `all` à vrai. Avec `desk`, la console ne rejoint aucun groupe et attend `call_started` : une radio de n'importe quel groupe peut l'appeler depuis son menu Contacts, comme une console à l'écoute d'un groupe. L'appel va à une console libre, de préférence à l'écoute d'un groupe, puis à la plus ancienne ; à la fin, `call_ended` et la connexion reste ouverte. Chaque onglet à l'écoute compte comme une présence dans le groupe.

## Messages

Dans `GET /api/messages`, `from` est la radio qui a écrit ; sans lui, c'est l'administrateur `by`. Un message sans `group` ni `to` est destiné à la console. `status` donne, pour chaque radio destinataire, 0 (en attente), 1 (reçu) ou 2 (lu). Le champ `messages` de `GET /api/state` change à chaque nouveauté : la console relit alors la liste.

## Historique

Dans `GET /api/history`, `id` est l'heure de début en millisecondes ; le donner dans `before` demande la suite. `from` a parlé, dans `group` ou en privé avec `to`. `call` signale un appel privé terminé, et `answered` que la personne appelée a parlé. `ms` est la durée, et `audio` indique qu'un enregistrement existe. Le champ `history` de `GET /api/state` change à chaque nouveauté.

## Statistiques

`GET /api/stats` renvoie `days`, un total par jour, et `rows`, un total par `device` et `group` sur la période. `talks` compte les prises de parole, `ms` leur durée, `calls` les appels privés passés, `up` et `down` les octets envoyés et reçus par la radio. Le groupe 0 est la liaison elle-même : maintien de la connexion, positions et messages. Le groupe 32768 réunit les appels privés. `device` vaut `console` pour toutes les consoles, dont les données ne sont pas comptées. Les octets sont estimés : taille des messages et coût du réseau autour. Les jours sont en temps universel et gardés 400 jours.

## Sécurité

- Mots de passe dérivés avec PBKDF2-SHA256, 600 000 tours. Après 10 essais faux, une adresse est bloquée 5 minutes.
- Cookie `HttpOnly`, `Secure` et `SameSite=Strict`. Les demandes venant d'un autre site sont refusées.
- `/api/voice` refuse une page d'un autre site, et se ferme en 10 secondes au plus après une déconnexion.
- Chaque écoute d'un enregistrement est inscrite dans le journal du serveur.
- Le jeton d'une radio n'est montré qu'à sa création. Le serveur n'en garde qu'une empreinte.
- Chaque modification est inscrite dans le journal du serveur avec le nom de l'administrateur.
- La page ne charge rien d'un autre site, sauf les images de la carte, demandées à `tile.openstreetmap.org`, ou à `tile.googleapis.com` quand la localisation sans GPS est activée.
- Derrière un proxy, celui-ci doit remplir `X-Forwarded-For`, ce que Caddy fait par défaut.

## Localisation sans GPS

Désactivée par défaut. Une fois activée par un administrateur, une radio dont le GPS échoue envoie les Wi-Fi et antennes qu'elle capte (`scan`, voir PROTOCOLE.md). Le serveur cherche, dans l'ordre :

1. la radio capte la même chose qu'avant : elle n'a pas bougé, sa position est seulement confirmée (`seen`) ;
2. deux Wi-Fi au moins ont déjà été vus par une radio dont le GPS marchait : position `wifi`, gratuite ;
3. sinon, une demande à l'API Geolocation de Google : position `google`.

`monthly` borne les demandes par radio et par mois (temps universel), `reserve` en ajoute pendant un SOS. Une demande refusée ou sans réponse n'est pas comptée. Après un refus de la clé, le serveur attend une heure, ou un changement des réglages.

Les conditions de Google imposent deux choses. Ses positions ne se montrent que sur une carte Google : `state.google_map` porte alors la clé de cette carte, et la console cache les positions `google` si la carte Google ne s'affiche pas. Comme les images de cette carte sont payantes, la console ne la charge que si une radio a une position `google` ; sinon elle garde OpenStreetMap. Et elles se gardent 30 jours au plus : le serveur les efface après 29 jours, des dernières positions comme des trajets, même si l'historique est gardé plus longtemps. Les copies de sauvegarde ne doivent donc pas être gardées plus de 30 jours, ou doivent exclure `tracks/` et `positions.json`.

Les positions `wifi` et `google` ne lèvent pas d'alerte d'arrêt ou de vitesse et ne comptent pas dans le chemin parcouru.

Une position `wifi` précise à 100 m peut lever une alerte de zone, si deux relevés de suite (20 minutes d'écart au plus) placent tout le cercle d'incertitude du mauvais côté de la limite. L'alerte finit de même, avec tout le cercle du bon côté ; pour le retour sur un site, son centre suffit. Ces positions étant précises à 50 m au mieux, une zone interdite de moins de 100 m de large n'est donc surveillée que par le GPS.

Une position `google` ne lève aucune alerte. Les [conditions de Google](https://cloud.google.com/maps-platform/terms) (3.2.3 c, copie du 27/10/2026) interdisent de créer un contenu à partir de ses réponses, et citent comme exemple le test d'un point dans un polygone avec l'API Places. L'API Geolocation n'est pas nommée : à faire confirmer par Google avant de changer cette règle.

### Préparer les clés Google

Dans un projet Google Cloud avec la facturation activée, activer « Geolocation API » et « Map Tiles API », puis créer deux clés :

- clé du serveur : limitée à Geolocation API et à l'adresse IP du serveur ;
- clé de la carte : limitée à Map Tiles API et au site de la console (`https://pocpro.exemple.com/*`). Elle est visible dans le navigateur, d'où cette limite.

Fixer aussi un quota par jour sur chaque API : c'est la seule limite que Google applique lui-même. Tarifs relevés en décembre 2026 : Geolocation, 10 000 demandes gratuites par mois puis 5 $ les 1 000 ; images de carte (2D Map Tiles), 100 000 gratuites par mois puis 0,60 $ les 1 000. La part gratuite vaut par compte de facturation, pas par client.
