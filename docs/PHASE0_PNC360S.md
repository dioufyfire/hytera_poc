# Phase 0 : résultats sur PNC360S

Essais du 13/12/2026 sur une PNC360S, avec l'app [radio-test](../tools/radio-test/README.md).

## Conclusion

Une app Kotlin ordinaire, sans droits système, reçoit le PTT et le SOS à l'appui et au relâchement. Le micro et le haut-parleur fonctionnent. Aucun point bloquant n'a été trouvé pour l'app Android, mais la 4G et la PNC550 restent à tester.

## Appareil

| | |
|---|---|
| Système | Android 7.1.2 (API 25), correctif de sécurité de septembre 2017 |
| Processeur | msm8909, 32 bits uniquement (`armeabi-v7a`) |
| Mémoire | 900 Mo, dont environ 45 Mo libres hors cache pendant les essais |
| Écran | 160x128 |

La bibliothèque Opus doit donc être compilée pour `armeabi-v7a`.

## Touches

| Touche | Code Android | Scancode | Diffusion constructeur |
|---|---|---|---|
| PTT | 142 (`F12`) | 88 | oui |
| SOS | 132 (`F2`) | 62 | oui |
| Haut / bas | 19 / 20 | non relevé | non observée |
| OK | 66 (`ENTER`) | 28 | non observée |
| Retour | 4 | 158 | non observée |
| Volume + / − | 24 / 25 | 115 / 114 | non observée |

Diffusion à écouter : `key.intent.action.onkeyevent`, avec les extras entiers `action` (0 = appui, 1 = relâchement) et `keycode`. Le récepteur doit être enregistré par un service au premier plan.

Le firmware émet aussi `com.slacorp.eptt.android.PTT_PRESS`, `PTT_RELEASE`, `START_EMERGENCY_CALL` et `CANCEL_EMERGENCY_CALL`. Seule `PTT_RELEASE` nous sert, pour réagir plus vite au relâchement.

| Situation | Résultat |
|---|---|
| App à l'écran | PTT et SOS reçus |
| Autre app à l'écran | PTT reçu par la diffusion |
| Radio débranchée, écran éteint environ 1 min, notre app au premier plan | le PTT réveille l'écran et est reçu |
| Écran éteint, autre app au premier plan (appui simulé par ADB) | le PTT réveille l'écran et est reçu |

Les veilles longues (plusieurs heures sur batterie) ne sont pas testées.

## Conflit avec une autre app PTT

L'app Shanli (`com.shanlitech.ptt`) écoutait la même diffusion et tentait de prendre la parole à chaque appui, même en arrière-plan. Toute autre app PTT doit être désactivée ou désinstallée lors de la préparation des radios.

## Latences

| Mesure | Résultat |
|---|---|
| Audio aller-retour, haut-parleur vers micro | médiane 288 à 292 ms sur 32 bips |
| Ouverture du micro après l'appui | 146 à 213 ms |
| UDP aller-retour en Wi-Fi local, 3 séries de 100 paquets | médiane 8 à 12 ms, maximum 719 ms, 8 pertes sur 300 |

La mesure audio comprend les tampons d'enregistrement et de lecture, sans optimisation. La voie rapide décrite plus bas la réduit de moitié. Les pics en Wi-Fi confirment le besoin d'un tampon de gigue.

## Prototype voix

Essais avec [voice-proto](../tools/voice-proto/README.md) : la radio parle au serveur, et un correspondant sur le Mac remplace la deuxième radio. Wi-Fi local, Opus à 16 kbit/s, paquets de 60 ms.

| Mesure | Résultat |
|---|---|
| Audio seul, voie normale à 48 kHz | 280 ms |
| Audio seul, voie rapide à 48 kHz | 130 à 132 ms |
| Bout en bout avec voie rapide | 256 à 289 ms |
| Encodage d'un paquet de 60 ms | environ 7 ms |
| Essai vocal, 3 messages, 218 paquets | aucune perte, aucune coupure |

Il faut donc lire en 48 kHz avec `FLAG_LOW_LATENCY`. Le bout en bout comprend deux passages par le serveur, une réserve de lecture de 60 ms, le haut-parleur et le micro.

Les mesures se font à un volume de 11 sur 15. Au maximum, elles deviennent irrégulières (bout en bout de 295 à 415 ms), sans doute parce que le bip sature et est détecté en retard.

Mamadou a jugé la voix claire mais faible, volume au maximum. Le signal du micro est bas (crête relevée à 3345 sur 32767), l'app remonte donc le niveau avant l'envoi (`VoiceLevel.kt`). Mamadou juge le volume bon avec cette correction ; l'essai sur le terrain reste à faire.

### Bruit au relâchement du PTT

Le micro capte le bouton : petits bruits jusqu'à environ 80 ms avant que l'app apprenne le relâchement, puis le clic. Trois mesures le suppriment, ce que Mamadou a confirmé à l'écoute, dernier mot complet :

- arrêt sur `com.slacorp.eptt.android.PTT_RELEASE`, émise environ 20 ms avant l'autre diffusion ;
- chaque trame attend 40 ms avant l'envoi, et celle du relâchement est jetée ;
- la fin du message est éteinte en 60 ms au lieu d'être coupée net.

Avec cette attente, le bout en bout mesuré passe à environ 340 ms (335 à 401 ms selon les bips). C'est plus que les 40 ms attendues ; l'écart n'est pas expliqué.

## Points d'attention

- **Horloge** : la radio affichait le 8 novembre 2024, même après connexion au Wi-Fi. Mamadou l'a réglée à la main. Le serveur de temps par défaut est `asia.pool.ntp.org`, et les requêtes échouaient. Une date fausse peut faire échouer la validation des certificats TLS.
- **SIM** : détectée, mais la radio n'était enregistrée sur aucun réseau mobile (urgences uniquement).

## Reste à faire

- [ ] Latence et pertes UDP en 4G, avec un serveur public
- [ ] Voix d'une radio à une autre par le serveur (prototype prêt, il manque une deuxième radio)
- [ ] Correction automatique de l'horloge
- [ ] PTT après une longue veille sur batterie
- [ ] Volume sur le terrain, dans le bruit
- [ ] Mêmes essais sur la PNC550
