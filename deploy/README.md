# Installer PoC Pro sur un serveur

Toutes les commandes se lancent sur le serveur, qui doit avoir Docker et `git`. Prévoir 1 Go de mémoire libre pour la construction ; ensuite le serveur est limité à 512 Mo.

Deux cas, choisis dans `.env` avec `COMPOSE_FILE` :

- **Traefik est déjà en place** avec d'autres services, par exemple chez Hostinger : `compose.yaml:compose.traefik.yaml`. Rien n'est changé dans Traefik.
- **Serveur dédié** sans autre site : `compose.yaml:compose.caddy.yaml`. Caddy s'occupe du HTTPS.

## 1. Préparer

- Un sous-domaine avec un enregistrement DNS **A** vers le serveur, sans enregistrement AAAA : la voix n'a été testée qu'en IPv4.
- Dans le pare-feu de l'hébergeur : TCP 80 et 443, et **UDP 50001** pour la voix. Docker ouvre le port sur la machine elle-même, sans passer par `ufw`.

```bash
git clone https://github.com/dioufyfire/hytera_poc.git ~/pocpro
cd ~/pocpro/deploy
cp .env.example .env
```

## 2. Régler

Avec Traefik, cette commande montre les noms à utiliser et si le port de la voix est libre. Elle ne modifie rien :

```bash
./check-traefik.sh
```

Si le réseau affiché est `host`, Traefik joint les conteneurs directement : garder `TRAEFIK_NETWORK=traefik-proxy` et créer ce réseau avec `docker network create traefik-proxy`.

Reporter ces noms et le domaine dans `.env`, puis vérifier. La commande ne doit rien afficher :

```bash
docker compose config -q
```

## 3. Installer

```bash
docker compose build
docker compose run --rm --no-deps ptt init
docker compose run --rm --no-deps ptt admin
docker compose up -d --wait
```

`admin` affiche le mot de passe de l'administrateur une seule fois. La console est ensuite sur `https://` suivi du domaine. Le certificat peut prendre une minute.

Ajouter une radio dans la console, puis la configurer en USB depuis un poste avec la commande affichée, sans certificat à ajouter.

## Ajouter l'instance d'un nouveau client

Chaque organisation a sa propre instance sur le même serveur : ses conteneurs, ses données, son domaine et son port de voix. L'instance installée plus haut, dans `deploy/.env`, s'appelle `pocpro` et ne change pas.

Avant : un sous-domaine du client avec un enregistrement DNS **A** vers le serveur, et le logo copié sur le serveur. Puis :

```bash
cd ~/pocpro && git pull && cd deploy
./new-instance.sh --id clienta --domaine ptt.clienta.com --nom "Client A" --logo ~/logo-clienta.png
```

Le script vérifie tout avant de rien créer, montre ce qu'il va faire et demande confirmation. Il prend le premier port de voix libre à partir de 50002, reprend les réglages Traefik de `deploy/.env`, crée le premier groupe, met le nom, la couleur (`--couleur`) et le logo, crée l'administrateur du client (`--admin`, par défaut `admin`), démarre l'instance et programme sa sauvegarde de chaque nuit dans `backups/clienta`. `./new-instance.sh -h` montre toutes les options.

À la fin il affiche le mot de passe de l'administrateur, une seule fois, et le port UDP à **ouvrir dans le pare-feu de l'hébergeur** : c'est la seule étape à faire à la main.

Toutes les instances partagent la même adresse IP et le port 443 : c'est le domaine qui désigne l'instance. Seul le port de voix diffère (`--port-voix` pour le choisir).

Selon ce qui fait le HTTPS sur le serveur :

- **Traefik** (cas par défaut) : rien à préciser, Traefik envoie chaque domaine vers son instance.
- **Un autre proxy** (nginx, Apache…) : `--port-web 8081`, ou `--port-web auto` pour le premier port libre. L'instance écoute sur ce port, sur la machine seulement, et le proxy y renvoie le domaine, WebSocket compris. Ce port ne s'ouvre pas sur Internet.
- **Serveur dédié sans proxy** : `--caddy`, une seule instance par serveur dans ce cas.

Ensuite, `instance.sh` lance une commande `docker compose` sur une instance :

```bash
./instance.sh liste                                  # instances, domaines, ports et état
./instance.sh clienta logs ptt --since 1h
./instance.sh clienta run --rm --no-deps ptt admin   # après un arrêt, voir « Mot de passe oublié »
./backup.sh clienta
```

Pour mettre à jour toutes les instances, la mise à jour reconstruit l'image une fois puis redémarre chaque instance :

```bash
cd ~/pocpro && git pull && cd deploy && ./instance.sh toutes up -d --build --wait
```

Pour retirer une instance en gardant ses données : `./instance.sh clienta down`. Ajouter `-v` efface ses données pour de bon.

## Contrôler les ports

PoC Pro n'a besoin que de trois ports publics :

| Port | Usage | Protection |
|---|---|---|
| TCP 443 | console et contrôle des radios | HTTPS, mot de passe ou jeton de radio |
| UDP 50001 | voix | chaque paquet est chiffré et vérifié, les autres sont ignorés |
| TCP 80 | certificat et renvoi vers le HTTPS | aucune donnée |

Cette commande montre tout ce qui écoute sur le serveur, avec ce qui n'est pas attendu. Elle ne modifie rien :

```bash
./check-ports.sh
```

Pour chaque ligne « À VÉRIFIER » : arrêter le service s'il ne sert plus, ou fermer le port dans le pare-feu de l'hébergeur. Les ports publiés par Docker passent à côté de `ufw`. Garder SSH ouvert, si possible avec une clé et sans mot de passe.

## Mettre à jour

Les données sont conservées. Les radios sont coupées quelques secondes et se reconnectent seules.

```bash
cd ~/pocpro && git pull && cd deploy && docker compose up -d --build --wait
```

## Sauvegarder

`backup.sh` fait deux copies, chaque nuit avec cron (`new-instance.sh` le programme pour chaque nouvelle instance) :

- **sur le serveur**, dans `deploy/backups` (ou `backups/<id>`) : radios, groupes, comptes et messages, 30 jours, pour réparer vite une erreur de manipulation ;
- **hors du serveur**, chiffrée : tout le volume de données (enregistrements vocaux, trajets, messages, statistiques, journal des accès) et la clé des enregistrements. C'est celle qui sert si le serveur est perdu. Elle est faite par [restic](https://restic.net), lancé dans un conteneur : rien à installer. Les données sont chiffrées sur le serveur avant de partir : le stockage ne voit que des fichiers illisibles.

### Mettre en place la copie hors du serveur (une fois)

1. Choisir le stockage : un espace S3 (Scaleway, OVH, AWS, Wasabi...), un serveur `rest-server` ou un serveur SSH, chez TENEZIS ou chez le client. Son pays compte pour la CDP comme celui du serveur : le choisir avec l'hébergement.
2. Créer le fichier de réglages et le remplir :

   ```bash
   cp backup.env.example backup.env && chmod 600 backup.env && nano backup.env
   ```

   Générer le mot de passe avec `openssl rand -base64 32` et **le ranger aussi hors du serveur** (gestionnaire de mots de passe) : sans lui, les copies sont illisibles, même pour TENEZIS.
3. Lancer une première sauvegarde et vérifier qu'elle apparaît :

   ```bash
   ./backup.sh && ./backup.sh liste
   ./backup.sh clienta && ./backup.sh clienta liste   # pour une autre instance
   ```

Chaque instance a son propre dépôt (`<RESTIC_REPOSITORY_BASE>/<id>`). Les copies sont gardées `GARDER_JOURS` jours (30 par défaut) : une donnée effacée du serveur après 90 jours disparaît des copies au plus 30 jours plus tard. Le compte rendu de chaque nuit est dans `backups/sauvegardes.log`, la date de la dernière copie réussie dans `backups/[<id>/]derniere-copie-distante`.

Pour l'instance `pocpro`, ajouter avec `crontab -e` :

```
15 2 * * * $HOME/pocpro/deploy/backup.sh >> $HOME/pocpro/deploy/backups/sauvegardes.log 2>&1
```

Pour un stockage SSH (`sftp:`), la clé doit être visible du conteneur : préférer S3 ou `rest:`, plus simples.

### Vérifier (chaque trimestre)

```bash
./backup.sh verifier          # relit 10 % des données à chaque fois
./backup.sh restaurer /tmp/essai && ls -R /tmp/essai/data | head && rm -rf /tmp/essai
```

Noter la date et le résultat : c'est le test de restauration promis dans le contrat.

### Restaurer

Réglages seuls, depuis la copie du serveur :

```bash
docker compose stop ptt
docker compose run --rm --no-deps -T --entrypoint sh ptt -c 'umask 077; cat > ptt.json' < backups/ptt-AAAA-MM-JJ.json
docker compose up -d --wait
```

Tout le volume, depuis la copie hors du serveur (par exemple sur un nouveau serveur, après avoir installé l'instance et recopié `backup.env`) :

```bash
./backup.sh restaurer /root/restauration           # ou : ./backup.sh clienta restaurer ...
docker compose stop ptt                             # ou : ./instance.sh clienta stop ptt
docker run --rm -v pocpro_data:/data -v /root/restauration/data:/from:ro --entrypoint sh restic/restic:0.20.0 -c 'cp -a /from/. /data/'
docker run --rm -v pocpro_keys:/keys -v /root/restauration/keys:/from:ro --entrypoint sh restic/restic:0.20.0 -c 'cp -a /from/. /keys/'
docker compose up -d --wait
rm -rf /root/restauration
```

Les volumes d'une autre instance s'appellent `<id>_data` et `<id>_keys` (`docker volume ls`).

## Chiffrement des enregistrements vocaux

Chaque enregistrement est chiffré (AES-256-GCM) avant d'être écrit. Rien à régler : au premier démarrage, le serveur crée une clé propre à l'instance dans le volume `<id>_keys`, séparé des données, puis chiffre les enregistrements déjà présents. L'écoute dans la console et sur les radios ne change pas.

**Garder une copie de la clé hors du serveur**, dans le gestionnaire de mots de passe de TENEZIS. Si elle est perdue, les enregistrements le sont aussi :

```bash
docker compose exec -T ptt cat /keys/history.key           # instance pocpro
./instance.sh clienta exec -T ptt cat /keys/history.key    # autre instance
```

Pour remettre une clé, coller sa ligne dans un fichier `cle.txt`. Elle est ajoutée au-dessus de la clé actuelle, qui continue de chiffrer ; l'autre sert à relire :

```bash
docker compose exec -T ptt sh -c 'umask 077; cd /keys && { cat; echo; cat history.key; } > new.key && mv new.key history.key' < cle.txt
docker compose restart ptt
```

Vérifier que les anciens enregistrements sont chiffrés, sur la ligne « anciens enregistrements chiffrés » avec `erreurs=0` (absente s'il n'y en avait aucun) :

```bash
docker compose logs ptt | grep enregistrements
```

Ce que cela protège : une copie du volume de données, ou un fichier sorti du serveur, ne permet plus d'écouter. Ce que cela ne protège pas : un administrateur du serveur, ou une copie complète de son disque, a accès à la clé. Le journal des prises de parole (qui, quand, quel groupe), les messages et les trajets GPS ne sont pas chiffrés.

Après cette mise à jour, une version plus ancienne du serveur ne sait plus lire les enregistrements chiffrés.

## En cas de problème

| Constat | À vérifier |
|---|---|
| `network ... could not be found` | `TRAEFIK_NETWORK` dans `.env`, avec `./check-traefik.sh` |
| Page « 404 page not found » | `TRAEFIK_ENTRYPOINT` et `PTT_DOMAIN` |
| Certificat inconnu dans le navigateur | `TRAEFIK_RESOLVER`, et les journaux de Traefik |
| Certificat refusé sur une radio | la date et l'heure de la radio |
| Mot de passe oublié | un autre administrateur en crée un dans « Comptes » ; sinon `docker compose stop ptt`, puis la commande `admin` de l'étape 3, puis `docker compose up -d` |
| Double authentification : téléphone et codes de secours perdus | un autre administrateur la retire dans « Comptes » ; sinon la même commande `admin`, qui la retire aussi |
| Double authentification : code toujours refusé | l'heure du serveur (`timedatectl`) et celle du téléphone, à régler en automatique |
| Le reste | `docker compose ps` et `docker compose logs ptt` |

### La voix arrive en retard

Le serveur note comment il a reçu chaque prise de parole d'une radio :

```bash
docker compose logs ptt --since 1h | grep "voix reçue"
```

`premiere_ms` va de l'appui sur le PTT à la première trame, bip compris : 300 à 600 est normal. `retard_debut_ms` et `retard_max_ms` disent de combien la voix est arrivée en retard sur son rythme. S'ils sont grands, le retard vient du réseau de la radio qui parle ; sinon, il vient de celles qui écoutent. `udp=false` signale une voix passée par la connexion sécurisée, plus lente.

Pour tout retirer en gardant les données : `docker compose down`. Ne pas ajouter `-v`, qui les efface.
