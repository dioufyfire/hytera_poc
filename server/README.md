# ptt-server

Serveur d'une organisation : connexion des radios, groupes, prise de parole et relais de la voix. Le protocole est décrit dans [docs/PROTOCOLE.md](../docs/PROTOCOLE.md).

## Essayer sur un réseau local

Il faut Go 1.27 ou plus récent.

```bash
go build ./cmd/ptt-server
go build ./cmd/radio-sim
./ptt-server init
./ptt-server enroll -id SERIE -label "Radio 1"
./ptt-server dev-cert -host 192.168.1.13,127.0.0.1
./ptt-server serve -cert dev-cert.pem -key dev-key.pem
```

`enroll` affiche le jeton de la radio une seule fois. Après un enrôlement, il faut redémarrer le serveur.

Pour simuler une radio qui renvoie ce qu'elle entend :

```bash
PTT_TOKEN=JETON ./radio-sim -url wss://127.0.0.1:8443/v1/radio -device SERIE -ca dev-cert.pem
```

En production, un proxy comme Caddy fait le TLS et le serveur se lance avec `serve -behind-proxy`. Le port HTTP ne doit alors jamais être exposé directement.

## Code

- `internal/hub` : règles des groupes et de la prise de parole, sans réseau
- `internal/proto` : messages, trames voix et chiffrement
- `internal/server` : WebSocket et UDP
- `internal/store` : radios et groupes, dans un fichier JSON en attendant PostgreSQL
- `internal/client` : client radio en Go, pour les tests et `radio-sim`

```bash
go test -race ./...
```
