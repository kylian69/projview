# Installation

## Serveur (VM 104 « Docker », 192.168.1.21, port 8090)

L'image est construite par la CI et publiée sur `ghcr.io/kylian69/projview-server` à chaque push sur `main` (décision D12).

### Prérequis

- Docker et Docker Compose (v2 ou plus).
- Un compte membre du groupe `docker`.
- Le paquet GHCR `projview-server` public (sinon `docker login ghcr.io` avec un jeton `read:packages`).

### Premier déploiement

```sh
mkdir -p ~/projview && cd ~/projview
curl -fsSLO https://raw.githubusercontent.com/kylian69/projview/main/server/docker-compose.yml
curl -fsSLO https://raw.githubusercontent.com/kylian69/projview/main/server/deploy.sh
chmod +x deploy.sh
curl -fsSL -o .env https://raw.githubusercontent.com/kylian69/projview/main/.env.example
chmod 600 .env
```

Dans `.env`, `PROJVIEW_IMAGE_TAG` désigne l'image en service (`sha-` suivi des 7 premiers caractères du commit, publié par la CI) ; `deploy.sh` le tient à jour.

Remplir `.env` avec les jetons stockés dans Vault (`secret/projview/server`), depuis une machine qui a le client `vault` :

```sh
vault kv get -field=write_token secret/projview/server   # → PROJVIEW_WRITE_TOKEN
vault kv get -field=read_token  secret/projview/server   # → PROJVIEW_READ_TOKEN
vault kv get -field=discord_webhook secret/projview/server  # → PROJVIEW_DISCORD_WEBHOOK (facultatif)
```

Sans `PROJVIEW_DISCORD_WEBHOOK`, le serveur fonctionne sans alerte (le journal de démarrage indique `"alertes_discord":false`).

En plus des attentes, le serveur alerte quand la lecture des transcriptions semble cassée (D37) : lignes non comprises pour une nouvelle version de Claude Code (une alerte par version), ou session qui enchaîne 3 fins de tour sans consommation reçue (une alerte par session).

Tunnel Cloudflare (D34) : le jeton du tunnel « Docker projview » va dans un fichier à part, lu par le seul conteneur `cloudflared` :

```sh
umask 077
printf 'TUNNEL_TOKEN=%s\n' "$(vault kv get -field=tunnel_token secret/projview/server)" > tunnel.env
```

Puis, au premier déploiement seulement (ensuite, voir « Mise à jour et retour arrière ») :

```sh
docker compose pull
docker compose up -d
docker compose ps          # l'état doit passer à « healthy » en moins d'une minute
docker compose logs --tail 20
```

La base SQLite est dans le volume nommé `projview_projview-data` (fichier `/data/projview.db` dans le conteneur). Les migrations s'appliquent au démarrage.

### Vérifications

Depuis la VM .27 (le jeton d'écriture est déjà dans `~/.config/projview/env`) :

```sh
set -a; . ~/.config/projview/env; set +a
cd ~/projview   # clone du dépôt sur la .27, pour les fichiers d'exemple

curl -s "$PROJVIEW_URL/api/health"
# {"db":"ok","schema":13,"status":"ok","version":"…"}

curl -s -o /dev/null -w '%{http_code}\n' -X POST -d @tests/fixtures/hooks/pre_tool_use.json "$PROJVIEW_URL/api/events"
# 401

curl -s -X POST -H "Authorization: Bearer $PROJVIEW_TOKEN" -d @tests/fixtures/hooks/pre_tool_use.json "$PROJVIEW_URL/api/events"
# {"id":1}

curl -s -H "Authorization: Bearer <read_token>" "$PROJVIEW_URL/api/events?limit=1"
# l'événement, avec --password=[MASQUÉ]
```

### Mise à jour et retour arrière

On ne déploie que des commits de `main`, avec `deploy.sh`, dans `~/projview` sur la VM 104 (récupérer d'abord la dernière version du script et du compose si elles ont changé) :

```sh
./deploy.sh sha-1234567     # image publiée par la CI pour ce commit
./deploy.sh --rollback      # retour à l'image d'avant le dernier déploiement (un second appel revient en avant)
```

Le script :

1. télécharge l'image ;
2. copie la base par `projview-server backup` (copie cohérente, `VACUUM INTO`), dans `sauvegardes/` (les 5 dernières, droits 600) ;
3. lance la nouvelle image sur une copie de cette copie, dans un conteneur jetable en lecture seule comme la production, sans alerte Discord : les migrations y tournent dans les mêmes conditions (incident du 16/12/2026) ;
4. si l'essai répond à `/api/health` en 60 s, écrit le tag dans `.env`, relance le service et attend sa réponse (90 s) ;
5. si l'essai échoue, la production n'est pas touchée ; si la production ne répond pas, l'image précédente est remise en service.

Au premier passage, s'il n'y a pas encore de `PROJVIEW_IMAGE_TAG` dans `.env` (compose sur `:main`), l'image en cours reçoit un tag local `avant-AAAAMMJJ-HHMMSS` pour pouvoir y revenir.

Une migration ne revient pas en arrière : l'image précédente redémarre sur la base migrée (les migrations ne font qu'ajouter). Pour retrouver la base d'avant, arrêter le service et remettre la copie de `sauvegardes/` dans le volume.

### Sauvegarde

La VM 104 est sauvegardée chaque nuit sur le Proxmox Backup Server ; `deploy.sh` garde en plus une copie de la base avant chaque déploiement. Procédures de restauration (copie de `sauvegardes/`, base seule depuis le PBS, VM entière), essai de restauration et agent QEMU : `docs/restauration.md`. Attention : sur la VM 104, Docker est dans `/home/docker-data`, la base est donc dans `/home/docker-data/volumes/projview_projview-data/_data/`.

Copie ponctuelle cohérente, sans arrêter le service (ne pas copier `projview.db` avec `cp` : les dernières écritures sont dans `projview.db-wal`) :

```sh
mkdir -p copie && chmod 777 copie
docker run --rm -v projview_projview-data:/data -v "$PWD/copie":/copie \
  ghcr.io/kylian69/projview-server:"$(sed -n 's/^PROJVIEW_IMAGE_TAG=//p' .env)" backup /data/projview.db /copie/projview-$(date +%F).db
```

## Interface

`http://192.168.1.21:8090/` à la maison, `https://projview.lumero.fr/` de partout (D34) : Cloudflare Access demande d'abord une connexion (une des adresses de la politique « Propriétaire Meniva », code par e-mail ou Google), valable 24 h. Ensuite, à la première visite, coller le jeton de lecture (`read_token`) ; un cookie le remplace pendant 90 jours (D16). Chaque navigateur a sa propre connexion, enregistrée par le serveur : « Déconnexion » la révoque vraiment, et une connexion sans visite depuis 90 jours est effacée (D40). Changer le jeton de lecture déconnecte tous les navigateurs.

Chaque session affiche la jauge de contexte (comme `/context` : rapportée au seuil d'auto-compaction, 400 000 tokens sur un modèle à 1 M) et son coût en équivalent tarif API. La page d'une session ajoute les totaux de tokens, la courbe du contexte avec les compactions, la courbe du coût cumulé et, si la barre d'état projview tourne, son coût et les quotas 5 h / 7 j (D20 à D22).

Le bouton épingle d'une session la garde en tête de l'Accueil, même terminée, sur tous les appareils (D29). La page Réglages (⚙, `#/reglages`) règle les sons joués par la page ouverte : fin du tour, attente d'une action, seuil de contexte (`PROJVIEW_CONTEXT_ALERT`), son, volume, heures de silence, toutes les sessions ou épinglées seulement. Ces réglages sont propres à chaque navigateur ; sur iPhone, toucher la page une fois pour autoriser le son (D30).

### Application installable et notifications push (phase 10, D42)

Sur iPhone (iOS 16.4 ou plus) : ouvrir projview dans Safari, bouton Partager, « Sur l'écran d'accueil », puis l'ouvrir depuis son icône. Il s'ouvre en plein écran et son icône porte un badge : le nombre de sessions qui demandent une action (même compte que « à traiter »). Dans Réglages, « Activer sur cet appareil » demande la permission d'iOS ; chaque appareil choisit ensuite ses types de notification (par défaut : demande d'autorisation, question, limite, reprise, erreur ; fin de tour et contexte à cocher), ses heures de silence et, au besoin, un texte neutre. Le bouton « Notification d'essai » en envoie une tout de suite ; les autres appareils abonnés sont listés et peuvent être retirés.

Une notification ne contient jamais de commande, de prompt ni de chemin : le projet, l'agent (Claude Code ou Codex) et ce qui se passe. La toucher ouvre la session ; autoriser y demande le PIN (D40). Une notification par attente et par appareil ; à l'ouverture de l'application, celles des attentes réglées ailleurs sont retirées. Limite d'iOS : le badge ne baisse pas tant que l'application est fermée, il se recale à son ouverture ou à la notification suivante.

Côté serveur, il faut une clé VAPID :

```sh
docker run --rm ghcr.io/kylian69/projview-server:sha-XXXXXXX vapid-keys
```

La clé privée va dans Vault (`secret/projview/server`, clé `vapid_private_key`, par `vault kv put` avec toutes les clés existantes) puis dans le `.env` du serveur (`PROJVIEW_VAPID_PRIVATE_KEY`). Le sujet VAPID est `PROJVIEW_PUBLIC_URL`, qui doit alors être en `https://` (sinon `PROJVIEW_VAPID_SUBJECT`). Changer la clé oblige chaque appareil à réactiver les notifications. Le serveur n'envoie qu'aux services de push connus (Apple, Google, Mozilla, Microsoft). Discord reste en place ; pour n'utiliser que le push, laisser `PROJVIEW_DISCORD_WEBHOOK` vide.

Une session arrêtée par une limite d'usage passe « en pause », avec l'heure de la reprise automatique. Le bouton « Annuler la reprise » l'annule, et « Reprendre automatiquement » la rétablit (D32).

### Ouvrir la session dans Claude ou ChatGPT (phase 13)

La page Session propose un lien vers la conversation d'origine :

| projview ouvert dans | Claude Code | Codex |
|---|---|---|
| un navigateur | page web claude.ai | page chatgpt.com, qui lance l'app ChatGPT |
| l'icône de l'écran d'accueil (PWA) | app Claude | app ChatGPT |

- Claude Code : la session doit être ouverte par Remote Control (service `claude-rc@` ou `/remote-control`). Le client lit son identifiant dans `~/.claude/sessions/<pid>.json`, un format non documenté par Anthropic : s'il change, le lien disparaît, sans autre effet. Une session déjà ouverte l'obtient au message suivant, une fois le client à jour.
- Codex : l'identifiant du fil suffit. ChatGPT n'a pas de page web pour lire un fil local.
- Si l'icône ouvre une page de connexion au lieu de l'app : appuyer longuement sur le bouton, puis choisir « Ouvrir dans “Claude” ». Les appuis suivants ouvrent de nouveau l'app (constaté le 22/12/2026).
- Sans identifiant sûr, il n'y a pas de lien. Il n'ouvre la conversation que si l'appareil est connecté au bon compte.

### Réglages du serveur (phase 2)

| Variable | Défaut | Rôle |
| --- | --- | --- |
| `PROJVIEW_CONTEXT_ALERT` | vide (désactivée) | alerte Discord quand le contexte d'une session dépasse ce pourcentage, par exemple `80` |
| `PROJVIEW_PRICING_FILE` | vide | fichier JSON de tarifs (dollars par million de tokens) qui complète ou remplace la table intégrée, par exemple `{"claude-opus-5-5": {"input": 4, "output": 20, "cache_read": 0.2}}` |
| `PROJVIEW_EVENTS_RETENTION_DAYS` | `30` | âge au-delà duquel les événements du fil sont supprimés (purge quotidienne ; `0` : jamais) |
| `PROJVIEW_TZ` | `Europe/Paris` | fuseau des jours et des heures des statistiques (D38) |
| `PROJVIEW_HISTORY_RETENTION_DAYS` | `0` | âge au-delà duquel l'historique (prompts, commandes, fichiers) est supprimé ; `0` : jamais (D39) |
| `PROJVIEW_DIGEST_AT` | vide (désactivé) | heure (`HH:MM`, fuseau `PROJVIEW_TZ`) du résumé quotidien de la veille sur Discord, par exemple `08:30` (phase 10) |
| `PROJVIEW_MOBILE_TOKEN` | vide (désactivé) | jeton de l'app iOS, valable pour `GET /api/mobile/summary` seulement (Vault : `mobile_token`, 32 caractères minimum, différent des autres jetons) ; iPhone perdu : changer cette seule valeur (D45) |
| `PROJVIEW_MOBILE_TLS_KEY` | vide (port fermé) | clé du port HTTPS local de l'app iOS (Vault : `mobile_tls_key`), produite par `projview-server mobile-key` ; demande `PROJVIEW_MOBILE_TOKEN`. Ce port ne sert que `GET /api/mobile/summary` ; l'app vérifie l'empreinte publique, écrite dans le journal de démarrage (`mobile_tls`). Changer la clé oblige à réinstaller l'app (D46) |
| `PROJVIEW_MOBILE_TLS_ADDR` | `:8443` | adresse d'écoute de ce port |

Le résumé quotidien donne le coût de la veille comparé à la moyenne des sept jours d'avant, le nombre de sessions Claude Code et Codex (coût de Codex en équivalent API), les prompts, le temps de travail, les limites atteintes, les attentes encore ouvertes, les projets de la journée et l'avancement des projets actifs. Il ne contient ni prompt, ni commande, ni chemin. Il part une seule fois par jour (table `digests`), rien n'est envoyé pour un jour sans activité, et un serveur arrêté à l'heure prévue l'envoie à son démarrage s'il est encore avant midi. Il demande `PROJVIEW_DISCORD_WEBHOOK`.

## API

« Lecture » : jeton de lecture en `Authorization: Bearer`, ou cookie posé par `/api/login`.

| Route | Accès | Rôle |
| --- | --- | --- |
| `GET /api/health` | libre | état du serveur et de la base, version, version du schéma |
| `POST /api/events` | écriture | enregistre un événement (enveloppe D15, `uid` facultatif D17) ; 201, 200 si doublon, 400, 401, 413 |
| `POST /api/events/batch` | écriture | `{"events":[…]}`, 500 au plus, 8 Mio ; réponse `{"accepted","duplicates","rejected"}` |
| `GET /api/events?limit=N` | lecture | derniers événements (1 ≤ N ≤ 500, 50 par défaut) |
| `GET /api/sessions` | lecture | sessions ouvertes, épinglées et fermées depuis 24 h, compteur `todo` |
| `GET /api/sessions/{id}` | lecture | une session et les tâches de l'agent |
| `GET /api/sessions/{id}/events?before=ID&limit=N` | lecture | fil d'événements, du plus récent au plus ancien |
| `GET /api/sessions/{id}/files` | lecture | `{"files":[{"path","count","last_at","url"}]}` : fichiers modifiés par la session (outils d'édition de Claude Code), lien GitHub quand le dépôt y est |
| `GET /api/sessions/{id}/commits` | lecture | `{"commits":[…]}` : commits faits pendant la session (même machine, même dépôt de travail, de 1 min avant le début à 2 min après le dernier événement) |
| `GET /api/sessions/{id}/usage` | lecture | courbe de consommation (un point par message API, 5 000 au plus, cumuls exacts) et compactions |
| `PUT /api/sessions/{id}/pin`, `DELETE …/pin` | lecture + `X-Projview: 1` | épingle ou désépingle une session (D29) ; 403 sans l'en-tête ou depuis une autre origine |
| `GET /api/notifications` | lecture | dernière notification de chaque conversation, non lues d'abord |
| `PUT /api/notifications/{session}/read` | lecture + `X-Projview: 1` | `{"key"}` : marque comme lue la notification vue ; une plus récente reste non lue |
| `PUT /api/notifications/read` | lecture + `X-Projview: 1` | `{"until"}` : marque comme lues celles créées jusqu'à cette date |
| `PUT /api/sessions/{id}/autoresume`, `DELETE …/autoresume` | lecture + `X-Projview: 1` | rétablit ou annule la reprise automatique d'une session en pause (D32) |
| `GET /api/sessions/{id}/autoresume` | écriture | `{"cancelled"}` : consultée par `projview resume-wait` avant de réveiller la session |
| `POST /api/analyses` | écriture | enregistre une analyse de `projview analyse` (enveloppe contenant un `projview:analysis`) ; 404 si le projet est inconnu (D33) |
| `GET /api/projects/lookup?key=…` | écriture | `{"id","registered"}` : le client vérifie qu'un projet est enregistré avant de l'analyser |
| `GET /api/projects/{id}/analyses?limit=N` | lecture | analyses du projet, des plus récentes aux plus anciennes (20 par défaut, 200 au plus) |
| `POST /api/projects` | écriture | enregistre un projet (enveloppe contenant un `projview:snapshot`) ; réponse `{"id"}` |
| `GET /api/projects` | lecture | projets enregistrés et non enregistrés, avec stack, avancement et sessions actives |
| `GET /api/projects/{id}` | lecture | un projet, ses racines et le dernier instantané détaillé de chacune |
| `GET /api/projects/{id}/timeline` | lecture | commits (2 000 au plus), sessions (500 au plus) et points d'avancement |
| `GET /api/projects/{id}/sessions?before=DATE&limit=N` | lecture | sessions du projet, des plus récentes aux plus anciennes |
| `POST /api/permissions` | écriture | `{"machine","wait_s","event"}` : enregistre une demande d'autorisation (`PermissionRequest`) ; 200 `{"status":"disabled"}` si le projet n'a pas la fonction, sinon 201 `{"id","status","expires_at"}` (D36) |
| `GET /api/permissions/{id}/wait?timeout=S` | écriture | attente longue (25 s au plus) de la réponse : `pending`, `allowed`, `denied`, `expired`, `answered_elsewhere` |
| `GET /api/permissions` | lecture | demandes en attente |
| `GET /api/stats?from=&to=&project=&machine=` | lecture | statistiques de la période (jours `AAAA-MM-JJ` du fuseau `PROJVIEW_TZ`, `to` compris ; sans `from` : depuis la première donnée ; `project=none` : hors projet) (D38) |
| `GET /api/history?q=&kind=&project=&machine=&from=&to=&before=` | lecture | sans `q`, journal des sessions ; avec `q`, sessions trouvées et extraits (passages entre les caractères 0x02 et 0x03) ; `kind` : `prompt`, `command`, `file`, `title`, `task` séparés par des virgules ; `before` : curseur `next` de la page précédente (D39) |
| `PUT /api/permissions/{id}` | lecture + `X-Projview: 1` | `{"decision":"allow"\|"deny"}` ; 409 si la demande est close |
| `PUT /api/projects/{id}/remote-permissions`, `DELETE …` | lecture + `X-Projview: 1` | active ou coupe les autorisations depuis projview pour un projet |
| `GET /api/stream` | lecture | flux SSE : `hello`, `session`, `event`, `project`, `permission`, battement toutes les 25 s |
| `GET /api/push` | lecture | `{"enabled","public_key","kinds","defaults","devices"}` : clé VAPID publique et appareils abonnés (sans leur adresse ni leurs clés) |
| `POST /api/push/subscriptions` | lecture + `X-Projview: 1` | `{"endpoint","keys":{"p256dh","auth"},"label","prefs"}` : abonne cet appareil (ou met à jour ses clés) ; 400 si l'adresse n'est pas celle d'un service de push connu, 409 sans clé VAPID |
| `PUT /api/push/subscriptions/{id}`, `DELETE …` | lecture + `X-Projview: 1` | `{"label","prefs":{"kinds","quiet_from","quiet_to","neutral"}}` : réglages d'un appareil, ou retrait |
| `POST /api/push/subscriptions/{id}/test` | lecture + `X-Projview: 1` | notification d'essai ; 410 si l'abonnement a expiré (appareil retiré) |
| `GET /api/badge` | lecture | `{"todo"}` : nombre de sessions qui demandent une action |
| `GET /api/mobile/summary` | mobile (Bearer seul) | résumé pour l'app iOS (D45) : `{"generated_at","waiting","active","sessions"}`, 8 sessions au plus, moins de 4 Ko, sans chemin, prompt ni commande ; exemple dans `tests/fixtures/mobile-summary.json` ; 404 sans `PROJVIEW_MOBILE_TOKEN`. En-tête facultatif `X-Projview-App-Expires` (RFC 3339) : fin de validité de l'app, pour les rappels Discord à 48 h, à 24 h et à l'expiration (D54) |
| `GET /api/me` | lecture | `{"ok", "context_alert"}` : vérifie la connexion, seuil de contexte du serveur |
| `POST /api/login`, `POST /api/logout` | libre | pose ou efface le cookie de l'interface |
| `GET /` | libre | interface web |

## Développement local

Prérequis : Go (voir `go.mod`), Node 24, `golangci-lint` (même version que la CI, `.github/workflows/ci.yml`).

```sh
make check        # gofmt, go vet, golangci-lint, go test -race, lint/tests/build web
make build        # bin/projview-server et bin/projview

PROJVIEW_ADDR=127.0.0.1:18090 PROJVIEW_DB=/tmp/projview.db \
PROJVIEW_WRITE_TOKEN=ecriture-locale-0123456789 PROJVIEW_READ_TOKEN=lecture-locale-0123456789 \
  ./bin/projview-server
```

## Client (machines émettrices)

### Installation

Depuis un clone du dépôt (Go requis) :

```sh
make install-client          # → ~/.local/bin/projview
```

Ou télécharger le binaire de sa plateforme dans la dernière release GitHub (`https://github.com/kylian69/projview/releases`) : `projview-linux-amd64`, `projview-darwin-arm64` (Mac Apple Silicon), `projview-darwin-amd64` (Mac Intel), `projview-windows-amd64.exe`, etc. Les sommes sont dans `SHA256SUMS` (D35).

macOS :

```sh
mkdir -p ~/.local/bin && cd ~/.local/bin
curl -fsSLO https://github.com/kylian69/projview/releases/latest/download/projview-darwin-arm64
curl -fsSLO https://github.com/kylian69/projview/releases/latest/download/SHA256SUMS
grep darwin-arm64 SHA256SUMS | shasum -a 256 -c - && rm SHA256SUMS
mv projview-darwin-arm64 projview && chmod +x projview
xattr -d com.apple.quarantine projview 2>/dev/null   # binaire non signé
./projview version
```

Ajouter `~/.local/bin` au `PATH` s'il n'y est pas (`~/.zshrc`).

Windows (PowerShell) :

```powershell
$dir = "$env:LOCALAPPDATA\Programs\projview"
New-Item -ItemType Directory -Force $dir | Out-Null
$base = "https://github.com/kylian69/projview/releases/latest/download"
Invoke-WebRequest "$base/projview-windows-amd64.exe" -OutFile "$dir\projview.exe"
Invoke-WebRequest "$base/SHA256SUMS" -OutFile "$dir\SHA256SUMS"
(Get-FileHash "$dir\projview.exe").Hash.ToLower()   # à comparer à la ligne windows-amd64 de SHA256SUMS
[Environment]::SetEnvironmentVariable("Path", "$([Environment]::GetEnvironmentVariable('Path','User'));$dir", "User")
& "$dir\projview.exe" version
```

Le binaire n'est pas signé : SmartScreen peut demander une confirmation au premier lancement.

Configuration dans `~/.config/projview/env` (droits 600 ; sous Windows `%USERPROFILE%\.config\projview\env`, protégé par le profil), lue aussi par les sessions lancées par systemd :

```sh
PROJVIEW_URL=http://192.168.1.21:8090
PROJVIEW_TOKEN=<write_token>
```

Machine qui sort de la maison (D55) : passer par le tunnel, en HTTPS, avec un jeton de service Cloudflare Access propre à la machine.

```sh
PROJVIEW_URL=https://projview.lumero.fr
PROJVIEW_TOKEN=<write_token>
PROJVIEW_ACCESS_CLIENT_ID=<identifiant du jeton de service>
PROJVIEW_ACCESS_CLIENT_SECRET=<secret du jeton de service>
PROJVIEW_MACHINE=<nom affiché, facultatif>
```

- Avec un jeton Access, le client refuse toute adresse qui n'est pas en `https://`. Ne pas utiliser l'adresse locale sur un ordinateur portable : le jeton d'écriture partirait en clair vers l'appareil qui a la même adresse sur un autre réseau.
- Access n'ouvre que l'envoi (`/api/events/batch`). l'enregistrement manuel (`projview DOSSIER`), `projview analyse`, la réponse aux autorisations et l'annulation d'une reprise depuis le téléphone ne marchent pas par ce chemin : installer les hooks avec `--no-resume`. Le projet se crée ou se rattache seul, par son remote Git.
- `projview status` vérifie les deux jetons par un lot vide, sans rien enregistrer.

Dossiers exclus (facultatif) : un chemin par ligne dans `~/.config/projview/exclude` (`~` accepté). Aucun événement n'est envoyé pour une session dont le dossier est dessous.

### Hooks Claude Code

```sh
projview install --dry-run   # affiche le différentiel de ~/.claude/settings.json, n'écrit rien
projview install             # même différentiel, puis demande confirmation
```

Sous Windows, les hooks sont écrits en forme exécutable (`"command": "C:/…/projview.exe", "args": ["hook"]`), sans shell, et la barre d'état avec des barres obliques, précédée de `&` si Git Bash est absent (D35). Les fins de ligne CRLF du fichier sont gardées.

L'installation garde l'ordre et le contenu des clés existantes et ne touche pas aux autres hooks. Elle ajoute, pour chacun des 17 événements suivis, un hook `command` asynchrone `"<chemin>/projview" hook`, et la barre d'état `"<chemin>/projview" statusline` (`--no-statusline` pour ne pas y toucher). Elle ajoute aussi le hook de reprise automatique : `StopFailure`, `matcher` `rate_limit`, `asyncRewake`, `timeout` 90000 s, `"<chemin>/projview" resume-wait` (`--no-resume` pour ne pas l'installer). Une barre d'état déjà configurée est enveloppée : elle continue de s'afficher, et `uninstall` la remet telle quelle. Avant d'écrire, elle sauvegarde le fichier (`settings.json.bak-AAAAMMJJ-HHMMSS`, droits 600). Relancer `install` ne change rien ; après un déplacement du binaire, elle met le chemin à jour. `projview uninstall` retire uniquement les entrées de projview, avec la même procédure.

Claude Code recharge normalement `settings.json` tout seul ; sinon, relancer les sessions ouvertes.

### Répondre aux autorisations depuis projview (facultatif)

Il faut d'abord, sur le serveur, un code PIN de 6 chiffres, demandé à chaque autorisation (D40). Sans PIN configuré, projview ne peut que refuser. Le serveur n'en garde que l'empreinte :

```sh
read -rsp 'PIN : ' p; echo
printf '%s\n%s\n' "$p" "$p" | docker run --rm -i ghcr.io/kylian69/projview-server:<tag> pin-hash; unset p
# → pbkdf2-sha256$600000$…  à ranger dans Vault (secret/projview/server, clé permission_pin_hash),
#   puis dans le .env du serveur : PROJVIEW_PERMISSION_PIN_HASH='pbkdf2-sha256$…' (entre apostrophes : la valeur contient des $)
```

Après 5 PIN incorrects d'affilée, les autorisations depuis projview sont bloquées 15 min et une alerte part sur Discord. Refuser ne demande pas de PIN. Un PIN de 6 chiffres se retrouve vite à partir de son empreinte : celle-ci reste un secret (Vault, `.env` en 600).

Ensuite, la fonction est coupée par défaut, à deux endroits (D36) :

1. Sur la machine : `projview install --permissions` ajoute un hook synchrone `PermissionRequest`, `timeout` 660 s, `"<chemin>/projview" permission` (même procédure : différentiel, sauvegarde, confirmation ; `--no-permissions` le retire, et un `install` ordinaire le garde s'il est déjà là). Puis `PROJVIEW_PERMISSIONS=1` dans `~/.config/projview/env`.
2. Dans projview : page du projet, « Autorisations depuis projview ».

Quand Claude Code demande une autorisation, la carte de la session montre la commande avec Autoriser / Refuser, à confirmer ; autoriser demande le PIN. La boîte de dialogue habituelle reste affichée : le premier qui répond l'emporte. Sans réponse en 10 min, ou si le serveur est injoignable, `projview permission` sort sans rien décider. Jamais d'« autoriser toujours ». En mode `auto`, Claude Code décide seul et aucune demande n'arrive.

### Enregistrer un projet

```sh
cd ~/homelab_infra
projview --dry-run   # affiche le JSON qui serait envoyé et les sessions passées trouvées, n'envoie rien
projview             # enregistre le projet, importe ses sessions passées, affiche l'adresse de sa page
```

`projview [--dry-run] [--no-history] [DOSSIER]` : sans dossier, le dossier courant. Un dépôt sans remote, ou un dossier hors Git, est accepté (clé `machine:/chemin`). Les autres worktrees du dépôt sont déclarés comme emplacements du projet : leurs sessions, passées et futures, y sont rattachées (D31). La commande envoie : sujets des commits, intitulés des cases à cocher et des TODO, premier paragraphe du README, et, pour chaque session passée (90 jours, 200 au plus), son titre ou son premier prompt ; tout est masqué. Les hooks envoient ensuite un instantané au plus toutes les 5 min par dépôt (début et fin de session). Rien n'est envoyé pour un dossier exclu ni avec `PROJVIEW_DISABLE=1`.

Pour essayer la commande contre un autre serveur (par exemple en local), utiliser un cache séparé : `XDG_CACHE_HOME=/tmp/essai projview …`. Sinon la consommation des sessions importées est marquée comme lue et ne partira plus vers le vrai serveur (D27).

### Analyser un projet

```sh
cd ~/homelab_infra
projview analyse --dry-run   # affiche le prompt et la commande claude, n'appelle pas Claude
projview analyse             # analyse par Claude, envoyée au serveur, résumé dans le terminal
```

`projview analyse [--dry-run] [--model M] [--budget USD] [DOSSIER]` : le projet doit d'abord être enregistré avec `projview`. La commande lance `claude -p` en mode sans extension (`--safe-mode`), avec des outils en lecture seule (Read, Glob, Grep), un budget de 2 $ estimés et 20 tours au plus. Compter 20 à 60 s. La session lancée ne remonte pas dans projview et ne laisse pas de transcription. Le résultat s'affiche sur la page Projet (carte « Analyse ») avec la comparaison avec l'analyse précédente (D33).

Réglages facultatifs dans `~/.config/projview/env` :

| Variable | Défaut | Rôle |
| --- | --- | --- |
| `PROJVIEW_ANALYSE_MODEL` | modèle de Claude Code | modèle de l'analyse, par exemple `sonnet` |
| `PROJVIEW_ANALYSE_BUDGET` | `2` | plafond estimé en dollars par analyse (0 à 50) |
| `PROJVIEW_ANALYSE_AUTO` | désactivée | `1` : analyse automatique à la fin d'une session, au plus une par jour et par projet, seulement s'il y a un nouveau commit ; journal `~/.cache/projview/analyse.log` |

### Fonctionnement et diagnostic

- `projview hook` sort toujours avec le code 0 et rend la main en 2 s au plus. Si le serveur ne répond pas, l'événement va dans `~/.cache/projview/queue/` et part avec l'événement suivant.
- Le hook lit aussi la transcription de la session (`~/.claude/projects/…`) : il n'en envoie que des chiffres (tokens par message, appels d'outils, compactions, modèle, version de Claude Code), jamais le texte. Position de lecture : `~/.cache/projview/transcripts/`.
- `projview statusline` affiche la barre enveloppée, ou `projview · ctx 9 % · 0,01 $ · <modèle>`, et envoie au plus toutes les 5 s un instantané (coût, contexte, quotas). Elle ne tourne que dans le terminal interactif : les sessions Remote Control n'en ont pas, leur jauge vient de la transcription.
- La fenêtre d'auto-compaction réglée (`autoCompactWindow` dans `settings.json` ou `CLAUDE_CODE_AUTO_COMPACT_WINDOW`) est transmise pour que la jauge suive `/context`.
- `projview resume-wait` : après une limite d'usage, attend sa levée (plus 1 min), vérifie auprès du serveur que la reprise n'a pas été annulée, puis sort avec le code 2. Claude Code réveille alors la session avec un message de reprise. Pas de reprise au-delà de 24 h ni après 3 reprises de suite. `PROJVIEW_AUTORESUME=0` dans `~/.config/projview/env` la coupe sur la machine (D32). Pour Codex, la reprise est désactivée sauf avec `PROJVIEW_CODEX_AUTORESUME=1` ([docs/codex.md](codex.md)).
- `projview permission` : sort toujours avec le code 0 ; n'écrit une décision que si elle vient de projview. Rien ne se passe sans `PROJVIEW_PERMISSIONS=1`, pour un dossier exclu, ou avec `PROJVIEW_DISABLE=1`.
- `PROJVIEW_DISABLE=1` : rien n'est envoyé (sessions lancées par `projview analyse`).
- `projview status` : configuration (sans afficher le jeton), santé du serveur, taille de la file d'attente, qu'il envoie si le serveur répond.
- Erreurs : `~/.cache/projview/hook.log` (sans contenu d'événement ni jeton).
