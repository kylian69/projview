# Décisions d'architecture

Format : date, contexte, décision, raison. Les décisions sont numérotées comme dans `PLAN.md`.

## 2026-12-11 — Décisions de départ

Validées par Kylian avant la phase 0. Pour D1 à D7, Kylian a laissé le choix technique à Claude.

### D1 — Go pour le serveur et le client

- Contexte : le client tournera sur trois systèmes (VM Linux, MacBook sous macOS, PC fixe sous Windows). Il est appelé par Claude Code à chaque appel d'outil. Python n'est pas garanti sur macOS et Windows, et `pipx` n'est pas installé sur la VM.
- Décision : Go pour le client et pour le serveur, dans le même dépôt.
- Raisons : un binaire autonome par système, sans dépendance à installer ; démarrage en quelques millisecondes, important pour un hook ; compilation croisée simple dans la CI ; un seul langage et une seule chaîne d'outils pour tout le projet. La proposition initiale (Python + FastAPI) est abandonnée pour ces raisons.

### D2 — Interface en Svelte + Vite, graphiques ECharts

- Raisons : interface légère et réactive, adaptée au temps réel ; ECharts couvre frise, treemap, jauges et courbes. Le résultat compilé est embarqué dans le binaire du serveur (`embed`), donc une seule image à déployer.

### D3 — SQLite

- Raisons : un seul utilisateur, faible volume ; pas de service de base à exploiter. Pilote pur Go (`modernc.org/sqlite`) pour garder une compilation sans CGO. Passage à PostgreSQL seulement si un besoin apparaît.

### D4 — Serveur sur la VM 104 « Docker » (pve3), port 8090

- Contexte : la VM 104 porte déjà les services du homelab (Termix, PFM). Docker Compose v5.5.0 présent, port 8090 libre (vérifié par Kylian le 2026-12-11).
- Raisons : rien à créer ; reste séparé de la VM .27, qui exécute Claude Code.

### D5 — Accès par le réseau local et Tailscale seulement

- Raisons : le tableau de bord contient des extraits de code et de sessions. Pas d'exposition publique ni de Cloudflare en V1.

### D6 — Hooks `command` asynchrones

- Raisons : les hooks HTTP de Claude Code sont synchrones et ajouteraient de la latence à chaque appel d'outil. Un hook `command` avec `"async": true` ne ralentit jamais la session. Exception prévue : la phase 6 (réponse aux permissions), qui a besoin d'une réponse synchrone.

### D7 — Nom `projview`

### D8 — Machines émettrices

- VM Claude-Code V2 (192.168.1.27, Linux) dès la phase 1 ; MacBook (macOS) et PC fixe (Windows) en phase 5.

### D9 — Secrets

- Vault (192.168.1.201), coffre kv-v2 `secret/`, chemin `secret/projview/server` : `write_token` (écriture, envoyé par les machines), `read_token` (accès à l'interface), `discord_webhook`.
- Sur chaque machine émettrice : `~/.config/projview/env`, droits 600, lignes `CLE=valeur` (sans `export`), au moins `PROJVIEW_TOKEN` et `PROJVIEW_URL`.
- Le client lit ce fichier lui-même : les sessions lancées par systemd (Remote Control) ne lisent pas `~/.profile`.

### D10 — Dossiers exclus

- Aucun au départ (Kylian, 2026-12-11). Le mécanisme `~/.config/projview/exclude` est quand même livré en phase 1.

## 2026-12-11 — Phase 0

### D11 — Un seul module Go, masquage partagé

- Contexte : le serveur et le client doivent masquer les secrets de la même façon (CLAUDE.md : masquage avant envoi et à l'ingestion).
- Décision : un module `github.com/kylian69/projview` à la racine ; `server/` et `client/` pour les commandes et leurs paquets internes, `internal/redact` partagé par les deux.
- Raisons : une seule implémentation testée du masquage ; un seul `go.mod`, une seule CI Go.

### D12 — Image publiée sur GHCR par la CI

- Contexte : pas de Docker sur la VM .27, et le serveur tourne sur la VM 104.
- Décision : la CI construit l'image à chaque PR et la publie sur `ghcr.io/kylian69/projview-server` à chaque push sur `main` (étiquettes `main` et `sha-…`). La VM 104 fait `docker compose pull`. Choix de Kylian.
- Raisons : aucun outil de construction sur l'hôte de production ; image identique à celle testée par la CI ; retour arrière possible par l'étiquette `sha-…`.

### D13 — Migrations SQL embarquées, migrateur maison

- Décision : fichiers `server/internal/store/migrations/NNNN_nom.sql`, embarqués dans le binaire, appliqués au démarrage dans l'ordre, chacun dans une transaction, version notée dans `schema_migrations`. Pas de migration descendante : on corrige par une nouvelle migration.
- Raisons : besoin très simple (un seul processus, SQLite) ; aucune dépendance supplémentaire ; une trentaine de lignes testées.

### D14 — Deux jetons, passés par variables d'environnement

- Décision : `PROJVIEW_WRITE_TOKEN` (seul accepté par `POST /api/events`) et `PROJVIEW_READ_TOKEN` (seul accepté par les routes de lecture) ; le serveur refuse de démarrer si l'un manque ou fait moins de 16 caractères. `GET /api/health` est sans jeton et ne révèle que l'état et la version. Comparaison en temps constant.
- Raisons : une machine émettrice compromise ne peut pas lire le tableau de bord ; le healthcheck Docker n'a pas besoin de secret.

### D15 — Format d'envoi des événements

- Décision : `POST /api/events` reçoit une enveloppe `{"machine", "user", "sent_at", "event"}` où `event` est le JSON brut du hook Claude Code. `event.session_id` et `event.hook_event_name` sont obligatoires ; le reste est conservé tel quel après masquage. Corps limité à 1 Mio.
- Raisons : le serveur reste tolérant aux évolutions du format des hooks (champ inconnu conservé, jamais d'erreur bloquante) ; la machine et l'heure d'envoi sont ajoutées par le client, comme prévu au PLAN.md §3.

## 2026-12-11 — Phase 1

### D16 — Connexion de l'interface par cookie

- Contexte : le navigateur ne peut pas envoyer d'en-tête `Authorization` avec `EventSource` (flux SSE), et l'interface doit rester protégée par le jeton de lecture (D14).
- Décision : `POST /api/login` reçoit le jeton de lecture une fois et pose un cookie `projview_auth` (`HttpOnly`, `SameSite=Strict`, 90 jours, `Secure` seulement en HTTPS). Le cookie contient un HMAC-SHA256 du jeton, pas le jeton. Les routes de lecture acceptent ce cookie ou le jeton en `Bearer`. `POST /api/logout` efface le cookie.
- Raisons : un seul secret à gérer ; changer le jeton de lecture invalide tous les cookies ; `SameSite=Strict` suffit contre les requêtes intersites, toutes les routes protégées étant en lecture.

### D17 — File d'attente du client et renvois sans doublon

- Contexte : le hook ne doit jamais bloquer Claude Code (2 s maximum) et rien ne doit être perdu quand le serveur est coupé ; plusieurs hooks asynchrones tournent en même temps.
- Décision : un événement non envoyé est écrit dans `~/.cache/projview/queue/` (un fichier par événement, droits 600, 5 000 au plus, les plus anciens supprimés au-delà). À chaque appel, le hook « réclame » jusqu'à 200 fichiers par renommage atomique (`.sending-<pid>`) et les envoie avec l'événement courant en un seul `POST /api/events/batch`. Un fichier réclamé depuis plus de 2 min est remis en file. Chaque enveloppe porte un `uid` aléatoire créé par le client ; le serveur ignore un `uid` déjà reçu.
- Raisons : aucun verrou (fonctionne aussi sous Windows) ; un double envoi possible (hook tué pendant l'envoi) reste sans effet ; l'ordre est rétabli côté serveur grâce à l'horodatage de capture (`sent_at`).

### D18 — Machine d'états et ordre des événements

- Contexte : PLAN.md §3 « États d'une session ». Les captures réelles du 11/12/2026 (`tests/fixtures/hooks/`) montrent un `SubagentStop` interne qui arrive après le `Stop` du tour, et des événements peuvent arriver en retard par la file d'attente.
- Décision : fonction pure `sessions.Apply`. Un événement plus ancien que celui qui a fixé l'état est enregistré sans changer l'état. Les sous-agents, les tâches et la compaction (`SessionStart` de source `compact` compris) ne changent pas l'état. Une session fermée ne se rouvre que par `SessionStart` ou `UserPromptSubmit`. « En erreur » après `StopFailure` ou 3 `PostToolUseFailure` consécutifs (une interruption par l'utilisateur ne compte pas). « Attend ton action » garde le détail de la `PermissionRequest` quand la `Notification` `permission_prompt` générique suit. « Silencieuse » est calculé à la lecture (30 min sans événement).
- Raisons : évite les faux « Travaille » après la fin d'un tour ; résiste aux retards de la file ; testable sur les captures réelles.

### D19 — Alertes Discord différées

- Décision : une alerte part si la session attend toujours après `PROJVIEW_ALERT_DELAY` (5 s par défaut), une seule fois par épisode d'attente (table `alerts`, acquittée quand la session sort de l'attente). Motifs réglables par `PROJVIEW_ALERT_REASONS` (`permission,input,elicitation,idle` par défaut). Message masqué, tronqué, sans mention (`allowed_mentions` vide), avec le lien vers la session (`PROJVIEW_PUBLIC_URL`). L'URL du webhook n'apparaît jamais dans le journal.
- Raisons : pas d'alerte pour une permission accordée tout de suite au clavier ; pas de répétition (PLAN.md §3 « Alertes », risque « bruit d'alertes »).

## 2026-12-11 — Phase 2

### D20 — La transcription comme source principale du contexte et des tokens

- Contexte : le plan prévoyait la barre d'état (`statusLine`) comme source. Vérification du 11/12/2026 : elle ne s'exécute que dans le terminal interactif, après la confiance du dossier ; les sessions Remote Control (sans terminal) ne la lancent jamais. La transcription (`transcript_path`), elle, existe pour toutes les sessions.
- Décision : le hook lit la transcription de façon incrémentale (`client/internal/transcript`) après `SessionStart`, `UserPromptSubmit`, `PostToolUse`, `Stop`, `SubagentStop`, `PreCompact`, `PostCompact` et `SessionEnd` : position par fichier dans `~/.cache/projview/transcripts/<session>.json`, verrou `O_EXCL` (lecture sautée si un autre hook lit déjà), 8 Mio et 300 enregistrements au plus par appel, lignes complètes seulement. Un message API s'étalant sur plusieurs lignes (une par bloc), il est dédoublonné par `message.id` ; les sous-agents (`<session>/subagents/agent-*.jsonl`) sont lus aussi. Les résultats partent comme événements synthétiques `projview:usage` et `projview:compact`, par la même enveloppe, la même file et le même `POST /api/events/batch` que les hooks. Le serveur les valide strictement (champs connus, chiffres et identifiants seulement) et les range dans `usage` et `compactions`, pas dans le fil.
- Jauge : contexte = `input + cache_read + cache_creation` du dernier message de la conversation principale, rapporté comme `/context` à la fenêtre d'auto-compaction : `autoCompactWindow` ou `CLAUDE_CODE_AUTO_COMPACT_WINDOW` s'ils sont réglés (lus par le client), sinon « auto » = 400 000 sur un modèle à fenêtre native de 1 M (doc Claude Code « model-config »), la fenêtre du modèle en dessous. La fenêtre du modèle vient des hooks (`context_window.context_window_size`, non documenté) ou de la barre d'état.
- Raisons : fonctionne pour toutes les sessions, y compris depuis le téléphone ; aucun texte de conversation ne quitte la machine ; hors ligne, la consommation est rattrapée comme les événements (D17) ; la lecture d'une transcription de 25 Mio prend ~12 ms par tranche de 8 Mio.

### D21 — Coût en équivalent tarif API

- Décision : coût calculé par message côté serveur (`server/internal/usage`) : entrée, sortie, lecture du cache, écriture du cache à 5 min (1,25 × l'entrée) et à 1 h (2 × l'entrée), tarif long contexte de Haiku 5.5 au-delà de 100 000 tokens. Table intégrée relevée le 11/12/2026 (données Anthropic du 2026-11-03), remplaçable ou complétable par `PROJVIEW_PRICING_FILE` (JSON). Modèle sans tarif : coût nul, compté dans `cost_unknown`. Le coût de la barre d'état (`cost.total_cost_usd`), quand il existe, est affiché à côté.
- Raisons : avec un abonnement, ce n'est pas ce qui est payé, mais c'est une mesure comparable entre sessions et projets ; l'interface le dit (« équivalent API »).

### D22 — Barre d'état enveloppée, envoi limité et sans file

- Décision : `projview install` ajoute `statusLine` = `"<exe>" statusline` (option `--no-statusline` pour s'en passer). Une barre existante est enveloppée : sa commande est gardée en argument `--wrap-b64` (base64 URL), lancée avec la même entrée (1 s au plus), et `uninstall` la restitue à l'identique ; `padding` et autres clés sont conservés. Sans barre enveloppée : `projview · ctx 9 % · 0,01 $ · Haiku 5.5`. Un instantané `projview:status` (coût, `used_percentage`, fenêtre, version, quotas 5 h / 7 j, lignes modifiées) part au plus toutes les 5 s par session, avec 800 ms au plus ; en cas d'échec il est abandonné.
- Raisons : la barre est appelée très souvent et annulée à chaque mise à jour (doc statusline) : elle doit rester instantanée ; un instantané périmé n'a pas d'intérêt à être rejoué.

### D23 — Rétention des événements et alerte de contexte

- Décision : une purge quotidienne supprime les `events` reçus il y a plus de `PROJVIEW_EVENTS_RETENTION_DAYS` jours (30 par défaut, 0 : jamais). Sessions, consommation, compactions, tâches et alertes sont gardées. Alerte Discord optionnelle `PROJVIEW_CONTEXT_ALERT` (en %, désactivée par défaut) : une alerte au franchissement, réarmée quand le contexte redescend de 10 points sous le seuil (compaction).
- Raisons : le fil détaillé n'a d'intérêt qu'à court terme et occupe l'essentiel de la base ; une alerte par franchissement évite le bruit.

### D24 — Attendre l'écriture de la transcription à Stop et PostCompact

- Contexte : démonstration du 11/12/2026 (Claude Code 2.1.345). Claude Code écrit les lignes de la transcription avec retard : l'horodatage d'une ligne est celui de sa création, pas de son écriture. À `Stop`, la réponse finale n'était pas encore dans le fichier ; à `PostCompact`, la frontière de compaction a été écrite 4 ms après le déclenchement du hook. La jauge restait un message en retard, et la compaction n'apparaissait qu'au prompt suivant.
- Décision : à `Stop` et `PostCompact`, le hook attend que la transcription ait grossi puis soit restée stable 300 ms, 1,2 s au plus, avant de la lire (`transcript.WaitWrites`). Le délai réseau de 2 s court après cette attente.
- Raisons : les hooks sont asynchrones, l'attente ne ralentit pas la session ; elle reste bornée, et un message manqué est rattrapé au hook suivant.
- Limite connue : juste après une compaction, la jauge affiche la taille du résumé (`postTokens`, par exemple 15 k), alors que `/context` compte aussi le prompt système, les outils et les fichiers rattachés (par exemple 38 k). Elle se recale au message suivant.

## 2026-12-11 — Phase 3

### D25 — Identité des projets et rattachement des sessions

- Contexte : programmesenclair travaille dans des worktrees Claude Code (`.claude/worktrees/…/pipeline`, branche `pipeline/documents-par-sujet`) ; un même projet peut donc avoir plusieurs racines sur une machine, et plusieurs machines (phase 5).
- Décision : la clé d'un projet est son remote normalisé (`origin`, sinon le premier) : schéma, `git@…:`, `.git` et **tout identifiant présent dans l'URL** retirés, hôte en minuscules (`github.com/kylian69/homelab_infra`). Sans remote, ou hors Git : `machine:/chemin`. Une racine = machine + `git rev-parse --show-toplevel` (worktree compris), avec sa branche. Une session est rattachée à la racine la plus longue de sa machine qui contient son `cwd` ; quand une racine apparaît, les sessions déjà connues dessous sont rattachées. Un projet vu seulement par les instantanés du hook est « non enregistré » (listé à part sur l'Accueil) ; la commande `projview` l'enregistre.
- Raisons : la clé par remote réunit worktrees et machines sans configuration ; un dépôt local reste utilisable ; les dépôts de passage n'encombrent pas l'Accueil.

### D26 — Contenu, limites et stockage des instantanés

- Décision : l'instantané (`projview:snapshot`, même enveloppe et même file que les hooks, D20) contient le dernier commit, le nombre de commits, les derniers commits (100 depuis le hook, 500 depuis la commande, sujet masqué), les fichiers suivis regroupés par dossier (3 niveaux, 300 dossiers, avec les modifications des 30 derniers jours), les langages par extension (sans Markdown, JSON ni TOML), la stack par indices fixes (sans rien exécuter), le premier paragraphe du README, la présence de `CLAUDE.md`, les cases `- [ ]` / `- [x]` des `.md` (suivis et non ignorés, plans d'abord, 100 fichiers et 1 000 cases), les TODO/FIXME en commentaire (total et 30 premiers). Plafond de 256 Kio : on retire d'abord les commits, puis les dossiers profonds. Délais : 1,5 s dans le hook (résultat partiel signalé), 10 s pour la commande. Le hook en envoie un au plus toutes les 5 min par racine, à `SessionStart`, `Stop` et `SessionEnd`, seulement dans un dépôt Git. Tous les textes sont masqués au client et revalidés au serveur.
- Stockage : un instantané identique au précédent de la même racine depuis moins d'une heure le remplace au lieu de s'ajouter ; seul le dernier de chaque racine garde son détail (JSON), les anciens ne gardent que les compteurs qui tracent l'avancement. Les commits sont dédoublonnés par projet (`UNIQUE(project_id, hash)`).
- Raisons : base bornée malgré un instantané toutes les 5 min ; ce qui sort de la machine se vérifie avec `projview --dry-run`.

### D27 — Import de l'historique local des sessions

- Contexte : le critère de la phase 3 demande « ses sessions passées », alors que le serveur ne connaît que les sessions vues depuis l'installation des hooks.
- Décision : `projview` lit `~/.claude/projects/*/*.jsonl` (premier niveau seulement, 90 jours, 200 sessions au plus) et garde les transcriptions dont le `cwd` est sous la racine ou l'un de ses worktrees. Par session : un événement `projview:history` (identifiant, `cwd`, début, fin, modèle, version, branche, titre = ligne `ai-title` de Claude Code, sinon premier prompt de 120 caractères masqué), puis toute sa consommation par le même `transcript.Reader` et le même état de lecture que le hook : rien n'est compté deux fois, et une session ouverte (verrouillée par un hook) est laissée au hook. Au serveur, une session importée est créée fermée ; une session déjà connue n'est pas écrasée, seuls ses champs vides sont complétés.
- Raisons : la frise et le coût d'un projet couvrent son passé récent dès le premier lancement, sans double comptage.
- Précaution : l'état de lecture est partagé avec le hook (`~/.cache/projview/transcripts/`). Un essai contre un autre serveur doit utiliser un cache séparé (`XDG_CACHE_HOME`), sinon la consommation lue part vers ce serveur et non vers le vrai.

### D28 — Frise et carte du dépôt

- Décision : page Projet avec une frise ECharts à deux couloirs (commits en points, sessions en barres du début à la fin qui ouvrent la session, trois rangées au plus quand elles se chevauchent), zoom au doigt et vue en tableau ; l'avancement des cases (barre globale, détail par fichier et section, courbe du pourcentage dès deux instantanés différents, sur un graphique séparé) ; une carte du dépôt en treemap (surface = nombre de fichiers, couleur = modifications des 30 derniers jours sur une seule teinte bleue, du clair au foncé en mode clair et inversement en mode sombre, avec légende et tableau, navigation par dossier). Couleurs catégorielles dans l'ordre fixe de la palette validée (bleu, orange, aqua, jaune ; « Autres » en gris), vérifiées avec le validateur de la skill dataviz en clair et en sombre.
- Raisons : lisible sur téléphone ; l'identité ne repose jamais sur la couleur seule (couloirs nommés, légendes, tableaux).

## 2026-12-11 — Phase 3 bis

### D29 — Épingle des sessions : seule écriture de l'interface

- Contexte : l'épingle doit être la même sur le téléphone et sur l'ordinateur, donc gardée sur le serveur ; or l'interface n'a que le jeton de lecture (cookie, D16), et le jeton d'écriture reste réservé aux machines émettrices.
- Décision : `PUT` / `DELETE /api/sessions/{id}/pin` acceptent les mêmes droits que la lecture (cookie de connexion ou jeton de lecture en Bearer), plus l'en-tête `X-Projview: 1` obligatoire et, s'il est présent, un en-tête `Origin` du même hôte. L'épingle est une colonne `sessions.pinned_at` (migration 0005), écrite seulement par cette route, jamais par l'ingestion. Le changement est publié sur le flux (`session`) ; les sessions épinglées sont toujours listées par `/api/sessions`, même fermées depuis plus de 24 h, et passent en tête de l'Accueil.
- Raisons : d'autres services du homelab tournent sur la même IP, et SameSite ne tient pas compte du port : sans l'en-tête, une page d'un autre service pourrait envoyer la requête avec le cookie. Un en-tête personnalisé impose une requête préalable CORS, que le serveur n'accepte pas. Le droit reste limité à cette action, sans effet sur les données reçues des machines.

### D30 — Sons joués par la page, réglages dans le navigateur

- Décision : la page ouverte joue un son à partir des changements d'état reçus en direct (`session`) : fin du tour (`working` → `idle`), attente d'une action (passage à `waiting`), seuil de contexte franchi (seuil du serveur, `PROJVIEW_CONTEXT_ALERT`, renvoyé par `/api/me`). Rien au chargement ni à la resynchronisation ; un même son n'est pas rejoué dans les 3 s. Les sons (carillon, bip, goutte, cloche) sont synthétisés dans la page en WAV (PCM 16 bits, volume intégré aux échantillons) et joués par un élément `<audio>` réutilisé, sans fichier ; sur Safari 17+, la session audio passe en « lecture » (`navigator.audioSession`). Correction du 11/12/2026 : la première version utilisait Web Audio, muet sur iPhone en mode silencieux, et iOS ignore le volume d'un élément `<audio>`. Les réglages (son par événement, volume, heures de silence pouvant passer minuit, toutes les sessions ou épinglées seulement) sont gardés dans le `localStorage` du navigateur.
- Raisons : aucun fichier audio à fournir ni licence à vérifier ; chaque appareil a ses propres envies de son (silence sur l'ordinateur, son sur le téléphone). Limites : Safari sur iPhone ne joue un son qu'après un premier appui sur la page ; aucun son page fermée ou téléphone verrouillé (Discord s'en charge).

### D31 — Worktrees déclarés comme racines

- Contexte : la session `a2208f1f` de programmesenclair, importée depuis un autre worktree que celui où `projview` avait été lancé, était restée sans projet : le serveur ne connaissait que la racine principale.
- Décision : la commande `projview` envoie, dans le champ `worktrees` de l'instantané, les autres worktrees du dépôt (`git worktree list`, 20 au plus, chemins absolus, dossiers exclus retirés). Le serveur les ajoute comme racines du projet (sans instantané propre, branche et date conservées si la racine existe déjà), puis rattache les sessions qu'elles contiennent ; un projet « non enregistré » créé par le hook dans un worktree, vidé ainsi, est supprimé. Le hook ne déclare pas de worktrees : seul l'enregistrement le fait.
- Raisons : les sessions de tous les worktrees rejoignent le projet sans intervention manuelle.

## 2026-12-12 — Phase 3 ter

### D32 — Reprise automatique après une limite d'usage

- Contexte : Claude Code reprend seul après une limite (`autoContinueAtUsageLimit`), mais pas dans les sessions Remote Control, celles de Kylian. Le hook `StopFailure` reçoit la limite (`error: "rate_limit"`, `last_assistant_message` : « You've hit your 5-hour limit · resets 1:40am (UTC) »), mais Claude Code ignore sa sortie et son code de retour.
- Essai du 12/12/2026 (dépôt jetable, réglages locaux) : un hook marqué `asyncRewake` qui attend 700 s (`timeout` 1200), puis sort avec le code 2, réveille la session inactive ; son stderr est remis à Claude, qui a répondu. Un `timeout` de 90 000 s est accepté de la même façon. La documentation ne donne pas de maximum.
- Décision : un second hook `StopFailure`, `matcher: "rate_limit"`, `asyncRewake: true`, `timeout: 90000`, appelle `projview resume-wait`. La commande lit l'heure de reprise (`internal/limits`, formats « 1:40am », « 9pm », « Dec 14, 9am », « 23:10 » avec un fuseau IANA). Elle attend cette heure plus 1 min, en vérifiant l'heure chaque minute (mise en veille). Juste avant le réveil, elle demande au serveur si la reprise a été annulée (`GET /api/sessions/{id}/autoresume`, jeton d'écriture, 2 s). Si le serveur ne répond pas, la reprise a lieu quand même. Elle sort ensuite avec le code 2 et le message de reprise. Heure illisible : nouvel essai 30 min plus tard. Pas de reprise dans les cas suivants (code 0) : `PROJVIEW_DISABLE=1`, dossier exclu, `PROJVIEW_AUTORESUME=0`, levée à plus de 24 h, 3 reprises de suite (compteur dans `~/.cache/projview/resume/`, remis à zéro par un `Stop`). Chaque étape envoie un événement `projview:resume` (`planned`, `fired`, `skipped` avec motif).
- Serveur : nouvel état `limited`, « en pause ». Il dure jusqu'à une heure après la levée ou la reprise prévue (migration 0006 : `limited_until`, `resume_at`, `resumes`, `autoresume_cancelled`). Une pause n'est comptée « à traiter » que si aucune reprise n'est prévue ou si elle a été annulée. `PUT` / `DELETE /api/sessions/{id}/autoresume` rétablissent ou annulent la reprise, avec l'autorisation de l'épingle (D29). Discord envoie deux alertes : « reprise prévue à HH:MM », puis « reprise lancée ».
- Règle de `CLAUDE.md` précisée : `resume-wait` est la seule commande qui peut sortir avec le code 2, et seulement pour réveiller la session. Un hook asynchrone ne peut ni bloquer ni faire échouer une session.
- Limites :
  - le passage par une vraie limite dans une session Remote Control, à constater à l'origine, l'a été (validé par Kylian le 17/12/2026, puis le 31/12/2026 pour le réveil unique) ;
  - si la session est fermée pendant l'attente, le hook meurt avec elle, sans effet ;
  - si Kylian relance la session à la main juste avant l'heure prévue et qu'aucun outil ni tour n'est encore terminé, le réveil arrive quand même : le message demande de ne pas refaire ce qui est déjà fait.
- Complément du 23/12/2026 : une seule attente par session. Le 23/12, une même limite a réveillé trois fois la session principale, « essai 1 sur 3 » à chaque fois ; cause probable : chaque message bloqué lançait sa propre attente. La dernière attente remplace maintenant les précédentes (fichier `<session_id>.wait` à côté du compteur, mécanisme déjà utilisé pour Codex, D47). Elle est annulée quand la conversation a repris : tour réussi (`Stop`) ou outil terminé par le fil principal (`PostToolUse`). Un événement parti avant l'arrêt ne l'annule pas.

## 2026-12-13 — Phase 4

### D33 — Analyse d'un projet par `claude -p`

- Contexte : la page Projet montre des faits (commits, cases, carte du dépôt). La phase 4 y ajoute une lecture par Claude : phase, jalons, avancement estimé, risques, prochaines étapes.
- Essai du 13/12/2026 : `claude -p` charge par défaut `CLAUDE.md`, les skills et tous les connecteurs MCP. Le premier tour faisait 140 000 tokens et dépassait un budget de 1 $ (`error_max_budget_usd`). Avec `--safe-mode`, l'analyse de projview prend 19 s pour 0,20 $ estimés. `--safe-mode` coupe aussi les hooks. Avec `--no-session-persistence`, aucune transcription n'est écrite, et le serveur ne voit pas la session. `--bare` est écarté : il n'accepte qu'une clé API, pas l'abonnement.
- Décision : `projview analyse [DOSSIER]` lance `claude -p --safe-mode --output-format json --json-schema <schéma> --tools Read,Glob,Grep --max-turns 20 --max-budget-usd 2 --no-session-persistence` dans la racine du projet, avec `PROJVIEW_DISABLE=1`, 10 min au plus et le prompt sur l'entrée standard.
  - Le prompt rassemble ce que projview connaît déjà : instantané, cases par section, 30 derniers commits, TODO, titres des 20 dernières sessions. Il désigne aussi les fichiers à lire (README, `CLAUDE.md`, plans) et rappelle les jalons de l'analyse précédente, pour que les intitulés restent comparables. Il passe par le masquage.
  - La sortie (`structured_output`) est relue et bornée par `internal/analysisdata`, au client puis au serveur : états de jalon permis, 30 jalons et 10 risques ou étapes au plus, textes masqués.
  - Elle est envoyée par `POST /api/analyses` (jeton d'écriture), avec le modèle, le coût estimé, la durée et le déclencheur (`analyses`, migration 0007). Le client vérifie d'abord que le projet est enregistré (`GET /api/projects/lookup`, jeton d'écriture), pour ne pas payer une analyse que le serveur refuserait.
  - Modèle et budget : `--model`, `--budget`, `PROJVIEW_ANALYSE_MODEL`, `PROJVIEW_ANALYSE_BUDGET`.
- Analyse automatique, désactivée par défaut (`PROJVIEW_ANALYSE_AUTO=1`) : à `SessionEnd`, le hook lance `projview analyse --auto` détaché et rend la main tout de suite. L'analyse ne tourne que si aucune analyse n'a eu lieu depuis 24 h pour cette racine, qu'il y a un nouveau commit depuis la dernière et que le projet est enregistré. Un verrou empêche deux analyses simultanées. Journal : `~/.cache/projview/analyse.log`.
- Interface : carte « Analyse » sur la page Projet. L'avancement estimé par Claude et les cases cochées restent deux barres distinctes et nommées. La comparaison avec l'analyse précédente montre l'écart en points, la phase et les jalons terminés, commencés, nouveaux ou retirés, rapprochés par intitulé. L'historique est présenté en tableau.
- Raisons : aucune nouvelle dépendance, et la connexion habituelle de Claude Code. Claude lit lui-même le dépôt, en lecture seule. Le coût est borné et lancé à la main par défaut.
- Limites : le coût affiché est une estimation au tarif de l'API, pas une facture de l'abonnement. Des jalons renommés d'une analyse à l'autre apparaissent comme retirés puis nouveaux.

## 2026-12-14 — Phase 5

### D34 — Accès distant par tunnel Cloudflare derrière Access (remplace D5)

- Contexte : Kylian veut ouvrir projview depuis le téléphone hors de la maison. Tailscale n'est pas installé sur la VM 104. Kylian a demandé un tunnel Cloudflare, le 14/12/2026. Le homelab en a déjà plusieurs : termix, cerveau-mcp, PFM.
- Décision :
  - `https://projview.lumero.fr` passe par un tunnel piloté à distance, « Docker projview », vers `http://projview:8090`. Toute autre adresse renvoie 404.
  - Le conteneur `cloudflared` vit dans le compose de projview et lit son jeton dans `tunnel.env` (droits 600, Vault `secret/projview/server`, clé `tunnel_token`). Le conteneur projview ne voit pas ce jeton.
  - Cloudflare Access protège tout le site : application « projview », politique réutilisable « Propriétaire Meniva » (adresses de Kylian), session de 24 h. La connexion projview, par jeton de lecture puis cookie (D16), reste en place derrière Access.
- Ce qui ne change pas : les machines émettrices envoient par le réseau local (`http://192.168.1.21:8090`). Le jeton d'écriture ne passe pas par Internet. Un poste hors de la maison garde ses événements en file (D17) et les envoie à son retour. Envoyer depuis l'extérieur demanderait un jeton de service Access, qui n'est pas prévu.
- Serveur : derrière le tunnel, le cookie est `Secure` (`X-Forwarded-Proto: https`). La vérification `Origin` des écritures de l'interface (D29) marche telle quelle, parce que `cloudflared` transmet l'hôte d'origine. Le flux SSE envoie un battement toutes les 25 s, sous le délai d'inactivité de Cloudflare (100 s).
- Raisons : les tunnels existants donnent un modèle connu. Rien n'écoute sur Internet, puisque le tunnel est sortant. Il y a deux verrous, Access puis le jeton de lecture, et aucun logiciel à installer sur le téléphone.
- `CLAUDE.md` est mis à jour : aucune autre exposition sans demande explicite.

### D35 — Client sous Windows et macOS

- Constats de la documentation de Claude Code et de la CI sous Windows et macOS (14/12/2026) :
  - Claude Code lance les hooks avec Git Bash s'il est installé, sinon avec PowerShell. PowerShell refuse `"C:\…\projview.exe" hook`, et Git Bash retire les `\` hors guillemets.
  - Le renommage seul ne garantissait pas, sous Windows, qu'un seul processus réclame un événement de la file : un essai de la CI l'a montré.
  - `git grep -E '\b…'` ne trouve rien sous macOS, dont l'ERE ne connaît pas `\b`.
  - Les systèmes de fichiers de macOS et de Windows ignorent la casse.
  - `/var` est un lien vers `/private/var` sous macOS, et Windows a des noms courts 8.3.
- Décisions :
  - Sous Windows, les hooks sont écrits en forme exécutable (`"command": "C:/…/projview.exe", "args": ["hook"]`), sans shell. La barre d'état, qui n'accepte pas `args`, est `"C:/…/projview.exe" statusline`, précédée de `&` si Git Bash est absent. Une barre enveloppée est lancée avec le même shell que Claude Code.
  - La file réclame un événement par un témoin créé en exclusif (`O_EXCL`), avant le renommage.
  - Les fins de ligne CRLF de `settings.json` sont gardées. La lettre de lecteur passe en majuscule, au client et à l'ingestion. Les worktrees sont comparés par fichier, et non par texte.
  - Le droit 600 du fichier `env` n'est pas vérifié sous Windows, où les droits passent par les ACL.
- Distribution : sur un tag `v*`, la CI publie une release GitHub avec les 6 binaires et `SHA256SUMS`. Les tests du client tournent sous Linux, Windows et macOS.

## 2026-12-14 — Phase 6

### D36 — Répondre aux demandes d'autorisation depuis projview

- Contexte : une session qui attend une autorisation apparaît déjà « en attente » dans projview, et une alerte Discord part. Kylian veut pouvoir répondre depuis le téléphone, y compris par le tunnel (D34). La fonction donne au tableau de bord le pouvoir d'autoriser une commande sur la machine.
- Essai du 14/12/2026 (Claude Code 2.1.346, `tmux`, `--permission-mode default`), avec un hook `PermissionRequest` `command` synchrone qui attend :
  - la boîte de dialogue normale s'affiche **pendant** que le hook attend : rien n'est retardé quand on ne répond pas dans projview ;
  - une réponse `allow` du hook ferme la boîte (« Allowed by PermissionRequest hook ») ; un `deny` avec message aussi, et Claude reçoit le message ;
  - une réponse donnée dans la boîte tue le processus du hook ; une sortie tardive est sans effet. Le premier qui répond l'emporte ;
  - en mode `auto` (réglage par défaut de Kylian), le classifieur décide et aucune demande n'arrive : la fonction ne sert qu'aux demandes réellement posées ;
  - entrée du hook : `tool_name`, `tool_input`, `permission_suggestions`, `permission_mode`, `session_id`, `cwd`, `transcript_path`, `prompt_id`…
  - d'après la documentation, un hook `async` ne peut pas décider : il faut un hook synchrone, distinct du hook d'envoi.
- Correction du plan (D6, phase 6) : hook **`command`** et non `http`. Un hook HTTP lirait le jeton dans une variable d'environnement, alors que le jeton est dans `~/.config/projview/env`. La commande réutilise la configuration, le masquage et les exclusions.
- Décision :
  - `projview permission` (hook `PermissionRequest`, `timeout` 660 s) envoie la demande masquée à `POST /api/permissions` (2 s au plus). Le serveur répond `disabled` si le projet n'a pas la fonction : la commande sort aussitôt, sans rien écrire. Sinon elle attend la réponse par `GET /api/permissions/{id}/wait` (tranches de 25 s), 10 min au plus. `allow` ou `deny` (message « Refusé depuis projview. ») sont écrits sur la sortie ; sans réponse, en cas d'erreur ou de panne du serveur, elle sort en code 0 sans rien écrire et la boîte normale reste seule.
  - Deux interrupteurs, coupés par défaut : `PROJVIEW_PERMISSIONS=1` sur la machine (et le hook, ajouté par `projview install --permissions`), et l'option « Autorisations depuis projview » du projet (`projects.remote_permissions`, migration 0008).
  - Le serveur garde les demandes (`permission_requests`) : `pending`, `allowed`, `denied`, `expired`, `answered_elsewhere`. Une seule demande en attente par session ; elle expire au délai ; elle se clôt `answered_elsewhere` dès que la session reçoit `PostToolUse`, `PostToolUseFailure`, `PermissionDenied`, `Stop`, `StopFailure`, `UserPromptSubmit` ou `SessionEnd`. Une demande close ne peut plus recevoir de réponse (409).
  - L'interface répond par `PUT /api/permissions/{id}` (cookie, `X-Projview`, `Origin`, comme D29), après une confirmation en deux temps. L'origine (`lan` ou `tunnel`) est notée en base et dans le journal du serveur.
  - L'alerte Discord d'une demande ouverte dans projview invite à y répondre, avec le lien de la session.
  - Jamais d'« autoriser toujours » : `updatedPermissions` n'est pas envoyé, et une règle `deny` de Claude Code l'emporte toujours.
- Raisons : l'essai montre que l'attente ne coûte rien quand on répond dans le terminal ou l'appli. La commande garde les règles du client (masquage, exclusions, `PROJVIEW_DISABLE`). Les deux interrupteurs et la confirmation limitent le risque principal : quiconque passe Access et le jeton de lecture peut autoriser une commande sur un projet activé.
- `CLAUDE.md` : `projview permission` rejoint les exceptions de la règle des commandes appelées par Claude Code.
- Vérifié avec Kylian le 15/12/2026 : une session Remote Control pilotée depuis l'appli affiche aussi sa demande pendant l'attente du hook, et la réponse donnée dans l'appli l'emporte.

## 2026-12-15 — Suites de la phase 6

### D37 — Surveiller le format des transcriptions

- Contexte : la consommation, le contexte et les compactions viennent de la lecture des transcriptions de Claude Code (D20), dont le format n'est pas documenté. Une mise à jour peut le changer sans prévenir, et projview afficherait alors des chiffres faux ou figés sans que personne ne s'en aperçoive. C'est un risque du plan (§ 6), que Kylian a voulu couvrir le 15/12/2026.
- Décision :
  - le client compte, à chaque lecture, les lignes de type `assistant` ou `compact_boundary` qu'il ne comprend pas (JSON qui ne se décode plus, `message.id`, `usage` ou `compactMetadata` absents). Une ligne d'un autre type dont le texte contient le marqueur n'est pas comptée. Quand le compteur n'est pas nul, il envoie `projview:transcript-health` (version de Claude Code, lignes lues, lignes non lues : des chiffres seulement) ;
  - le serveur cumule ces signalements par version (`transcript_health`, migration 0009) et envoie une alerte Discord à la première occurrence de chaque version ;
  - si plus rien n'est lu, la version n'est même plus connue. Le serveur alerte donc aussi, une fois par session, quand une session reçoit 3 fins de tour (`Stop`) sans aucune consommation depuis, la première depuis plus de 30 min.
- Vérifications du 15/12/2026 : sur les 44 transcriptions de la VM .27, 4 536 lignes lues et aucune ligne non comprise. Sur la base de production, aucune session n'a plus d'une fin de tour après sa dernière consommation : le seuil de 3 ne donne pas de fausse alerte.
- Raisons : coût nul en temps normal (aucun envoi tant que tout est lu), alerte dès la première session après une mise à jour, aucun texte de conversation transmis.

### D38 — Statistiques : résumés durables des événements

- Contexte : Kylian veut des statistiques dans le temps (phase 7). Le coût et les tokens sont gardés sans limite dans `usage`, mais les événements (prompts, outils, changements d'état) sont purgés à 30 jours (D23) : sans résumé, les statistiques d'un mois disparaîtraient le mois suivant.
- Décision :
  - migration 0010 : `state_spans` (une ligne par état terminé : `working`, `waiting` et son motif, `limited`, `error`, avec début et durée) et `daily_counts` (compteurs par jour et par session : prompts, appels et échecs d'outil, interruptions, demandes d'autorisation, limites, reprises, erreurs d'API). Les deux sont remplies à l'ingestion, dans la transaction de l'événement, et ne sont jamais purgées. La migration les remplit en rejouant les événements encore en base (depuis le 11/12/2026), avec la même machine d'états ;
  - `sessions.span_start` garde le début de l'état courant (`state_at` change à chaque événement) ;
  - bornes : un travail sans événement depuis plus de 30 min s'arrête au dernier événement (session plantée ou abandonnée) ; une attente ou une erreur de plus de 12 h, une pause de plus de 8 jours ne sont pas comptées ; l'état inactif n'est pas compté ;
  - « Claude t'a attendu » compte les autorisations, les questions et les formulaires, pas l'attente d'une nouvelle consigne (`idle`), qui est ton temps libre ;
  - les tables portent la session, pas le projet : un rattachement ultérieur de la session à un projet est suivi sans reprise ;
  - jours et heures dans le fuseau `PROJVIEW_TZ` (`Europe/Paris` par défaut, base des fuseaux embarquée dans le binaire). Les compteurs sont datés à l'ingestion dans ce fuseau ;
  - `GET /api/stats?from=&to=&project=&machine=` (lecture) calcule tout à la demande : 8 ms sur la base de production. Regroupement par jour jusqu'à 92 jours, puis par semaine (du lundi). Écart avec la période précédente de même durée quand la période est explicite ;
  - couleurs des projets fixes quel que soit le filtre : les quatre projets les plus coûteux depuis le début reçoivent les couleurs 1 à 4 dans l'ordre de leur identifiant, les autres la couleur « autres ».
- Vérifications du 15/12/2026, sur une copie de la base de production : migration en 0,2 s ; coût sur 7 jours, 30 jours et depuis le début identique au centime aux requêtes SQL directes et à la somme des sessions (178,30 $) ; 89 prompts, comme dans les événements.
- Limites : les sessions importées (antérieures au 11/12/2026) n'ont que leur coût ; prompts, temps et outils sont comptés depuis le début du suivi en direct, ce que la page indique.
- Raisons : deux petites tables suffisent (quelques lignes par session et par jour), les agrégats restent exacts après la purge, et le calcul à la demande évite toute table de cumul à tenir à jour.

### D39 — Historique et recherche en texte intégral

- Contexte : Kylian veut retrouver une session passée par ce qu'il y a demandé ou fait (phase 8). Les événements, qui portent les prompts et les commandes, sont purgés à 30 jours (D23).
- Décision :
  - migration 0011 : `history_items` (session, date, type, texte, nombre d'occurrences) et son index FTS5 `history_fts` (`unicode61 remove_diacritics 2` : casse et accents indifférents), tenu à jour par des déclencheurs. Une ligne par texte distinct et par session : une commande relancée dix fois n'apparaît qu'une fois, avec son compteur et sa dernière date ;
  - types gardés : `prompt` (2 000 caractères), `command` (commandes Bash, 500 caractères), `file` (fichiers modifiés par Edit, MultiEdit, Write, NotebookEdit, relatifs au dossier de la session ; les lectures sont exclues, elles noieraient les résultats), `title` (titre des sessions importées), `task` (sujets des tâches de l'agent) ;
  - remplie à l'ingestion, dans la transaction de l'événement, à partir du contenu déjà réduit et masqué : rien de nouveau ne part des machines. La migration reprend les événements encore en base (depuis le 11/12/2026), la table `tasks` et les titres des sessions ;
  - la purge des événements ne touche pas l'historique ; `PROJVIEW_HISTORY_RETENTION_DAYS` le borne (`0`, sans limite, par défaut) ;
  - `GET /api/history?q=&kind=&project=&machine=&from=&to=&before=` (lecture). Sans `q` : le journal des sessions, de la plus récente à la plus ancienne. Avec `q` : les sessions trouvées, triées par leur dernier passage trouvé, avec trois extraits au plus (prompts, puis titres, fichiers, tâches, enfin commandes) et le nombre de passages. Pagination par curseur (`date|session`) ;
  - la syntaxe FTS est neutralisée : chaque mot devient un préfixe entre guillemets (`"deploy"*`), tous les mots sont exigés, la ponctuation sépare les mots. Une recherche avec guillemets, tirets ou `NEAR(` ne peut pas échouer ;
  - les passages trouvés sont délimités par les caractères de contrôle 0x02 et 0x03, jamais par du HTML : l'interface les met en gras sans interpréter le texte.
- Sessions importées : leur titre est indexé ; c'est le titre donné par Claude Code ou, à défaut, le premier prompt (voir l'import des sessions passées). Leurs autres prompts et leurs commandes ne sont pas envoyés à l'import.
- Vérifications du 16/12/2026, sur une copie de la base de production : migration en 0,4 s, 1 484 éléments (1 332 commandes, 94 prompts, 53 fichiers, 5 titres). Recherches en 1 à 2 ms : « deployer » trouve « Déployer », « stats.js » le fichier `web/src/lib/stats.js`, « docker compose pull » la session des déploiements.
- Incident du 16/12/2026 au premier déploiement : la reprise de la migration 11 a échoué en production avec `disk I/O error (6410)`, soit `SQLITE_IOERR_GETTEMPPATH`. Le conteneur est en lecture seule (`read_only: true`) et SQLite n'y trouve aucun dossier temporaire pour son tri. La migration est transactionnelle : la base est restée au schéma 10. Le serveur a redémarré en boucle environ 3 min, puis l'image précédente (`sha-07beeef`) a été remise ; les clients ont renvoyé leur file d'attente. Correction : la base est ouverte avec `temp_store(MEMORY)`. Les essais locaux ne pouvaient pas le voir (`/tmp` y est accessible). Désormais, une migration qui reprend des données est d'abord essayée sur la VM 104, dans un conteneur jetable en lecture seule, sur une copie de la base.
- Raisons : FTS5 est déjà dans le pilote SQLite, l'index reste petit (le texte est borné et dédoublonné), et le masquage fait à l'ingestion vaut aussi pour l'historique.

### D40 — PIN pour autoriser depuis l'interface, connexion révocable

- Date : 16/12/2026 (revue du 16/12/2026, `docs/revue-2026-12-16.md`, C2). Complète D36 et D16.
- Contexte : le jeton de lecture suffisait pour autoriser une commande depuis projview. Le cookie de connexion valait 90 jours, était le même pour tous les navigateurs et « Déconnexion » ne le révoquait pas. Sur le réseau local (port 8090), Cloudflare Access n'est pas devant.
- Décision :
  - un PIN de 6 chiffres est exigé pour autoriser depuis l'interface. Refuser n'en demande pas ;
  - le serveur ne garde que l'empreinte du PIN : PBKDF2-SHA256 de la bibliothèque standard, 600 000 tours, sel aléatoire, au format `pbkdf2-sha256$tours$sel$empreinte`. Elle est produite par `projview-server pin-hash`, rangée dans Vault (`secret/projview/server`, clé `permission_pin_hash`) puis dans le `.env` du serveur (`PROJVIEW_PERMISSION_PIN_HASH`, entre apostrophes) ;
  - sans empreinte configurée, le serveur refuse toute autorisation depuis l'interface ;
  - après 5 erreurs d'affilée, les autorisations sont bloquées 15 min et une alerte part sur Discord. Un succès remet le compteur à zéro. Le compteur est en mémoire : un redémarrage du serveur le remet à zéro ;
  - le PIN voyage dans le corps de `PUT /api/permissions/{id}`, jamais dans une URL ni dans un journal ;
  - connexion révocable : chaque connexion reçoit un identifiant aléatoire gardé dans la table `ui_sessions` (migration 0013). Le cookie porte cet identifiant et sa signature HMAC par le jeton de lecture. « Déconnexion » supprime la ligne. Changer le jeton de lecture invalide toujours tous les cookies. Une connexion sans visite depuis 90 jours est purgée ;
  - l'ancien cookie fixe n'est plus accepté : il faut se reconnecter une fois sur chaque appareil.
- Raisons : autoriser une commande est la seule action de l'interface qui agit sur une machine. Un PIN de 6 chiffres se retrouve vite à partir de son empreinte, donc l'empreinte reste un secret et c'est le blocage, en ligne, qui protège vraiment. Une notification push ne pourra pas demander le PIN : elle ouvrira la page de la demande.

### D41 — Suivi de Codex CLI

- Date : 17/12/2026. Complète D36 et D40.
- Contexte : Kylian utilise Codex CLI sur la VM .27 à côté de Claude Code et veut les mêmes fonctions dans projview : sessions, activité, tokens, alertes Discord, autorisations depuis le téléphone avec le PIN, 10 min d'attente. Codex a écrit l'intégration (branche `codex/projview-mobile`, `f63ea40` et `d06964d`) ; la session principale l'a relue et fusionnée.
- Décision :
  - Codex appelle `projview codex-hook` par ses hooks (`$CODEX_HOME/hooks.json`, Linux seulement). `projview install --codex [--permissions]` fusionne les groupes projview sans toucher aux autres, avec sauvegarde horodatée ; Codex exige ensuite de les approuver dans `/hooks`, et à nouveau après chaque changement ;
  - le hook est asynchrone et sort toujours avec le code 0, comme `projview hook`. Avec `--permissions`, le groupe `PermissionRequest` est synchrone et attend jusqu'à 600 s, comme `projview permission` (D36) ; sans décision, Codex reprend son circuit normal ;
  - l'adaptateur ne garde que le nécessaire : prompt, commande Bash, transitions, modèle. Les entrées des autres outils, les résultats d'outils et le chemin de la trace ne partent pas. Masquage, dossiers exclus, file d'attente et `PROJVIEW_DISABLE` sont ceux du client ;
  - sessions identifiées par le préfixe `codex-` (pas de colonne en base pour l'instant). `Interrupt` vaut `Stop` ; un `SessionStart` tardif ne remet pas en attente une session déjà au travail ;
  - tokens lus dans `$CODEX_HOME/sessions/**/rollout-*-<id>.jsonl` (fichier régulier, sans lien symbolique), dédoublonnés par le cumul de la session. Le contexte est rapporté à la fenêtre donnée par Codex. Pas de tarif : le coût est « non renseigné » et n'entre pas dans les totaux ;
  - autorisations à distance pour les seules commandes Bash affichables en entier et inchangées par le masquage ; patchs, MCP et commandes masquées restent locaux. Le PIN (D40) et les deux interrupteurs (machine, projet) sont partagés avec Claude Code ;
  - ces autorisations sont réservées aux terminaux lancés par `projview codex` (`codex --no-daemon` avec `PROJVIEW_CODEX_TERMINAL=1`). Les fils du serveur Codex partagé (app ChatGPT, `codex` seul, `codex exec`) sont suivis mais leurs demandes vont directement à Codex.
- Raisons : un seul tableau de bord et un seul téléphone pour les deux assistants. `hooks.json` vaut pour tous les fils de l'utilisateur : sans la restriction, une demande d'un fil ouvert dans l'app ChatGPT attendrait 10 min dans projview avant d'y être proposée, et `codex exec` resterait bloqué (choix de Kylian, 17/12/2026).
- Complément du 17/12/2026 : contrairement à Claude Code, Codex n'est pas bloqué pendant une demande d'autorisation. Il livre le `PreToolUse` de la commande demandée en même temps que la `PermissionRequest`, parfois juste après, et continue d'exécuter d'autres commandes pendant l'attente. Lors du second essai, la session est donc repassée « Travaille » à la milliseconde : pas de carte, pas d'alerte Discord. Ensuite, le `PostToolUse` d'un `test -d` lancé en parallèle a clos la demande au bout de 4 min 40 s. Pour les seules sessions `codex-` :
  - le `PreToolUse` de la commande en attente ne fait pas sortir la session de l'attente ;
  - tant qu'une demande attend dans projview, les `PreToolUse`, `PostToolUse` et `PostToolUseFailure` d'une autre commande non plus ;
  - seule la fin de la commande demandée (même `tool_input`) clôt la demande ; `Stop`, `UserPromptSubmit`, `SessionEnd` et `PermissionDenied` la closent toujours.
- Complément du 17/12/2026 (phase 9 ter) : la restriction aux terminaux `projview codex` reste le réglage par défaut. Avec `PROJVIEW_CODEX_SHARED=1` dans `~/.config/projview/env`, le client transmet aussi la demande d'un fil du serveur partagé, mais seulement s'il trouve dans la trace locale du fil la preuve d'un tour interactif :
  - en-tête du fil (`session_meta`) de source `cli` ou `vscode`, hors sous-agent ;
  - tour racine du `turn_id` de la demande, déclenché par `composer`, `remote_ios`, ou `user` pour un fil terminal ; tout autre déclencheur (`exec`, automatisation, création par un agent, revue) laisse la décision à Codex ;
  - dernier `turn_context` du tour avec `approvals_reviewer: "user"`. Le hook passe avant la revue automatique de Codex : sans cette condition, chaque demande qu'elle règle en quelques secondes attendrait le téléphone jusqu'à 10 min (16 demandes en 14 min dans un fil Desktop du 17/12) ;
  - lecture bornée (en-tête de 256 Kio, 4 derniers Mio) et locale, rien n'est envoyé ; trace absente, exclue, incomplète ou inconnue : décision à Codex.

  Raisons : Kylian veut répondre depuis projview quel que soit l'appareil du fil, sans freiner `codex exec` ni la revue automatique. Le déclencheur est déclaratif : il choisit seulement où la question est posée, le PIN reste exigé pour autoriser. Seuls les déclencheurs observés sont acceptés ; `remote_web` et `remote_desktop` attendent d'être vus.
- Complément du 17/12/2026 (recette de la phase 9 ter) :
  - Codex CLI 0.178.0 fait passer le `codex` d'un terminal classique par le démon partagé. Sa trace porte alors `source: vscode` et non `cli`. Le déclencheur `user` est donc admis pour les deux sources. Les autres conditions sont inchangées : tour racine, dernier contexte en revue `user`, `exec` refusé, y compris pour `codex exec resume`.
  - Une demande dont le dernier contexte désigne explicitement un autre approbateur (`auto_review`) n'est pas transmise au serveur. Le hook sort avec le code 0 sans rien décider. La session ne passe pas « en attente » et aucune alerte Discord ne part. Cela vaut avec ou sans l'option. Si le contexte ou le champ manque, ou si la trace est illisible, l'événement est envoyé comme avant : une alerte de trop vaut mieux qu'une demande manquée.

## 2026-12-17 — Orientation mobile

### D42 — iPhone : PWA principale et application compagnon native gratuite

- Contexte : Kylian veut l'expérience iPhone la plus complète possible, entièrement gratuite. Il ne veut ni abonnement Apple Developer, ni App Store, ni application tierce (AltStore, Home Assistant…). L'orientation a été arrêtée avec Codex le 17/12/2026. La décision de ne jamais recourir à un compte Apple payant est définitive.
- Décision :
  - **PWA (phase 10)** : l'application principale pour consulter et administrer projview.
    - Installée sur l'écran d'accueil, en plein écran, avec son icône.
    - Notifications Web Push, application fermée et iPhone verrouillé. Web Push ne demande pas de compte développeur Apple.
    - Badge du nombre d'actions en attente, ouverture directe de la session ou de la demande, PIN maintenu (D40).
    - Réglages par appareil et par type d'événement. Claude Code et Codex sont traités de la même façon.
    - Pas de doublons, et rien de sensible sur l'écran verrouillé.
  - **Application compagnon native (phase 11)** : Swift et SwiftUI, avec une extension WidgetKit qui porte aussi les Live Activities.
    - Elle est installée depuis Xcode sur le MacBook avec le compte Apple gratuit (Personal Team) et ne reproduit pas l'interface web.
    - Elle lit une API de résumé, en lecture seule, avec un secret propre à l'appareil, révocable et gardé dans le trousseau.
    - Live Activities lancées et mises à jour localement seulement.
  - Serveur Go, SQLite et interface Svelte inchangés dans leur principe. Aucune protection affaiblie, et Cloudflare Access reste devant tout (D34).
- Vérifié dans la documentation officielle le 17/12/2026 :
  - Web Push (WebKit) :
    - iOS 16.4 ou plus, application ajoutée à l'écran d'accueil, permission demandée après un geste de l'utilisateur ;
    - API Badging disponible, y compris pendant le traitement d'un push ;
    - aucun push silencieux : un push sans notification affichée fait révoquer l'abonnement ;
    - serveurs `*.push.apple.com` ; Declarative Web Push à partir d'iOS 18.4 (`app_badge`, `navigate`).
  - Compte gratuit (Apple) :
    - profils valables 7 jours ;
    - 3 applications par appareil ;
    - 10 identifiants d'application et 3 appareils par 7 jours ;
    - capacités disponibles : App Groups, partage du trousseau et modes d'arrière-plan ;
    - capacités indisponibles : notifications push, notifications urgentes et domaines associés.
  - WidgetKit : 40 à 70 actualisations par jour (toutes les 15 à 60 min). Les actualisations ne comptent pas quand l'application est au premier plan ou qu'un bouton du widget lance une App Intent. Les dates et chronomètres avancent sans actualisation, et les requêtes réseau passent par une `URLSession` en arrière-plan.
  - ActivityKit :
    - lancement en principe au premier plan, ou par une App Intent ;
    - 8 h d'activité, puis 4 h sur l'écran verrouillé ;
    - données limitées à 4 Ko, `staleDate` ;
    - pas de réseau dans l'activité ;
    - mise à jour à distance seulement par APNs, donc impossible avec un compte gratuit.
  - `devicectl` : installation par `device install app`, appareil déverrouillé exigé. L'association sans fil demande iOS 27 ou plus, sinon une première association par câble.
  - Cloudflare Access : un client hors navigateur passe avec un jeton de service (`CF-Access-Client-Id`, `CF-Access-Client-Secret`) et une politique « Service Auth ».
- Incohérences relevées et traitées dans le plan :
  - le badge ne peut pas baisser en arrière-plan sans notification affichée. Il se corrige à la notification suivante ou à l'ouverture ;
  - les Live Activities ne sont pas en temps réel quand l'application est suspendue ;
  - un widget ou une activité ouvre l'application native, pas la PWA, puisqu'il n'y a pas de liens universels ;
  - le renouvellement automatique bute sur un iPhone verrouillé ;
  - l'authentification de l'application native derrière Access reste à choisir en 11.1 avec Kylian ;
  - la session Access de 24 h dans la PWA reste à vérifier, et elle n'est pas allongée sans accord.
- Raisons : le Web Push gratuit couvre les alertes distantes, ce qu'une application native gratuite ne peut pas faire sans APNs. L'application native apporte ce que le web n'a pas (widgets, Live Activities, Dynamic Island) sans dupliquer l'interface. Si sa signature expire, la PWA ne perd rien.

### D43 — Web Push maison, résumé quotidien et rattachement des commits (17/12/2026)

- Contexte : phase 10 (D42). Il faut des notifications sur l'iPhone sans compte Apple payant, sans nouvelle dépendance Go et sans rien de sensible sur l'écran verrouillé.
- Choix :
  - Web Push écrit avec la seule bibliothèque standard de Go : chiffrement RFC 8291 (aes128gcm), signature VAPID RFC 8292 (ES256), vérifié avec les vecteurs de test de la RFC. Clé dans Vault (`vapid_private_key`). Sujet VAPID = `PROJVIEW_PUBLIC_URL`, pour ne publier aucune adresse e-mail.
  - Envoi seulement vers les services de push connus (Apple, Google, Mozilla, Microsoft), en https, pour éviter que le serveur appelle d'autres adresses.
  - Charge au format déclaratif de WebKit (`web_push: 8030`, `navigate`, `app_badge`), lue aussi par le service worker, qui affiche la notification avec `tag` = session. iOS affiche la notification du service worker quand il en montre une, sinon la notification déclarative.
  - Contenu limité au nom du projet, à l'outil (Claude Code ou Codex) et au type d'attente, ou à un texte neutre si l'appareil le choisit. Jamais de commande, de prompt ni de chemin. Le PIN reste demandé à l'ouverture (D40).
  - Une seule notification par épisode et par appareil (table `push_deliveries`). Réglages par appareil : types, heures de silence (fuseau `PROJVIEW_TZ`), texte neutre. Par défaut, les attentes seulement : demande d'autorisation, attente, limite, reprise et erreur, sans fin de tour ni contexte.
  - Badge = actions en attente, recalculé à chaque push et à l'ouverture. Il ne peut pas baisser en arrière-plan, faute de push silencieux sur iOS.
  - Un commit est rattaché à une session s'il a été fait sur la même machine, dans la racine connue la plus longue (ce qui sépare les worktrees), entre une minute avant le début de la session et deux minutes après son dernier événement. En cas de doute, la session la plus récente l'emporte. Pour les commits déjà en base, seulement quand une seule session convient.
  - Résumé quotidien à `PROJVIEW_DIGEST_AT`. Il part une seule fois par jour (table `digests`) et rattrape l'envoi au démarrage jusqu'à midi. Rien n'est envoyé un jour sans activité.
  - Migrations 0014 (push), 0015 (commits) et 0016 (résumés), une par lot au lieu d'une seule 0014.
- Raisons : aucune dépendance ni service tiers en plus des services de push eux-mêmes, et Discord garde son rôle. La partie déclarative suffit à iOS ; le service worker couvre les navigateurs de bureau et le remplacement des notifications d'une même session.

### D44 — Authentification et conclusions de l'étude iOS (18/12/2026)

- Contexte : étude 11.1 (D42) sur l'iPhone Duo, avec le compte Apple gratuit. La connexion Access faite dans le navigateur intégré (`ASWebAuthenticationSession`) reste dans Safari : l'app ne reçoit pas `CF_Authorization` et retombe en 302. Ni le widget ni les réveils en arrière-plan ne peuvent donc s'en servir.
- Choix :
  - Lecture du résumé par le réseau local d'abord, avec un délai court, puis par le tunnel avec un jeton de service Cloudflare Access en déplacement. Une application Access propre au chemin du résumé, avec une politique « Service Auth ». Le jeton est créé par Kylian avec une durée de validité et rangé dans le trousseau partagé de l'iPhone. Le secret projview du résumé reste exigé en plus.
  - L'îlot compact de la Dynamic Island n'affiche aucun texte : c'est une capsule verticale étroite sur les deux écrans de l'iPhone Duo.
  - La `staleDate` d'une Live Activity n'est jamais dans le passé au lancement, et la vue signale elle-même une donnée de plus de 15 min.
  - Un toucher sur un widget ou sur l'activité ouvre une page de session native. « Ouvrir dans projview » mène à Safari, pas à la PWA.
- Raisons : c'est la seule méthode qui marche en 4G depuis le widget et en arrière-plan, sans modifier le serveur ni affaiblir Access. Le réseau local évite de dépendre du tunnel à la maison. Les choix d'affichage viennent des essais sur l'appareil : texte tronqué, activité invisible avec une échéance passée.
- Mise en place (22/12/2026) : créés par la session principale, à la demande explicite de Kylian. Application Access « projview résumé mobile », limitée à `projview.lumero.fr/api/mobile/summary`, avec une seule règle « Service Auth » pour le jeton `projview-iphone`, valable un an (22/12/2027). L'application Access de projview n'a pas changé.

### D45 — Widgets iOS et résumé mobile (21/12/2026)

- Contexte : partie iOS de la 11.2, faite par Codex sur le MacBook (`codex/phase-11-2`). Les widgets doivent lire projview eux-mêmes, en réseau local puis par le tunnel (D44). La relecture a relevé des écarts entre le contrat Swift (`ios/Shared/Summary.swift`) et le serveur.
- Choix :
  - Jeton mobile dédié, `PROJVIEW_MOBILE_TOKEN` (Vault : `mobile_token`). `GET /api/mobile/summary` accepte seulement `Authorization: Bearer` avec ce jeton : ni le cookie de l'interface ni le jeton de lecture. Le jeton mobile ne vaut pour aucune autre route. Sans lui, la route répond 404.
  - Contrat du résumé :
    - `tokens` est la somme entrée + sortie + cache écrit, sans les lectures du cache (choix de Kylian du 22/12/2026 : elles faisaient 97 % du total d'une longue session) ;
    - `waiting` est calculé comme le badge (attente, erreur, limite sans reprise prévue ou avec reprise annulée) ;
    - `resume_at` n'est envoyé que pour une reprise prévue et non annulée (D32), et le nouveau champ `limited_until` donne la fin de la limite ;
    - `waiting_kind` est transmis tel quel (`permission`, `input`, `elicitation`, `idle`) ;
    - `project` n'est jamais vide (nom du projet, sinon nom du dossier, 40 caractères au plus), et le nouveau champ `branch` n'est envoyé que pour un worktree ;
    - dates en UTC, RFC 3339 sans fractions de seconde ;
    - au plus 8 sessions et moins de 4 096 octets ;
    - rien de sensible : ni dossier complet, ni prompt, ni commande, ni machine.
  - Exemple partagé `tests/fixtures/mobile-summary.json`, produit par les tests du serveur et décodé par ceux de l'app.
  - Exception ATS limitée à l'adresse `192.168.1.21` au lieu de `NSAllowsLocalNetworking`, qui avait été validé pendant l'étude. D'après la documentation d'Apple relevée par la session du MacBook, `NSExceptionDomains` accepte une adresse IP depuis iOS 17. Confirmé par l'essai réel du 22/12/2026 : elle fonctionne sur l'iPhone, sans repli vers `NSAllowsLocalNetworking`.
  - Les widgets affichent un chronomètre seulement pour une session en cours depuis moins de 24 h, sinon l'heure ou la date du dernier événement (22/12/2026).
  - Côté app : pas de redirection suivie, pas de bascule vers le tunnel sur 401, 403 ou 404 (404 : jeton mobile non configuré), aucun secret dans le journal.
  - Risque connu, tranché par D46 : l'app essaie d'abord `http://192.168.1.21` et y envoie le jeton mobile en clair, même sur un autre Wi-Fi qui utilise la même plage d'adresses. Portée limitée au résumé, jeton révocable. Pistes : réseau local seulement sur le Wi-Fi de la maison, ou HTTPS sur le réseau local.
- Raisons : le jeton de lecture ouvre toute l'API, prompts compris. Un jeton limité au résumé se révoque seul si l'iPhone est perdu. Le chiffre du widget doit égaler celui des notifications. Le `.iso8601` de Swift refuse les fractions de seconde.

### D46 — HTTPS local avec clé épinglée pour l'app iOS (22/12/2026)

- Contexte : l'app et les widgets essaient d'abord le réseau local, en HTTP, et y envoyaient le jeton mobile en clair (D45). Sur un autre Wi-Fi aux mêmes adresses, un appareil pouvait le recevoir.
- Choix :
  - Un second port, 8443, en HTTPS (TLS 1.3), ouvert seulement avec `PROJVIEW_MOBILE_TLS_KEY`. Il ne sert que `GET /api/mobile/summary`, avec le même jeton mobile. Le port 8090 ne change pas, et le tunnel ne passe pas par 8443.
  - Certificat auto-signé, refait à chaque démarrage. L'app compare l'empreinte SHA-256 de la clé publique (format SubjectPublicKeyInfo, en base64) à celle inscrite dans son code, et refuse toute autre clé avant d'envoyer la requête. Elle passe alors par le tunnel.
  - Empreinte en service depuis le 22/12/2026 : `XhxT7vM86BQYjB49mba4+xA4b722EFtKrk+h/NYV7tc=`. Elle est publique et peut être dans le dépôt. La clé privée est dans Vault (`mobile_tls_key`) et dans le `.env`.
  - Une fois la nouvelle app installée, le jeton mobile est changé.
- Raisons : ni nom de domaine, ni autorité de certification, ni service tiers, et rien à renouveler. Limiter l'essai local au Wi-Fi de la maison demanderait de lire le nom du réseau (autorisation et localisation sur iOS), et un nom de Wi-Fi s'imite.
- Limite : changer la clé oblige à réinstaller l'app avec la nouvelle empreinte.
- Complément du 22/12/2026 : l'exception ATS sur l'IP locale (D45) est retirée, inutile avec la clé épinglée d'après l'essai sur le simulateur. À confirmer sur l'iPhone.

### D47 — Codex complet (22/12/2026, complète D41)

- Contexte : phase 12. Codex est suivi depuis le 17/12, mais sans coût, quotas, fichiers modifiés ni pause après une limite, et ses patchs ne pouvaient pas être autorisés à distance.
- Choix :
  - Coût au tarif public d'OpenAI, présenté comme un équivalent API. Un modèle sans tarif public reste sans coût. Le résumé mobile n'envoie toujours pas de coût pour Codex (D45).
  - Un patch est autorisable avec le PIN s'il est affichable en entier : 8 Kio au plus, sans secret reconnu ni dossier exclu. Il est relié à sa fin par une empreinte SHA-256, et son contenu est effacé à la clôture de la demande.
  - Limite d'usage détectée par le hook `PostModelRequest`, car Codex n'envoie pas de `Stop` dans ce cas. L'heure de reprise vient du message d'erreur.
  - Reprise par `codex queue --resume`, désactivée par défaut (`PROJVIEW_CODEX_AUTORESUME=1`).
  - Les demandes MCP restent dans Codex.
- Raisons : même suivi pour les deux agents, sans jamais autoriser à distance ce que Kylian ne voit pas en entier. Aucune vraie limite n'a encore été observée, d'où la reprise désactivée.

### D48 — Notifications lues partagées (22/12/2026)

- Contexte : phase 12, nouvel accueil (`docs/phase-10-accueil.md`), consulté depuis plusieurs appareils.
- Choix :
  - Une ligne par conversation, enregistrée quand Discord ou au moins un appareil a reçu l'alerte. Un même épisode ne compte qu'une fois.
  - L'état lu ou non lu est partagé entre les appareils.
  - Lire une notification ne répond à aucune demande et ne change pas le badge.
  - Une page laissée ouverte sans activité ne marque rien comme lu.
- Raisons : ne pas relire la même alerte sur chaque appareil, sans masquer une demande encore ouverte.

### D49 — Liens vers Claude et ChatGPT (22/12/2026)

- Contexte : phase 13. La page Session ne permettait pas de rejoindre la conversation d'origine.
- Choix :
  - L'identifiant Remote Control est lu par le client dans `~/.claude/sessions/<pid>.json` (`bridgeSessionId`), un format non documenté. En cas de doute, pas de lien et aucune erreur.
  - Seul l'identifiant circule, validé par le client, le serveur et l'interface. L'adresse est construite à l'affichage.
  - Le fragment `#no_universal_links` garde le lien Claude dans le navigateur. Sans lui, iOS ouvre l'app.
  - Codex : `chatgpt.com/codex/open-app?codex_thread_id=…`, car ChatGPT n'a pas de page web pour lire un fil local.
- Limites : un terminal Claude sans Remote Control n'a pas de bouton. L'iPhone peut se mettre à ouvrir claude.ai dans le navigateur ; un appui long sur le bouton rétablit l'app (`docs/installation.md`).

### D50 — Recopie du journal SQLite hors des envois (23/12/2026)

- Contexte : le 22/12/2026, 7 envois ont échoué après 2 s pendant que la CI de `pfm`, sur la même VM, créait environ 58 000 fichiers. SQLite recopiait son journal WAL dans la base pendant un envoi, sur l'unique connexion.
- Choix : `wal_checkpoint(PASSIVE)` chaque minute sur une connexion dédiée ; `wal_autocheckpoint` porté à 16 000 blocs (environ 64 Mo), comme filet de sécurité ; avertissement au-delà d'une seconde.
- Raison : les envois n'attendent plus cette recopie. Mesuré sur une copie, avec des synchronisations de 2,5 s : 193 échecs sur 230 avant, 0 sur 264 après.
- Écarté : allonger le délai du client (règle du projet) ; `synchronous=OFF`, qui risque d'abîmer la base en cas de coupure.
- Limite : une synchronisation reste possible dans l'envoi qui suit une recopie. Cause en production très probable, mais pas observée directement : à confirmer pendant les prochains jobs « Vérifications » de `pfm`.

### D51 — Renouvellement de l'app iPhone (23/12/2026)

- Contexte : phase 11.4. Avec un compte Apple gratuit, l'app cesse de s'ouvrir après 7 jours. Xcode réutilise le profil en cache tant qu'il est valide, donc recompiler et réinstaller ne repousse pas l'échéance.
- Choix :
  - Un script sur le MacBook (`ios/outils/renouveler.sh`), lancé par `launchd`. À moins de 48 h de l'échéance, il écarte les profils en cache de projview pour en obtenir de neufs, et les remet en cas d'échec.
  - Il n'installe qu'un commit de `main` validé à la main (`valider <commit>`).
  - Rappel local dans l'app 24 h avant l'expiration, et notification macOS en cas d'échec. Pas de rappel envoyé par le serveur (revu le 26/12/2026, D54).
- Raisons : pas d'interruption si le renouvellement a lieu avant l'échéance. Le rappel local ne dépend ni du Mac ni du réseau.
- Limites : le Mac doit être allumé, session ouverte, et l'iPhone joignable et déverrouillé. Obtenir un profil neuf avant l'échéance a été essayé une fois, sans installation. L'installation par le script, la signature lancée par `launchd` et le rappel restent à constater sur l'iPhone.

### D52 — Connexions de lecture séparées (23/12/2026, complète D50)

- Contexte : le 23/12/2026, pendant la CI de `pfm`, une lecture des projets a duré 4,7 s et `/api/health` a répondu 503. Lectures et envois partageaient une seule connexion. Blocage reproduit sur une copie de la base, avec un disque ralenti.
- Choix : une connexion d'écriture unique et 4 connexions de lecture au plus (`query_only`, `temp_store` en mémoire). Les méthodes qui lisent et écrivent ensemble restent sur la première, que teste `/api/health`. `/api/projects` ne lit que le dernier instantané utile.
- Raison : en mode WAL, une lecture ne retient pas les écritures. Mesuré sur une copie, lectures disque ralenties de 20 ms : 17 envois échoués sur 208 avant, 5 à 8 après ; contrôles de santé en échec : 2 avant, 0 après.
- Limite : l'enregistrement d'un envoi lit aussi le disque et peut encore dépasser 2 s. Un cache SQLite de 16 Mo (5 échecs → 1 en essai) était gardé en réserve ; écarté le 31/12/2026, gain non retrouvé : après 4 000 envois, 3,1 lectures disque par envoi au lieu de 4,5, pour environ 35 écritures inchangées.

### D53 — Masquage complété et base remasquée (23/12/2026)

- Contexte : essai du 23/12/2026 avec 33 formats de secrets factices, la plupart restaient lisibles : `sshpass -p`, `docker login -p`, `redis-cli -a`, `vault kv put`, valeurs entre apostrophes ou avec espaces, cookies, jetons de tunnel Cloudflare, mots de passe et PIN écrits dans une phrase.
- Choix :
  - Ces formats sont masqués par le client avant envoi et par le serveur à l'ingestion.
  - La migration 20 repasse le masquage sur tout le texte en base, y compris les colonnes oubliées par la migration 12. Elle écrase l'ancien texte dans le fichier (`secure_delete`) et reconstruit l'index de recherche. Elle est irréversible.
  - Avec les outils ajoutés, les références (`"$VAR"`, `@fichier`, gabarits) restent lisibles.
- Raisons : masquer seulement les nouveaux envois laisserait les anciens secrets en base. Une commande qui ne contient qu'une référence n'expose rien et doit rester autorisable à distance.
- Limites : `net use` n'est pas couvert, ni un mot de passe fait seulement de lettres au milieu d'une phrase. Les copies d'avant la migration (`sauvegardes/` sur la VM 104, sauvegardes PBS) gardent l'ancien texte : un vrai mot de passe tapé dans l'un de ces formats est à changer.

### D54 — Rappel Discord avant l'expiration de l'app iPhone (26/12/2026, complète D51)

- Contexte : le MacBook n'est pas allumé chaque semaine. La tâche `launchd` ne suffit donc pas à renouveler l'app avant son échéance.
- Choix :
  - L'app et ses widgets transmettent leur fin de validité à chaque lecture du résumé (en-tête `X-Projview-App-Expires`). Le serveur la garde (migration 21).
  - Rappel Discord à 48 h, à 24 h et à l'expiration, une fois chacun. Un envoi échoué est repris ; après un arrêt du serveur, seul le rappel le plus récent part.
  - Deux dates à moins d'une heure d'écart sont la même échéance : l'app et ses widgets ont chacun leur profil.
- Raison : le serveur est toujours allumé, et Discord prévient même si l'app n'est plus ouverte.
- Limites : après un renouvellement, la nouvelle date n'est connue qu'à la lecture suivante de l'app ou d'un widget. Pas d'heures de silence : les rappels partent à l'heure de l'échéance.

### D55 — Client d'une machine mobile par le tunnel (31/12/2026, complète D34)

- Contexte : phase 5, client sur le MacBook, utilisé surtout à l'école. Le client envoie le jeton d'écriture en HTTP à `192.168.1.21`. Sur un autre réseau, un appareil inconnu peut avoir cette adresse et recevoir le jeton et les événements (même risque que D46).
- Choix, validé par Kylian :
  - Une machine qui sort de la maison passe toujours par `https://projview.lumero.fr`, même à la maison, avec un jeton de service Access qui lui est propre (`PROJVIEW_ACCESS_CLIENT_ID`, `PROJVIEW_ACCESS_CLIENT_SECRET`).
  - Access n'ouvre à ce jeton que `/api/events/batch`, une route que le site n'utilise pas. Le serveur demande toujours le jeton d'écriture.
  - Avec un jeton Access, le client refuse d'envoyer en clair. Il ne suit plus aucune redirection et n'accepte que la réponse de projview : une page de connexion ou un portail Wi-Fi laisse les événements en file.
- Ce qui change par rapport à D34 : le jeton d'écriture passe par Internet pour ces machines, en HTTPS et derrière Access. Les VM du homelab gardent le réseau local.
- Raisons : protégé sur tous les réseaux, suivi en direct, aucun changement du serveur. Un HTTPS local à clé épinglée aurait évité Internet, mais retardé les événements jusqu'au retour à la maison.
- Limites : reprise automatique (D32), réponse aux autorisations (D36), enregistrement manuel (`projview DOSSIER`) et `projview analyse` ne passent pas par ce chemin. Cloudflare déchiffre le trafic du tunnel, comme pour le site.
