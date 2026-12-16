# PoC Pro Superviseur

App Android du superviseur, pour un téléphone Android 8 ou plus récent. Elle affiche la console web du serveur : chaque fonction de la console est donc aussi dans l'app, sans rien écrire deux fois. Ce que le web fait mal est fait par l'app elle-même :

- **Veille des SOS** : l'app garde une liaison ouverte avec le serveur, même écran éteint ou app fermée, et après un redémarrage du téléphone. Un SOS allume l'écran et sonne comme un réveil jusqu'à ce qu'on ouvre la notification ; elle disparaît quand un responsable prend le SOS en charge. Les alertes automatiques (batterie, zone, vitesse, hors ligne) font une notification discrète. Quand la console est à l'écran, c'est elle qui sonne.
- **Micro** : demandé à la première prise de parole.
- **Bouton PTT physique** : le bouton PTT d'un téléphone Hytera, ou celui d'un kit piéton, fait comme la barre d'espace de la console.
- **Fichiers** : le choix d'un logo ou d'une version de l'app des radios ouvre le sélecteur du téléphone.

## Utilisation

Au premier lancement, saisir l'adresse du serveur (par exemple `pocpro.tenezis.pro`), puis se connecter avec un compte de la console. La veille des SOS démarre avec la connexion : la notification « Veille des SOS active » le confirme. Pour changer de serveur, effacer les données de l'app dans les réglages d'Android.

Seul un vrai certificat est accepté, sauf pour un serveur d'essai sur l'ordinateur du développeur (`10.0.2.2` depuis l'émulateur, `127.0.0.1`).

## Compiler

Depuis le dossier `android` :

```bash
./gradlew :superviseur:assembleDebug :superviseur:lintDebug
```

L'APK est dans `superviseur/build/outputs/apk/debug/`. Il s'installe comme toute app hors Play Store (autoriser les sources inconnues), ou par `adb install`.

## Limites connues

- L'écoute d'un groupe s'arrête quand l'app n'est plus à l'écran. La veille des SOS, elle, continue.
- Les rapports PDF s'enregistrent par le partage d'impression d'Android ; à vérifier sur le terrain.
