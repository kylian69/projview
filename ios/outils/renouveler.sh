#!/bin/bash
# Renouvellement de l'app iPhone (11.4). Mode d'emploi : docs/ios.md.
#   valider <commit>  enregistre le commit de main à installer (à la main)
#   a-blanc           fait les vérifications, sans signer ni installer
#   auto              renouvelle si l'échéance est proche (tâche launchd)
#   installer         signe et installe sans attendre l'échéance (à la main)
#   activer, desactiver, etat   tâche launchd et situation
set -u
umask 077
ICI="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=commun.sh
. "$ICI/commun.sh"
LABEL=fr.lumero.projview.renouvellement
PLIST="$HOME/Library/LaunchAgents/$LABEL.plist"
mkdir -p "$BASE"

# Commit enregistré, copie du dépôt sur ce commit et sans modification.
verifier_source() {
  local voulu
  voulu="$(cat "$BASE/commit" 2>/dev/null)"
  if [ -z "$voulu" ]; then echec source "aucun commit validé"; return 1; fi
  if [ "$(git -C "$SRC" rev-parse HEAD 2>/dev/null)" != "$voulu" ] \
    || [ -n "$(git -C "$SRC" status --porcelain 2>&1)" ]; then
    echec source "la copie du dépôt ne correspond pas au commit validé"; return 1
  fi
  if [ ! -s "$SRC/ios/Config/Local.xcconfig" ]; then
    echec source "Config/Local.xcconfig absent de la copie"; return 1
  fi
}

remettre_profils() {
  local f
  for f in "$COTE"/*.mobileprovision; do
    [ -e "$f" ] && [ ! -e "$PROFILS/$(basename "$f")" ] && cp -p "$f" "$PROFILS/"
  done
  return 0
}

# Xcode réutilise un profil tant qu'il est valide : on écarte ceux de projview
# pour en obtenir de neufs, et on les remet en cas d'échec.
signer() {
  local f nom rc brut="$BASE/compilation.brut" jour
  jour="$(date +%F)"
  if [ "$(grep -cx "$jour" "$BASE/essais" 2>/dev/null)" -ge "$ESSAIS_MAX" ] 2>/dev/null; then
    noter "déjà $ESSAIS_MAX essais de signature aujourd'hui, reprise demain"; return 1
  fi
  echo "$jour" >> "$BASE/essais"
  mkdir -p "$COTE"
  rm -f "$COTE"/*.mobileprovision "$BASE/compile"
  for f in "$PROFILS"/*.mobileprovision; do
    [ -e "$f" ] || continue
    nom="$(security cms -D -i "$f" 2>/dev/null | plutil -extract Name raw - 2>/dev/null)"
    case "$nom" in *": $APP_ID" | *": $APP_ID."*) mv "$f" "$COTE/" ;; esac
  done
  trap 'remettre_profils; exit 1' INT TERM HUP
  noter "compilation et signature de $(cut -c1-7 "$BASE/commit")"
  avec_delai 900 xcodebuild -project "$SRC/ios/Projview.xcodeproj" -scheme ProjviewApp \
    -configuration Debug -destination 'generic/platform=iOS' \
    -derivedDataPath "$BASE/dd" -allowProvisioningUpdates build > "$brut" 2>&1
  rc=$?
  trap - INT TERM HUP
  if [ $rc -ne 0 ]; then
    remettre_profils
    grep -E 'error:|errSec' "$brut" | sort -u | head -5 | masquer >> "$BASE/journal.log"
    rm -f "$brut"
    echec signature "compilation ou signature impossible (code $rc). Vérifier le compte Apple dans Xcode et le trousseau"
    return 1
  fi
  rm -f "$brut"
  cp "$BASE/commit" "$BASE/compile"
}

# Compilation déjà prête (iPhone parti entre-temps) : même commit, 5 jours restants.
deja_prete() {
  local e
  cmp -s "$BASE/commit" "$BASE/compile" && e="$(expiration_app "$APP")" \
    && [ $((e - $(date +%s))) -gt $((5 * 86400)) ]
}

# Attend au plus $2 secondes que l'iPhone soit joignable et déverrouillé.
attendre_iphone() {
  local fin=$((SECONDS + $2)) etat
  while :; do
    etat_iphone "$1"; etat=$?
    [ $etat -eq 0 ] && return 0
    [ $SECONDS -ge $fin ] && return $etat
    sleep 10
  done
}

# $1 : « oui » pour installer même si l'échéance est lointaine.
renouveler() {
  local forcer="$1" maintenant avant neuve id etat
  maintenant="$(date +%s)"
  avant="$(echeance)" || avant=''
  if [ "$forcer" != oui ]; then
    if [ -z "$avant" ]; then echec echeance "échéance inconnue : lancer « installer » une première fois"; return 1; fi
    a_renouveler "$avant" "$maintenant" || return 0
  fi
  verifier_source || return 1
  if ! id="$(iphone)"; then
    noter "iPhone introuvable, nouvel essai plus tard"
    if [ -n "$avant" ] && [ $((avant - maintenant)) -lt 86400 ]; then
      echec absent "l'app expire le $(lisible "$avant") et l'iPhone est introuvable"
    fi
    return 1
  fi
  attendre_iphone "$id" "$ATTENTE"; etat=$?
  if [ $etat -ne 0 ]; then
    noter "iPhone verrouillé ou injoignable ($etat), nouvel essai plus tard"
    if [ -n "$avant" ] && [ $((avant - maintenant)) -lt 86400 ]; then
      echec verrouille "l'app expire le $(lisible "$avant"). Déverrouiller l'iPhone près du Mac"
    fi
    return 1
  fi
  deja_prete || signer || return 1
  if ! neuve="$(expiration_app "$APP")"; then echec profil "date du nouveau profil illisible"; return 1; fi
  if [ "$neuve" -le "${avant:-$maintenant}" ]; then
    echec profil "le profil obtenu n'est pas plus récent, rien n'a été installé"; return 1
  fi
  if ! attendre_iphone "$id" $((ATTENTE * 2)); then noter "iPhone reverrouillé, installation remise"; return 1; fi
  if ! avec_delai 300 xcrun devicectl device install app --device "$id" --timeout 240 "$APP" >/dev/null 2>&1; then
    echec installation "installation refusée ou interrompue"; return 1
  fi
  echo "$neuve" > "$BASE/expiration"
  noter "installé : $(cut -c1-7 "$BASE/commit"), expire le $(lisible "$neuve")"
  notifier "App renouvelée jusqu'au $(lisible "$neuve"). Ouvre-la pour relancer la Live Activity."
}

a_blanc() {
  local e id
  if e="$(echeance)"; then
    if a_renouveler "$e" "$(date +%s)"; then noter "à blanc : expire le $(lisible "$e"), à renouveler"
    else noter "à blanc : expire le $(lisible "$e"), rien à faire"; fi
  else noter "à blanc : échéance inconnue"; fi
  verifier_source && noter "à blanc : source prête ($(cut -c1-7 "$BASE/commit"))"
  if id="$(iphone)"; then
    etat_iphone "$id"
    case $? in 0) noter "à blanc : iPhone prêt" ;; 1) noter "à blanc : iPhone verrouillé" ;;
      *) noter "à blanc : iPhone injoignable" ;; esac
  else noter "à blanc : iPhone introuvable"; fi
  noter "à blanc : rien n'a été signé ni installé"
}

valider() {
  local depot commit
  depot="$(git -C "$ICI" rev-parse --show-toplevel)" || { echo "À lancer depuis le dépôt." >&2; return 1; }
  git -C "$depot" fetch -q origin main || return 1
  commit="$(git -C "$depot" rev-parse --verify -q "${1:-}^{commit}")" || { echo "Commit inconnu." >&2; return 1; }
  if ! git -C "$depot" merge-base --is-ancestor "$commit" origin/main; then
    echo "Refusé : ce commit n'est pas dans origin/main." >&2; return 1
  fi
  [ -d "$SRC/.git" ] || git init -q "$SRC" || return 1
  git -C "$SRC" fetch -q "$depot" refs/remotes/origin/main || return 1
  git -C "$SRC" checkout -q --detach "$commit" || return 1
  cp "${PROJVIEW_XCCONFIG:-$depot/ios/Config/Local.xcconfig}" "$SRC/ios/Config/Local.xcconfig" || return 1
  cp "$ICI/renouveler.sh" "$ICI/commun.sh" "$BASE/" || return 1
  echo "$commit" > "$BASE/commit"
  noter "commit validé : $(git -C "$SRC" log -1 --format='%h %s')"
}

activer() {
  [ -x "$BASE/renouveler.sh" ] || { echo "Lancer d'abord « valider <commit> »." >&2; return 1; }
  echeance >/dev/null || { echo "Échéance inconnue : lancer d'abord « installer »." >&2; return 1; }
  mkdir -p "$(dirname "$PLIST")"
  rm -f "$PLIST"
  plutil -create xml1 "$PLIST"
  plutil -insert Label -string "$LABEL" "$PLIST"
  plutil -insert ProgramArguments -json '["/bin/bash"]' "$PLIST"
  plutil -insert ProgramArguments.1 -string "$BASE/renouveler.sh" "$PLIST"
  plutil -insert ProgramArguments.2 -string auto "$PLIST"
  # Heures fixes : un passage manqué pendant la veille est rattrapé au réveil.
  plutil -insert StartCalendarInterval -json '[{"Minute":0},{"Minute":15},{"Minute":30},{"Minute":45}]' "$PLIST"
  plutil -insert RunAtLoad -bool true "$PLIST"
  launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null
  launchctl bootstrap "gui/$(id -u)" "$PLIST" && noter "tâche automatique activée"
}

desactiver() {
  launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null
  rm -f "$PLIST"
  noter "tâche automatique désactivée"
}

etat() {
  local e
  if e="$(echeance)"; then echo "Expire le $(lisible "$e")"; else echo "Échéance inconnue"; fi
  echo "Commit validé : $(cut -c1-7 "$BASE/commit" 2>/dev/null || echo aucun)"
  if [ -e "$PLIST" ]; then echo "Tâche automatique : active"; else echo "Tâche automatique : inactive"; fi
  tail -n 5 "$BASE/journal.log" 2>/dev/null
}

case "${1:-}" in
  auto | installer)
    # Un seul renouvellement à la fois, Mac tenu éveillé jusqu'à la fin.
    if [ -z "${PROJVIEW_VERROU:-}" ]; then
      PROJVIEW_VERROU=1 exec lockf -s -t 0 "$BASE/verrou" caffeinate -i /bin/bash "$0" "$@"
    fi
    if [ "$1" = installer ]; then
      printf "Installer %s sur l'iPhone ? (oui/non) " "$(cut -c1-7 "$BASE/commit" 2>/dev/null)"
      read -r rep
      [ "$rep" = oui ] || { echo "Annulé."; exit 1; }
      renouveler oui
    else renouveler non; fi ;;
  a-blanc) a_blanc ;;
  valider) valider "${2:-}" ;;
  activer) activer ;;
  desactiver) desactiver ;;
  etat) etat ;;
  *) sed -n '2,8p' "$0"; exit 64 ;;
esac
