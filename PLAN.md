# projview — plan du projet

Version 1 du plan, 11 décembre 2026. Nom de travail : `projview` (à changer si besoin).

## 1. Objectif

Voir, depuis un navigateur (PC ou téléphone), pour n'importe quel projet :

- **le projet lui-même** : ce que c'est, sa stack, son état et sa progression dans le temps, sous forme graphique ;
- **les sessions Claude Code qui travaillent dessus, en direct** : la tâche en cours, la liste de tâches de l'agent, le dernier outil utilisé, le remplissage du contexte, la consommation de tokens ;
- **les moments où il faut agir** : une permission à accorder, une question posée, une session terminée ou en erreur, avec une alerte Discord.

Contraintes :

- fonctionner pour tous les projets, sans configuration propre à chacun ;
- serveur central sur le homelab, plusieurs machines émettrices (d'abord la VM Claude-Code V2 `.27`, ensuite le poste) ;
- ne jamais ralentir ni bloquer une session Claude Code, même si le serveur est éteint ;
- accessible depuis le réseau local, et de l'extérieur seulement par un tunnel Cloudflare derrière Cloudflare Access (D34).

Depuis le 17/12/2026, les sessions de Codex CLI sont suivies de la même façon (phase 9 bis, D41).

Sur iPhone (orientation du 17/12/2026, D42) : l'application web installable (PWA, phase 10) reste l'application principale, avec les notifications push. Une application compagnon native légère (widgets, Live Activities, phase 11) la complète. Le tout est gratuit : ni abonnement Apple Developer, ni App Store, ni application tierce. Aucune phase ne reposera sur un compte Apple payant.

Hors périmètre : les conversations de l'app Claude (web, mobile, desktop) qui ne passent pas par Claude Code. Elles ne sont pas accessibles en local.

## 2. D'où viennent les données

| Source | Ce qu'elle fournit | Comment |
| --- | --- | --- |
| Hooks Claude Code | début et fin de session, prompt envoyé, chaque outil (avant, après, échec), permission demandée, notification (attente d'entrée, permission, tâche finie), tâche créée ou terminée, sous-agents, compaction, erreur d'API | Commande `projview hook` appelée en hook `command` avec `"async": true`, qui lit le JSON sur stdin et l'envoie au serveur |
| Barre d'état (statusline) | modèle, pourcentage de contexte utilisé, tokens du contexte, coût de la session | Commande `projview statusline` : affiche la ligne habituelle et envoie les valeurs au serveur en arrière-plan, au plus une fois toutes les 5 s |
| Transcription de session (`transcript_path`, fichier JSONL) | messages, tokens par message, appels d'outils détaillés | Lu par morceaux par `projview hook`, à partir du dernier décalage connu |
| Le dépôt du projet | racine Git, remote, branche, commits, fichiers, stack, README, `CLAUDE.md`, cases à cocher et TODO | Commande `projview` et `projview hook` (instantané limité à un toutes les 5 min par projet) |
| Claude en mode non interactif (`claude -p`) | interprétation : phase du projet, jalons, avancement estimé, prochaines étapes | Commande `projview analyse`, lancée à la main ou en fin de session |

Points de vigilance :

- Le format des fichiers JSONL de transcription n'est pas documenté et peut changer. L'analyseur doit être défensif (champ inconnu ignoré, jamais d'erreur bloquante) et testé sur des fichiers d'exemple.
- `claude -p` lancé par projview déclenche lui-même les hooks : la variable `PROJVIEW_DISABLE=1` doit faire ignorer ces sessions.
- Les hooks HTTP natifs existent, mais ils sont synchrones et ajouteraient de la latence à chaque appel d'outil. On garde des hooks `command` asynchrones. Seule exception, la phase 6 (répondre aux permissions à distance).

## 3. Architecture

```
 Machine émettrice (VM .27, puis poste)            Homelab (serveur central)
 ┌───────────────────────────────────┐          ┌──────────────────────────────┐
 │ Claude Code                       │          │ projview-server (Docker)     │
 │  ├─ hooks ──► projview-hook ──────┼── HTTPS ─►  API d'ingestion (jeton)     │
 │  └─ statusline ► projview-statusl.│  ou HTTP │  SQLite                      │
 │                                   │  sur LAN │  Flux temps réel (SSE)       │
 │ projview (CLI) dans un dossier ───┼──────────►  Interface web               │
 │                                   │          │  Alertes Discord (webhook)   │
 │ File d'attente locale si le       │          └──────────────────────────────┘
 │ serveur ne répond pas             │                     ▲
 └───────────────────────────────────┘                     │ navigateur
                                                     PC, téléphone (LAN, tunnel CF)  
```

### Composants

1. **projview-server** : API, base, interface web et alertes, dans un seul conteneur.
   - Go, SQLite en pur Go (`modernc.org/sqlite`, mode WAL), Server-Sent Events pour le direct. Un seul binaire, interface embarquée.
   - Interface : Svelte + Vite, compilée puis embarquée dans le binaire. Graphiques avec ECharts.
2. **projview-hook** : sous-commande `projview hook` du binaire client en Go (même dépôt), sans aucune dépendance sur la machine : un exécutable par système (Linux, macOS, Windows).
   - Lit le JSON du hook, ajoute machine, utilisateur et horodatage, masque les secrets, envoie au serveur (délai max 2 s).
   - Si l'envoi échoue : écrit l'événement dans `~/.cache/projview/queue/`, renvoyé au prochain appel.
   - Sur `Stop`, `PostToolUse` et `SessionEnd` : lit la suite de la transcription et envoie les tokens et messages.
   - Sort toujours avec le code 0.
   - Jeton : lu dans `PROJVIEW_TOKEN`, sinon dans `~/.config/projview/env` (lignes `CLE=valeur`). Les sessions lancées par systemd (Remote Control) ne lisent pas `~/.profile` : le client doit donc savoir lire ce fichier lui-même.
3. **projview-statusline** : sous-commande `projview statusline`, qui enveloppe la barre d'état existante, avec envoi limité dans le temps.
4. **projview (CLI)**, même binaire :
   - `projview` : détecte le projet du dossier courant, l'enregistre, envoie un instantané, affiche l'URL de sa page.
   - `projview install` : installe hooks et barre d'état dans `~/.claude/settings.json`, avec sauvegarde du fichier et fusion propre (ne jamais écraser une configuration existante).
   - `projview analyse` : lance l'interprétation par `claude -p`.
   - `projview status` : santé de la file d'attente et de la connexion au serveur.
5. **projview sur iPhone** (D42) :
   - la PWA, c'est-à-dire l'interface web ajoutée à l'écran d'accueil, avec un service worker pour les notifications Web Push (phase 10) ;
   - une application compagnon native, en Swift et SwiftUI, avec une extension WidgetKit qui porte aussi les Live Activities (phase 11). Elle est installée depuis Xcode sur le MacBook avec un compte Apple gratuit, et elle ne lit qu'une API de résumé, en lecture seule.

### Identité d'un projet

- Clé : l'URL du remote Git normalisée (`github.com/kylian69/homelab_infra`). Sans remote : chemin absolu + nom de la machine.
- Une session est rattachée au projet dont la racine contient son `cwd`. Une session lancée hors d'un projet connu crée un projet « non enregistré », visible dans une liste à part.
- Le même dépôt sur deux machines est un seul projet. Les sessions affichent la machine d'origine.

### Modèle de données (première version)

- `projects` : id, clé, nom, racine(s) par machine, stack détectée, date d'enregistrement.
- `snapshots` : projet, date, branche, dernier commit, nombre de commits, fichiers par dossier, cases cochées / total, TODO.
- `sessions` : id Claude, projet, machine, modèle, mode de permission, début, fin, état, dernier événement.
- `events` : session, type, horodatage, outil, résumé, contenu masqué (JSON).
- `tasks` : session, intitulé, état (créée, en cours, terminée).
- `usage` : session, horodatage, pourcentage de contexte, tokens d'entrée, de sortie et de cache, coût.
- `analyses` : projet, date, phase, jalons, avancement estimé, résumé, prochaines étapes (JSON produit par `claude -p`).
- `alerts` : session, type, date d'envoi, date de prise en compte.

### États d'une session

| État | Déclencheur |
| --- | --- |
| Travaille | `UserPromptSubmit`, `PreToolUse`, `PostToolUse` |
| Attend ton action | `Notification` (`permission_prompt`, `agent_needs_input`, `idle_prompt`, `elicitation_dialog`) ou `PermissionRequest` |
| Tour terminé | `Stop` |
| En erreur | `StopFailure`, `PostToolUseFailure` répétés |
| Fermée | `SessionEnd` |
| Silencieuse | aucun événement depuis 30 min sans `SessionEnd` |

### Interface

1. **Accueil** : cartes des projets (avancement, dernière activité), bandeau des sessions actives, compteur « à traiter » en tête.
2. **Projet** :
   - en-tête : nom, stack, branche, machines ;
   - frise : commits, sessions et jalons sur le même axe du temps ;
   - avancement : jalons de l'analyse et cases à cocher des fichiers de plan ;
   - carte du dépôt : treemap par dossier, colorée par activité récente ;
   - sessions du projet, en cours et passées.
3. **Session** : état en grand, tâche en cours, liste des tâches de l'agent, fil des événements en direct, jauge de contexte, tokens et coût, fichiers modifiés.
4. Interface pensée d'abord pour le téléphone : une colonne, gros indicateurs d'état.

### Alertes

- Discord, par webhook, dans un salon dédié : « Session X sur projet Y attend ta permission pour : Bash `…` ».
- Une alerte par attente, pas de répétition tant que l'état ne change pas. Lien direct vers la page de la session.

### Sécurité

- Écoute sur le réseau local ; accès extérieur par un tunnel Cloudflare sortant, derrière Cloudflare Access, puis la connexion projview (D34, qui remplace D5).
- Jeton d'écriture partagé (en-tête `Authorization: Bearer`), stocké dans Vault, fourni aux machines par variable d'environnement `PROJVIEW_TOKEN`. La lecture de l'interface est protégée par un second jeton ou un mot de passe simple.
- Masquage avant envoi et à l'ingestion : jetons GitHub, clés API, `Authorization:`, `password=`, contenus de fichiers `.env`, clés privées.
- Liste de dossiers exclus (`~/.config/projview/exclude`) : aucune donnée envoyée pour les sessions lancées dessous.
- Pas de contenu complet de fichiers dans la base : chemins, résumés et diffs tronqués seulement.
- Rétention : événements détaillés 30 jours, agrégats conservés.
- iPhone (D42) : les notifications push ne portent ni commande ni contenu sensible, et le PIN reste exigé pour autoriser (D40). L'application native n'a qu'un accès en lecture seule à une API de résumé. Son secret est gardé dans le trousseau de l'iPhone, révocable, jamais dans le code. Aucune protection n'est affaiblie pour l'intégration iOS. Toute nouvelle voie d'accès par Cloudflare Access se décide avec Kylian.

## 4. Phases

Chaque phase se termine par une démonstration et la validation de Kylian avant la suivante.

### Phase 0 — Socle

- Dépôt structuré : `server/`, `web/`, `client/` (hook, statusline, CLI), `docs/`, `tests/`.
- `docker-compose.yml` du serveur, volume pour SQLite, `healthcheck`.
- API d'ingestion `POST /api/events` avec jeton, `GET /api/health`.
- Schéma de base et migrations.
- Lint, tests, CI GitHub Actions.
- `docs/decisions.md` (décisions d'architecture) et `docs/installation.md`.

Fini quand : le conteneur tourne sur l'hôte choisi, un `curl` avec jeton enregistre un événement, sans jeton il est refusé, la CI est verte.

### Phase 1 — Sessions en direct

- `projview-hook` avec file d'attente locale et masquage.
- `projview install` (fusion sûre de `~/.claude/settings.json`, sauvegarde préalable).
- Machine d'états des sessions, flux SSE.
- Pages Accueil (sessions) et Session (fil d'événements, tâche en cours, tâches de l'agent).
- Alertes Discord sur « attend ton action ».

Fini quand : une session lancée sur la VM .27 apparaît en moins de 2 s ; une demande de permission passe la session en « Attend ton action » et envoie une alerte Discord ; serveur coupé, la session Claude Code continue normalement et les événements arrivent au redémarrage.

### Phase 2 — Contexte et consommation

- `projview statusline` (enveloppe de la barre existante) : complément (coût officiel, quotas), pas la source principale.
- Lecture incrémentale des transcriptions : tokens par message, appels d'outils. **Source principale** du contexte et des tokens (correction du 11/12/2026 : la barre d'état ne tourne pas dans les sessions Remote Control, D20).
- Jauge de contexte, courbe de tokens par session, coût.
- Alerte optionnelle au-delà de 80 % de contexte.

Fini quand : la jauge suit la valeur de `/context` à quelques pour cent près, et la courbe de tokens est cohérente avec la session.

### Phase 3 — Projets

- Commande `projview` : détection de la racine, du remote, de la stack (fichiers `package.json`, `pyproject.toml`, `go.mod`, `Cargo.toml`, `*.tf`, `docker-compose.yml`, `Chart.yaml`, playbooks Ansible…), lecture du README et du `CLAUDE.md`.
- Instantanés : à la commande, en début et fin de session (limités).
- Rattachement des sessions aux projets.
- Import de l'historique local : la commande `projview` importe les sessions passées du projet depuis `~/.claude/projects/` (ajout du 11/12/2026, D27).
- Page Projet : en-tête, frise, treemap, sessions, cases à cocher.

Fini quand : `projview` lancé dans `~/homelab_infra` crée la page du projet avec sa stack, sa frise et ses sessions passées ; un dépôt sans remote fonctionne aussi.

### Phase 3 bis — Épingles et sons

Ajoutée le 11/12/2026 à la demande de Kylian.

- Épingler une session : l'épingle est gardée sur le serveur, donc partagée entre le téléphone et l'ordinateur ; les sessions épinglées restent en tête de l'Accueil, même terminées. L'interface n'a aujourd'hui que le jeton de lecture : elle reçoit le droit d'écrire pour cette seule action (`PUT` / `DELETE /api/sessions/{id}/pin`), le reste reste en lecture.
- Sons joués par la page ouverte, à partir des changements d'état reçus en direct : contexte au-delà du seuil, fin du travail (`Stop`), attente d'une action (permission, question). Page Réglages : activer ou couper chaque son, choix du son, volume, heures de silence, bouton d'essai. Réglages gardés dans le navigateur.
- Limites : Safari sur iPhone ne joue un son qu'après un premier appui sur la page ; aucun son page fermée ou téléphone verrouillé (Discord s'en charge).
- Correctif de la phase 3 (ajouté le 11/12/2026) : `projview` déclare aussi les autres worktrees du dépôt (`git worktree list`) comme racines du projet, pour que les sessions passées d'un autre worktree soient rattachées. Constaté sur programmesenclair : la session `a2208f1f`, importée depuis le worktree `bridge-cse_01L9sjCnLg…`, était restée sans projet (rattachée à la main le 11/12/2026).

Fini quand : une session épinglée depuis le téléphone apparaît épinglée sur l'ordinateur ; la page ouverte joue le son choisi à la fin d'un tour et à l'attente d'une permission, et se tait pendant les heures de silence ; les sessions passées de tous les worktrees d'un dépôt sont rattachées à son projet.

### Phase 3 ter — Reprise automatique après une limite

Ajoutée le 12/12/2026 à la demande de Kylian.

- Constat : à une limite d'usage, Claude Code envoie `StopFailure` (`error: "rate_limit"`, message « resets 1:40am (UTC) »). Sa reprise automatique intégrée (`autoContinueAtUsageLimit`) ne fonctionne pas pour les sessions Remote Control, et un hook `StopFailure` ne peut pas faire continuer Claude.
- Moyen : un second hook `StopFailure` (matcher `rate_limit`, `asyncRewake`) appelle `projview resume-wait`, qui attend l'heure de reprise, vérifie auprès du serveur que la reprise n'a pas été annulée, puis réveille la session (code 2, message de reprise). 3 reprises de suite au plus, rien au-delà de 24 h, désactivable (`PROJVIEW_AUTORESUME=0`).
- Serveur et interface : état « en pause (limite) » avec l'heure de reprise, bouton « Annuler la reprise », événements « limite atteinte » et « reprise lancée », alertes Discord.
- Préalable : essai de faisabilité de `asyncRewake` (réveil d'une session inactive, délai supérieur à 600 s) avant tout code.

Fini quand : l'essai montre une session inactive réveillée par le hook ; à une vraie limite atteinte dans une session Remote Control, projview affiche la pause avec l'heure de reprise, la session repart seule après la levée de la limite, et une reprise annulée depuis le téléphone ne repart pas.

### Phase 4 — Interprétation

- `projview analyse` : prompt envoyé à `claude -p` avec README, `CLAUDE.md`, fichiers de plan, derniers commits et résumé des dernières sessions ; réponse en JSON validé par un schéma (phase, jalons avec état, avancement estimé, risques, prochaines étapes).
- Historique des analyses, comparaison avec la précédente.
- Option : analyse automatique à `SessionEnd`, au plus une par jour et par projet.
- Aucune session lancée par `projview analyse` ne remonte dans le tableau de bord.

Fini quand : sur deux projets différents (par ex. `homelab_infra` et StellarStack), l'analyse donne des jalons crédibles, relus par Kylian.

### Phase 5 — Postes de travail et multi-machine

- Installation du client sur le MacBook (macOS) et le PC fixe (Windows) : binaires compilés par la CI, publiés dans les releases GitHub.
- Sous Windows, vérifier l'appel des hooks par Claude Code et les chemins (`%USERPROFILE%\.claude`, `%APPDATA%`).
- Même projet vu depuis deux machines.
- Accès distant depuis le téléphone vérifié (tunnel Cloudflare + Access, D34).

Fini quand : une session sur le poste et une sur la VM, dans le même dépôt, apparaissent dans le même projet avec leur machine.

### Phase 6 — Optionnelle : agir depuis le tableau de bord

- Hook `PermissionRequest` synchrone (`projview permission`, en `command` et non en HTTP, D36) : la demande s'affiche dans l'interface avec Autoriser / Refuser ; la boîte normale reste utilisable, et sans réponse sous le délai, Claude Code reprend la main normalement.
- Désactivée par défaut, activable par projet. À décider après la phase 5, car elle donne au serveur le pouvoir d'autoriser des commandes.

### Phase 7 — Statistiques

Ajoutée le 15/12/2026 à la demande de Kylian.

- Données durables, qui survivent à la purge des événements à 30 jours : durées de chaque état d'une session (`state_spans`) et compteurs par jour (`daily_counts`). Coût et tokens lus dans `usage` (D38).
- Page « Statistiques » pensée pour le téléphone :
  - filtres : période, projet, machine ;
  - tuiles avec l'écart à la période précédente ;
  - coût par jour, empilé par projet ;
  - tableau par projet ;
  - carte de chaleur des heures de travail ;
  - temps d'attente et délai de réponse ;
  - modèles et sous-agents ;
  - outils ;
  - faits marquants.
- Une carte « 30 derniers jours » sur la page Projet.

Fini quand : la page affiche les chiffres réels sur 7 et 30 jours, avec des totaux de coût égaux à la somme des sessions, relue par Kylian sur le téléphone.

### Phase 8 — Historique et recherche

Ajoutée le 15/12/2026 à la demande de Kylian.

- Index durable en texte intégral (SQLite FTS5) : prompts, commandes, fichiers modifiés, titres de session, tâches de l'agent. Le masquage reste celui de l'ingestion, la rétention est réglable (D39).
- Page « Historique » :
  - journal des sessions jour par jour ;
  - recherche insensible aux accents, avec extraits ;
  - filtres par type, projet et période.

Fini quand : une recherche par mot d'un prompt, par nom de fichier et par commande retrouve la bonne session, essayée par Kylian sur le téléphone.

### Phase 9 — Correctifs de la revue du 16/12/2026

Ajoutée le 16/12/2026 à la demande de Kylian. Détail : `docs/revue-2026-12-16.md`.

- Masquage complété (mots de passe, options de ligne de commande, JWT, préfixes de jetons), avec remasquage des données en base.
- Code PIN pour autoriser depuis projview, cookie de connexion révocable.
- En-têtes de sécurité HTTP et cache des fichiers de l'interface.
- Déploiement par image épinglée, migration essayée sur une copie avant la mise en service, retour arrière automatique.
- Correctifs de l'interface, documentation de la restauration depuis le PBS, tests manquants.

Fini quand : les formats listés dans la revue sont masqués, y compris dans l'historique déjà en base ; une autorisation sans PIN ou avec un mauvais PIN est refusée ; aucune violation CSP sur les pages ; un déploiement avec une migration qui échoue revient seul à l'image précédente.

### Phase 9 bis — Suivi de Codex

Ajoutée le 17/12/2026 à la demande de Kylian. Codé par Codex (branche `codex/projview-mobile`), relu et fusionné par la session principale. Détail : `docs/codex.md`.

- Sessions de Codex CLI dans projview, à côté de celles de Claude Code : hooks Codex (`projview codex-hook`, fichier `~/.codex/hooks.json`, sous Linux), identifiant préfixé `codex-`, mention Codex sur les cartes et les pages.
- Tokens lus dans la trace locale de Codex (compteurs seulement), jauge de contexte rapportée à la fenêtre donnée par Codex. Pas de tarif : aucun coût affiché pour Codex.
- Autorisations depuis le téléphone pour les commandes Bash affichables en entier, avec le PIN (D40), 10 min d'attente puis retour au terminal. Réservées aux terminaux lancés par `projview codex` ; les fils du serveur Codex partagé restent suivis mais répondent dans Codex (D41).
- Aucune régression pour Claude Code.

Fini quand : depuis le téléphone en 4G, une session Codex et une session Claude Code simultanées apparaissent distinctes ; une demande Codex est refusée, une autre autorisée avec le PIN, une troisième revient au terminal après 10 min ; l'alerte Discord arrive ; les tokens sont cohérents après deux tours ; `/exit` ferme la carte.

### Phase 9 ter — Autorisations des fils Codex partagés

Ajoutée le 17/12/2026 à la demande de Kylian, avant la phase 10. Codé par Codex (branche `codex/projview-9-ter`), relu et fusionné par la session principale. Détail : `docs/codex.md`.

- Option `PROJVIEW_CODEX_SHARED=1` (désactivée par défaut) : les demandes des fils du serveur Codex partagé (terminal `codex` seul, app iPhone, Desktop et Web reliés à la .27) peuvent aussi être tranchées depuis projview.
- Seul un tour interactif lancé par une personne est transmis : déclencheur `composer`, `remote_ios` ou `user` (fil terminal), tour racine, hors sous-agent, et revue des autorisations réglée sur l'utilisateur (`approvals_reviewer: "user"`). Revue automatique, `codex exec`, automatisations et cas inconnus : la décision reste à Codex, sans attente.
- Interrupteurs, PIN et commandes affichables inchangés ; aucun changement pour Claude Code ni pour le serveur.

Fini quand : en réel, une demande du terminal `codex`, d'un fil iPhone et d'un fil Desktop arrive au téléphone et aboutit (autorisation avec PIN, refus) ; en revue automatique et avec `codex exec` (y compris une reprise), aucune carte ni attente ; sans réponse, retour à Codex après 10 min ; option coupée, retour immédiat à Codex.

### Phase 10 — Application web installable (PWA) et confort

Ajoutée le 16/12/2026 à la demande de Kylian, complétée le 17/12/2026 (D42). Détail : `docs/revue-2026-12-16.md` (F1 à F5). La PWA reste l'application principale pour consulter et administrer projview sur l'iPhone.

- **Installation**
  - Ajout à l'écran d'accueil de l'iPhone. Web Push sur iOS exige iOS 16.4 ou plus et l'application ajoutée à l'écran d'accueil ; à expliquer dans les Réglages.
  - Manifeste (`display: standalone`, nom, `id` stable, thème) : plein écran, sans l'interface de Safari.
  - Icône personnalisée projview : `apple-touch-icon`, 192 et 512 px, favicon.
- **Notifications Web Push**
  - Elles arrivent application fermée et iPhone verrouillé, et restent dans le centre de notifications.
  - Service worker minimal, sans mode hors ligne. Clés VAPID dans Vault. Abonnements gardés par le serveur (`push_subscriptions`), un par appareil, révocables.
  - Envoi depuis le module d'alertes, avec les motifs et les délais de Discord (D19).
  - Claude Code et Codex sont traités de la même façon. Codex n'a pas de coût (D41).
  - Discord reste en place, et devient désactivable si le push suffit.
- **Badge** : nombre d'actions en attente (sessions qui attendent, demandes d'autorisation ouvertes) sur l'icône, par l'API Badging. Il est mis à jour à chaque notification et à chaque ouverture de l'application. Limite d'iOS : voir « Points à vérifier ».
- **Ouverture directe** : toucher une notification ouvre la page de la session ou de la demande d'autorisation concernée. Le PIN reste demandé pour autoriser (D40), et une notification ne peut pas autoriser.
- **Réglages par appareil et par type d'événement** : attente d'action, demande d'autorisation, fin de tour, limite atteinte, reprise lancée, erreur, contexte au-delà du seuil. Les heures de silence sont reprises des sons (phase 3 bis). Un bouton envoie une notification d'essai.
- **Doublons**
  - Une notification par épisode et par appareil, comme Discord (D19).
  - Une notification remplace la précédente de la même session (`tag`), si iOS le permet.
  - Les notifications d'une attente close (réponse donnée ailleurs) sont retirées à l'ouverture de l'application ou à la notification suivante.
- **Écran verrouillé**
  - Jamais de commande, de prompt, de chemin ni de contenu masqué dans la notification. Elle donne le projet, l'agent et le type d'événement, ou un texte neutre selon le réglage de l'appareil (« projview : une action attend »).
  - Le contenu chiffré de Web Push n'est lu que par l'appareil.
- **Confort** (inchangé)
  - Fichiers modifiés par session, commits rattachés aux sessions.
  - Résumé quotidien sur Discord.
  - Page Projet sur deux colonnes au bureau, fil d'événements plus compact.

Points à vérifier en début de phase (D42) :

- **Badge** : iOS interdit les push silencieux, et chaque push doit afficher une notification, sinon l'abonnement est révoqué. Le badge ne peut donc pas descendre en arrière-plan quand une attente est réglée ailleurs. Il se corrige à la notification suivante ou à l'ouverture de l'application.
- **Cloudflare Access dans la PWA** : la session Access dure 24 h (D34). Il faut vérifier si l'application de l'écran d'accueil garde ses cookies à part de Safari, et ce qui se passe quand une notification ouvre l'application alors que la session Access a expiré : connexion dans l'application, ou départ vers Safari. Ne rien allonger ni contourner sans l'accord de Kylian.
- **Remplacement par `tag`** : non documenté par WebKit pour iOS, à essayer.
- **Déclaratif ou service worker** : Declarative Web Push (iOS 18.4 et plus) porte le badge (`app_badge`) et l'adresse à ouvrir (`navigate`) sans JavaScript. Le service worker reste nécessaire pour les anciennes versions ; on choisit l'un ou l'autre au plan détaillé.

Fini quand :

- une demande d'autorisation, Claude Code puis Codex, fait vibrer l'iPhone verrouillé. La notification n'affiche aucune commande. La toucher ouvre la demande, et l'autorisation demande le PIN ;
- l'application s'ouvre en plein écran depuis son icône, et son badge donne le nombre d'actions en attente ;
- un type d'événement coupé sur un appareil n'y arrive plus, mais arrive encore sur un autre ;
- une même attente ne produit qu'une notification par appareil ;
- le résumé du matin arrive sur Discord ;
- une session affiche ses fichiers et ses commits.

### Phase 11 — Application compagnon iOS native gratuite

Ajoutée le 17/12/2026 à la demande de Kylian (D42).

- Application native légère, en Swift et SwiftUI, avec WidgetKit et ActivityKit. Elle complète la PWA sans la reproduire : un résumé, des widgets, des Live Activities, une page minimale pour une session.
- Elle réutilise le serveur projview existant (Go, SQLite, Svelte inchangés). Une API légère en lecture seule (`GET /api/mobile/summary`, nom à fixer) donne le résumé, qui doit rester sous 4 Ko pour les Live Activities. Le secret de l'application est propre à l'appareil et révocable depuis projview.
- Compte Apple gratuit (Personal Team), sans abonnement Apple Developer, sans App Store, sans AltStore, sans Home Assistant ni autre application tierce, sans coût obligatoire. Aucune phase ne reposera sur un compte payant : la décision est définitive.
- Si la signature expire, seule l'application native s'arrête. La PWA, les notifications et le serveur n'en dépendent pas.

Limites connues, d'après la documentation Apple (17/12/2026) :

- **Compte gratuit**
  - Profils d'approvisionnement valables 7 jours ; il faut recompiler et réinstaller ensuite.
  - 3 applications au plus par appareil, 10 identifiants d'application et 3 appareils par période de 7 jours.
  - Capacités disponibles : App Groups, partage du trousseau et modes d'arrière-plan.
  - Capacités indisponibles : notifications push (APNs), notifications urgentes (« Time Sensitive ») et domaines associés (pas de liens universels).
- **Pas d'APNs**
  - Les Live Activities ne se pilotent pas à distance. Elles ne se mettent à jour que si l'application tourne, au premier plan ou pendant un temps d'arrière-plan accordé par iOS, sans garantie.
  - Pas de temps réel quand l'application est suspendue : les alertes distantes restent l'affaire de la PWA.
- **Widgets**
  - De 40 à 70 actualisations par jour et par widget, soit une toutes les 15 à 60 min, à la discrétion d'iOS.
  - Une actualisation ne compte pas dans ce budget quand l'application est au premier plan ou quand un bouton du widget lance une App Intent.
  - Chronomètres et comptes à rebours (`Text(timerInterval:)`, `ProgressView(timerInterval:)`) avancent sans actualisation.
- **Live Activities**
  - 8 h d'activité au plus, puis 4 h sur l'écran verrouillé.
  - Lancement en principe depuis l'application au premier plan, ou par une App Intent (`LiveActivityIntent`).
  - Pas d'accès réseau depuis l'activité.
  - `staleDate` signale des données périmées.
- **Dynamic Island** : seulement sur un iPhone qui en a une.

#### 11.1 — Étude de faisabilité

Preuve de concept sur le MacBook et l'iPhone de Kylian, avec le compte Apple gratuit, avant tout développement complet. Toute incompatibilité est signalée avant de poursuivre.

- Signature et installation de l'application et de son extension. Vérifier si l'extension compte dans la limite de 3 applications par appareil.
- Widgets et Live Activities locales.
- Dynamic Island sur l'iPhone Duo de Kylian (iPhone pliant, iOS 27.3).
  - Sur l'écran extérieur, Apple la place dans une bande verticale sur le côté, qui s'agrandit pour les Live Activities. Sa présence sur l'écran intérieur n'est pas documentée.
  - Il faut essayer les affichages minimal, compact et étendu sur les deux écrans. Il faut aussi essayer les widgets plié et déplié, et la carte sur l'écran verrouillé.
  - L'application doit suivre la mise en page d'Apple : largeur compacte sur l'écran extérieur, largeur normale sur l'écran intérieur. Device Hub, dans Xcode, permet d'essayer les différentes positions.
- Partage de données entre l'application et l'extension (App Group, trousseau partagé).
- Authentification derrière Cloudflare Access, sans affaiblir la protection. Pistes à comparer, à trancher avec Kylian :
  - jeton de service Access réservé à l'API de résumé, avec une application Access propre à ce chemin et une politique « Service Auth » ;
  - accès limité au réseau local ;
  - connexion Access par le navigateur intégré (`ASWebAuthenticationSession`), session de 24 h.
- Actualisation en arrière-plan : `BGAppRefreshTask`, requêtes réseau du widget (`URLSession` en arrière-plan), fréquence réellement observée sur quelques jours.
- Ouverture depuis un widget ou une activité. Les liens universels étant indisponibles, un toucher ouvre l'application native (schéma d'URL propre), pas la PWA. On mesure ce que vaut la page minimale de l'application, ou l'ouverture dans Safari, qui garde des cookies à part.
- Limites réelles du compte gratuit, relevées et notées.

Fini quand : un rapport dans `docs/ios.md` dit, point par point, ce qui marche, ce qui ne marche pas et ce qui change dans 11.2 à 11.4, et Kylian a choisi la méthode d'authentification.

Faite le 18/12/2026, rapport `docs/ios.md`, D44.

#### 11.2 — Widgets personnalisés

- Écran d'accueil : petit, moyen et grand. Écran verrouillé : rectangulaire, circulaire et en ligne, selon les possibilités d'iOS.
- Contenu :
  - sessions actives, sessions qui demandent une intervention ;
  - distinction entre Claude Code et Codex ;
  - projet et état de la session ;
  - jauge de contexte ;
  - tokens et coût quand ils sont connus (pas de coût pour Codex) ;
  - temps écoulé, compte à rebours avant la reprise après une limite (D32) ;
  - date de dernière actualisation.
- Choix des projets ou des sessions suivis (configuration du widget par App Intent), sessions épinglées (D29).
- Actualisation manuelle par un bouton du widget, qui ne consomme pas le budget.
- Couleurs et affichage personnalisables dans les limites d'iOS. L'écran verrouillé est rendu en monochrome, et l'utilisateur peut teinter l'écran d'accueil.
- Données lues périodiquement auprès du serveur, dans les limites de rafraîchissement d'iOS.
- Lecture du résumé : réseau local, puis tunnel avec le jeton de service Access (D44), par une seule fonction partagée par l'app, le widget et les réveils.
- Le jeton et l'application Access du chemin du résumé sont créés par Kylian avant les essais en déplacement.
- Côté serveur : `GET /api/mobile/summary` au format de `ios/Shared/Summary.swift` (moins de 4 Ko pour 8 sessions).
- Vraie mise en page du grand widget.
- Le widget lit lui-même le serveur (variante « réseau »), sans dépendre des réveils de l'app ; fréquence de référence de 15 à 16 min environ, moins la nuit.
- Installée et validée sur l'iPhone le 22/12/2026. Tunnel validé le même jour avec le jeton de service Access. Fréquence relevée du 22 au 25/12 : 15 min en médiane en journée, 52 min au plus, sauf trois trous de 2 h 37 à 7 h 32 pour le format moyen.
- Risque ouvert jusqu'à l'installation de la nouvelle app : jeton mobile envoyé en clair sur le réseau local. Solution : HTTPS local à clé épinglée (D46), puis changement du jeton.

Fini quand : les widgets de chaque format affichent les données réelles de projview, et leur fréquence d'actualisation observée est notée.

#### 11.3 — Live Activities et Dynamic Island

- Lancées localement depuis l'application native : carte sur l'écran verrouillé, Dynamic Island en affichage minimal, compact et étendu.
- Suivi d'une session ou vue globale des sessions : état, projet, agent, jauge de contexte, durée.
- Chronomètre et compte à rebours calculés par iOS, sans actualisation.
- Données potentiellement périmées signalées clairement (`staleDate`, heure de la dernière donnée).
- Actualisation quand l'application est active ou quand iOS accorde un temps d'arrière-plan. Aucune promesse de temps réel application suspendue : la PWA assure les alertes distantes.
- Accès à la session depuis l'activité, dans les limites de navigation d'iOS (voir 11.1).
- Pas de relance automatique possible (ni push, ni réveil la nuit) : l'app relance ou propose de relancer le suivi quand Kylian l'ouvre et qu'aucune activité ne tourne.
- Vérifier l'ouverture de l'app depuis la carte de la Live Activity.
- Îlot compact sans texte sur l'iPhone Duo (symboles et jauges) ; `staleDate` jamais passée au lancement ; relancer l'activité après chaque réinstallation.
- Page de session native comme cible des touchers ; Safari en secours, avec sa propre connexion Access.
- Plan détaillé validé par Kylian le 22/12/2026. Il ne touche que `ios/` et `docs/ios.md`, sans changement du serveur ni du contrat du résumé (la phase 12 se fait en parallèle) :
  - **Relance à l'ouverture** : l'app mémorise dans l'App Group la cible suivie et l'heure de lancement ; « Arrêter » efface ce choix. À l'ouverture, elle relit d'abord le serveur. Activité en cours : mise à jour, et remplacée par une neuve au-delà de 4 h. Activité disparue après 8 h ou plus, ou après une réinstallation : relance automatique, qu'un réglage peut couper. Disparue plus tôt (sans doute retirée à la main) : l'app propose seulement « Reprendre le suivi ». Précisé le 22/12/2026 : avant 8 h, une carte arrêtée par iOS (`ended`) ou par une réinstallation est relancée, une carte retirée à la main ne l'est pas ; après 8 h, iOS ne permet pas de les distinguer, l'app relance. Une session absente du résumé n'est pas relancée.
  - **Rafraîchir sans ouvrir l'app** : bouton « Actualiser » sur la carte et dans l'îlot étendu (`LiveActivityIntent`). Essai limité : mise à jour de l'activité depuis l'extension, à chaque lecture des widgets ; si iOS ne le permet pas sur l'iPhone, le code est retiré et la limite écrite dans `docs/ios.md`.
  - **Affichage** : aucun texte dans l'îlot compact, dernier recours compris. Carte et îlot étendu : projet et branche, état ou motif d'attente, agent, jauge, durée ou compte à rebours, heure de la donnée. Session suivie absente du résumé : dernier état connu, avec « Plus dans le résumé ». Rien de sensible.
  - **Ouverture** : un toucher sur la carte ouvre la session suivie ; en vue globale, chaque ligne ouvre la sienne. Chaque ouverture est notée dans le journal.
  - Code et tests sur le simulateur avant le 25/12 ; installation unique avec le HTTPS (D46) après le relevé de fréquence.

Fini quand : une Live Activity locale suit une session réelle sur l'écran verrouillé et dans la Dynamic Island (appareil compatible), et l'indication de données périmées apparaît quand l'application est suspendue.

#### 11.4 — Installation et renouvellement depuis le MacBook

- Installation par Xcode avec le compte Apple gratuit, sans App Store. Documentation dans `docs/ios.md` :
  - première installation ;
  - activation du mode développeur sur l'iPhone (Réglages, Confidentialité et sécurité) ;
  - confiance dans le certificat ;
  - association initiale avec le MacBook ;
  - installation et réinstallation en Wi-Fi, sans câble ;
  - renouvellement manuel de la signature tous les 7 jours.
- Le renouvellement des 7 jours supprime la Live Activity : la relancer, ou le rappeler.
- Procédure vérifiée : `xcodebuild -allowProvisioningUpdates` puis `xcrun devicectl device install app`, en Wi-Fi.
- D'après Apple, l'association sans fil demande iOS 27 ou plus. Sinon, il faut une première association par câble, puis le Wi-Fi sur le même réseau suffit.
- Constat du 23/12/2026 : Xcode réutilise le profil en cache tant qu'il est valide. Il faut écarter les profils de projview avant de compiler pour repousser l'échéance (D51).
- Étude d'une automatisation gratuite, avec les seuls outils d'Apple (optionnelle, à valider en conditions réelles) :
  - `launchd` (agent utilisateur) lance une vérification quotidienne ;
  - l'expiration est lue dans le profil embarqué du dernier build ;
  - sous 48 h de l'expiration, `xcodebuild` recompile et signe, puis `xcrun devicectl device install app` installe l'application ;
  - si l'iPhone est injoignable ou verrouillé (Apple demande un appareil déverrouillé pour `devicectl`), une nouvelle tentative a lieu plus tard ;
  - une notification signale le succès ou l'échec : notification macOS, et si possible un événement projview, qui part en Web Push vers l'iPhone.
- Points d'attention :
  - le Mac doit être allumé et la session ouverte ;
  - `xcodebuild` doit pouvoir signer sans interface (compte dans Xcode, trousseau déverrouillé) ;
  - l'iPhone est souvent verrouillé la nuit.
- Si l'automatisation n'est pas fiable, le renouvellement manuel hebdomadaire suffit.

Fini quand : la réinstallation en Wi-Fi est faite. Le renouvellement automatique a été essayé sur au moins une échéance réelle et documenté, ou bien sa non-faisabilité est expliquée.

Fini quand (phase 11) :

- l'application native est installée gratuitement sur l'iPhone de Kylian ;
- les widgets affichent les données réelles de projview ;
- les Live Activities locales et la Dynamic Island fonctionnent sur un appareil compatible ;
- les limites de rafraîchissement sont identifiées et écrites ;
- la réinstallation en Wi-Fi est validée ;
- le renouvellement automatique est testé et documenté, ou sa non-faisabilité est expliquée ;
- application native expirée ou supprimée, la PWA et ses notifications marchent comme avant.

### Phase 12 — Codex complet et nouvel accueil

Ajoutée le 22/12/2026, menée en parallèle de la phase 11, sans toucher à `ios/` ni au contrat du résumé mobile. Mode d'emploi : `docs/codex.md`.

- Codex au niveau de Claude Code (D47) : coût en équivalent API, quotas, fichiers modifiés, patchs autorisables, pause et reprise après une limite.
- Filtre par agent (Claude Code, Codex) dans les statistiques et l'historique.
- Accueil décrit dans `docs/phase-10-accueil.md`, avec les notifications lues partagées entre les appareils (D48).

Fini quand : un patch est autorisé puis un autre refusé depuis le téléphone ; une notification lue sur un appareil l'est sur l'autre ; le coût et les quotas de Codex s'affichent ; une limite met la session en pause.

### Phase 13 — Ouvrir la session dans Claude ou ChatGPT

Ajoutée le 22/12/2026. Mode d'emploi : `docs/installation.md`. Décision : D49.

- Un bouton sur la page Session ouvre la conversation d'origine.
- App iOS et icône de l'écran d'accueil : app Claude ou ChatGPT.
- Site dans un navigateur : page claude.ai, ou page chatgpt.com qui lance l'app ChatGPT.

Fini quand : le bouton ouvre la bonne conversation au bon endroit depuis un ordinateur, Safari sur iPhone, l'icône de l'écran d'accueil et l'app iOS.

## 5. Décisions

Validées le 11 décembre 2026. Le détail et les raisons sont dans `docs/decisions.md`.

| # | Sujet | Décision |
| --- | --- | --- |
| D1 | Langage | Go pour le serveur et le client (un binaire client par système, sans dépendance) |
| D2 | Interface | Svelte + Vite, ECharts, embarquée dans le binaire du serveur |
| D3 | Base | SQLite (passage à PostgreSQL seulement si besoin) |
| D4 | Hôte du serveur | VM 104 « Docker » (pve3), 192.168.1.21, port **8090** (libre, vérifié le 11/12) |
| D5 | Accès | ~~LAN + Tailscale, pas de Cloudflare en V1~~ remplacée par D34 |
| D6 | Hooks | `command` asynchrones ; phase 6 : un hook `command` synchrone (D36) |
| D7 | Nom | `projview` |
| D8 | Machines émettrices | VM .27 (Linux), puis MacBook (macOS) et PC fixe (Windows) en phase 5 |
| D9 | Secrets | Vault, chemin `secret/projview/server` (`write_token`, `read_token`, `discord_webhook`) ; sur chaque machine, `~/.config/projview/env` (droits 600) |
| D10 | Dossiers exclus | aucun au départ ; le mécanisme d'exclusion est quand même livré |
| D11 | Code | un seul module Go ; masquage `internal/redact` partagé client/serveur |
| D12 | Image | construite par la CI, publiée sur GHCR (`ghcr.io/kylian69/projview-server`) |
| D13 | Migrations | fichiers SQL embarqués, migrateur maison |
| D14 | Jetons | écriture et lecture séparés, par variables d'environnement |
| D15 | Envoi | enveloppe `machine`, `user`, `sent_at`, `event` (JSON brut du hook) |
| D16 | Interface | connexion par le jeton de lecture, puis cookie (HMAC du jeton) |
| D17 | File d'attente | un fichier par événement, réclamé par renommage ; `uid` pour ignorer les renvois |
| D18 | États | machine d'états pure, événements en retard sans effet, sous-agents et compaction neutres |
| D19 | Alertes | Discord après 5 s d'attente, une par épisode, motifs réglables |
| D20 | Consommation | transcription lue par le hook, événements `projview:*` ; jauge rapportée à la fenêtre d'auto-compaction, comme `/context` |
| D21 | Coût | équivalent tarif API, table intégrée remplaçable (`PROJVIEW_PRICING_FILE`) |
| D22 | Barre d'état | `projview statusline` enveloppe la barre existante ; instantané toutes les 5 s au plus, sans file |
| D23 | Rétention | événements gardés 30 jours ; alerte de contexte optionnelle, une par franchissement |
| D24 | Écriture différée de la transcription | à Stop et PostCompact, le hook attend la fin d'écriture (1,2 s au plus) avant de lire |
| D25 | Identité des projets | remote normalisé sans identifiants, sinon `machine:/chemin` ; racine la plus longue pour rattacher une session ; projets « non enregistrés » à part |
| D26 | Instantanés | contenu borné à 256 Kio, 5 min par racine depuis le hook ; détail gardé dans le dernier instantané seulement |
| D27 | Historique local | `projview` importe 90 jours / 200 sessions, avec le même état de lecture que le hook |
| D28 | Page Projet | frise ECharts, avancement des cases, treemap d'activité sur une seule teinte |
| D29 | Épingle | `PUT`/`DELETE /api/sessions/{id}/pin` avec le cookie de lecture, en-tête `X-Projview` et `Origin` vérifiés |
| D30 | Sons | joués par la page à partir du flux, WAV fabriqué dans la page et joué par `<audio>` ; réglages dans le navigateur |
| D31 | Worktrees | déclarés comme racines par la commande `projview`, sessions rattachées |
| D32 | Reprise après une limite | hook `StopFailure` `asyncRewake` → `projview resume-wait` attend la levée puis réveille la session (code 2) ; annulable depuis l'interface |
| D33 | Analyse | `projview analyse` : `claude -p --safe-mode`, sortie structurée validée, outils en lecture seule, budget 2 $ ; automatique à `SessionEnd` en option, une par jour au plus |
| D34 | Accès distant | tunnel Cloudflare `projview.lumero.fr` (conteneur `cloudflared` du compose) derrière Cloudflare Access ; les clients envoient toujours par le LAN |
| D35 | Windows et macOS | hooks Windows en forme exécutable, file réclamée par témoin exclusif, releases GitHub sur tag `v*`, tests du client sur les 3 systèmes |
| D36 | Autorisations à distance | hook `command` synchrone `projview permission`, deux interrupteurs (machine et projet) coupés par défaut, premier qui répond l'emporte, confirmation en deux temps |
| D37 | Format des transcriptions | le client compte les lignes qu'il ne comprend pas ; alerte une fois par version de Claude Code, et pour une session sans consommation après 3 fins de tour |
| D38 | Statistiques | durées d'état (`state_spans`) et compteurs par jour (`daily_counts`) remplis à l'ingestion et jamais purgés ; agrégats calculés à la demande par `GET /api/stats`, jours dans le fuseau `PROJVIEW_TZ` |
| D39 | Historique | `history_items` et index FTS5 (accents indifférents) remplis à l'ingestion, gardés après la purge des événements ; `GET /api/history`, syntaxe de recherche neutralisée, extraits sans HTML |
| D40 | PIN et connexion révocable | PIN de 6 chiffres exigé pour autoriser depuis l'interface (empreinte PBKDF2 dans Vault et `.env`, blocage 15 min après 5 erreurs, refus sans PIN) ; connexion de l'interface révocable (`ui_sessions`), l'ancien cookie fixe n'est plus accepté |
| D41 | Codex | hooks Codex CLI (`projview codex-hook`, Linux) vers le même serveur, sessions `codex-…`, tokens de la trace locale sans coût ; autorisations Bash à distance réservées aux terminaux `projview codex` |
| D42 | iPhone | PWA principale avec Web Push (phase 10) ; application compagnon native gratuite, widgets et Live Activities locales, compte Apple gratuit, installée depuis Xcode (phase 11) ; jamais de compte Apple payant, d'App Store ni d'application tierce |
| D43 | Notifications et confort | Web Push écrit en Go standard (RFC 8291 et 8292), envoi limité aux services de push connus, une notification par attente et par appareil, rien de sensible ; commits rattachés aux sessions par machine, racine et fenêtre de temps ; résumé quotidien sur Discord |
| D44 | Authentification iOS | réseau local d'abord, puis tunnel avec un jeton de service Access créé par Kylian et gardé dans le trousseau partagé ; îlot compact sans texte, `staleDate` jamais passée, page de session native |
| D45 | Widgets iOS et résumé mobile | jeton mobile dédié (`PROJVIEW_MOBILE_TOKEN`), valable seulement pour `GET /api/mobile/summary` ; contrat du résumé (tokens sans les lectures du cache, `waiting` comme le badge, `limited_until`, `branch` des worktrees, dates sans fractions, moins de 4 Ko) ; exception ATS sur l'IP locale (retirée avec D46) |
| D46 | HTTPS local pour l'app iOS | port 8443 en TLS 1.3, réservé au résumé mobile ; clé publique du serveur épinglée dans l'app, sinon passage par le tunnel ; jeton mobile changé ensuite |
| D47 | Codex complet | coût en équivalent API au tarif public ; patchs autorisables avec le PIN s'ils sont affichables en entier, contenu effacé à la clôture ; limite détectée par `PostModelRequest` ; reprise par `codex queue --resume`, désactivée par défaut |
| D48 | Notifications lues partagées | une ligne par conversation, un même épisode ne compte qu'une fois ; lire une notification ne répond à aucune demande et ne change pas le badge |
| D49 | Liens vers Claude et ChatGPT | identifiant Remote Control lu dans `~/.claude/sessions/<pid>.json` (format non documenté), sans lien en cas de doute ; seul l'identifiant circule, l'adresse est construite à l'affichage ; `#no_universal_links` garde le lien Claude dans le navigateur ; Codex par `chatgpt.com/codex/open-app` |

## 6. Risques

- Format des transcriptions qui change avec une mise à jour de Claude Code → analyseur défensif, tests sur fichiers d'exemple, version de Claude Code enregistrée avec chaque session. Correction (phase 1) : aucun champ des hooks ne donne cette version ; elle sera lue dans la transcription en phase 2. Surveillance ajoutée le 15/12/2026 (D37) : alerte Discord quand des lignes ne sont plus comprises.
- Fuite de secrets ou de code du travail → masquage, dossiers exclus, pas de contenu complet.
- Bruit d'alertes → une alerte par changement d'état, réglages par type.
- Coût de l'analyse par `claude -p` → déclenchement manuel par défaut, limité à une par jour et par projet en automatique.
- iPhone (D42) :
  - la signature de l'application native expire tous les 7 jours, ce qui la rend inutilisable jusqu'à la réinstallation. La PWA n'en dépend pas, et il y a une procédure manuelle, plus une automatisation éventuelle ;
  - Apple peut changer les règles du compte gratuit ou de Web Push. On s'appuie sur la documentation officielle, revue à chaque phase.
