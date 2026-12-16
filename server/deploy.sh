#!/usr/bin/env bash
# Déploie une image de projview-server sur la VM 104, en essayant d'abord la
# nouvelle image (et ses migrations) sur une copie de la base, dans un
# conteneur jetable en lecture seule comme la production (incident du
# 16/12/2026, revue du 16/12/2026).
#
# Usage, dans le dossier du compose (~/projview sur la VM 104) :
#   ./deploy.sh sha-1234567    déploie cette image
#   ./deploy.sh --rollback     revient à l'image d'avant le dernier déploiement
#
# Étapes : téléchargement de l'image ; copie cohérente de la base (gardée dans
# sauvegardes/, les 5 dernières) ; essai sur une copie de la copie ; si l'essai
# répond, mise en service (tag écrit dans .env) et vérification ; sinon, ou si
# la production ne répond pas, retour à l'image précédente.
set -euo pipefail

IMAGE=${PROJVIEW_IMAGE:-ghcr.io/kylian69/projview-server}
VOLUME=${PROJVIEW_VOLUME:-projview_projview-data}
CONTAINER=${PROJVIEW_CONTAINER:-projview}
TRIAL=projview-essai
ENV_FILE=.env
PREV_FILE=.env.previous
BACKUPS=sauvegardes
TRIAL_WAIT=${PROJVIEW_TRIAL_WAIT:-60}
PROD_WAIT=${PROJVIEW_PROD_WAIT:-90}

cd "$(dirname "$0")"

say() { printf '%s\n' "deploy : $*"; }
die() {
	printf '%s\n' "deploy : $*" >&2
	exit 1
}

# Tag actuel dans .env (sans guillemets), vide s'il n'y en a pas.
current_tag() {
	sed -n -E "s/^PROJVIEW_IMAGE_TAG=['\"]?([^'\"]*)['\"]?$/\1/p" "$ENV_FILE" | tail -n 1
}

# Écrit le tag dans .env, en gardant les autres lignes et les droits du fichier.
set_tag() {
	if grep -q -E '^PROJVIEW_IMAGE_TAG=' "$ENV_FILE"; then
		sed -i -E "s|^PROJVIEW_IMAGE_TAG=.*|PROJVIEW_IMAGE_TAG=$1|" "$ENV_FILE"
	else
		printf 'PROJVIEW_IMAGE_TAG=%s\n' "$1" >>"$ENV_FILE"
	fi
}

# Attend que le conteneur réponde à /api/health (healthcheck du binaire).
wait_ready() {
	local name=$1 seconds=$2 i
	for ((i = 0; i < seconds; i++)); do
		if docker exec "$name" /projview-server healthcheck >/dev/null 2>&1; then
			return 0
		fi
		if [[ $(docker inspect -f '{{.State.Running}}' "$name" 2>/dev/null || echo false) != true ]]; then
			return 1
		fi
		sleep 1
	done
	return 1
}

# Met en service un tag et vérifie que la production répond.
start_prod() {
	set_tag "$1"
	docker compose up -d "$CONTAINER"
	wait_ready "$CONTAINER" "$PROD_WAIT"
}

# Tag de l'image en service. Sans tag dans .env (compose sur :main, avant
# l'épinglage), l'image en cours reçoit un tag local pour pouvoir y revenir.
previous_tag() {
	local tag
	tag=$(current_tag)
	if [[ -n $tag ]]; then
		printf '%s\n' "$tag"
		return
	fi
	local id
	id=$(docker inspect -f '{{.Image}}' "$CONTAINER" 2>/dev/null) || die "aucun tag dans $ENV_FILE et conteneur $CONTAINER introuvable"
	tag="avant-$(date +%Y%m%d-%H%M%S)"
	docker tag "$id" "$IMAGE:$tag"
	printf '%s\n' "$tag"
}

rollback() {
	[[ -s $PREV_FILE ]] || die "aucun déploiement précédent ($PREV_FILE absent)"
	local tag cur
	tag=$(cat "$PREV_FILE")
	cur=$(current_tag)
	say "retour à $tag"
	start_prod "$tag" || die "l'image $tag ne répond pas non plus : voir docker compose logs $CONTAINER"
	# Un second --rollback revient à l'image quittée.
	[[ -z $cur ]] || printf '%s\n' "$cur" >"$PREV_FILE"
	say "en service : $tag"
}

# Dossier de travail (global : nettoyé par le piège de sortie).
work=""

deploy() {
	local tag=$1 prev stamp
	[[ $tag =~ ^[A-Za-z0-9_.-]+$ ]] || die "tag invalide : $tag"
	[[ -f $ENV_FILE ]] || die "$ENV_FILE absent"

	say "téléchargement de $IMAGE:$tag"
	docker pull "$IMAGE:$tag"
	prev=$(previous_tag)
	[[ $prev != "$tag" ]] || die "$tag est déjà en service"

	work=$(mktemp -d)
	chmod 777 "$work" # l'image tourne sous l'uid 65532
	trap 'docker rm -f "$TRIAL" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

	say "copie de la base"
	docker run --rm -v "$VOLUME":/data -v "$work":/copie "$IMAGE:$tag" \
		backup /data/projview.db /copie/avant.db
	mkdir -p "$BACKUPS"
	stamp=$(date +%Y%m%d-%H%M%S)
	cp "$work/avant.db" "$BACKUPS/projview-$stamp-$prev.db"
	chmod 600 "$BACKUPS/projview-$stamp-$prev.db"
	# shellcheck disable=SC2012 # noms maîtrisés, sans espace
	ls -1t "$BACKUPS"/projview-*.db | tail -n +6 | xargs -r rm -f
	# docker run --env-file ne retire pas les guillemets (Compose, si) : copie
	# sans guillemets, par ex. pour l'empreinte du PIN qui contient des $.
	(
		umask 077
		sed -E "s/^([A-Za-z_][A-Za-z0-9_]*)='(.*)'$/\1=\2/; s/^([A-Za-z_][A-Za-z0-9_]*)=\"(.*)\"$/\1=\2/" "$ENV_FILE" >"$work/env"
	)
	mkdir "$work/essai"
	chmod 777 "$work/essai"
	cp "$work/avant.db" "$work/essai/projview.db"
	chmod 666 "$work/essai/projview.db"

	say "essai de $tag sur la copie (lecture seule, sans alerte)"
	docker rm -f "$TRIAL" >/dev/null 2>&1 || true
	docker run -d --name "$TRIAL" --read-only --cap-drop ALL --security-opt no-new-privileges:true \
		--env-file "$work/env" -e PROJVIEW_DB=/essai/projview.db -e PROJVIEW_DISCORD_WEBHOOK= \
		-v "$work/essai":/essai "$IMAGE:$tag" >/dev/null
	if ! wait_ready "$TRIAL" "$TRIAL_WAIT"; then
		docker logs --tail 30 "$TRIAL" >&2 || true
		die "l'essai de $tag a échoué : production inchangée ($prev)"
	fi
	say "essai réussi : $(docker exec "$TRIAL" /projview-server version 2>/dev/null || echo '?')"
	docker rm -f "$TRIAL" >/dev/null

	say "mise en service de $tag (précédente : $prev)"
	if ! start_prod "$tag"; then
		docker compose logs --tail 30 "$CONTAINER" >&2 || true
		say "$tag ne répond pas : retour à $prev"
		start_prod "$prev" || die "l'image $prev ne répond pas non plus : voir docker compose logs $CONTAINER"
		die "déploiement de $tag annulé, $prev remise en service"
	fi
	printf '%s\n' "$prev" >"$PREV_FILE"
	say "en service : $tag ($BACKUPS/projview-$stamp-$prev.db : base d'avant le déploiement)"
}

case ${1:-} in
--rollback) rollback ;;
"" | -h | --help) sed -n '2,15p' "$0" ;;
*) deploy "$1" ;;
esac
