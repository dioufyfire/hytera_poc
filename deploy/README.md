# Installer PoC Pro sur un serveur

Toutes les commandes se lancent sur le serveur, qui doit avoir Docker et `git`. Prévoir 1 Go de mémoire libre pour la construction ; ensuite le serveur est limité à 512 Mo.

Deux cas, choisis dans `.env` avec `COMPOSE_FILE` :

- **Traefik est déjà en place** avec d'autres services, par exemple chez Hostinger : `compose.yaml:compose.traefik.yaml`. Rien n'est changé dans Traefik.
- **Serveur dédié** sans autre site : `compose.yaml:compose.caddy.yaml`. Caddy s'occupe du HTTPS.

## 1. Préparer

- Un sous-domaine avec un enregistrement DNS **A** vers le serveur, sans enregistrement AAAA : la voix n'a été testée qu'en IPv4.
- Dans le pare-feu de l'hébergeur : TCP 80 et 443, et **UDP 50001** pour la voix. Docker ouvre le port sur la machine elle-même, sans passer par `ufw`.

Le dépôt est privé : le serveur le lit avec une **clé de déploiement** en lecture seule, propre à ce serveur.

```bash
ssh-keygen -t ed25519 -N '' -C "pocpro-$(hostname)" -f ~/.ssh/pocpro_deploy
cat ~/.ssh/pocpro_deploy.pub
```

Coller la ligne affichée dans GitHub, **Settings > Deploy keys > Add deploy key** du dépôt, sans cocher « Allow write access ». Puis :

```bash
cat >> ~/.ssh/config <<'CONF'
Host github-pocpro
  HostName github.com
  User git
  IdentityFile ~/.ssh/pocpro_deploy
  IdentitiesOnly yes
CONF
git clone github-pocpro:dioufyfire/hytera_poc.git ~/pocpro
cd ~/pocpro/deploy
cp .env.example .env
```

Sur un serveur déjà installé avec l'ancienne adresse HTTPS, créer la clé et le bloc `Host` de la même façon, puis : `cd ~/pocpro && git remote set-url origin github-pocpro:dioufyfire/hytera_poc.git && git pull`.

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

`backup.sh` copie radios, groupes, administrateurs et messages dans `deploy/backups` et garde 30 jours. Les enregistrements vocaux n'en font pas partie : ils restent dans le dossier `history` du volume de données, environ 10 Mo par heure de parole. Les statistiques du tableau de bord non plus : elles sont dans le dossier `stats` du même volume. Pour le lancer chaque nuit, ajouter avec `crontab -e` :

```
15 2 * * * $HOME/pocpro/deploy/backup.sh
```

Ces copies restent sur la même machine : en garder aussi une ailleurs. Pour en restaurer une :

```bash
docker compose stop ptt
docker compose run --rm --no-deps -T --entrypoint sh ptt -c 'umask 077; cat > ptt.json' < backups/ptt-AAAA-MM-JJ.json
docker compose up -d --wait
```

## En cas de problème

| Constat | À vérifier |
|---|---|
| `network ... could not be found` | `TRAEFIK_NETWORK` dans `.env`, avec `./check-traefik.sh` |
| Page « 404 page not found » | `TRAEFIK_ENTRYPOINT` et `PTT_DOMAIN` |
| Certificat inconnu dans le navigateur | `TRAEFIK_RESOLVER`, et les journaux de Traefik |
| Certificat refusé sur une radio | la date et l'heure de la radio |
| Mot de passe oublié | un autre administrateur en crée un dans « Comptes » ; sinon `docker compose stop ptt`, puis la commande `admin` de l'étape 3, puis `docker compose up -d` |
| Le reste | `docker compose ps` et `docker compose logs ptt` |

### La voix arrive en retard

Le serveur note comment il a reçu chaque prise de parole d'une radio :

```bash
docker compose logs ptt --since 1h | grep "voix reçue"
```

`premiere_ms` va de l'appui sur le PTT à la première trame, bip compris : 300 à 600 est normal. `retard_debut_ms` et `retard_max_ms` disent de combien la voix est arrivée en retard sur son rythme. S'ils sont grands, le retard vient du réseau de la radio qui parle ; sinon, il vient de celles qui écoutent. `udp=false` signale une voix passée par la connexion sécurisée, plus lente.

Pour tout retirer en gardant les données : `docker compose down`. Ne pas ajouter `-v`, qui les efface.
