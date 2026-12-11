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
curl -fsSL -o .env https://raw.githubusercontent.com/kylian69/projview/main/.env.example
chmod 600 .env
```

Remplir `.env` avec les jetons stockés dans Vault (`secret/projview/server`), depuis une machine qui a le client `vault` :

```sh
vault kv get -field=write_token secret/projview/server   # → PROJVIEW_WRITE_TOKEN
vault kv get -field=read_token  secret/projview/server   # → PROJVIEW_READ_TOKEN
```

Puis :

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
# {"db":"ok","schema":1,"status":"ok","version":"…"}

curl -s -o /dev/null -w '%{http_code}\n' -X POST -d @tests/fixtures/hooks/pre_tool_use.json "$PROJVIEW_URL/api/events"
# 401

curl -s -X POST -H "Authorization: Bearer $PROJVIEW_TOKEN" -d @tests/fixtures/hooks/pre_tool_use.json "$PROJVIEW_URL/api/events"
# {"id":1}

curl -s -H "Authorization: Bearer <read_token>" "$PROJVIEW_URL/api/events?limit=1"
# l'événement, avec --password=[MASQUÉ]
```

### Mise à jour et retour arrière

```sh
cd ~/projview
docker compose pull && docker compose up -d
```

Pour revenir à une version précise, remplacer `:main` par `:sha-<7 caractères>` dans `docker-compose.yml`.

### Sauvegarde

```sh
docker run --rm -v projview_projview-data:/data -v "$PWD":/backup alpine \
  sh -c 'cp /data/projview.db /backup/projview-$(date +%F).db'
```

(Copie à chaud acceptable pour l'instant ; une sauvegarde cohérente avec `VACUUM INTO` arrivera avec la rétention.)

## API (phase 0)

| Route | Jeton | Rôle |
| --- | --- | --- |
| `GET /api/health` | aucun | état du serveur et de la base, version, version du schéma |
| `POST /api/events` | écriture | enregistre un événement (enveloppe décrite en D15) ; 201, 400, 401, 413 |
| `GET /api/events?limit=N` | lecture | derniers événements (1 ≤ N ≤ 500, 50 par défaut) |
| `GET /` | aucun | interface web (provisoire) |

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

Arrive en phase 1 (`projview hook`, `projview install`). En phase 0, les binaires `projview` (Linux, macOS, Windows ; amd64 et arm64) sont produits par la CI comme artefacts et ne font qu'afficher leur version.
