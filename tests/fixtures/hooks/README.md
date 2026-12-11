# Exemples d'événements de hooks

Enveloppes au format de `POST /api/events` : `machine`, `user`, `sent_at`, et `event` (JSON brut transmis par Claude Code sur stdin au hook).

Fichiers anonymisés : identifiants, chemins et noms de machine fictifs. Le format des champs de `event` suit https://code.claude.com/docs/en/hooks ; il sera revérifié et complété en phase 1 avec des captures réelles anonymisées.

`pre_tool_use.json` contient volontairement un faux mot de passe (`--password=demo-secret-123`) pour vérifier le masquage à l'ingestion.
