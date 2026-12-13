# Radio Test

App de diagnostic de la phase 0. Elle vérifie sur une vraie radio que nos apps peuvent capter le PTT et le SOS, et mesure les latences audio et réseau. Ce n'est pas l'app « TENEZIS PTT ».

## Compiler et installer

Il faut un JDK 17 ou plus récent, et `ANDROID_HOME` pointant vers le SDK Android avec le NDK 28.2.13676358 et CMake 3.22.1. La première compilation télécharge Opus 1.6.1.

```bash
./gradlew assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
adb shell pm grant com.tenezis.radiotest android.permission.RECORD_AUDIO
adb shell am start -n com.tenezis.radiotest/.MainActivity
adb logcat -s RadioTest
```

Tenir le PTT enregistre la voix, le relâcher la rejoue.

## Mesures

Latence audio (un bip par seconde, volume haut, pièce calme) :

```bash
adb shell am start -n com.tenezis.radiotest/.MainActivity --es test audio --ei rate 48000 --ez fast true
```

Sans `fast`, Android utilise la voie de lecture normale, plus lente d'environ 150 ms sur la PNC360S.

Latence UDP : lancer `python3 echo_udp.py` sur une machine joignable par la radio, puis :

```bash
adb shell am start -n com.tenezis.radiotest/.MainActivity --es test udp --es host ADRESSE --ei port 50000
```

## Voix par le serveur

Voir [voice-proto](../voice-proto/README.md) pour lancer le serveur et le correspondant.

```bash
adb shell am start -n com.tenezis.radiotest/.MainActivity --es test voice --es host ADRESSE
adb shell am start -n com.tenezis.radiotest/.MainActivity --es test e2e --es host ADRESSE
```

`voice` : le PTT parle dans le groupe 1. `e2e` : mesure la latence complète (correspondant en mode `-live`).

## Fichiers

- `HardwareKeys.kt` : codes des touches de la PNC360S
- `KeyService.kt` : service au premier plan qui reçoit PTT et SOS
- `Audio.kt` : enregistrement, réécoute et latence audio
- `UdpLatency.kt` et `echo_udp.py` : latence réseau
- `VoiceClient.kt` : parole, réception et lecture par le serveur
- `OpusCodec.kt` et `cpp/` : compression de la voix avec libopus
- `VoiceLevel.kt` : remonte le niveau de la voix avant l'envoi
