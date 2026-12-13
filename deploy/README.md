# Installer PoC Pro sur un serveur

Une machine Linux avec Docker suffit. Caddy obtient et renouvelle seul le certificat HTTPS.

## Préparer

1. Un serveur Ubuntu 24.04 ou Debian 12, avec 2 Go de mémoire au moins, [Docker Engine](https://docs.docker.com/engine/install/) et `rsync`.
2. Un sous-domaine, par exemple `ptt.exemple.com`, avec un enregistrement DNS **A** vers l'adresse du serveur. Ne pas ajouter d'enregistrement AAAA : la voix n'a été testée qu'en IPv4.
3. Les ports ouverts chez l'hébergeur : TCP 80 et 443, UDP 50001. Docker ouvre ces ports lui-même sur la machine, sans passer par `ufw`.
4. Un accès SSH par clé, avec un utilisateur autorisé à utiliser Docker.

Les ports 80 et 443 doivent être libres. Si un autre site tourne déjà sur la machine, il faut adapter `compose.yaml` pour passer par son proxy.

## Installer

Depuis ce dossier, sur votre poste :

```bash
./deploy.sh utilisateur@serveur ptt.exemple.com
```

Puis, sur le serveur, créer l'administrateur. Le mot de passe s'affiche une seule fois :

```bash
cd ~/pocpro/deploy && docker compose stop ptt && docker compose run --rm --no-deps ptt admin; docker compose start ptt
```

La console est sur `https://ptt.exemple.com`. Y ajouter les radios, puis les configurer en USB avec la commande affichée, sans certificat à ajouter. La même commande `admin` redonne un mot de passe oublié.

## Mettre à jour

```bash
./deploy.sh utilisateur@serveur
```

Les données sont conservées. Les radios sont coupées quelques secondes et se reconnectent seules.

## Sauvegarder

`backup.sh` copie radios, groupes et administrateurs dans `~/pocpro/deploy/backups` et garde 30 jours. Pour le lancer chaque nuit, ajouter cette ligne avec `crontab -e` sur le serveur :

```
15 2 * * * $HOME/pocpro/deploy/backup.sh
```

Ces copies restent sur la même machine : en garder aussi une ailleurs. Pour en restaurer une :

```bash
cd ~/pocpro/deploy && docker compose stop ptt
docker compose run --rm --no-deps -T --entrypoint sh ptt -c 'umask 077; cat > ptt.json' < backups/ptt-AAAA-MM-JJ.json
docker compose start ptt
```

## Surveiller

```bash
docker compose ps
docker compose logs -f ptt
```

Si une radio affiche une erreur de certificat, vérifier d'abord sa date et son heure.
