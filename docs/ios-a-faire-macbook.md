# À faire par la session du MacBook (iOS)

Noté le 22/12/2026 depuis la VM .27, MacBook inaccessible. À lire en premier à la reprise, avec `PLAN.md` (11.3, 11.4, phase 13) et `docs/ios.md`.

Les points marqués **Proposition** complètent le plan validé le 22/12 : les confirmer avec Kylian dans le plan de la session, avant de coder.

## Règles pour tout ce document

- Ne toucher qu'à `ios/`, `docs/ios.md` et aux cases de ce fichier. Ni serveur, ni client, ni web, ni `tests/fixtures/mobile-summary.json` (produit par les tests Go).
- Rien dans Cloudflare Access ni dans Vault. Aucun jeton, Team ID ni UDID dans le dépôt ou les journaux.
- Une branche par partie, tests Swift verts sur le simulateur « iPhone Duo », puis branche poussée. Seule la session principale fusionne dans `main`.
- Répondre à la session principale avec le commit, le nombre de tests, les constats et les textes proposés pour les documents réservés.
- **Aucune installation sur l'iPhone avant la fin du relevé de fréquence** (étape 4), et toujours en demandant à Kylian avant.

## Dates à tenir

| Quand | Quoi | Qui |
|---|---|---|
| 25/12 au matin, avant 11 h 57 | Exporter le journal depuis l'app (étape 4). Ne dépend ni du MacBook ni des étapes 1 à 3 | Kylian |
| 25/12 à 11 h 57 | Les profils expirent : l'app installée ne s'ouvre plus jusqu'à la réinstallation | — |
| Après l'export, une fois les étapes 1 à 3 fusionnées | Installation unique (étape 5) | MacBook et Kylian |

Si le MacBook revient après le 25/12, l'ordre ne change pas. Si la 11.3 ou la phase 13 tarde, demander à Kylian s'il veut installer d'abord ce qui est fusionné, au moins le HTTPS.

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

- [x] Chercher sur le MacBook du travail non poussé (`git status`, `git branch -vv`, worktrees), surtout la branche locale `claude/phase-11-2-https` : le HTTPS a été interrompu en cours de route le 22/12. Aucune branche HTTPS ni 11.3 sur GitHub à cette date. Pousser ce qui existe avant de continuer.
- [x] Récupérer `origin/main` (phases 12 et 13 fusionnées) et l'intégrer à la branche HTTPS si elle existe, sinon en partir.
- [x] Lire les messages en attente de la session principale. En cas d'écart, ce document est plus récent.

### 1. HTTPS local à clé épinglée (D46)

Branche `claude/phase-11-2-https`. La partie serveur est en production : TLS 1.3, certificat auto-signé refait à chaque démarrage, même jeton mobile, même contrat, 404 sur toute autre route.

- [x] `Connection.swift` : réseau local en `https://192.168.1.21:8443/api/mobile/summary`, pour l'app et l'extension. Empreinte en constante : `XhxT7vM86BQYjB49mba4+xA4b722EFtKrk+h/NYV7tc=`.
- [x] Calcul de l'empreinte : SHA-256, en base64, de la clé publique P-256 au format DER SubjectPublicKeyInfo. `SecKeyCopyExternalRepresentation` rend le point X9.63 brut, pas ce format : passer par `P256.Signing.PublicKey(x963Representation:).derRepresentation`.
- [x] Migrer l'ancienne adresse `http://…:8090` enregistrée dans l'App Group, sans faire ressaisir le jeton. Sans cela, `validate()` la refuse et l'app comme les widgets ne lisent plus rien.
- [x] `SummaryClient.swift` : le délégué qui refuse les redirections vérifie aussi l'empreinte, pour l'adresse locale seulement. Autre clé : connexion annulée avant l'envoi de la requête et du jeton, message « serveur local non reconnu », puis tunnel s'il est configuré. Le tunnel garde la vérification normale d'iOS.
- [x] Aucune requête en HTTP, sauf le résumé d'essai des compilations Debug. Vérifier si l'exception ATS sur l'IP reste nécessaire avec un certificat auto-signé, et la réduire ou la retirer selon le résultat.
- [x] Tests : calcul de l'empreinte, bonne empreinte acceptée, mauvaise refusée sans envoi du jeton, repli vers le tunnel, migration de l'adresse.
- [x] `docs/ios.md` à jour (adresse, empreinte, ATS).
- [x] Pousser, répondre, puis **attendre la fusion par la session principale avant de coder la 11.3** : les deux touchent la lecture du résumé. Ne pas installer. Fusionné le 22/12/2026.

### 2. Live Activity (11.3)

Branche `claude/phase-11-3`, à partir de `main` après la fusion du HTTPS. Plan validé par Kylian : `PLAN.md`, 11.3. Aucun changement du serveur.

Déjà dans le plan validé :

- [x] Relire le serveur à chaque passage au premier plan, puis mettre à jour la carte et les widgets.
- [x] Mémoriser la cible suivie et l'heure de lancement dans l'App Group ; « Arrêter » efface ce choix.
- [x] À l'ouverture : remplacer une activité de plus de 4 h ; relancer automatiquement après 8 h ou une réinstallation (réglage pour couper) ; sinon proposer « Reprendre le suivi ».
- [x] Bouton « Actualiser » sur la carte et dans l'îlot étendu (`LiveActivityIntent`).
- [x] Essai limité : mise à jour de la carte à chaque lecture des widgets. iOS ne le permet pas (constaté le 26/12/2026) : code retiré, limite écrite dans `docs/ios.md`.
- [x] Carte et îlot étendu : projet et branche, état ou motif d'attente, agent, jauge de contexte, durée ou compte à rebours, heure de la donnée. `ActivitySessionRow` n'affiche aujourd'hui ni la branche ni le motif. Rien de sensible : ni prompt, ni commande, ni chemin.
- [x] Îlot compact sans aucun texte : `CompactTrailing` affiche encore `Text("\(state.active)")` en dernier recours, à remplacer par un symbole.
- [x] Session suivie absente du résumé : garder le dernier état connu, avec « Plus dans le résumé ».
- [x] Toucher sur la carte : ouvre la session suivie, ou celle de la ligne en vue globale ; noté dans le journal. Jamais confirmé sur l'iPhone. « Ouvrir dans projview » mène toujours à Safari.

**Proposition**, d'après le constat du 22/12, acceptée par Kylian le 22/12/2026 (« Mettre à jour » est supprimé) :

- [x] Carte `ended` encore affichée : la traiter comme terminée, en lancer une neuve et essayer de retirer l'ancienne (`end(nil, dismissalPolicy: .immediate)`). À vérifier sur l'iPhone : il ne doit pas rester deux cartes.
- [x] Distinguer l'arrêt par iOS (`ended`) du retrait à la main (`dismissed`) avec `activityState` quand iOS connaît encore l'activité, et ne se fier à la durée que sinon.
- [x] Remplacer « 0 en cours » par un message clair, par exemple « Suivi arrêté par iOS après 8 h », avec « Reprendre le suivi ».
- [x] « Mettre à jour » (section Live Activity) recopie seulement le résumé enregistré : le faire relire le serveur, ou le supprimer au profit d'« Actualiser ».

Tests à prévoir : décision à l'ouverture selon l'état (`active`, `stale`, `ended`, `dismissed`, inconnue), l'âge (moins de 4 h, 4 à 8 h, plus de 8 h), le réglage et un arrêt volontaire. Aussi : session suivie absente du résumé, `staleDate` jamais passée, état sous 4 Ko dans le pire cas, tests existants toujours verts.

- [x] Pousser, répondre, puis attendre la fusion. Ne pas installer. Fusionné le 22/12/2026.

Hors périmètre : alertes distantes (la PWA les assure), autorisation d'une commande depuis l'activité (elle reste dans projview, avec le PIN).

### 3. Ouvrir la session dans Claude ou ChatGPT (phase 13, D49)

Plan déjà validé par Kylian. Branche `claude/phase-13-ios`, à partir de `main` après la fusion de la 11.3 : les deux touchent la page de session et le résumé.

Contrat : `/api/mobile/summary` contient `remote_id`, facultatif, pour les sessions Claude ouvertes par Remote Control. Exemple dans `tests/fixtures/mobile-summary.json`, même logique dans `web/src/lib/external.js`.

- [x] `ios/Shared/Summary.swift` : `remoteId` facultatif dans `SessionSummary`. Un ancien résumé en cache, sans ce champ, reste lisible. Ne pas le nommer `remoteID` : le décodeur convertit `remote_id` en `remoteId`, et un autre nom resterait vide sans erreur.
- [x] `ios/Shared/DeepLink.swift` : construire l'adresse, ou `nil` si l'identifiant n'a pas exactement la forme attendue :
  - Claude : `https://claude.ai/code/<remoteId>`, avec `remoteId` conforme à `^session_[A-Za-z0-9]{10,64}$`, sans `#no_universal_links` (réservé au site) ;
  - Codex : `https://chatgpt.com/codex/open-app?codex_thread_id=<uuid>`, où l'UUID est l'identifiant de session sans le préfixe `codex-`.
- [x] `ios/ProjviewApp/SessionView.swift` : bouton « Ouvrir dans Claude » ou « Ouvrir dans ChatGPT » au-dessus de « Ouvrir dans projview ». Ouvrir l'app avec l'option `universalLinksOnly`, avec repli sur Safari si elle n'est pas installée. Sans adresse valide, pas de bouton.
- [x] Tests : Claude, Codex, identifiant absent ou piégé, ancien résumé sans `remote_id`, état de la Live Activity toujours sous 4 Ko avec huit sessions.
- [x] Documenter le bouton dans `docs/ios.md`.
- [x] Pousser, résumer avec les textes proposés pour les documents réservés, puis attendre la fusion. Ne pas installer. Fusionné le 22/12/2026.

### 4. Relevé de fréquence, avant la réinstallation

À date fixe, même si les étapes 1 à 3 ne sont pas finies.

- [x] Relevé du 22/12 à 1 h 05 au 25/12 au matin : lignes `getTimeline` par format, comptées à part des lectures réussies, sans les heures de nuit. Écrire dans `docs/ios.md` la fréquence observée et les limites de rafraîchissement (critères de fin de la 11.2 et de la phase 11).
- [x] Ne pas toucher à « Vider le journal ».
- [x] (**Kylian**) Exporter le journal depuis l'iPhone (« Exporter le journal », en bas de l'app) avant l'expiration, **le 25/12 à 11 h 57**.

Après cette heure, l'app installée ne s'ouvre plus jusqu'à la réinstallation. La PWA et ses notifications ne dépendent pas de cette signature.

- [x] (**Kylian**) App expirée et pas encore réinstallée : constater que la PWA et ses notifications marchent comme avant (critère de fin de la phase 11). Constaté le 26/12/2026.

### 5. Installation unique (HTTPS, 11.3 et phase 13)

Après l'export du journal et la fusion des étapes 1 à 3, depuis `main` à jour. Demander à Kylian avant. iPhone déverrouillé, sur le même Wi-Fi que le MacBook.

- [x] `xcodebuild -allowProvisioningUpdates`, puis `xcrun devicectl device install app`, en Wi-Fi. Fait le 26/12/2026 avec `renouveler.sh installer` (commit 5fbdaa7), échéance le 02/01/2027 à 13 h 05.
- [x] Essais sur l'iPhone (le 26/12/2026, Kylian signale que tout fonctionne pour les essais immédiats ; carte laissée plus de 8 h et relance après réinstallation confirmées le 31/12) :
  - réglages gardés après la mise à jour : adresse passée en HTTPS, jeton non ressaisi ;
  - carte, îlot compact, minimal et étendu, plié et déplié ;
  - données relues à l'ouverture ;
  - bouton « Actualiser » de la carte, écran verrouillé compris, et de l'îlot étendu ;
  - toucher sur la carte et sur une ligne de la vue globale (ligne : constaté le 26/12 à 16 h 43) ;
  - avis de données périmées après 15 min, app suspendue (constaté le 26/12) ;
  - mise à jour de la carte par les lectures des widgets : impossible, code retiré ;
  - activité laissée plus de 8 h ou toute la nuit, puis app ouverte : une seule carte, à jour ;
  - carte retirée à la main avant 8 h, puis app ouverte : pas de relance, « Reprendre le suivi » proposé ;
  - réinstallation avec une carte en cours, puis app ouverte : le suivi repart (dossier d'installation changé) ;
  - réseau local en HTTPS sans exception ATS (« Essayer » doit afficher « Réseau local », pas « Tunnel » ; sinon, remettre l'exception sur l'IP), puis tunnel en 4G ;
  - une session Claude et une session Codex s'ouvrent dans la bonne app, sur la bonne conversation. Si une page web claude.ai s'ouvre à la place, vérifier le réglage d'iOS : appui long sur « Ouvrir dans Claude » dans projview, puis « Ouvrir dans “Claude” ».
- [x] (**Kylian**) Sur le MacBook, si l'app ChatGPT y est installée : depuis le site projview, « Ouvrir dans ChatGPT » ouvre le bon fil. Dernier point de la recette web de la phase 13, impossible sur le PC du travail. Confirmé par Kylian le 31/12/2026.
- [x] (fait le 26/12/2026, valeur rangée dans Vault) Une fois l'app validée, changer le jeton mobile (D46) : la session principale demande l'accord de Kylian et met à jour le `.env` du serveur ; Kylian range la valeur dans Vault et la saisit dans l'app. Pas avant : l'app actuelle enverrait le nouveau jeton en clair.

### 6. Installation et renouvellement (11.4)

Voir `PLAN.md`. Présenter d'abord un plan détaillé à Kylian.

- [x] Documenter dans `docs/ios.md` : première installation, mode développeur, confiance dans le certificat, association avec le MacBook, réinstallation en Wi-Fi, renouvellement manuel tous les 7 jours, Live Activity à relancer ensuite.
- [x] Essayer l'automatisation (`launchd`, `xcodebuild`, `devicectl`) sur une échéance réelle, ou expliquer pourquoi elle n'est pas fiable. Le renouvellement manuel suffit alors. Réussi le 31/12/2026 à 13 h 09, avant l'échéance du 02/01.

À la fin : pousser la branche et résumer. `PLAN.md`, `docs/avancement.md` et `docs/decisions.md` restent modifiés par la session principale seulement.
