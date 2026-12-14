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
- [ ] Position approximative par le réseau quand le GPS ne capte pas, avec un service gratuit.
- [x] Alarmes SOS : touche d'urgence, alerte console sonore, acquittement.
- [ ] Micro ouvert automatique après un SOS, en option.
- [x] Historique des appels avec enregistrement et réécoute.
- [x] Poste dispatcher web : parole et écoute depuis le navigateur, carte et alarmes.
- [x] Poste dispatcher web : appels privés.
- [ ] Personnalisation logo + nom de l'organisation.
- [ ] Interface tactile de l'app pour la PNC550.

**Livrable** : périmètre fonctionnel demandé couvert pour une organisation.

## Demandes du terrain (décembre 2026)
- [x] Batterie des radios dans la console, avec demande de recharge.
- [x] Indicateur en direct « Serveur en ligne ».
- [x] Bip chaque minute sur une radio déconnectée.
- [x] Contrôle des ports et des flux du serveur.
- [ ] LED de la radio : rouge clignotant déconnectée, vert continu en communication, si la PNC360S le permet.
- [x] Rôles de la console : opérateur ou administrateur.
- [x] Journaux de débogage dans la console, pour l'administrateur.
- [ ] Tableau de bord : données consommées et communications par radio et par groupe.
- [ ] Alarmes de maisons, d'appartements et de magasins dans la console, une fois le matériel choisi.

## Phase 3 — Console TENEZIS et licences (3 à 4 semaines)
- [ ] `tenezis-admin` : organisations, abonnements, inventaire radios, fonctionnalités activées.
- [ ] Licences signées Ed25519, synchronisation automatique avec les instances, période de grâce.
- [ ] Activation/désactivation des fonctions côté instance et côté app selon la licence.
- [ ] Supervision des instances ; script de création d'une nouvelle instance.

**Livrable** : TENEZIS crée et pilote ses clients sans intervention technique.

## Phase 4 — Industrialisation et extensions
- [ ] Mises à jour OTA de l'app Android.
- [ ] Prise en charge d'autres modèles de radios (table de touches configurable, mode apprentissage).
- [ ] 2FA admins, rôles fins, rapports (temps de parole, alarmes).
- [ ] Sauvegardes automatisées, supervision Prometheus/Grafana, tests de charge.
- [ ] Étude d'une instance multi-organisations si le nombre de clients le justifie.
