# ptt-server

Serveur d'une organisation : connexion des radios, groupes, prise de parole et relais de la voix. Le protocole est décrit dans [docs/PROTOCOLE.md](../docs/PROTOCOLE.md).

## Essayer sur un réseau local

Il faut Go 1.27 ou plus récent.

```bash
go build ./cmd/ptt-server
go build ./cmd/radio-sim
./ptt-server init
./ptt-server admin
./ptt-server enroll -id SERIE -label "Radio 1"
./ptt-server dev-cert -host 192.168.1.13,127.0.0.1
./ptt-server serve -cert dev-cert.pem -key dev-key.pem -console ../console-web/dist
```

`admin` et `enroll` affichent le mot de passe et le jeton une seule fois. La console est sur https://127.0.0.1:8443, une fois compilée comme l'explique [console-web/README.md](../console-web/README.md). Le navigateur avertit que le certificat de test est inconnu.

Quand le serveur tourne, il réserve le fichier de données : radios et groupes se gèrent alors dans la console. En cas de mot de passe perdu, arrêter le serveur et relancer `./ptt-server admin`.

Pour simuler une radio qui renvoie ce qu'elle entend :

```bash
PTT_TOKEN=JETON ./radio-sim -url wss://127.0.0.1:8443/v1/radio -device SERIE -ca dev-cert.pem
```

L'installation sur un serveur est décrite dans [deploy/README.md](../deploy/README.md).

En production, un proxy comme Caddy fait le TLS et le serveur se lance avec `serve -behind-proxy`. Le port HTTP ne doit alors jamais être exposé directement.

Avec `-sos`, la radio simulée déclenche une alerte.

## Code

- `internal/alarm` : alertes SOS
- `internal/admin` : API de la console et connexion des administrateurs
- `internal/history` : historique et enregistrements, un dossier par jour dans `history/`, enregistrements chiffrés avec la clé de `-history-key` (`crypt.go`)
- `internal/hub` : règles des groupes et de la prise de parole, sans réseau
- `internal/message` : messages écrits et accusés, dans `messages.json`
- `internal/battery` : dernier niveau de batterie de chaque radio, en mémoire
- `internal/journal` : dernières lignes du journal, pour la console
- `internal/nearby` : position sans GPS, par les Wi-Fi et antennes captés ; Wi-Fi appris dans `nearby-wifi.json`, demandes payantes dans `nearby-use.json`
- `internal/position` : dernière position de chaque radio, dans `positions.json`
- `internal/trail` : trajets des radios, une ligne par position dans `tracks/AAAA-MM-JJ.jsonl`, effacés avec l'historique
- `internal/watch` : alertes automatiques et de zone ; les alertes finies sont ajoutées à `alerts.jsonl`, pour les rapports
- `internal/proto` : messages, trames voix et chiffrement
- `internal/server` : WebSocket et UDP
- `internal/stats` : données et communications par jour, radio et groupe, dans le dossier `stats`
- `internal/store` : radios, groupes, employés et comptes de la console, dans un fichier JSON en attendant PostgreSQL
- `internal/client` : client radio en Go, pour les tests et `radio-sim`

```bash
go test -race ./...
```
