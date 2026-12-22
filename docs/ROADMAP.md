# Feuille de route

Durées indicatives pour 1 développeur à temps plein ; elles seront affinées après la phase 0.

## Phase 0 — Validation technique (1 à 2 semaines)
Objectif : lever les risques avant d'écrire le produit.
- [ ] Capturer les événements des touches **PTT** et **urgence** sur PNC360S **et PNC550** (`getevent`, `logcat`, récepteur de diffusions) et vérifier si l'app PoC Hytera peut être désactivée.
- [ ] Prototype Android : enregistrement micro → Opus (NDK) → UDP → lecture sur une 2e radio. Mesurer latence et consommation data.
- [ ] Vérifier que l'UDP passe sur les SIM utilisées (sinon repli WSS prioritaire).
- [ ] Préparer le serveur d'hébergement (Docker, domaine, TLS).
- [ ] Figer le protocole v1 (`proto/`).

**Livrable** : rapport de faisabilité + démo voix radio → serveur → radio.

## Phase 1 — MVP « appel de groupe » (4 à 6 semaines)
- [ ] `ptt-server` : authentification radio, présence, groupes, floor control, relais Opus UDP + repli WSS.
- [ ] Licence minimale (fichier signé statique : expiration, nb max de radios).
- [ ] App Android : service premier plan, touche PTT matérielle, choix du groupe au pavé, tonalités, reconnexion automatique, démarrage au boot.
- [ ] Console org. : connexion admin, liste des radios (activer/désactiver), gestion des groupes.
- [ ] Déploiement Docker Compose + script ADB de provisionnement.

**Livrable** : une organisation pilote utilise les appels de groupe sur ses PNC360S.

## Phase 2 — Fonctions de base complètes (4 à 6 semaines)
- [x] Appels privés 1-à-1.
- [x] Messagerie texte (groupe/privé, hors-ligne, accusés).
- [x] GPS : remontée périodique, carte en direct.
- [ ] GPS : historique de trajets.
- [x] Position par les Wi-Fi et les antennes quand le GPS ne capte pas, avec Google (payant au-delà d'une part gratuite, désactivé par défaut).
- [x] Alarmes SOS : touche d'urgence, alerte console sonore, acquittement.
- [ ] Micro ouvert automatique après un SOS, en option.
- [x] Historique des appels avec enregistrement et réécoute.
- [x] Poste dispatcher web : parole et écoute depuis le navigateur, carte et alarmes.
- [x] Poste dispatcher web : appels privés.
- [ ] Personnalisation logo + nom de l'organisation (console faite, rapports à venir).
- [ ] Interface tactile de l'app pour la PNC550.

**Livrable** : périmètre fonctionnel demandé couvert pour une organisation.

## Demandes du terrain (décembre 2026)
- [x] Batterie des radios dans la console, avec demande de recharge.
- [x] Indicateur en direct « Serveur en ligne ».
- [x] Bip chaque minute sur une radio déconnectée.
- [x] Contrôle des ports et des flux du serveur.
- [x] LED de la radio : rouge clignotant déconnectée, vert continu en communication.
- [x] Rôles de la console : opérateur ou administrateur.
- [x] Journaux de débogage dans la console, pour l'administrateur.
- [x] Tableau de bord : données consommées et communications par radio et par groupe.
- [ ] Alarmes de maisons, d'appartements et de magasins dans la console, une fois le matériel choisi.
- [x] Mise à jour de l'app à distance (OTA) : dépôt d'une version dans la console, téléchargement et installation par les radios, suivi des versions. L'installation sans confirmation demande un réglage de chaque radio par USB, une seule fois.
- [ ] Batterie, première étape : mesurer la baisse de niveau par heure et par radio, regrouper les signaux de présence (aujourd'hui 15, 20 et 30 s, chacun de son côté), espacer le GPS quand la radio ne bouge pas.
- [ ] Batterie, deuxième étape : laisser le processeur dormir entre deux signaux, sans retarder les appels ni les SOS.
- [ ] 3G, première étape : type de réseau visible dans la console et le journal, réserve de son plus grande et débit réduit en 3G.
- [ ] 3G, deuxième étape : réglages d'après les mesures faites sur le terrain.

## Avant les premiers clients (décembre 2026)
Dans cet ordre, choisi à partir du comparatif avec Pocstars :
- [x] Design revu de la console, nom, couleur et logo du client.
- [x] Annonce générale : parler à toutes les radios d'un coup.
- [x] Travailleur isolé : la radio demande un appui régulier, sans réponse l'alarme part comme un SOS.
- [x] Alertes automatiques : batterie faible, radio hors ligne pendant le service, arrêt prolongé, vitesse excessive.
- [x] Rejeu des trajets : garder les positions et rejouer le parcours d'une radio sur une période.
- [x] Zones : dessiner un site ou une zone interdite, alerte à l'entrée ou à la sortie.
- [x] Rapports PDF et CSV aux couleurs du client : activité, alarmes et délais de réponse, trajets.
- [x] Console plus lisible : icônes avec bulle, horloge, menus de la carte et des zones, points d'intérêt.
- [x] Bandeau d'alertes compact : une ligne avec un compteur par type, panneau trié par gravité.
- [x] App mobile du superviseur (Android, sur téléphone), hybride : la console web dans l'app, avec veille des SOS écran éteint, micro et bouton PTT physique. Voir [android/superviseur](../android/superviseur/README.md).
- [ ] App du superviseur, suite : écoute d'un groupe app en arrière-plan, essais sur le terrain.

Règle à partir de décembre 2026 : chaque nouvelle fonction de la console est pensée pour l'app du superviseur aussi. L'app affiche la console web : une fonction de la console y est donc tout de suite, à condition qu'elle reste utilisable sur un écran de téléphone (essai à 390 pixels de large).

## Phase 3 — Console TENEZIS et licences (3 à 4 semaines)
- [ ] `tenezis-admin` : organisations, abonnements, inventaire radios, fonctionnalités activées.
- [ ] Licences signées Ed25519, synchronisation automatique avec les instances, période de grâce.
- [ ] Activation/désactivation des fonctions côté instance et côté app selon la licence.
- [ ] Supervision des instances ; script de création d'une nouvelle instance.

**Livrable** : TENEZIS crée et pilote ses clients sans intervention technique.

## Phase 4 — Industrialisation et extensions
- [ ] Prise en charge d'autres modèles de radios (table de touches configurable, mode apprentissage).
- [ ] 2FA admins, rôles fins, rapports (temps de parole, alarmes).
- [ ] Sauvegardes automatisées, supervision Prometheus/Grafana, tests de charge.
- [ ] Étude d'une instance multi-organisations si le nombre de clients le justifie.
