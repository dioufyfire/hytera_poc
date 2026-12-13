# Phase 0 : résultats sur PNC360S

Essais du 13/12/2026 sur une PNC360S, avec l'app [radio-test](../tools/radio-test/README.md).

## Conclusion

Une app Kotlin ordinaire, sans droits système, reçoit le PTT et le SOS à l'appui et au relâchement. Le micro et le haut-parleur fonctionnent. Aucun point bloquant n'a été trouvé pour l'app Android, mais la 4G, le codec Opus et la PNC550 restent à tester.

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

Le firmware émet aussi `com.slacorp.eptt.android.PTT_PRESS`, `PTT_RELEASE`, `START_EMERGENCY_CALL` et `CANCEL_EMERGENCY_CALL`. Nous ne les utilisons pas.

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

La mesure audio comprend les tampons d'enregistrement et de lecture, sans optimisation. L'objectif de 400 ms de bout en bout sera difficile à tenir sans réduire ces tampons, car le réseau et le regroupement des trames s'y ajoutent. Les pics en Wi-Fi confirment le besoin d'un tampon de gigue.

## Points d'attention

- **Horloge** : la radio affichait le 8 novembre 2024, même après connexion au Wi-Fi. Le serveur de temps par défaut est `asia.pool.ntp.org`, et les requêtes échouaient. Une date fausse peut faire échouer la validation des certificats TLS.
- **SIM** : détectée, mais la radio n'était enregistrée sur aucun réseau mobile (urgences uniquement).

## Reste à faire

- [ ] Latence et pertes UDP en 4G, avec un serveur public
- [ ] Voix Opus d'une radio à une autre par le serveur
- [ ] Réduction de la latence audio
- [ ] Correction de l'horloge
- [ ] PTT après une longue veille sur batterie
- [ ] Mêmes essais sur la PNC550
