# Prototype voix

Petit serveur UDP en Go qui relaie la voix Opus dans un groupe, une personne à la fois, et un correspondant de test qui remplace la deuxième radio.

Prototype de la phase 0 : **sans authentification ni chiffrement**, à utiliser uniquement sur un réseau local.

```bash
go test ./...
go run ./cmd/server
go run ./cmd/parrot
```

- `cmd/server` : le serveur, port UDP 50001. `relay.go` contient toute la logique.
- `cmd/parrot` : renvoie chaque message reçu. Avec `-live`, recopie aussitôt le groupe 1 vers le groupe 2 pour mesurer la latence.
- `wire` : format des paquets, à garder identique à `VoiceClient.kt` dans [radio-test](../radio-test/README.md).

Sur Mac, le pare-feu peut bloquer le serveur au premier lancement : il faut autoriser les connexions entrantes.
