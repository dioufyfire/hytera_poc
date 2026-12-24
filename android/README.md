# PoC Pro

Ce dossier contient deux apps : celle des radios (`app`, décrite ici) et celle du superviseur (`superviseur`, voir [son README](superviseur/README.md)).

App Android des radios. Elle se connecte à [ptt-server](../server/README.md) selon [docs/PROTOCOLE.md](../docs/PROTOCOLE.md). Pensée d'abord pour la Hytera PNC360S : Android 7, écran 160x128 sans tactile.

## Utilisation

- **PTT** : tenir, attendre le bip, parler, relâcher. Fonctionne aussi quand l'app n'est pas à l'écran.
- **Touches du haut** (PNC360S) : à gauche **Menu / OK** (ouvrir le menu, entrer, valider), à droite **Retour**. Le bas de l'écran rappelle leur rôle : « Menu » ou « OK » à gauche, « Retour » à droite quand il a un effet.
- **Haut / bas** : sur l'écran principal, choisir un autre groupe puis OK pour le rejoindre (le choix est retenu) ; dans un menu, faire défiler.
- **Menu** : Voice Replay (s'il y a des messages manqués), Contacts (la Console en premier, puis les radios en ligne, pour un appel privé ; la console reçoit l'appel dès qu'elle est ouverte, même sans écouter de groupe), Messages (écrire au groupe, relire les 20 derniers messages lus), Groupes, Paramètres (volume du haut-parleur, informations : version, radio, serveur, réseau, batterie). Retour remonte d'un niveau ; sans touche pendant 15 secondes, le menu se ferme. Pendant un appel, PTT pour parler et OK pour raccrocher. La radio appelée sonne toutes les 5 secondes jusqu'à ce qu'elle réponde avec le PTT.
- **Message reçu**, fond bleu : haut / bas pour lire la suite, OK pour répondre avec un texte tout prêt, Retour pour fermer.
- **Messages manqués**, fond bleu et LED bleue qui clignote : après une coupure du réseau, la radio affiche combien de messages du groupe elle a manqués (5 au plus, de moins de 10 minutes). Menu puis Voice Replay les rejoue, du plus ancien au plus récent ; OK ou Retour arrête. Retour sans rejeu les oublie. Le direct et le PTT passent toujours avant.
- **SOS** : tenir 1,5 seconde. La radio sonne trois notes montantes quand le serveur a reçu l'alerte, et celles du groupe sonnent. Seul un responsable y met fin, dans la console.
- **Travailleur isolé**, si la console l'a réglé pour la radio : sans appui sur une touche pendant le temps choisi, la radio bipe et affiche « Tout va bien ? ». N'importe quelle touche répond. Sans réponse dans la minute, elle part en SOS, marqué « Travailleur isolé » dans la console.
- **Annonce générale** : la console parle à toutes les radios à la fois ; l'écran affiche « Annonce : » et le nom de la console.
- Fond orange : alerte SOS en cours. Fond rouge : vous parlez. Fond vert : quelqu'un parle.

## Compiler

Il faut un JDK 17 ou plus récent et `ANDROID_HOME`, avec le NDK 28.2.13676358 et CMake 3.22.1. La première compilation télécharge Opus 1.6.1.

```bash
./gradlew testDebugUnitTest assembleDebug lintDebug
```

## Préparer une radio

Désinstaller ou désactiver d'abord toute autre app PTT, puis enrôler la radio sur le serveur avec son numéro de série ADB et la brancher :

```bash
PTT_TOKEN=JETON ./provision.sh wss://ptt.exemple.com/v1/radio
```

Depuis un PC Windows, créer d'abord un kit avec la dernière app compilée, puis l'envoyer sur le PC et suivre son `LISEZMOI.txt`. Le kit ne contient aucun jeton :

```bash
windows/creer-kit.sh
```

Toutes les radios doivent recevoir une app compilée sur le même poste : Android refuse une mise à jour signée par un autre. Sauvegarder `~/.android/debug.keystore` : sans lui, plus aucune radio ne pourra être mise à jour.

## Mise à jour à distance

Une fois la radio préparée avec cette version, les suivantes se publient depuis la console, onglet Application, avec l'APK de `app/build/outputs/apk/debug`. Le numéro de version suit le nombre de commits : compiler après le dernier commit. Pour essayer d'abord, publier pour une ou deux radios seulement.

La préparation rend l'app propriétaire de l'appareil (`dpm set-device-owner`), ce qui permet d'installer sans confirmation. Android le refuse si un compte existe sur la radio : elle demande alors de confirmer chaque installation. La préparation coupe aussi le contrôle Play Protect du Play Store (`package_verifier_enable` à 0) : sur la PNC360S il plante à chaque installation faite par l'app, qui reste alors bloquée. Il ne concerne que les apps installées hors du Play Store, et se remet avec la valeur 1.

Avant de désinstaller l'app, lui faire rendre ce rôle, radio branchée :

```bash
adb shell am broadcast -a com.tenezis.pocpro.RENDRE_LA_RADIO -n com.tenezis.pocpro/.OwnerRelease
```

Avec un serveur de test, ajouter le chemin de son certificat. L'app n'accepte alors que ce certificat.

L'horloge de la radio doit être juste, sinon le certificat du serveur est refusé.

## Logo

Les icônes viennent de la maquette PoC Pro de décembre 2026, pour les deux apps :

- icône principale : `res/mipmap-*/ic_launcher.png` (Android 7 et avant, dont la PNC360S) ;
- icône adaptative : `res/mipmap-anydpi-v26/ic_launcher.xml`, avec ses trois calques dans `res/drawable-nodpi/` (premier plan, arrière-plan, monochrome) ;
- icône de notification : `res/drawable-*/ic_notification.png`, blanche sur fond transparent.

Le fond d'écran de la radio au repos est `app/src/main/res/drawable-nodpi/fond_radio.png` (320 x 256, le double de l'écran de la PNC360S). Pour en changer, remplacer ces images en gardant leurs noms et leurs tailles.

## Position

Quand le suivi est actif pour la radio dans la console, l'app envoie sa position chaque minute, et toutes les 10 secondes pendant son SOS. Le GPS doit être allumé et autorisé, ce que fait `provision.sh`. Sur une radio déjà préparée, le relancer ou l'autoriser à la main :

```bash
adb shell pm grant com.tenezis.pocpro android.permission.ACCESS_FINE_LOCATION
adb shell settings put secure location_providers_allowed +gps
```

Le GPS a besoin du ciel : à l'intérieur, la console garde la dernière position connue, avec son heure. Si l'administrateur a activé la localisation sans GPS, la radio relève alors les Wi-Fi et antennes autour d'elle. Pour qu'elle voie les Wi-Fi même quand son Wi-Fi est éteint, ce que fait aussi `provision.sh` :

```bash
adb shell settings put global wifi_scan_always_enabled 1
```

## Code

- `PttService` : connexion, touches et prise de parole ; tourne en permanence
- `ServerLink` et `VoiceProtocol` : WebSocket, UDP et chiffrement
- `Talker`, `VoiceLevel`, `Player`, `Audio` : micro, niveau de la voix, lecture et bips
- `Sos` : notre alerte, gardée jusqu'à sa prise en charge
- `BatteryWatch` : niveau de la batterie, envoyé à la console
- `Led` : LED rouge clignotante hors connexion, verte pendant une communication
- `Locator` : position GPS
- `Surroundings` : Wi-Fi et antennes captés, quand le GPS échoue
- `Updater` et `Owner` : mise à jour à distance
- `MainActivity` et `PttState` : écran
- `HardwareKeys` : touches de la PNC360S
- `Config`, `provision.sh` et `windows/` : préparation d'une radio

## Réglage 4G

La carte SIM doit utiliser l'APN Internet de l'opérateur, pas son APN WAP : celui-ci passe par un proxy et bloque la connexion au serveur, alors que la radio affiche bien la 4G. Constaté avec Orange (60801) : `wap` ne marche pas, `internet` marche. Le réglage est dans les paramètres de réseau mobile de la radio, et il est à vérifier sur chaque radio.
