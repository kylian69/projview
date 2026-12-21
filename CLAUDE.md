# projview — consignes pour Claude Code

Le projet est décrit dans `PLAN.md`. Le lire en entier avant toute action.

## Façon de travailler

- Une phase à la fois, dans l'ordre de `PLAN.md`. Commencer chaque phase en mode plan, présenter le plan détaillé, attendre l'accord de Kylian avant de coder.
- À la fin de chaque phase : démonstration des critères « Fini quand », mise à jour de `docs/avancement.md` (cases cochées, date), commit, puis arrêt. Ne pas enchaîner sur la phase suivante sans accord.
- Une décision d'architecture nouvelle ou modifiée va dans `docs/decisions.md` (date, contexte, choix, raison).
- Si une hypothèse du plan s'avère fausse (format d'un hook, champ absent, limite de Claude Code), le dire et proposer une correction du plan plutôt que la contourner en silence.
- Vérifier la documentation de Claude Code (hooks, statusline) plutôt que supposer un format : https://code.claude.com/docs/en/hooks et https://code.claude.com/docs/en/statusline

## Sessions en parallèle (worktrees)

- Le service `claude-rc@projview` tourne en `--spawn worktree` : la session de départ travaille dans `~/projview` sur `main` (session principale) ; chaque nouvelle session reçoit son propre worktree dans `.claude/worktrees/`, sur sa propre branche. En terminal : `claude -w nom-de-la-tache`.
- Une branche par session de worktree. Elle termine en poussant sa branche (`git push -u origin <branche>`) et en résumant ce qu'elle contient ; la fusion dans `main` se fait depuis la session principale, après les tests.
- On ne déploie que depuis `main` (l'image Docker est construite à partir de `main`), et seule la session principale déploie.
- « Une phase à la fois » reste valable : les worktrees servent aux tâches indépendantes (correctif, étude, essai), pas à mener deux phases en même temps.
- `PLAN.md`, `docs/avancement.md` et `docs/decisions.md` sont modifiés par la session principale seulement ; une session de worktree propose ses changements de ces fichiers dans son résumé.
- `AGENTS.md` reprend ces consignes pour Codex (partie iOS sur le MacBook) : toute modification de `CLAUDE.md` doit y être reportée pour qu'ils restent cohérents ; en cas de contradiction, `CLAUDE.md` l'emporte.

## Règles impératives

- Les commandes appelées par Claude Code ou Codex (`projview hook`, `projview statusline`, `projview resume-wait`, `projview permission`, `projview codex-hook`) ne doivent jamais bloquer ni faire échouer une session : code de sortie 0 en toutes circonstances, délai réseau de 2 s maximum, aucune exception non rattrapée. Seule exception : `projview resume-wait`, hook asynchrone (`asyncRewake`) qui ne peut ni bloquer ni faire échouer la session, sort avec le code 2 pour la réveiller après une limite d'usage, et seulement dans ce cas (D32). Autre exception : `projview permission`, hook synchrone, peut attendre une réponse de projview jusqu'à son délai (10 min), sort toujours avec le code 0 et n'écrit rien en cas de doute, ce qui laisse la boîte de dialogue normale décider (D36). De même, `projview codex-hook --permissions` (hook `PermissionRequest` de Codex) attend au plus 600 s, sort avec le code 0 et ne décide rien en cas de doute (D41).
- Ne jamais écraser `~/.claude/settings.json` : sauvegarde horodatée, fusion des clés existantes, affichage du différentiel et confirmation de Kylian avant écriture.
- Ignorer tout événement quand `PROJVIEW_DISABLE=1` (sessions lancées par `projview analyse`).
- Aucun secret dans le dépôt, les logs ou la base. Le jeton vient de la variable `PROJVIEW_TOKEN`, sinon du fichier `~/.config/projview/env` (lignes `CLE=valeur`, droits 600). Fournir un `.env.example` sans valeurs.
- Masquer les secrets avant envoi (client) et à l'ingestion (serveur), avec tests.
- Ne rien envoyer pour un dossier listé dans `~/.config/projview/exclude`.
- Le serveur n'est joignable depuis Internet que par le tunnel Cloudflare `projview.lumero.fr`, derrière Cloudflare Access (D34). Aucune autre exposition, et aucun accès au tunnel sans Access, sans demande explicite.

## Environnement

- Exécution : VM Claude-Code V2 (192.168.1.27), compte `homelab` sans sudo. Installer les outils dans l'espace utilisateur : Go dans `~/.local/go`, `npm` local, `uv` (déjà installé).
- Serveur : conteneur Docker sur la VM 104 « Docker » (pve3, 192.168.1.21), port 8090, déployé avec `docker compose` (D4).
- Secrets : HashiCorp Vault du homelab (192.168.1.201). Ne pas écrire dans Vault sans accord.

## Qualité

- Tests : `go test` côté serveur et client, `vitest` côté web, avec des fichiers d'exemple de hooks et de transcriptions dans `tests/fixtures/` (anonymisés).
- Lint et formatage : `gofmt`, `go vet` et `golangci-lint` (Go), `eslint` + `prettier` (web).
- CI GitHub Actions : lint, tests, construction de l'image du serveur et des binaires client (Linux, macOS, Windows).
- Messages de commit en français, à l'impératif, courts.

## État de la VM .27 au 11 décembre 2026

- Go 1.27.5 dans `~/.local/go`, présent dans le `PATH` des sessions Remote Control (`claude-rc@.service`).
- `~/.config/projview/env` en place (droits 600) : `PROJVIEW_TOKEN` (jeton d'écriture) et `PROJVIEW_URL=http://192.168.1.21:8090`.
- Vault : `secret/projview/server` contient `write_token`, `read_token` et `discord_webhook`. La politique `admin` n'a pas la capacité `patch` : utiliser `vault kv put` plutôt que `vault kv patch`.
- `~/.claude/settings.json` : aucune barre d'état ni aucun hook configurés (sauvegarde `settings.json.bak-2026-12-11`), donc rien à fusionner pour la barre d'état et les hooks.
