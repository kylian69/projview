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
