#!/bin/bash
# Crée l'instance PoC Pro d'une nouvelle organisation sur ce serveur, à côté des autres :
# son domaine, son port de voix, ses données, son nom et son logo, son administrateur et sa
# sauvegarde de chaque nuit. À lancer sur le serveur, depuis deploy/.
#
#   ./new-instance.sh --id clienta --domaine ptt.clienta.com --nom "Client A" [options]
#
# Options :
#   --id <id>            nom court de l'instance : minuscules, chiffres et tirets (obligatoire)
#   --domaine <domaine>  sous-domaine de la console, déjà pointé vers ce serveur (obligatoire)
#   --nom <nom>          nom de l'organisation, affiché sur la console et les rapports (obligatoire)
#   --logo <fichier>     logo PNG, JPEG ou WebP de moins de 512 Ko
#   --couleur <#rrggbb>  couleur principale de la console
#   --groupe <nom>       nom du premier groupe de radios (par défaut : Général)
#   --admin <identifiant> compte administrateur de l'organisation (par défaut : admin)
#   --port-voix <port>   port UDP de la voix (par défaut : le premier libre à partir de 50002)
#   --port-web <port>    port d'écoute HTTP de l'instance sur la machine (127.0.0.1), pour un
#                        autre proxy (nginx...) qui fait le HTTPS et renvoie le domaine vers ce port.
#                        « auto » : le premier libre à partir de 8081. Sans cette option : Traefik.
#   --caddy              serveur sans Traefik : Caddy prend les ports 80 et 443 (une seule instance)
#   --sans-sauvegarde    ne pas ajouter la sauvegarde de chaque nuit dans la crontab
#   --oui                ne pas demander de confirmation
set -Eeuo pipefail
cd "$(dirname "$0")"

usage() { sed -n '2,/^set -Eeuo/{/^set -Eeuo/d;s/^# \{0,1\}//p}' "$0" >&2; exit 2; }
fail() { echo "Erreur : $*" >&2; exit 1; }
setting() { sed -n "s/^$2=//p" "$1" 2>/dev/null | tail -1; }

ID= DOMAIN= NAME= LOGO= COLOR= GROUP=Général ADMIN=admin PORT= WEB= CADDY= CRON=1 YES=
while [[ $# -gt 0 ]]; do
  case $1 in
    --id) ID=${2-} ;;
    --domaine) DOMAIN=${2-} ;;
    --nom) NAME=${2-} ;;
    --logo) LOGO=${2-} ;;
    --couleur) COLOR=${2-} ;;
    --groupe) GROUP=${2-} ;;
    --admin) ADMIN=${2-} ;;
    --port-voix) PORT=${2-} ;;
    --port-web) WEB=${2-} ;;
    --caddy) CADDY=1; shift; continue ;;
    --sans-sauvegarde) CRON=; shift; continue ;;
    --oui) YES=1; shift; continue ;;
    -h|--help) usage ;;
    *) echo "Option inconnue : $1" >&2; usage ;;
  esac
  [[ $# -ge 2 ]] || fail "valeur manquante après $1"
  shift 2
done

# 1. Vérifier ce qui est demandé, avant de rien créer.
[[ -n $ID && -n $DOMAIN && -n $NAME ]] || usage
command -v docker >/dev/null || fail "Docker est introuvable sur cette machine."
[[ $ID =~ ^[a-z0-9][a-z0-9-]{1,29}$ ]] || fail "--id : 2 à 30 caractères, minuscules, chiffres et tirets."
[[ $ID != pocpro && $ID != toutes && $ID != liste ]] || fail "--id : $ID est déjà réservé."
DIR=instances/$ID
[[ ! -e $DIR ]] || fail "l'instance $ID existe déjà ($DIR)."
[[ $DOMAIN =~ ^[a-z0-9]([a-z0-9.-]*[a-z0-9])?\.[a-z]{2,}$ ]] || fail "--domaine : $DOMAIN n'est pas un nom de domaine."
for f in .env instances/*/.env; do
  [[ -f $f && $(setting "$f" PTT_DOMAIN) == "$DOMAIN" ]] && fail "$DOMAIN est déjà utilisé par $f."
done
if [[ -n $LOGO ]]; then
  [[ -f $LOGO ]] || fail "logo introuvable : $LOGO"
  (( $(wc -c < "$LOGO") <= 512 * 1024 )) || fail "le logo doit peser moins de 512 Ko."
fi
if [[ -n $COLOR ]]; then
  COLOR=${COLOR,,}
  [[ $COLOR =~ ^#[0-9a-f]{6}$ ]] || fail "--couleur : au format #rrggbb, par exemple #0b6478."
fi
[[ $ADMIN =~ ^[A-Za-z0-9._-]{2,40}$ ]] || fail "--admin : lettres, chiffres, point, tiret ou souligné."

# Le port de la voix : le suivant de ceux déjà donnés, et libre sur la machine.
used_ports() {
  local f
  for f in .env instances/*/.env; do [[ -f $f ]] && setting "$f" PTT_VOICE_PORT; done
  if command -v ss >/dev/null; then ss -Hlun | awk '{print $5}' | sed -E 's/.*:([0-9]+)$/\1/'; fi
  return 0
}
USED=$(used_ports | sort -un)
if [[ -z $PORT ]]; then
  PORT=50002
  while grep -qx "$PORT" <<< "$USED"; do PORT=$((PORT + 1)); done
else
  [[ $PORT =~ ^[0-9]+$ ]] && (( PORT >= 1024 && PORT <= 65535 )) || fail "--port-voix : entre 1024 et 65535."
  grep -qx "$PORT" <<< "$USED" && fail "le port UDP $PORT est déjà pris."
fi

# Le port d'écoute HTTP, si un autre proxy fait le HTTPS.
if [[ -n $WEB ]]; then
  [[ -z $CADDY ]] || fail "--port-web et --caddy ne vont pas ensemble."
  WEB_USED=$({
    for f in .env instances/*/.env; do [[ -f $f ]] && setting "$f" PTT_WEB_PORT; done
    if command -v ss >/dev/null; then ss -Hltn | awk '{print $4}' | sed -E 's/.*:([0-9]+)$/\1/'; fi
    true
  } | sort -un)
  if [[ $WEB == auto ]]; then
    WEB=8081
    while grep -qx "$WEB" <<< "$WEB_USED"; do WEB=$((WEB + 1)); done
  else
    [[ $WEB =~ ^[0-9]+$ ]] && (( WEB >= 1024 && WEB <= 65535 )) || fail "--port-web : entre 1024 et 65535, ou auto."
    grep -qx "$WEB" <<< "$WEB_USED" && fail "le port TCP $WEB est déjà pris."
  fi
fi

# HTTPS : par Traefik, avec les réglages de l'instance déjà en place, par un autre proxy, ou par Caddy.
if [[ -n $WEB ]]; then
  FILES=compose.yaml:compose.port.yaml
elif [[ -n $CADDY ]]; then
  FILES=compose.yaml:compose.caddy.yaml
  if command -v ss >/dev/null && ss -Hltn | awk '{print $4}' | grep -qE ':(80|443)$'; then
    fail "les ports 80 ou 443 sont déjà pris : sans --caddy, l'instance passe par Traefik."
  fi
else
  FILES=compose.yaml:compose.traefik.yaml
  NETWORK=$(setting .env TRAEFIK_NETWORK) ENTRYPOINT=$(setting .env TRAEFIK_ENTRYPOINT) RESOLVER=$(setting .env TRAEFIK_RESOLVER)
  NETWORK=${NETWORK:-traefik-proxy} ENTRYPOINT=${ENTRYPOINT:-websecure} RESOLVER=${RESOLVER:-letsencrypt}
  docker network inspect "$NETWORK" >/dev/null 2>&1 ||
    fail "le réseau Traefik $NETWORK est introuvable. ./check-traefik.sh montre le bon nom ; sinon --caddy."
fi

# Le DNS : un avertissement seulement, il peut être en cours de propagation.
if command -v getent >/dev/null; then
  if ! getent ahostsv4 "$DOMAIN" >/dev/null; then
    echo "Attention : $DOMAIN n'a pas encore d'adresse IPv4. Le certificat attendra l'enregistrement A."
  fi
  if getent ahostsv6 "$DOMAIN" 2>/dev/null | grep -q ':'; then
    echo "Attention : $DOMAIN a une adresse IPv6. La voix n'est testée qu'en IPv4 : retirer l'enregistrement AAAA."
  fi
fi

if [[ -n $WEB ]]; then HTTPS="votre proxy, vers 127.0.0.1:$WEB"
elif [[ -n $CADDY ]]; then HTTPS=Caddy
else HTTPS="Traefik (réseau $NETWORK)"; fi
if [[ -n $CRON ]]; then SAVE="chaque nuit, dans backups/$ID"; else SAVE=non; fi
if [[ -n $CRON && -f backup.env ]]; then SAVE="$SAVE et copie chiffrée hors du serveur"
elif [[ -n $CRON ]]; then SAVE="$SAVE (pas de copie hors du serveur : créer backup.env)"; fi
cat <<EOF

Nouvelle instance :
  instance        $ID
  organisation    $NAME
  console         https://$DOMAIN
  voix            UDP $PORT
  HTTPS           $HTTPS
  premier groupe  $GROUP
  administrateur  $ADMIN
  logo            ${LOGO:-aucun}
  sauvegarde      $SAVE

EOF
if [[ -z $YES ]]; then
  read -r -p "Créer cette instance ? [o/N] " answer
  [[ $answer =~ ^[oOyY]$ ]] || { echo "Rien n'a été créé."; exit 0; }
fi

# 2. Écrire les réglages de l'instance.
umask 077
mkdir -p "$DIR"
ENV=$DIR/.env
{
  echo "# Instance $ID, créée le $(date +%F) par new-instance.sh. Aucun secret ici."
  echo "COMPOSE_FILE=$FILES"
  echo "PTT_INSTANCE=$ID"
  echo "PTT_DOMAIN=$DOMAIN"
  echo "PTT_VOICE_PORT=$PORT"
  [[ -n $WEB ]] && echo "PTT_WEB_PORT=$WEB"
  if [[ -z $CADDY && -z $WEB ]]; then
    echo "TRAEFIK_NETWORK=$NETWORK"
    echo "TRAEFIK_ENTRYPOINT=$ENTRYPOINT"
    echo "TRAEFIK_RESOLVER=$RESOLVER"
  fi
} > "$ENV"
compose() { docker compose --env-file "$ENV" "$@"; }
trap 'echo; echo "Échec. Pour tout retirer et recommencer : ./instance.sh $ID down -v && rm -r $DIR" >&2' ERR
compose config -q

# 3. Préparer les données : premier groupe, nom, couleur, logo et administrateur.
echo "Construction de l'image, quelques minutes la première fois..."
compose build -q
compose run --rm --no-deps -T ptt init -group "$GROUP"
BRAND=(-name "$NAME")
[[ -n $COLOR ]] && BRAND+=(-color "$COLOR")
if [[ -n $LOGO ]]; then
  compose run --rm --no-deps -T ptt brand "${BRAND[@]}" -logo - < "$LOGO"
else
  compose run --rm --no-deps -T ptt brand "${BRAND[@]}"
fi
PASSWORD=$(compose run --rm --no-deps -T ptt admin -user "$ADMIN" 2>/dev/null)
[[ -n $PASSWORD ]] || fail "le mot de passe de l'administrateur n'a pas été créé."

# 4. Démarrer.
compose up -d --wait
trap - ERR

# 5. Sauvegarde de chaque nuit, à une heure propre à l'instance pour ne pas les lancer ensemble.
if [[ -n $CRON ]] && command -v crontab >/dev/null; then
  MINUTE=$(( $(cksum <<< "$ID" | cut -d' ' -f1) % 60 ))
  mkdir -p backups
  LINE="$MINUTE 2 * * * $PWD/backup.sh $ID >> $PWD/backups/sauvegardes.log 2>&1"
  (crontab -l 2>/dev/null | grep -vF "backup.sh $ID" || true; echo "$LINE") | crontab -
  BACKUP="chaque nuit à 2h$(printf %02d "$MINUTE") dans $PWD/backups/$ID"
else
  BACKUP="non programmée : ajouter avec crontab -e « 15 2 * * * $PWD/backup.sh $ID »"
fi

# 6. Le certificat peut prendre une minute.
STATE="pas encore joignable : vérifier le DNS, puis ./instance.sh $ID logs ptt"
for _ in $(seq 12); do
  if curl -fsS -m 5 -o /dev/null "https://$DOMAIN/healthz" 2>/dev/null; then STATE="en ligne"; break; fi
  sleep 5
done

cat <<EOF

Instance $ID créée.

  Console          https://$DOMAIN ($STATE)
  Identifiant      $ADMIN
  Mot de passe     $PASSWORD
                   affiché une seule fois : le transmettre au client, qui le change dans la console
  Voix             ouvrir UDP $PORT dans le pare-feu de l'hébergeur
${WEB:+  Proxy            renvoyer https://$DOMAIN vers http://127.0.0.1:$WEB (WebSocket compris)
}  Sauvegarde       $BACKUP

  À conserver hors du serveur : la clé des enregistrements vocaux, affichée par
    ./instance.sh $ID exec -T ptt cat /keys/history.key

  Gérer l'instance           ./instance.sh $ID ps | logs ptt | restart
  Mettre à jour              ./instance.sh $ID up -d --build --wait
  Mettre à jour toutes       cd .. && git pull && cd deploy && ./instance.sh toutes up -d --build --wait
EOF
