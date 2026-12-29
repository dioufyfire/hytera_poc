# Console web

Administration d'une organisation : radios, groupes et activité en direct. Faite avec React, TypeScript et Vite. L'API est décrite dans [docs/API_CONSOLE.md](../docs/API_CONSOLE.md).

Il faut Node.js 22 ou plus récent et pnpm.

## Développer

Lancer d'abord `ptt-server` sur le port 8443 (voir [server/README.md](../server/README.md)), puis :

```bash
pnpm install
pnpm dev
```

La console s'ouvre sur http://localhost:5173 et se met à jour à chaque fichier enregistré. Utiliser Chrome, Edge ou Firefox : Safari refuse le cookie de connexion sur une adresse `http`.

## Compiler

```bash
pnpm build
```

Le serveur sert ensuite le résultat avec `ptt-server serve -console ../console-web/dist`.

## Code

- `src/api.ts` : appels au serveur et types
- `src/App.tsx` : connexion et mise à jour de l'état
- `src/Console.tsx` : écran principal
- `src/Tabs.tsx` : onglets et leurs pages ; une nouvelle page se range dans un des cinq onglets
- `src/DeviceList.tsx` : liste des radios, en cartes ou en tuiles sur un téléphone
- `src/Holder.tsx`, `src/Staff.tsx` : affectation des radios et employés
- `src/Alarms.tsx`, `src/siren.ts` : alertes SOS et sirène
- `src/ServerStatus.tsx` : indicateur « Serveur en ligne »
- `src/Batteries.tsx` : niveau des batteries et alerte à 20 % et moins
- `src/brand.ts`, `src/BrandDialog.tsx` : nom, couleur et logo du client
- `src/Dashboard.tsx` : données et communications, pour les administrateurs
- `src/Logs.tsx` : journal du serveur en direct, pour les administrateurs
- `src/Users.tsx` : comptes et droits, pour les administrateurs
- `src/Map.tsx` : carte des positions, avec Leaflet
- `src/gather.ts` : regroupement des radios superposées, et leur éventail
- `src/Usage.tsx` : usages des radios et leurs icônes sur la carte
- `src/ground.ts` : fond des cartes, OpenStreetMap ou Google
- `src/NearbyDialog.tsx` : réglages de la localisation sans GPS
- `src/voice.ts`, `src/VoiceBar.tsx`, `src/capture.worklet.js` : écoute et parole dans un groupe, avec WebCodecs
- `src/Messages.tsx`, `src/TextsDialog.tsx` : messages écrits et réponses rapides
- `src/History.tsx`, `src/AlarmHistory.tsx`, `src/RecordingDialog.tsx` : historique des voix et des alarmes, réécoute et réglage de l'enregistrement
- `src/DeviceDialogs.tsx`, `src/GroupDialogs.tsx`, `src/PasswordDialog.tsx` : fenêtres
- `src/ui.tsx` : éléments partagés
- `src/style.css` : couleurs et mise en page
