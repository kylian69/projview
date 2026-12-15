# Transcriptions de Claude Code (fixtures)

Extraits de vraies transcriptions (`~/.claude/projects/<dossier>/<session>.jsonl`), Claude Code 2.1.345, capturés le 2026-12-11 et anonymisés : identifiants remplacés, chemins ramenés à `/home/dev/exemple`, **tout texte remplacé par `…`**. Seuls la structure et les chiffres (`usage`, horodatages, modèles) sont d'origine.

| Fichier | Contenu |
| --- | --- |
| `00000000-0000-4000-8000-000000000020.jsonl` | conversation principale : 13 lignes `assistant` pour 8 messages API, puis une compaction (`compact_boundary`) |
| `00000000-0000-4000-8000-000000000020/subagents/agent-a0000000000000001.jsonl` | sous-agent : `isSidechain: true`, `agentId`, modèle différent |
| `abime.jsonl` | ligne JSON invalide, puis dernière ligne incomplète (fichier en cours d'écriture) |
| `format-change.jsonl` | format modifié à la main (D37) : un message lisible, puis `usage` renommé, `input_tokens` devenu texte, `compactMetadata` renommé, et deux lignes `user` dont le texte contient `"type":"assistant"` (à ne pas compter) |

Constats :

- un message API s'étale sur **plusieurs lignes**, une par bloc de contenu (`thinking`, `text`, `tool_use`), chacune avec le même `message.id` et le même `usage` : dédoublonner par `message.id` ;
- contexte occupé après un message = `input_tokens + cache_read_input_tokens + cache_creation_input_tokens` ;
- la compaction : `type: "system"`, `subtype: "compact_boundary"`, `compactMetadata.trigger` (`manual` ou `auto`), `preTokens`, `postTokens` ;
- `version` (version de Claude Code) figure sur chaque ligne.
