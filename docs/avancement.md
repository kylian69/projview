# Avancement

Suivi des phases de `PLAN.md`. Une phase est cochée après la démonstration de ses critères « Fini quand » et la validation de Kylian.

## Phase 0 — Socle

Terminée le 2026-12-11 (commit déployé `77fa978`, CI verte, run 48773850518).

- [x] Dépôt structuré : `server/`, `web/`, `client/`, `docs/`, `tests/`
- [x] `docker-compose.yml` du serveur, volume pour SQLite, `healthcheck`
- [x] API d'ingestion `POST /api/events` avec jeton, `GET /api/health`
- [x] Schéma de base et migrations
- [x] Lint, tests, CI GitHub Actions
- [x] `docs/decisions.md` et `docs/installation.md`
- [x] Fini quand : le conteneur tourne sur la VM 104 (`/root/projview`, état « healthy », données conservées après redémarrage)
- [x] Fini quand : un `curl` avec jeton enregistre un événement (201), sans jeton ou avec un mauvais jeton il est refusé (401), secret masqué à la relecture
- [x] Fini quand : la CI est verte (Go, web, image publiée sur GHCR, client pour 6 plateformes)

## Phase 1 — Sessions en direct

Terminée le 2026-12-11 (commit déployé `946610d`, CI verte, run 48780972707). Démonstration sur la VM .27 avec une session interactive réelle (Claude Code 2.1.345).

- [x] `projview hook` avec file d'attente locale et masquage (D17)
- [x] `projview install` / `uninstall` (fusion sûre, différentiel, sauvegarde horodatée), `projview status`
- [x] Machine d'états des sessions (D18), flux SSE
- [x] Pages Accueil et Session (connexion par cookie, D16)
- [x] Alertes Discord (D19)
- [x] Fini quand : la session apparaît en moins de 2 s (confiance du dossier à 12:43:14.837, session enregistrée à 12:43:14.933)
- [x] Fini quand : une demande de permission passe la session en « Attend ton action » (12:43:36.7) et l'alerte Discord part 5,6 s plus tard ; acquittée à l'accord (12:43:56.9)
- [x] Fini quand : serveur coupé, Claude répond normalement (6 s pour lire 3 fichiers), 11 événements en file ; au redémarrage, le prompt suivant les envoie tous, fil complet et dans l'ordre, file vide

## Phase 2 — Contexte et consommation

Terminée le 11/12/2026.

- [x] `projview statusline` (barre enveloppée, D22)
- [x] Lecture incrémentale des transcriptions (source principale, D20 ; attente de l'écriture à Stop et PostCompact, D24)
- [x] Jauge de contexte, courbe de tokens, coût (équivalent API, D21)
- [x] Alerte optionnelle au-delà de 80 % de contexte (D23)

Démonstration du 11/12/2026 (session `claude` interactive, Haiku 5.5) :

- Jauge : 57 341 tokens (14,3 %) pour `/context` « 57.3k/400k (14%) », puis 45 353 (11,3 %) pour « 45.4k/400k (11%) ».
- `/compact` : la compaction (57 729 → 14 498) est reçue dès `PostCompact`, la courbe s'interrompt et le marqueur apparaît. Juste après, la jauge montre le résumé (15 k) quand `/context` compte 38 k : elle se recale au message suivant (D24).
- Totaux : 7 messages, entrée 14, sortie 1 422, cache lu 245 611, cache écrit 78 311, 0,01883 $, identiques à un calcul indépendant sur la transcription.
- Session Remote Control (sans barre d'état) : jauge à 183 829 tokens pour 185 239 dans la transcription, soit un appel d'outil d'écart.

## Phase 3 — Projets

Terminée le 11/12/2026.

- [x] Commande `projview` (détection du projet et de la stack, `--dry-run`, D25)
- [x] Instantanés (commande et hooks, 5 min par dépôt au plus, D26)
- [x] Import de l'historique local des sessions (D27)
- [x] Rattachement des sessions aux projets (racine la plus longue, worktrees compris, D25)
- [x] Accueil par projets et page Projet : frise, avancement, carte du dépôt, TODO, sessions (D28)

Démonstration du 11/12/2026 (serveur 21bd5b8, schéma 4) :

- `projview --dry-run` dans `~/homelab_infra` : JSON relu (clé `github.com/kylian69/homelab_infra`, stack OpenTofu, Ansible, GitHub Actions, 87 commits, 96 fichiers, 50/61 cases) et 3 sessions passées listées, rien envoyé.
- `projview` dans `~/homelab_infra` : page créée avec la stack, la frise (87 commits, 3 sessions du 27/11), l'avancement, la carte du dépôt ; 3 sessions passées importées (58 messages, 3,29 $ en équivalent API).
- Dépôt sans remote (`carnet-local`, 5 commits, `PLAN.md` à cases) : clé `claude-code:/…/carnet-local`, page complète, courbe d'avancement dès deux instantanés différents (essai local).
- programmesenclair : la session en cours dans le worktree est rattachée par l'instantané de son `Stop` ; le projet apparaît « non enregistré » avec la racine du worktree et la branche `pipeline/documents-par-sujet`.
- Cette session projview : rattachée au projet dès `projview ~/projview`.
- Captures iPhone de l'Accueil et des pages Projet, en clair et en sombre.
- Incident : un essai contre un serveur local a fait avancer l'état de lecture partagé avec le hook ; quelques messages de cette session et de celle de programmesenclair sont comptés sur le serveur local et non sur le vrai. Précaution documentée (D27, `XDG_CACHE_HOME`).

## Phase 3 bis — Épingles et sons

Terminée le 12/12/2026.

- [x] Épingler une session (gardé sur le serveur)
- [x] Sons : dépassement de contexte, fin du travail, attente d'une action
- [x] Page Réglages des sons (activation, choix, volume, heures de silence)
- [x] Correctif de la phase 3 : worktrees déclarés comme racines du projet

Démonstration (11–12/12/2026, serveur au schéma 5) :

- Épingle : une session épinglée depuis l'iPhone apparaît aussitôt épinglée sur l'ordinateur (confirmé par Kylian ; aussi vérifié avec Playwright, profils iPhone et bureau). Seule écriture de l'interface, avec l'en-tête `X-Projview` et l'origine vérifiés (D29).
- Sons : vérifiés avec Playwright (un son à la fin d'un tour et à une demande de permission, aucun pendant les heures de silence), puis entendus par Kylian sur PC et sur iPhone. La première version (Web Audio) était muette sur iPhone en mode silencieux : remplacée par un WAV fabriqué dans la page et joué par `<audio>` (D30).
- Worktrees : la session `a2208f1f` remise sans projet (sauvegarde `projview.db.bak-20261211-225530`), puis `projview` relancé dans `~/programmesenclair` : ses deux worktrees sont déclarés comme emplacements et la session est rattachée par le serveur, sans intervention (D31).

## Phase 3 ter — Reprise automatique après une limite

- [x] Essai de faisabilité de `asyncRewake` (12/12/2026 : réveil après 700 s, `timeout` 90 000 accepté)
- [x] Lecture de l'heure de reprise
- [x] Commande `projview resume-wait` et son hook
- [x] État « en pause » et annulation de la reprise (serveur)
- [x] Pause et reprise dans l'interface
- [x] Constat à une vraie limite atteinte — validé par Kylian le 17/12/2026 ; la base de production compte 17 arrêts sur limite d'usage (`StopFailure` `rate_limit`, le dernier le 16/12 à 23:23) et 7 alertes de reprise (la dernière le 17/12 à 02:31)

**À tester par Kylian.** Le hook est installé sur la VM .27 depuis le 12/12/2026. La sauvegarde de `settings.json` a été faite juste avant : `settings.json.bak-20261212-153152`. À la prochaine limite d'usage dans une session Remote Control, vérifier les points suivants :

1. projview affiche la session « En pause (limite) », avec l'heure de reprise, et Discord annonce la reprise prévue.
2. À l'heure prévue, plus 1 min, la session repart seule sans action de ta part, et Discord annonce « reprise lancée ».
3. Une autre fois, toucher « Annuler la reprise » depuis le téléphone : la session ne doit pas repartir.

Si la session ne repart pas, noter l'heure de la limite et regarder `~/.cache/projview/hook.log` ainsi que le fil de la session dans projview. On cochera la phase une fois les points 1 à 3 constatés.

## Phase 4 — Interprétation

- [x] `projview analyse` (essai du 13/12/2026 : `--safe-mode` indispensable, 140 000 tokens au premier tour sans lui ; projview analysé en 28 s pour 0,33 $ estimés)
- [x] Historique et comparaison des analyses
- [x] Analyse automatique optionnelle (désactivée par défaut, `PROJVIEW_ANALYSE_AUTO=1`)
- [x] Jalons crédibles sur deux projets, relus par Kylian (homelab_infra et programmesenclair, validés le 15/12/2026)

## Phase 5 — Postes de travail et multi-machine

- [ ] Client sur macOS et Windows (releases GitHub)
  - [x] Client capable de passer par le tunnel, sans envoi en clair (D55) — 31/12/2026
  - [x] Accès Cloudflare limité à `/api/events/batch` et jeton de service du MacBook, valable jusqu'au 31/12/2027 — 31/12/2026 (sans jeton valide : refusé ; reste du site : connexion demandée)
  - [x] Version `v0.7.0` publiée et installée sur le MacBook — 31/12/2026 (17 hooks et barre d'état, sans reprise ni autorisations à distance ; premiers événements reçus par le tunnel en 0,1 à 0,7 s, rattachés au même projet que la VM)
  - [ ] Essai du MacBook hors de la maison
  - [x] Windows : `v0.7.0` installée sur le PC fixe par le réseau local — 31/12/2026 (Claude Code en ligne de commande dans l'IDE ; hooks sans shell, barre d'état existante enveloppée et toujours affichée, outils, contexte et coût reçus ; sans reprise ni autorisations à distance)
- [x] Même projet vu depuis deux machines (`claude-code` et `macbook` dans le projet projview, vu par Kylian le 31/12/2026)
- [x] Accès distant depuis le téléphone (tunnel Cloudflare `projview.lumero.fr` derrière Access, D34 ; essai en 4G validé par Kylian le 14/12/2026)

Le 14/12/2026, Kylian a choisi de garder les deux premières cases. Elles attendent un besoin : il ne lance aujourd'hui Claude Code ni sur le Mac ni sur le PC. Ses sessions passent par Remote Control sur la VM .27, ou par claude.ai et l'appli, que projview ne voit pas. Le client est prêt : release `v0.5.0`, compatibilité Windows et macOS, tests sur les 3 systèmes (D35). Il restera à l'installer, puis à faire la démonstration sur deux machines.

## Phase 6 — Optionnelle : agir depuis le tableau de bord

- [x] Réponse aux permissions depuis l'interface (validée par Kylian le 15/12/2026 : autoriser et refuser depuis le téléphone en 4G par le tunnel, alertes Discord, réponse dans l'appli en Remote Control)

Le 14/12/2026 : essai préalable concluant (la boîte normale reste affichée pendant l'attente du hook, D36). Livré : `projview permission` et `projview install --permissions`, demandes enregistrées par le serveur (migration 0008), boîte Autoriser / Refuser sur la carte et la page de la session, option par projet, invitation dans l'alerte Discord. Essai de bout en bout en local avec une vraie session : autoriser, refuser, et réponse dans le terminal (demande close « répondue ailleurs »). Le 15/12/2026 : déployée (schéma 8), installée sur la VM .27 (`projview install --permissions`, `PROJVIEW_PERMISSIONS=1`), activée sur le projet projview. Essais de Kylian concluants, y compris en Remote Control : l'appli affiche sa propre demande pendant que le hook attend, et la réponse donnée dans l'appli l'emporte.

## Surveillance du format des transcriptions (D37)

- [x] Lignes non comprises comptées par le client, alerte par version de Claude Code et pour une session sans consommation (déployée le 15/12/2026, schéma 9 ; client 5cabf48 sur la VM .27)

## Phase 7 — Statistiques

- [x] Données durables (durées d'état, compteurs par jour) — 15/12/2026, D38
- [x] Page « Statistiques » et carte du projet — 15/12/2026
- [x] Chiffres réels relus par Kylian sur le téléphone — 16/12/2026

## Phase 8 — Historique et recherche

- [x] Index durable en texte intégral — 16/12/2026, D39
- [x] Page « Historique » (journal et recherche) — 16/12/2026
- [x] Recherche essayée par Kylian sur le téléphone — 16/12/2026

## Phase 9 — Correctifs de la revue du 16/12/2026

Terminée le 18/12/2026 (serveur `sha-02d668f` depuis la phase 10).

Détail des tâches : `docs/revue-2026-12-16.md`.

- [x] Masquage complété et remasquage des données en base — 16/12/2026
- [x] PIN pour autoriser, connexion révocable — 16/12/2026, D40
- [x] En-têtes de sécurité HTTP et cache de l'interface — 16/12/2026
- [x] Déploiement par image épinglée (`server/deploy.sh`) — 16/12/2026
- [x] Correctifs de l'interface et tests manquants — 16/12/2026
- [x] Déployé : PIN créé, `deploy.sh` lancé sur la VM 104, client réinstallé sur la .27 — 16/12/2026 (`sha-d65f69c`, schéma 13)
- [x] Documentation de la restauration (`docs/restauration.md`) — 17/12/2026 ; chemin réel de la base corrigé (`/home/docker-data`), commande de vérification essayée sur une copie
- [x] Essai de restauration depuis le PBS — 17/12/2026 : pas assez de place sur pve3 pour une VM d'essai, donc restauration de fichiers (méthode B) depuis la sauvegarde `vm/104/2026-12-17T01:00:12Z` ; `projview.db` et `projview.db-wal` lus sur une copie : `integrity_check` = `ok`, schéma 13, 5 885 événements (dernier à 22:23:49Z le 16/12), identiques à la production avant 02:00 ; les 4 lignes de consommation absentes ont toutes été écrites après la sauvegarde (rattrapage des transcriptions à 02:31 et 14:10)
- [x] Agent invité QEMU installé et actif — 17/12/2026 : option activée et VM 104 arrêtée puis démarrée par Kylian ; l'installation bloquait faute d'inodes sur `/var` (k3s, pod `staging-app` en boucle de redémarrage : 148 000 fichiers), k3s arrêté et désactivé avec l'accord de Kylian ; 13 conteneurs repartis, projview sain
- [x] Sauvegarde PBS prise avec gel du système de fichiers — 18/12/2026 : sur la VM 104, `qemu-ga` a reçu `guest-fsfreeze` à 02:00:15 puis `guest-fsthaw` à 02:00:16, pendant la sauvegarde de la nuit
- [x] Fini quand : les formats listés dans la revue sont masqués, y compris dans l'historique déjà en base — 17/12/2026 : les 12 formats de la revue masqués et 4 cas à garder intacts (`redact.String`) ; copie de la base de production analysée sur la VM 104 (19 tables, 107 776 textes) : aucun secret en clair. Les 136 textes que le masquage modifierait encore sont déjà masqués, l'écart vient d'un deuxième passage sur le JSON brut, juste après `[MASQUÉ]`, ou sur des valeurs vides
- [x] Fini quand : une autorisation sans PIN ou avec un mauvais PIN est refusée — 17/12/2026, mauvais PIN refusé au téléphone pendant la recette Codex, autorisations Claude et Codex avec le bon PIN
- [x] Fini quand : aucune violation CSP sur les pages — 17/12/2026 : production `sha-9a73267` parcourue au format téléphone dans un navigateur sans interface (connexion, accueil, statistiques 7 j et 12 mois en clair et en sombre, historique et recherche, réglages, projet, session Claude, session Codex), en-tête CSP présent, 0 violation ; les sons (`blob:`) ne sont pas joués pendant ce parcours
- [x] Fini quand : un déploiement avec une migration qui échoue revient seul à l'image précédente — 17/12/2026, copie isolée sur la VM 104 (conteneur, volume, registre local et port distincts, base copiée de la production, `deploy.sh` inchangé). Migration invalide : essai sur copie en échec, service resté sur l'image précédente, schéma 13. Image qui passe l'essai mais tombe en service : retour seul à l'image précédente en 8 s. `--rollback` vérifié. Copie supprimée, production jamais arrêtée

## Phase 9 bis — Suivi de Codex (D41)

Détail : `docs/codex.md`.

- [x] Intégration codée par Codex (`f63ea40`, `d06964d`), relue, `make check` et `make build` verts, fusionnée — 17/12/2026
- [x] Autorisations à distance réservées aux terminaux `projview codex` — 17/12/2026
- [x] Déployé : serveur sur la VM 104 (`sha-565ed5f`, schéma 13), client sur la .27, `~/.codex/hooks.json` écrit avec `--permissions` — 17/12/2026
- [x] Hooks projview approuvés dans `/hooks` d'une session Codex (**Kylian**) — 17/12/2026
- [x] Fini quand : sessions Codex et Claude Code simultanées et distinctes, vues du téléphone en 4G (**Kylian**) — 17/12/2026
- [x] Fini quand : refus, autorisation avec PIN et retour au terminal après 10 min sur Codex, alerte Discord (**Kylian**) — 17/12/2026. L'autorisation arrive à Codex, mais la commande échoue dans son bac à sable (`bwrap` sur `/etc/vault-snapshot`, règle `deny` d'un chemin absent dans `~/.codex/config.toml`) ; même échec approuvée dans le terminal, à corriger côté Codex
- [x] Fini quand : tokens cohérents après deux tours, carte fermée par `/exit` (**Kylian**) — 17/12/2026
- [x] Bac à sable de Codex corrigé : la commande approuvée réussit, sans erreur `bwrap` — 17/12/2026
- [x] Correctif : Codex livre le `PreToolUse` avec la demande et exécute d'autres commandes pendant l'attente ; la session reste en attente et seule la commande demandée clôt sa demande (complément de D41), déployé `sha-9a73267` — 17/12/2026
- [x] Vérifier une autorisation Codex avec le PIN qui aboutit, après correction du bac à sable par Codex (**Kylian**) — 17/12/2026 : `~/test-codex-5` créé, carte visible et alerte Discord, autorisation depuis le téléphone avec le PIN

## Phase 9 ter — Autorisations des fils Codex partagés (D41)

Terminée le 2026-12-17 (client .27 `v0.6.0-36-gf7e5206`, serveur inchangé `sha-9a73267`).

Détail : `docs/codex.md`.

- [x] Option `PROJVIEW_CODEX_SHARED` codée par Codex (`25eba3c`) ; revue : les demandes réglées par la revue automatique de Codex auraient attendu le téléphone, corrigé par Codex (`472e466`) ; relu, rejoué sur les traces réelles de la .27, `make check` vert, fusionné — 17/12/2026
- [x] Recette : le terminal `codex` passe par le démon partagé (`source: vscode`) et n'était pas reconnu ; une demande en revue automatique faisait partir une alerte Discord. Corrigé par Codex (`54fb2e7`) ; relu, rejoué sur les traces réelles (terminal accepté, `exec` et `exec resume` refusés, tours `auto_review` ignorés), `make check` vert, fusionné ; complément de D41 — 17/12/2026
- [x] Client installé sur la .27 (`v0.6.0-31-g4664e81`, puis `v0.6.0-36` après le correctif) et `PROJVIEW_CODEX_SHARED=1` ajouté à `~/.config/projview/env` (sauvegarde horodatée) ; serveur inchangé, pas de déploiement — 17/12/2026
- [x] Fini quand : demandes du terminal `codex`, d'un fil iPhone et d'un fil Desktop transmises au téléphone, autorisation avec PIN et refus aboutis, alerte Discord — 17/12/2026 (Kylian, téléphone) : iPhone (`remote_ios`) refusé, dossier absent ; Desktop (`composer`) autorisé avec le PIN, dossier créé ; terminal `codex` par le démon partagé (`vscode` + `user`, après `54fb2e7`) autorisé avec le PIN, dossier créé ; alerte Discord à chaque fois
- [x] Fini quand : `codex exec` et `codex exec resume` d'un fil terminal sans carte ni attente — 17/12/2026 : `PermissionRequest` émis mais déclencheur `exec` (y compris en reprise du fil terminal `01a2841e`), aucune demande ni alerte, fin en 11 s et 17 s ; Codex refuse lui-même la commande faute d'interaction
- [x] Fini quand : fil en revue automatique sans carte ni attente — 17/12/2026 : fil Desktop en `auto_review`, revue de Codex lancée, dossier créé en 8 s ; ni demande, ni attente, ni alerte dans projview (après `54fb2e7` ; avant, une alerte Discord partait)
- [x] Option coupée ou serveur injoignable : retour immédiat à Codex — 17/12/2026 : binaire installé sur une vraie trace interactive, faux serveur local ; avec `PROJVIEW_CODEX_SHARED=0`, aucune demande (27 ms) ; avec `1`, demande tentée puis refusée par le serveur, aucune décision (28 ms)
- [x] Fini quand : sans réponse, retour à Codex après 10 min — 17/12/2026 : fil Desktop (`~/test-9ter-d`), attente du hook close par le serveur à 18:45:40, 10 min pile après la demande ; la question réapparaît dans Codex Desktop (« Refuser » / « Autoriser une fois »), constaté par Kylian

## Phase 10 — Application web installable (PWA) et confort (D42)

Terminée le 18/12/2026 (serveur `sha-02d668f`, schéma 16).

Détail : `PLAN.md` et `docs/revue-2026-12-16.md` (F1 à F5). Code terminé le 17/12/2026 (branche de worktree fusionnée), constats iPhone en attente.

- [x] Points à vérifier en début de phase : Web Push déclaratif et service worker à la fois, badge recalculé à chaque push et à l'ouverture (D43) ; session Access dans la PWA à constater
- [x] Installation : manifeste, icônes, plein écran
- [x] Web Push : service worker, clés VAPID, abonnements par appareil, envoi depuis les alertes (Claude Code et Codex)
- [x] Badge du nombre d'actions en attente (code livré ; le chiffre ne s'est pas affiché sur l'iPhone le 17/12/2026, Kylian n'en a pas besoin : non poursuivi)
- [x] Ouverture directe de la session ou de la demande, PIN maintenu
- [x] Réglages par appareil et par type d'événement, notification d'essai
- [x] Pas de doublons, rien de sensible sur l'écran verrouillé
- [x] Fichiers modifiés par session, commits rattachés aux sessions (pas de liste de fichiers pour Codex)
- [x] Résumé quotidien sur Discord (`PROJVIEW_DIGEST_AT`)
- [x] Page Projet sur deux colonnes, fil d'événements compact, branche des worktrees ; ECharts gardé (1,4 s en 4G correcte, 4,2 s en 4G lente sur le serveur local non compressé)
- [x] Déployé — 17/12/2026 : `sha-02d668f`, schéma 16 (migrations 0014 à 0016 essayées d'abord sur une copie dans un conteneur en lecture seule : 104 commits sur 298 rattachés à une session, routes fichiers, commits et push vérifiées) ; clé VAPID dans Vault (`vapid_private_key`), `.env` : `PROJVIEW_PUBLIC_URL` en `https://projview.lumero.fr`, `PROJVIEW_DIGEST_AT=08:30` ; démarrage avec `push=true` et `resume_quotidien=08:30`
- [x] Fini quand : iPhone verrouillé qui vibre pour une demande Claude Code puis Codex, sans commande affichée, demande ouverte, PIN demandé (**Kylian**) — 17/12/2026, constaté par Kylian, avec la notification d'essai
- [x] Fini quand : plein écran, badge juste, réglages par appareil respectés, une seule notification par attente (**Kylian**) — 17/12/2026 : installation en plein écran, réglages par appareil (texte neutre, heures de silence, types) et notification unique constatés ; badge retiré des critères par Kylian (il ne s'affiche pas et n'est pas utile)
- [x] Fini quand : résumé du matin sur Discord, fichiers et commits d'une session — 17/12/2026 : fichiers et commits d'une session, page Projet sur deux colonnes constatés par Kylian ; résumé du 17/12 envoyé sur Discord le 18/12 à 08:30 (journal : « résumé quotidien », `envoi: ok`), reçu par Kylian

## Phase 11 — Application compagnon iOS native gratuite (D42)

Détail : `PLAN.md`. Ajoutée le 17/12/2026, commencée le 18/12/2026 sur le MacBook (branche `claude/phase-11`). Compte Apple gratuit uniquement, décision définitive.

- [x] 11.1 Étude de faisabilité sur le MacBook et l'iPhone (rapport `docs/ios.md`, choix de l'authentification par Kylian) — 18/12/2026. Tout marche avec le compte gratuit : signature 7 jours, installation en Wi-Fi, widgets des 6 formats, Live Activity, Dynamic Island sur les deux écrans de l'iPhone Duo, App Group et trousseau partagé, réveils en arrière-plan, ouverture par `projview://session/<id>`. Authentification choisie par Kylian : réseau local, puis jeton de service Access en déplacement (D44). Durée de vie de la Live Activity et fréquence d'arrière-plan sur plusieurs jours à compléter.
- [x] 11.2 Widgets de l'écran d'accueil et de l'écran verrouillé sur les données réelles — close le 26/12/2026, avec l'accord de Kylian
  - [x] Partie iOS (Codex sur le MacBook, [branche `codex/phase-11-2`](https://github.com/kylian69/projview/tree/codex/phase-11-2)) — 21/12/2026 : accès réseau local puis tunnel, réglages, widgets des 6 formats configurables, variante « réseau » ; 29 tests Swift verts ; fusionnée sans déploiement
  - [x] Partie serveur : `GET /api/mobile/summary` avec le jeton mobile dédié (D45) — 21/12/2026, `sha-2f8ae7e` (schéma 16) ; jeton ajouté au `.env` ; en production : 200 avec le jeton mobile, 401 sans jeton ou avec le jeton de lecture, `waiting` égal au badge
  - [x] Jeton mobile rangé dans Vault, clé `mobile_token` (**Kylian**) — 22/12/2026
  - [x] Ajustements iOS au résumé réel (`limited_until`, `branch`, motifs d'attente, « Jeton mobile », 404, test sur `tests/fixtures/mobile-summary.json`) — 21/12/2026, branche `claude/phase-11-2-ajustements`, 32 tests Swift verts
  - [x] Installation sur l'iPhone et essai sur données réelles (**Kylian**) — 22/12/2026, branche `claude/phase-11-2-installation`, 33 tests Swift verts : réseau local (15 à 34 ms), six formats, configuration, actualisation et ouverture validés
  - [x] HTTPS local, partie serveur : port 8443 et clé (D46) — 22/12/2026, `sha-732c0f5` ; en production : 200 avec la bonne empreinte, connexion refusée avec une autre, 401 sans jeton, 404 sur les autres routes
  - [x] HTTPS local, code iOS et tests — 22/12/2026, branche `claude/phase-11-2-https`, 42 tests Swift dans la suite : clé épinglée, ancienne adresse migrée, essai sur le simulateur contre le vrai serveur
  - [x] HTTPS local, puis jeton mobile changé — 26/12/2026 : app installée (commit `5fbdaa7`), ancien jeton refusé (401), lectures avec le nouveau reçues par le réseau local et par le tunnel (200)
  - [x] Nouveau jeton mobile rangé dans Vault, clé `mobile_token` (**Kylian**) — 26/12/2026
  - [x] Clé du port HTTPS rangée dans Vault, clé `mobile_tls_key` (**Kylian**) — 22/12/2026
  - [x] Accès par le tunnel : application Access réservée au résumé et jeton de service `projview-iphone` (valable jusqu'au 22/12/2027) — 22/12/2026, créés par la session principale à la demande de Kylian ; depuis Internet : 200 avec les deux jetons, 403 sans jeton de service, 401 sans jeton mobile, reste de projview inchangé (302 vers la connexion)
  - [x] Essai du tunnel sur l'iPhone, hors du réseau local (**Kylian**) — 22/12/2026 à 11 h 37 : « Tunnel » affiché, requête confirmée dans le journal du serveur (200)
  - [x] Jeton de service `projview-iphone` : pas de copie dans Vault, à recréer en cas de perte — 26/12/2026, choix de Kylian. Noté rangé par erreur le 22/12/2026 ; aucune clé de ce nom dans les 9 versions de `secret/projview/server` ni dans la version actuelle des autres secrets de `secret/`. L'iPhone garde sa copie ; en cas de perte : nouveau jeton dans Cloudflare, saisi dans l'app et rangé aussitôt dans Vault
  - [x] Fréquence observée sur données réelles, du 22 au 25/12/2026 : une actualisation toutes les 15 min en médiane en journée, écart maximal de 52 min ; trois trous de 2 h 37 à 7 h 32 le 24/12 pour le format moyen, inexpliqués. Détail dans `docs/ios.md` — 26/12/2026
- [x] 11.3 Live Activities locales et Dynamic Island — 31/12/2026
  - [x] Code et tests — 22/12/2026, branche `claude/phase-11-3`, 49 tests Swift dans la suite (2 sautés par défaut) : relance à l'ouverture, bouton « Actualiser », affichage complété
  - [x] Installation et essais sur l'iPhone (étape 5 de `docs/ios-a-faire-macbook.md`) : app installée et essais immédiats validés par Kylian le 26/12/2026 ; carte laissée plus de 8 h (une seule carte, à jour, à l'ouverture) et relance après une réinstallation confirmées par Kylian le 31/12/2026
  - [x] Données périmées signalées sur la carte après 15 min — 26/12/2026, capture de Kylian à 15 h 38 : « Données périmées, du 15:20 »
  - [x] Essai de mise à jour de la carte par les widgets : iOS ne le permet pas — 26/12/2026, journal de l'app de 13 h 07 à 18 h 45 : « 0 activité visible » à chaque essai. La carte se met à jour à l'ouverture de l'app, par son bouton « Actualiser » et aux réveils en arrière-plan (9 entre 13 h 39 et 17 h 55, espacés de 15 à 56 min, dont 3 sans données à cause de l'ancien jeton)
  - [x] Retirer ce code de `SummaryProvider.timeline` et écrire la limite dans `docs/ios.md` (MacBook) — 30/12/2026, branche `ios-retrait-essai-widget`, 55 tests Swift réussis et 2 sautés (serveur réel) sur le simulateur ; installé sur l'iPhone le 31/12/2026
- [x] 11.4 Installation, réinstallation en Wi-Fi, renouvellement manuel documenté — 26/12/2026
- [x] 11.4 Renouvellement automatique (`launchd`, `xcodebuild`, `devicectl`) essayé sur une échéance réelle, ou non-faisabilité expliquée — 31/12/2026
  - [x] Script, rappel dans l'app et documentation — 23/12/2026, branche `ios-renouvellement`, 57 tests Swift dans la suite (2 sautés par défaut), 15 cas simulés du script (D51)
  - [x] Installation réelle par le script, en Wi-Fi (29 s) — 26/12/2026, échéance le 02/01/2027 à 13 h 05
  - [x] Tâche `launchd` activée sur le MacBook, avec l'accord de Kylian — 26/12/2026
  - [x] Rappel Discord avant l'expiration (D54) : serveur déployé `sha-8af779e` (schéma 21), échéance du 02/01/2027 transmise à la main — 26/12/2026
  - [x] Rappel Discord reçu (48 h avant) : envoyé une fois par le serveur le 31/12/2026 à 13 h 06, réception confirmée par Kylian
  - [x] Date transmise par l'app elle-même — 31/12/2026 à 13 h 10, juste après l'installation : 07/01/2027 à 13 h 10 en base, rappels remis à zéro
  - [x] Première échéance renouvelée automatiquement — 31/12/2026, de 13 h 09 à 13 h 10, commit `7bc5285`, sans intervention (journal du script lu par la session du MacBook)
- [x] Fini quand : limites de rafraîchissement identifiées et écrites (`docs/ios.md`) — 26/12/2026
- [x] Fini quand : application native expirée, la PWA et ses notifications marchent comme avant — constaté par Kylian le 26/12/2026

## Phase 12 — Codex complet et nouvel accueil (D47, D48)

Détail : `PLAN.md` et `docs/codex.md`. Codée le 22/12/2026 dans un worktree, en parallèle de la phase 11.

- [x] Agent, coût, quotas et fichiers de Codex — 22/12/2026
- [x] Patchs autorisables avec le PIN — 22/12/2026, essai local
- [x] Pause et reprise après une limite — 22/12/2026, limite simulée
- [x] Accueil et notifications partagées — 22/12/2026, essai local
- [x] Déploiement, client de la .27 et réapprobation dans `/hooks` (**Kylian**) — 22/12/2026 : serveur `sha-0eb85f3` (schéma 18, migrations d'abord essayées sur une copie de la base), client `v0.6.0-123-g0eb85f3`, hook `PostModelRequest` ajouté et approuvé ; coût de 3 250 anciennes réponses Codex recalculé
- [x] Recette au téléphone (**Kylian**) — 22/12/2026
  - [x] Patch autorisé avec le PIN, puis un autre refusé — 22/12/2026, par le tunnel : premier fichier créé, second absent, contenu des patchs effacé de la base après la réponse
  - [x] Notification lue sur le téléphone, passée en « lue » sur l'ordinateur — constaté par Kylian
  - [x] Coût et quotas d'une session Codex affichés — constaté par Kylian
- [ ] Reprise constatée sur une vraie limite, puis activée

## Phase 13 — Ouvrir la session dans Claude ou ChatGPT (D49)

Détail : `PLAN.md` et `docs/installation.md`. Codée le 22/12/2026 dans un worktree.

- [x] Adresses essayées sur l'iPhone depuis Notes (**Kylian**) — 22/12/2026 : Claude app et web, Codex fil partagé et terminal indépendant
- [x] Client, serveur et site — 22/12/2026, essai local
- [x] Déploiement et client de la .27 — 22/12/2026 : serveur `sha-e6a653d` (schéma 19, migration d'abord essayée sur une copie de la base : aucune ligne perdue, 13 anciennes sessions de worktree reliées), client `v0.6.0-128-ge6a653d` ; identifiant reçu dans l'API pour une session active hors worktree
- [x] Recette : ordinateur, Safari sur iPhone, icône de l'écran d'accueil (**Kylian**) — 31/12/2026
  - [x] Ordinateur, Claude : page web ouverte — 22/12/2026
  - [x] Ordinateur, ChatGPT : l'app s'ouvre sur la bonne conversation depuis le MacBook, constaté par Kylian — 31/12/2026 (non vérifiable sur le PC du travail, sans l'app)
  - [x] Safari sur iPhone : Claude reste dans Safari, ChatGPT ouvre l'app — 22/12/2026
  - [x] Icône de l'écran d'accueil, ChatGPT : l'app s'ouvre — 22/12/2026
  - [x] Icône de l'écran d'accueil, Claude : l'app s'ouvre — 22/12/2026, après un appui long puis « Ouvrir dans “Claude” » : l'iPhone ouvrait claude.ai dans le navigateur, depuis Notes aussi ; toujours bon après un passage par Safari
- [x] App iOS, après la 11.3 (session du MacBook) — 26/12/2026
  - [x] Bouton codé et testé — 22/12/2026, branche `claude/phase-13-ios`, 53 tests Swift dans la suite (2 sautés par défaut)
  - [x] Installation et essai sur l'iPhone — 26/12/2026, constaté par Kylian

## Améliorations hors phase

- [x] Curseur placé dans le champ du PIN au tap sur « Autoriser », et replacé après un PIN refusé (demande de Kylian) : essai au format téléphone sur un serveur local (focus sur le champ numérique, mauvais PIN puis bon PIN, décision `allow` reçue par le hook), 88 tests web, CI verte ; déployé `sha-33f0d31` — 17/12/2026
- [x] Vérifier sur l'iPhone que le clavier numérique s'ouvre seul (**Kylian**) — constaté par Kylian le 17/12/2026
- [x] Une seule reprise automatique par session après une limite d'usage (D32, complément) : trois attentes simultanées essayées avec le vrai programme, un seul réveil ; client de la .27 `v0.6.0-146-g97e8842` — 23/12/2026
  - Constaté sur de vraies limites le 24/12/2026 : 15 reprises prévues dans 8 sessions, 15 lancées, une seule par session à chaque limite ; validé par Kylian le 31/12/2026
- [x] Recopie du journal SQLite hors des envois (D50) : 0 échec sur 264 envois avec un disque ralenti, 193 sur 230 avant ; déployé `sha-97fead1` — 23/12/2026
- [x] Connexions de lecture séparées (D52), après un blocage constaté pendant le job `pfm` du 23/12 à 12 h 50 : envois en échec 17 → 5 à 8 sur 208 avec un disque ralenti — 23/12/2026
  - Constat du 23/12/2026 (`sha-e0c58e7`), job `pfm` de 15 h 03 : 3 envois différés sur la .27, 2 erreurs 500 sur 92 envois reçus au moment du relevé, tous renvoyés ; aucune lecture longue en cause. Le disque saturé bloque aussi l'enregistrement des envois : D50 et D52 ne suffisent pas, reste à alléger la CI de `pfm`
- [ ] Confirmer D50 et D52 en production : aucun « envoi différé » sur la .27 pendant plusieurs jobs « Vérifications » de `pfm`, avec des sessions actives
  - Relevé du 23/12/2026 de 15 h 03 à 18 h 42, étape par étape : pendant les « Vérifications » de `pfm`, toutes les erreurs tombent pendant `npm ci` (26 sur 201 envois, 12 installations sur 15) ; aucune pendant les types, le lint, les tests ou la compilation
  - CI de `pfm` allégée le 23/12/2026 (PR #59 et #60, projet `pfm`) : les PR réutilisent `node_modules` si rien n'a changé. Sur les 2 jobs concernés, 81 envois, aucune erreur, 97 ms au plus. `npm ci` reste complet à chaque fusion sur `main`, et des envois y sont encore différés, comme pendant certains déploiements de `pfm`
  - Relevé du 26/12/2026 à 13 h 42 au 31/12/2026 à 15 h (`sha-8af779e`) : 9 099 envois hors des jobs de `pfm`, aucune erreur, 608 ms au plus. Pendant 23 « Vérifications », 13 erreurs 500 sur 830 envois : 12 pendant `npm ci` (4 installations complètes sur 7), 1 pendant la compilation. Sur la .27, 12 envois différés, tous pendant des jobs de `pfm`, file d'attente vide au relevé. Critère non rempli
  - Cache SQLite de 16 Mo essayé le 31/12/2026 sur une copie de la base, non retenu et non déployé : autant d'échecs avec et sans (9 sur 210 ; essais courts, lectures ralenties de 100 ms), 30 % de lectures en moins après une longue mise en route, écritures inchangées (environ 35 par envoi). Cause précise des attentes, lecture ou écriture, à mesurer pendant un `npm ci` réel
- [x] Masquage complété et historique remasqué (D53, migration 20) : base de 88 Mo, coupure d'environ 35 s ; ancien texte absent des octets du fichier après recopie du journal ; déployé `sha-ea43bbe` (schéma 20), client de la .27 `v0.6.0-164-gea43bbe` — 23/12/2026
