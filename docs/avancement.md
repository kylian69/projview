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

- [ ] `projview-statusline`
- [ ] Lecture incrémentale des transcriptions
- [ ] Jauge de contexte, courbe de tokens, coût
- [ ] Alerte optionnelle au-delà de 80 % de contexte

## Phase 3 — Projets

- [ ] Commande `projview` (détection du projet et de la stack)
- [ ] Instantanés
- [ ] Rattachement des sessions aux projets
- [ ] Page Projet

## Phase 4 — Interprétation

- [ ] `projview analyse`
- [ ] Historique et comparaison des analyses
- [ ] Analyse automatique optionnelle

## Phase 5 — Postes de travail et multi-machine

- [ ] Client sur macOS et Windows (releases GitHub)
- [ ] Même projet vu depuis deux machines
- [ ] Accès Tailscale depuis le téléphone

## Phase 6 — Optionnelle : agir depuis le tableau de bord

- [ ] Réponse aux permissions depuis l'interface
