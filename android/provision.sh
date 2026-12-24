#!/bin/bash
# Prépare une radio branchée en USB : installe PoC Pro, accorde ses droits et dépose sa configuration.
#
#   PTT_TOKEN=JETON ./provision.sh wss://hôte/v1/radio [certificat-de-test.pem]
#
# Le numéro de série ADB sert d'identifiant : c'est celui à donner à « ptt-server enroll -id ».
# Avec plusieurs radios branchées, choisir avec ANDROID_SERIAL.
set -euo pipefail
cd "$(dirname "$0")"

URL=${1:?adresse du serveur manquante}
CA=${2:-}
: "${PTT_TOKEN:?variable PTT_TOKEN manquante}"
APK=${APK:-app/build/outputs/apk/debug/app-debug.apk}
PKG=com.tenezis.pocpro
DIR=/sdcard/Android/data/$PKG/files

SERIAL=$(adb get-serialno)
CONFIG=$(mktemp)
trap 'rm -f "$CONFIG"' EXIT
URL=$URL SERIAL=$SERIAL CA=$CA python3 - > "$CONFIG" <<'PY'
import json, os
env = os.environ
config = {"url": env["URL"], "device": env["SERIAL"], "token": env["PTT_TOKEN"]}
if env["CA"]:
    config["ca"] = open(env["CA"]).read()
print(json.dumps(config))
PY

adb install -r "$APK"
adb shell pm grant $PKG android.permission.RECORD_AUDIO
adb shell pm grant $PKG android.permission.ACCESS_FINE_LOCATION
adb shell settings put secure location_providers_allowed +gps # allume le GPS
# Wi-Fi éteint, la radio peut quand même relever les Wi-Fi autour d'elle : localisation sans GPS.
adb shell settings put global wifi_scan_always_enabled 1
# Sans cette exemption, Android coupe le réseau de l'app pendant les longues veilles.
adb shell dumpsys deviceidle whitelist +$PKG
# Le contrôle Play Protect du Play Store plante sur la PNC360S et bloque les mises à jour à distance.
# Il ne vérifie que les apps installées hors du Play Store. Pour le remettre : valeur 1.
adb shell settings put global package_verifier_enable 0
# Propriétaire de l'appareil : les mises à jour à distance s'installent sans confirmation.
# Refusé si un compte (Google ou autre) existe sur la radio : elle demandera alors de confirmer.
adb shell dumpsys device_policy | grep -qF "ComponentInfo{$PKG/" \
  || adb shell dpm set-device-owner $PKG/.Owner \
  || { echo "Mises à jour à distance : la radio demandera une confirmation à chaque installation."
       adb shell settings put secure install_non_market_apps 1 # Android 7
       adb shell appops set $PKG REQUEST_INSTALL_PACKAGES allow || true; } # Android 8 et plus
adb shell mkdir -p $DIR
adb push "$CONFIG" $DIR/config.json
# « -S » relance l'app pour qu'elle lise la nouvelle configuration.
adb shell am start -S -n $PKG/.MainActivity
echo "Radio $SERIAL prête."
