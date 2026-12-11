# Entrées de la barre d'état (fixtures)

JSON reçu sur stdin par la commande `statusLine`, capturé le 2026-12-11 (Claude Code 2.1.345, Haiku 5.5, session interactive) et anonymisé.

- `01-debut.json` : avant la première réponse : `used_percentage` et `current_usage` à `null`, compteurs à 0 ;
- `02-apres-outil.json` : après deux échanges et un appel d'outil.

Constat : `context_window_size` vaut 1 000 000, mais `used_percentage` (9) et `/context` (« 34.5k/400k tokens (9%) ») se rapportent à la **fenêtre d'auto-compaction** : `auto` vaut 400 000 sur les modèles à fenêtre native de 1 M (doc « model-config »), réglable par `autoCompactWindow` ou `CLAUDE_CODE_AUTO_COMPACT_WINDOW`. Les hooks ne donnent que `context_window_size`.
