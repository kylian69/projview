# Avancement

**État au 2026-12-12** : 46 cases cochées sur 71. Phase en cours : aucune (phases 0 à 3 bis terminées, phase 3 bis le 2026-12-12). Prochaine étape : plan de la phase 4 (interprétation), à valider par Kylian.

Ce fichier est la référence de l'avancement : une case par étape des phases de `PLAN.md`. Chaque changement qui termine une étape coche sa case (avec le commit ou la PR) et met à jour la ligne « État ». Une phase est terminée après la démonstration de ses critères « Fini quand » et la validation de Kylian.

Les tâches marquées **Kylian** sont aussi des cases dans le cerveau (note `40-projets/visualiseur-projets`), pour apparaître dans « à traiter ». Quand l'une est cochée d'un côté, elle est cochée de l'autre.

## Phase 0 — Socle

Terminée le 2026-12-11 (commit déployé `77fa978`, CI verte, run 48773850518).

- [x] **Kylian** : valider les décisions de départ (D1 à D10, commit `dca9865`) et le plan de la phase 0
- [x] **Kylian** : ranger `write_token`, `read_token` et `discord_webhook` dans Vault, remplir `/root/projview/.env` sur la VM 104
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

- [x] **Kylian** : valider le plan de la phase 1
- [x] **Kylian** : accepter l'écriture des hooks dans `~/.claude/settings.json` de la VM .27 (sauvegarde `settings.json.bak-20261211-124256`)
- [x] **Kylian** : ajouter `PROJVIEW_DISCORD_WEBHOOK` et `PROJVIEW_PUBLIC_URL` dans `/root/projview/.env`
- [x] `projview hook` avec file d'attente locale et masquage (D17)
- [x] `projview install` / `uninstall` (fusion sûre, différentiel, sauvegarde horodatée), `projview status`
- [x] Machine d'états des sessions (D18), flux SSE
- [x] Pages Accueil et Session (connexion par cookie, D16)
- [x] Alertes Discord (D19)
- [x] Fini quand : la session apparaît en moins de 2 s (confiance du dossier à 12:43:14.837, session enregistrée à 12:43:14.933)
- [x] Fini quand : une demande de permission passe la session en « Attend ton action » (12:43:36.7) et l'alerte Discord part 5,6 s plus tard ; acquittée à l'accord (12:43:56.9)
- [x] Fini quand : serveur coupé, Claude répond normalement (6 s pour lire 3 fichiers), 11 événements en file ; au redémarrage, le prompt suivant les envoie tous, fil complet et dans l'ordre, file vide

## Phase 2 — Contexte et consommation

Terminée le 11/12/2026 (commits `c035a44` à `82b81d7`).

- [x] **Kylian** : valider le plan de la phase 2
- [x] `projview statusline` (barre enveloppée, D22)
- [x] Lecture incrémentale des transcriptions (source principale, D20 ; attente de l'écriture à Stop et PostCompact, D24)
- [x] Jauge de contexte, courbe de tokens, coût (équivalent API, D21)
- [x] Alerte optionnelle au-delà de 80 % de contexte (D23)
- [x] Fini quand : la jauge suit `/context` à quelques pour cent près (57,3 k pour 57 341 tokens, voir la démonstration)
- [x] Fini quand : la courbe de tokens est cohérente avec la session (totaux identiques à un calcul indépendant sur la transcription)

Démonstration du 11/12/2026 (session `claude` interactive, Haiku 5.5) :

- Jauge : 57 341 tokens (14,3 %) pour `/context` « 57.3k/400k (14%) », puis 45 353 (11,3 %) pour « 45.4k/400k (11%) ».
- `/compact` : la compaction (57 729 → 14 498) est reçue dès `PostCompact`, la courbe s'interrompt et le marqueur apparaît. Juste après, la jauge montre le résumé (15 k) quand `/context` compte 38 k : elle se recale au message suivant (D24).
- Totaux : 7 messages, entrée 14, sortie 1 422, cache lu 245 611, cache écrit 78 311, 0,01883 $, identiques à un calcul indépendant sur la transcription.
- Session Remote Control (sans barre d'état) : jauge à 183 829 tokens pour 185 239 dans la transcription, soit un appel d'outil d'écart.

## Phase 3 — Projets

Terminée le 11/12/2026 (commits `a57a60f` à `f222da7`).

- [x] **Kylian** : valider le plan de la phase 3
- [x] Commande `projview` (détection du projet et de la stack, `--dry-run`, D25)
- [x] Instantanés (commande et hooks, 5 min par dépôt au plus, D26)
- [x] Import de l'historique local des sessions (D27)
- [x] Rattachement des sessions aux projets (racine la plus longue, worktrees compris, D25)
- [x] Accueil par projets et page Projet : frise, avancement, carte du dépôt, TODO, sessions (D28)
- [x] Fini quand : `projview` dans `~/homelab_infra` crée la page du projet avec sa stack, sa frise et ses sessions passées
- [x] Fini quand : un dépôt sans remote fonctionne aussi (`carnet-local`)

Démonstration du 11/12/2026 (serveur 21bd5b8, schéma 4) :

- `projview --dry-run` dans `~/homelab_infra` : JSON relu (clé `github.com/kylian69/homelab_infra`, stack OpenTofu, Ansible, GitHub Actions, 87 commits, 96 fichiers, 50/61 cases) et 3 sessions passées listées, rien envoyé.
- `projview` dans `~/homelab_infra` : page créée avec la stack, la frise (87 commits, 3 sessions du 27/11), l'avancement, la carte du dépôt ; 3 sessions passées importées (58 messages, 3,29 $ en équivalent API).
- Dépôt sans remote (`carnet-local`, 5 commits, `PLAN.md` à cases) : clé `claude-code:/…/carnet-local`, page complète, courbe d'avancement dès deux instantanés différents (essai local).
- programmesenclair : la session en cours dans le worktree est rattachée par l'instantané de son `Stop` ; le projet apparaît « non enregistré » avec la racine du worktree et la branche `pipeline/documents-par-sujet`.
- Cette session projview : rattachée au projet dès `projview ~/projview`.
- Captures iPhone de l'Accueil et des pages Projet, en clair et en sombre.
- Incident : un essai contre un serveur local a fait avancer l'état de lecture partagé avec le hook ; quelques messages de cette session et de celle de programmesenclair sont comptés sur le serveur local et non sur le vrai. Précaution documentée (D27, `XDG_CACHE_HOME`).

## Phase 3 bis — Épingles et sons

Terminée le 12/12/2026 (commits `42940f8` à `4616a5a`, serveur déployé `e182084`).

- [x] **Kylian** : valider le plan de la phase 3 bis
- [x] Épingler une session (gardé sur le serveur)
- [x] Sons : dépassement de contexte, fin du travail, attente d'une action
- [x] Page Réglages des sons (activation, choix, volume, heures de silence)
- [x] Correctif de la phase 3 : worktrees déclarés comme racines du projet
- [x] Fini quand : une session épinglée depuis le téléphone apparaît épinglée sur l'ordinateur
- [x] Fini quand : la page joue le son choisi à la fin d'un tour et à l'attente d'une permission, et se tait pendant les heures de silence
- [x] Fini quand : les sessions passées de tous les worktrees d'un dépôt sont rattachées à son projet
- [x] **Kylian** : entendre les sons sur PC et sur iPhone, vérifier l'épingle entre les deux

Démonstration (11–12/12/2026, serveur au schéma 5) :

- Épingle : une session épinglée depuis l'iPhone apparaît aussitôt épinglée sur l'ordinateur (confirmé par Kylian ; aussi vérifié avec Playwright, profils iPhone et bureau). Seule écriture de l'interface, avec l'en-tête `X-Projview` et l'origine vérifiés (D29).
- Sons : vérifiés avec Playwright (un son à la fin d'un tour et à une demande de permission, aucun pendant les heures de silence), puis entendus par Kylian sur PC et sur iPhone. La première version (Web Audio) était muette sur iPhone en mode silencieux : remplacée par un WAV fabriqué dans la page et joué par `<audio>` (D30).
- Worktrees : la session `a2208f1f` remise sans projet (sauvegarde `projview.db.bak-20261211-225530`), puis `projview` relancé dans `~/programmesenclair` : ses deux worktrees sont déclarés comme emplacements et la session est rattachée par le serveur, sans intervention (D31).

## Phase 4 — Interprétation

- [ ] **Kylian** : valider le plan de la phase 4
- [ ] `projview analyse` : prompt envoyé à `claude -p` (README, `CLAUDE.md`, fichiers de plan, derniers commits, résumé des dernières sessions)
- [ ] Réponse en JSON validée par un schéma (phase, jalons avec état, avancement estimé, risques, prochaines étapes)
- [ ] Historique des analyses
- [ ] Comparaison avec l'analyse précédente
- [ ] Jalons de l'analyse affichés dans la page Projet
- [ ] Analyse automatique optionnelle à `SessionEnd`, au plus une par jour et par projet
- [ ] Aucune session lancée par `projview analyse` ne remonte dans le tableau de bord (`PROJVIEW_DISABLE=1`)
- [ ] Fini quand : sur deux projets différents (par ex. `homelab_infra` et StellarStack), l'analyse donne des jalons crédibles
- [ ] **Kylian** : relire les jalons des deux analyses

## Phase 5 — Postes de travail et multi-machine

- [ ] **Kylian** : valider le plan de la phase 5
- [ ] Binaires du client publiés dans les releases GitHub par la CI (aujourd'hui : artefacts de CI seulement)
- [ ] Windows : appel des hooks par Claude Code et chemins (`%USERPROFILE%\.claude`, `%APPDATA%`) vérifiés
- [ ] **Kylian** : installer le client sur le MacBook (macOS)
- [ ] **Kylian** : installer le client sur le PC fixe (Windows)
- [ ] Même projet vu depuis deux machines
- [ ] **Kylian** : vérifier l'accès par Tailscale depuis le téléphone
- [ ] Fini quand : une session sur le poste et une sur la VM, dans le même dépôt, apparaissent dans le même projet avec leur machine

## Phase 6 — Optionnelle : agir depuis le tableau de bord

- [ ] **Kylian** : décider après la phase 5 si la phase 6 se fait (le serveur pourrait autoriser des commandes)
- [ ] Hook `PermissionRequest` en HTTP synchrone
- [ ] Demande affichée dans l'interface avec Autoriser / Refuser
- [ ] Sans réponse sous le délai, Claude Code reprend la main normalement
- [ ] Désactivée par défaut, activable par projet

## Entretien

- [ ] **Kylian** : décider de garder ou supprimer en base l'événement d'exemple de la phase 0 (`id 1`, machine `vm-exemple`) et la session de démo `demo-projview`
- [ ] **Kylian** (optionnel) : compte dédié du groupe `docker` sur la VM 104 pour le déploiement, à la place de `root`
