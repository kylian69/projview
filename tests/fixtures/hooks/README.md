# Exemples d'événements de hooks

## Enveloppes (`*.json` à la racine)

Format de `POST /api/events` : `machine`, `user`, `sent_at`, et `event` (JSON brut transmis par Claude Code sur stdin au hook). Servent aux `curl` de vérification et aux tests de l'API.

`pre_tool_use.json` contient volontairement un faux mot de passe (`--password=demo-secret-123`) pour vérifier le masquage à l'ingestion.

`stop_failure_rate_limit.json` : `StopFailure` réel d'une limite d'usage atteinte (session Remote Control, 11/12/2026, Claude Code 2.1.345), anonymisé : `error` vaut `rate_limit` et l'heure de levée n'est donnée que dans `last_assistant_message` (« resets 1:40am (UTC) ») ; pas de champ `error_details`.

## Captures réelles (`taches/`, `permission/`)

JSON brut reçu sur stdin par un hook, capturé le 11 décembre 2026 avec Claude Code 2.1.345, un fichier par événement, numérotés dans l'ordre d'arrivée. Anonymisés : identifiants de session, chemins, noms d'utilisateur.

- `taches/` : session `claude -p` qui crée deux tâches (`TaskCreate`), les passe en cours puis terminées (`TaskUpdate`), lance `ls`, lit un fichier et fait échouer une commande (`PostToolUseFailure`).
- `permission/` : session interactive ; une première commande passe en mode auto, puis en mode manuel une commande demande une permission (`PermissionRequest`, puis `Notification` de type `permission_prompt`), accordée, puis `/exit`.

Constats par rapport à la documentation (https://code.claude.com/docs/en/hooks) :

- les événements d'outils et `Stop` portent aussi `model` et `context_window.context_window_size`, non documentés ;
- `TaskUpdate` a pour entrée `{"taskId", "status"}` et `TaskCreate` `{"subject", "description", "activeForm"}` ; le passage « en cours » n'existe que dans le `PostToolUse` de `TaskUpdate` ;
- un `SubagentStop` avec `agent_type` vide (sous-agent interne de Claude Code) arrive **après** le `Stop` du tour : les événements de sous-agents ne doivent pas changer l'état de la session ;
- la `Notification` `permission_prompt` arrive plusieurs secondes après la `PermissionRequest` et ne porte que `"Claude needs your permission"` ;
- aucun champ ne donne la version de Claude Code.
