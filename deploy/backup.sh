#!/bin/bash
# Sauvegarde une instance. À lancer sur le serveur, chaque nuit avec cron (new-instance.sh le programme).
#
#   ./backup.sh [<id>]                       sauvegarde de la nuit
#   ./backup.sh [<id>] liste                 copies hors du serveur
#   ./backup.sh [<id>] verifier              relit une partie des copies hors du serveur (chaque trimestre)
#   ./backup.sh [<id>] restaurer <dossier>   extrait la dernière copie hors du serveur dans <dossier>
#
# <id> : instance créée par new-instance.sh ; sans <id>, l'instance pocpro de deploy/.env.
#
# Deux copies :
# - sur le serveur, dans backups/[<id>/] : réglages (radios, groupes, comptes) et messages, 30 jours, pour
#   réparer vite une erreur de manipulation ;
# - hors du serveur, si deploy/backup.env existe : tout le volume de données (enregistrements, trajets,
#   messages, journal des accès...) et la clé des enregistrements, chiffré avant de partir par restic, gardé GARDER_JOURS jours. C'est
#   celle qui sert si le serveur est perdu. Voir backup.env.example et la section Sauvegarder du README.
set -euo pipefail
cd "$(dirname "$0")"
umask 077

RESTIC_IMAGE=restic/restic:0.20.0

ID=pocpro
if [[ $# -gt 0 && $1 != liste && $1 != verifier && $1 != restaurer ]]; then
  ID=$1
  shift
fi
ACTION=${1:-sauvegarder}

if [[ $ID == pocpro ]]; then
  ENV=.env DIR=backups
else
  ENV=instances/$ID/.env DIR=backups/$ID
fi
[[ -f $ENV ]] || { echo "Instance $ID inconnue." >&2; exit 1; }
PROJECT=$(sed -n 's/^PTT_INSTANCE=//p' "$ENV" | tail -1)
VOLUME=${PROJECT:-pocpro}_data # volume « data » de compose.yaml
KEYS=${PROJECT:-pocpro}_keys   # volume « keys » : clé des enregistrements

# restic lance restic dans un conteneur, avec le dépôt chiffré de l'instance. Rien à installer sur le serveur.
restic() {
  docker run --rm -i --env-file backup.env -e RESTIC_REPOSITORY="${RESTIC_REPOSITORY_BASE%/}/$ID" \
    -v pocpro-restic-cache:/root/.cache/restic --hostname "$ID" "${MOUNTS[@]}" "$RESTIC_IMAGE" "$@"
}
MOUNTS=()

# setting lit une valeur de backup.env, écrit comme un .env de docker : CLE=valeur, sans guillemets.
setting() { sed -n "s/^$1=//p" backup.env | tail -1; }

remote() {
  if [[ ! -f backup.env ]]; then
    echo "Pas de copie hors du serveur : créer deploy/backup.env à partir de backup.env.example." >&2
    return 1
  fi
  RESTIC_REPOSITORY_BASE=$(setting RESTIC_REPOSITORY_BASE)
  GARDER_JOURS=$(setting GARDER_JOURS)
  [[ -n $RESTIC_REPOSITORY_BASE && -n $(setting RESTIC_PASSWORD) ]] ||
    { echo "backup.env : RESTIC_REPOSITORY_BASE et RESTIC_PASSWORD sont obligatoires." >&2; return 1; }
}

case $ACTION in
  sauvegarder)
    # 1. Copie rapide sur le serveur.
    mkdir -p "$DIR"
    FILE=$DIR/ptt-$(date +%F).json
    docker compose --env-file "$ENV" exec -T ptt cat /data/ptt.json > "$FILE.tmp"
    [[ -s $FILE.tmp ]]
    mv "$FILE.tmp" "$FILE"
    # Absent tant qu'aucun message n'a été envoyé.
    if docker compose --env-file "$ENV" exec -T ptt cat /data/messages.json > "$FILE.tmp" 2>/dev/null; then
      mv "$FILE.tmp" "${FILE/ptt-/messages-}"
    else
      rm -f "$FILE.tmp"
    fi
    find "$DIR" -maxdepth 1 \( -name 'ptt-*.json' -o -name 'messages-*.json' \) -mtime +30 -delete

    # 2. Copie chiffrée hors du serveur.
    if [[ ! -f backup.env ]]; then
      echo "Attention : aucune copie hors du serveur (deploy/backup.env absent)." >&2
      exit 0
    fi
    remote
    MOUNTS=(-v "$VOLUME:/data:ro")
    PATHS=(/data)
    # Sans cette clé, les enregistrements restaurés seraient illisibles.
    if docker volume inspect "$KEYS" >/dev/null 2>&1; then
      MOUNTS+=(-v "$KEYS:/keys:ro")
      PATHS+=(/keys)
    else
      echo "Attention : volume $KEYS absent, clé des enregistrements non sauvegardée." >&2
    fi
    if ! restic cat config >/dev/null 2>&1; then
      echo "Création du dépôt chiffré de $ID."
      restic init
    fi
    restic backup --quiet --host "$ID" --tag pocpro "${PATHS[@]}"
    restic forget --quiet --host "$ID" --group-by host --keep-within "${GARDER_JOURS:-30}d" --prune
    echo "$(date '+%F %T') sauvegarde hors du serveur faite" > "$DIR/derniere-copie-distante"
    ;;
  liste)
    remote
    restic snapshots --host "$ID"
    ;;
  verifier)
    # Relit un dixième des données à chaque fois : en quelques trimestres, tout a été relu.
    remote
    restic check --read-data-subset=10%
    ;;
  restaurer)
    TARGET=${2:?indiquer le dossier où extraire la copie, par exemple ./restauration}
    remote
    mkdir -p "$TARGET"
    TARGET=$(cd "$TARGET" && pwd)
    MOUNTS=(-v "$TARGET:/restore")
    restic restore latest --host "$ID" --target /restore
    echo "Copie extraite dans $TARGET (data, et keys pour la clé des enregistrements). Pour la remettre en service, voir « Restaurer » dans le README."
    ;;
  *)
    sed -n '2,8s/^# \{0,1\}//p' "$0" >&2
    exit 2
    ;;
esac
