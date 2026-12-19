#!/bin/bash
# Montre les ports ouverts sur le serveur et ceux qui ne servent pas à PoC Pro. Ne modifie rien.
# Le pare-feu de l'hébergeur peut en bloquer une partie : c'est une seconde protection.
set -uo pipefail
VOICE=${1:-50001}
# Ports de voix des instances créées par new-instance.sh.
OTHERS=" $(sed -n 's/^PTT_VOICE_PORT=//p' "$(dirname "$0")"/instances/*/.env 2>/dev/null | tr '\n' ' ')"

command -v ss >/dev/null || { echo "Commande ss introuvable : à lancer sur le serveur Linux." >&2; exit 1; }
echo "Ports joignables depuis l'extérieur si le pare-feu les laisse passer :"
ss -Hltun | awk '{print $1, $5}' | grep -vE ' (127\.|\[::1\]|\[::ffff:127\.)' |
  sed -E 's/ .*:([0-9]+)$/ \1/' | sort -u -k1,1 -k2,2n | while read -r proto port; do
  case "$proto/$port" in
    tcp/443) use="console et radios" ;;
    tcp/80) use="certificat et renvoi vers le HTTPS" ;;
    "udp/$VOICE") use="voix des radios" ;;
    tcp/22) use="SSH, à protéger par une clé" ;;
    udp/443) use="HTTP/3 du proxy" ;;
    udp/68) use="adresse réseau de la machine (DHCP)" ;;
    udp/*) if [[ $OTHERS == *" $port "* ]]; then use="voix d'une autre instance"; else use="À VÉRIFIER, inutile à PoC Pro"; fi ;;
    *) use="À VÉRIFIER, inutile à PoC Pro" ;;
  esac
  printf '  %-4s %-6s %s\n' "$proto" "$port" "$use"
done
echo
echo "Ports publiés par Docker, que ufw ne filtre pas :"
docker ps --format '{{.Names}} {{.Ports}}' | grep -E -- '->' | sed 's/^/  /'
echo
echo "Renvoi du HTTP vers le HTTPS :"
DOMAIN=$(sed -n 's/^PTT_DOMAIN=//p' "$(dirname "$0")/.env" 2>/dev/null)
if [[ -n $DOMAIN ]]; then
  curl -s -m 5 -o /dev/null -w '  réponse %{http_code}, vers %{redirect_url}\n' "http://$DOMAIN/" || echo "  pas de réponse sur le port 80"
else
  echo "  PTT_DOMAIN absent de .env"
fi
