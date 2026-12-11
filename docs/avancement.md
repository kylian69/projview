# Avancement

Suivi des phases de `PLAN.md`. Une phase est cochée après la démonstration de ses critères « Fini quand » et la validation de Kylian.

## Phase 0 — Socle

- [x] Dépôt structuré : `server/`, `web/`, `client/`, `docs/`, `tests/`
- [x] `docker-compose.yml` du serveur, volume pour SQLite, `healthcheck`
- [x] API d'ingestion `POST /api/events` avec jeton, `GET /api/health`
- [x] Schéma de base et migrations
- [x] Lint, tests, CI GitHub Actions
- [x] `docs/decisions.md` et `docs/installation.md`
- [ ] Fini quand : le conteneur tourne sur la VM 104
- [ ] Fini quand : un `curl` avec jeton enregistre un événement, sans jeton il est refusé
- [ ] Fini quand : la CI est verte

## Phase 1 — Sessions en direct

- [ ] `projview-hook` avec file d'attente locale et masquage
- [ ] `projview install`
- [ ] Machine d'états des sessions, flux SSE
- [ ] Pages Accueil et Session
- [ ] Alertes Discord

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
