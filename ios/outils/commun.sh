# Fonctions du renouvellement de l'app iPhone (11.4), chargées par renouveler.sh.
# Compatible avec le bash 3.2 de macOS. Aucun identifiant n'est journalisé.

APP_ID=fr.lumero.projview
BASE="${PROJVIEW_RENOUV_DIR:-$HOME/Library/Application Support/projview-renouvellement}"
PROFILS="${PROJVIEW_PROFILS_DIR:-$HOME/Library/Developer/Xcode/UserData/Provisioning Profiles}"
SRC="$BASE/src"
COTE="$BASE/profils-de-cote"
APP="$BASE/dd/Build/Products/Debug-iphoneos/ProjviewApp.app"
SEUIL=$((48 * 3600))
ESSAIS_MAX=3
ATTENTE="${PROJVIEW_ATTENTE:-60}"

# Retire Team ID, UDID et UUID d'un texte.
masquer() {
  sed -E -e 's/[0-9A-Fa-f]{8}-([0-9A-Fa-f]{4}-){3}[0-9A-Fa-f]{12}/<id>/g' \
    -e 's/[0-9A-Fa-f]{8}-[0-9A-Fa-f]{16}/<id>/g' \
    -e 's/(^|[^A-Za-z0-9])[A-Z0-9]{10}([^A-Za-z0-9]|$)/\1<id>\2/g'
}

noter() {
  local ligne
  ligne="$(date '+%Y-%m-%d %H:%M:%S') $(printf '%s' "$*" | masquer)"
  echo "$ligne"
  echo "$ligne" >> "$BASE/journal.log"
  if [ "$(wc -l < "$BASE/journal.log")" -gt 1000 ]; then
    tail -n 800 "$BASE/journal.log" > "$BASE/journal.tmp" && mv "$BASE/journal.tmp" "$BASE/journal.log"
  fi
}

notifier() {
  [ -n "${PROJVIEW_SANS_NOTIF:-}" ] && return 0
  osascript -e 'on run a' -e 'display notification (item 1 of a) with title "projview (iPhone)"' \
    -e 'end run' "$1" >/dev/null 2>&1 || true
}

# Échec : journal à chaque fois, notification une fois par jour et par motif.
echec() {
  local cle="$1" vu="$BASE/notifies"
  shift
  noter "ÉCHEC : $*"
  if ! grep -qx "$(date +%F) $cle" "$vu" 2>/dev/null; then
    echo "$(date +%F) $cle" >> "$vu"
    notifier "Renouvellement : $*"
  fi
}

lisible() { date -r "$1" '+%d/%m/%Y %H:%M'; }

# Date d'expiration (secondes) d'un profil ; échoue si elle est illisible.
expiration_profil() {
  local iso
  iso="$(security cms -D -i "$1" 2>/dev/null | plutil -extract ExpirationDate raw - 2>/dev/null)" || return 1
  date -j -u -f '%Y-%m-%dT%H:%M:%SZ' "$iso" +%s 2>/dev/null
}

# La plus proche des deux échéances : l'app et son extension de widgets.
expiration_app() {
  local a w
  a="$(expiration_profil "$1/embedded.mobileprovision")" || return 1
  w="$(expiration_profil "$1/PlugIns/ProjviewWidgets.appex/embedded.mobileprovision")" || return 1
  if [ "$a" -lt "$w" ]; then echo "$a"; else echo "$w"; fi
}

# Échéance de la version installée, écrite après chaque installation réussie.
echeance() {
  local e
  e="$(cat "$BASE/expiration" 2>/dev/null)" || return 1
  case "$e" in '' | *[!0-9]*) return 1 ;; esac
  echo "$e"
}

# Vrai s'il faut renouveler : $1 échéance, $2 maintenant.
a_renouveler() { [ $(($1 - $2)) -le "$SEUIL" ]; }

# Identifiant du seul iPhone réel associé (jamais affiché).
iphone() {
  local f="$BASE/appareils.json" n i ids=''
  xcrun devicectl list devices --timeout 15 --json-output "$f" >/dev/null 2>&1 || { rm -f "$f"; return 1; }
  n="$(plutil -extract result.devices raw "$f" 2>/dev/null || echo 0)"
  for ((i = 0; i < n; i++)); do
    [ "$(plutil -extract "result.devices.$i.hardwareProperties.reality" raw "$f" 2>/dev/null)" = physical ] || continue
    [ "$(plutil -extract "result.devices.$i.hardwareProperties.platform" raw "$f" 2>/dev/null)" = iOS ] || continue
    [ "$(plutil -extract "result.devices.$i.connectionProperties.pairingState" raw "$f" 2>/dev/null)" = paired ] || continue
    ids="$ids $(plutil -extract "result.devices.$i.identifier" raw "$f")"
  done
  rm -f "$f"
  # shellcheck disable=SC2086
  set -- $ids
  [ $# -eq 1 ] && echo "$1"
}

# 0 déverrouillé, 1 verrouillé, 2 injoignable.
etat_iphone() {
  local f="$BASE/verrou.json" v
  xcrun devicectl device info lockState --device "$1" --timeout 15 --json-output "$f" >/dev/null 2>&1 \
    || { rm -f "$f"; return 2; }
  v="$(plutil -extract result.passcodeRequired raw "$f" 2>/dev/null)"
  rm -f "$f"
  case "$v" in false) return 0 ;; true) return 1 ;; *) return 2 ;; esac
}

# Lance une commande avec un délai maximal en secondes (124 si dépassé).
avec_delai() {
  local max="$1" pid debut=$SECONDS
  shift
  "$@" &
  pid=$!
  while kill -0 "$pid" 2>/dev/null; do
    if [ $((SECONDS - debut)) -ge "$max" ]; then
      kill "$pid" 2>/dev/null; sleep 2; kill -9 "$pid" 2>/dev/null
      wait "$pid" 2>/dev/null
      return 124
    fi
    sleep 1
  done
  wait "$pid"
}
