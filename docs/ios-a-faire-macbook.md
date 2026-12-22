# À faire par la session du MacBook (iOS)

Noté le 22/12/2026 depuis la VM .27, MacBook inaccessible. À lire en premier à la reprise, avec `PLAN.md` (11.3, 11.4, phase 13) et `docs/ios.md`.

Les points marqués **Proposition** complètent le plan validé le 22/12 : les confirmer avec Kylian dans le plan de la session, avant de coder.

## Constat du 22/12/2026 sur l'iPhone

Version installée : celle de la 11.2 (Live Activity de l'étude 11.1). Kylian signale une carte bloquée sur « Données périmées, du 11:35 ».

| Heure | Relevé |
|---|---|
| ≈ 7 h 01 | Lancement de la Live Activity, vue globale (déduit de « lancée il y a 8 h 37 ») |
| 11 h 35 | Dernière donnée reçue par la carte |
| 15 h 07 | Heure affichée par un widget |
| 15 h 10 min 08 s | « Dernière donnée » de l'app à l'ouverture, avant « Actualiser » |
| ≈ 15 h 34 | Carte encore signalée par Kylian, toujours à 11 h 35 |
| 15 h 38 min 26 s | « Actualiser » réussi, iPhone en 4G |
| 15 h 38 min 29 s | Journal : `relevé Live Activity (vue globale) : ended, lancée il y a 8 h 37` ; « 0 en cours », « Mettre à jour » et « Arrêter » grisés |

Ce qu'on en tire :

- Le serveur, l'accès et les widgets marchent. Seule la carte n'est pas mise à jour.
- **Avant la fin de l'activité** : les widgets lisent le serveur, mais ne transmettent rien à la carte (`SummaryProvider.timeline` et `RefreshIntent` n'appellent pas `LiveActivityController`). À l'ouverture, l'app recopie le dernier résumé enregistré sans relire le serveur (`ProjviewApp.swift`, cas `.active`).
- **Après la fin** : l'activité est `ended`, sans doute arrêtée par iOS à 8 h (heure exacte non observée). La carte reste affichée, figée. `LiveActivityController.running` l'ignore : « Actualiser » n'a donc aucun effet sur elle, et rien ne l'explique à l'écran.

## Ordre des tâches

### 0. Avant tout

- [ ] Chercher sur le MacBook du travail 11.3 ou HTTPS non poussé (`git status`, `git branch -vv`, worktrees). Aucune branche 11.3 sur GitHub le 22/12 : le pousser avant de continuer.
- [ ] Repartir de `origin/main` à jour (phases 12 et 13 fusionnées).

### 1. HTTPS local à clé épinglée (D46)

- [ ] Réseau local en `https://192.168.1.21:8443/api/mobile/summary`, dans l'app et l'extension. Empreinte SHA-256 de la clé publique (SubjectPublicKeyInfo, base64) : `XhxT7vM86BQYjB49mba4+xA4b722EFtKrk+h/NYV7tc=`.
- [ ] Toute autre clé est refusée avant l'envoi de la requête, puis passage par le tunnel.
- [ ] Retirer l'exception ATS pour HTTP si elle ne sert plus.
- [ ] Pousser et faire fusionner cette partie par la session principale avant de coder la 11.3 (ordre fixé par la session principale). L'installation reste unique, à l'étape 4.

### 2. Live Activity (11.3)

Déjà dans le plan validé :

- [ ] Relire le serveur à chaque passage au premier plan, puis mettre à jour la carte et les widgets.
- [ ] Mémoriser la cible suivie et l'heure de lancement dans l'App Group ; « Arrêter » efface ce choix.
- [ ] À l'ouverture : remplacer une activité de plus de 4 h ; relancer automatiquement après 8 h ou une réinstallation (réglage pour couper) ; sinon proposer « Reprendre le suivi ».
- [ ] Bouton « Actualiser » sur la carte et dans l'îlot étendu (`LiveActivityIntent`).
- [ ] Essai limité : mise à jour de la carte à chaque lecture des widgets. Si iOS ne le permet pas, retirer le code et écrire la limite dans `docs/ios.md`.
- [ ] Îlot compact sans aucun texte : `CompactTrailing` affiche encore `Text("\(state.active)")` en dernier recours.
- [ ] Session suivie absente du résumé : garder le dernier état connu, avec « Plus dans le résumé ».
- [ ] Toucher sur la carte : ouvre la session suivie, ou celle de la ligne en vue globale ; noté dans le journal. Jamais confirmé sur l'iPhone.

**Proposition**, d'après le constat du 22/12 :

- [ ] Carte `ended` encore affichée : la traiter comme terminée, en lancer une neuve et essayer de retirer l'ancienne (`end(nil, dismissalPolicy: .immediate)`). À vérifier sur l'iPhone : il ne doit pas rester deux cartes.
- [ ] Distinguer l'arrêt par iOS (`ended`) du retrait à la main (`dismissed`) avec `activityState` quand iOS connaît encore l'activité, et ne se fier à la durée que sinon.
- [ ] Remplacer « 0 en cours » par un message clair, par exemple « Suivi arrêté par iOS après 8 h », avec « Reprendre le suivi ».
- [ ] « Mettre à jour » (section Live Activity) recopie seulement le résumé enregistré : le faire relire le serveur, ou le supprimer au profit d'« Actualiser ».

Tests à prévoir : décision à l'ouverture selon l'état (`active`, `stale`, `ended`, `dismissed`, inconnue), l'âge (moins de 4 h, 4 à 8 h, plus de 8 h), le réglage et un arrêt volontaire.

### 3. Relevé de fréquence, avant la réinstallation

- [ ] Relevé du 22/12 à 1 h 05 au 25/12 au matin : lignes `getTimeline` par format et lectures réussies. Résultats dans `docs/ios.md`.
- [ ] Ne pas toucher à « Vider le journal ». Kylian exporte le journal depuis l'iPhone avant l'expiration, **le 25/12 à 11 h 57**.

Après cette heure, l'app installée ne s'ouvre plus jusqu'à la réinstallation. La PWA et ses notifications ne dépendent pas de cette signature.

### 4. Installation unique (11.3 + HTTPS)

- [ ] `xcodebuild -allowProvisioningUpdates`, puis `xcrun devicectl device install app`, en Wi-Fi.
- [ ] Essais sur l'iPhone :
  - carte et îlot, plié et déplié ;
  - données relues à l'ouverture ;
  - bouton « Actualiser » de la carte ;
  - toucher sur la carte ;
  - avis de données périmées, app suspendue ;
  - activité laissée plus de 8 h, puis app ouverte : une seule carte, à jour ;
  - réseau local en HTTPS, puis tunnel en 4G.
- [ ] Une fois l'app validée, changer le jeton mobile (D46) : Vault et `.env` par la session principale avec Kylian, puis saisie dans l'app.

### 5. Ensuite

- [ ] Phase 13, partie iOS : bouton « Ouvrir dans Claude » ou « Ouvrir dans ChatGPT » sur la page de session. Le serveur envoie déjà `remote_id` dans le résumé ; il manque dans `ios/Shared/Summary.swift`. Reprendre les adresses et la validation de `web/src/lib/external.js` (D49). Une page web claude.ai au lieu de l'app sur iPhone vient d'un réglage d'iOS : appui long sur le lien, puis « Ouvrir dans Claude ».
- [ ] 11.4 : renouvellement tous les 7 jours et essai d'automatisation (`PLAN.md`).

À la fin : pousser la branche et résumer. `PLAN.md`, `docs/avancement.md` et `docs/decisions.md` restent modifiés par la session principale seulement.
