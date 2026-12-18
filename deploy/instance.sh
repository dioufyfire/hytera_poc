#!/bin/bash
# Lance une commande docker compose sur l'instance d'une organisation.
#
#   ./instance.sh liste                         toutes les instances, leur domaine, leur port et leur état
#   ./instance.sh <id> <commande compose>       par exemple : ./instance.sh clienta logs ptt --since 1h
#   ./instance.sh toutes <commande compose>     la même commande sur chaque instance, l'une après l'autre
#
# L'instance « pocpro » est celle de deploy/.env, installée avant ce script. Les autres sont dans
# instances/<id>/.env, créées par new-instance.sh.
set -euo pipefail
cd "$(dirname "$0")"

# env_file donne le fichier .env d'une instance.
env_file() {
  if [[ $1 == pocpro ]]; then echo .env; else echo "instances/$1/.env"; fi
}

# ids donne toutes les instances installées.
ids() {
  [[ -f .env ]] && echo pocpro
  local f
  for f in instances/*/.env; do
    [[ -f $f ]] && basename "$(dirname "$f")"
  done
  return 0
}

setting() { sed -n "s/^$2=//p" "$1" | tail -1; }

if [[ $# -eq 0 ]]; then
  sed -n '2,9s/^# \{0,1\}//p' "$0" >&2
  exit 2
fi

case $1 in
  liste)
    printf '%-16s %-32s %-6s %-6s %s\n' INSTANCE DOMAINE UDP HTTP ÉTAT
    for id in $(ids); do
      f=$(env_file "$id")
      state=$(docker compose --env-file "$f" ps ptt --format '{{.Status}}' 2>/dev/null || true)
      web=$(setting "$f" PTT_WEB_PORT)
      printf '%-16s %-32s %-6s %-6s %s\n' "$id" "$(setting "$f" PTT_DOMAIN)" \
        "$(setting "$f" PTT_VOICE_PORT)" "${web:--}" "${state:-arrêtée}"
    done
    ;;
  toutes)
    shift
    [[ $# -gt 0 ]] || { echo "Indiquer la commande compose à lancer." >&2; exit 2; }
    for id in $(ids); do
      echo "== $id"
      docker compose --env-file "$(env_file "$id")" "$@"
    done
    ;;
  *)
    id=$1
    shift
    f=$(env_file "$id")
    [[ -f $f ]] || { echo "Instance $id inconnue. ./instance.sh liste montre les instances." >&2; exit 1; }
    exec docker compose --env-file "$f" "$@"
    ;;
esac
