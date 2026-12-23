#!/bin/bash
# Essais de renouveler.sh avec de faux outils Apple : rien n'est signé,
# installé ni notifié. Chaque cas a son dossier et tourne en parallèle.
set -u
OUTILS="$(cd "$(dirname "$0")" && pwd)"
T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT
MAINTENANT=$(date +%s)
mkdir "$T/bin"

profil() { # fichier, nom, expiration en secondes
  mkdir -p "$(dirname "$1")"
  plutil -create xml1 "$1"
  plutil -insert Name -string "iOS Team Provisioning Profile: $2" "$1"
  plutil -insert ExpirationDate -date "$(date -u -r "$3" +%Y-%m-%dT%H:%M:%SZ)" "$1"
}

cat > "$T/bin/security" <<'X'
#!/bin/bash
cat "$4"
X
cat > "$T/bin/osascript" <<'X'
#!/bin/bash
echo "${@: -1}" >> "$CAS/notifs"
X
cat > "$T/bin/xcodebuild" <<'X'
#!/bin/bash
echo x >> "$CAS/compilations"
ls "$PROJVIEW_PROFILS_DIR" > "$CAS/cache-pendant"
if [ -e "$CAS/signature-ko" ]; then echo "error: No Account for Team \"ABCDE12345\""; exit 65; fi
mkdir -p "$PROJVIEW_RENOUV_DIR/dd/Build/Products/Debug-iphoneos"
cp -R "$CAS/produit" "$PROJVIEW_RENOUV_DIR/dd/Build/Products/Debug-iphoneos/ProjviewApp.app"
X
cat > "$T/bin/xcrun" <<'X'
#!/bin/bash
while [ $# -gt 0 ]; do
  case "$1" in list) c=list ;; lockState) c=lock ;; install) c=install ;; --json-output) j="$2" ;; esac; shift
done
case $c in
  list) cp "$CAS/appareils" "$j" ;;
  lock) echo "{\"result\":{\"passcodeRequired\":$(cat "$CAS/verrouille")}}" > "$j" ;;
  install) echo x >> "$CAS/installations"; [ ! -e "$CAS/installation-ko" ] ;;
esac
X
chmod +x "$T/bin/"*

appareil() { printf '{"identifier":"%s","hardwareProperties":{"reality":"%s","platform":"iOS"},"connectionProperties":{"pairingState":"paired"}}' "$1" "$2"; }

preparer() { # nom, heures avant l'échéance, jours du nouveau profil
  CAS="$T/$1"
  export CAS PROJVIEW_RENOUV_DIR="$T/$1/base" PROJVIEW_PROFILS_DIR="$T/$1/profils"
  mkdir -p "$CAS/base/src/ios/Config" "$CAS/profils"
  echo "/ios/Config/Local.xcconfig" > "$CAS/base/src/.gitignore"
  (cd "$CAS/base/src" && git init -q && git add . \
    && git -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -qm essai)
  echo "X = 1" > "$CAS/base/src/ios/Config/Local.xcconfig"
  git -C "$CAS/base/src" rev-parse HEAD > "$CAS/base/commit"
  echo $((MAINTENANT + $2 * 3600)) > "$CAS/base/expiration"
  profil "$CAS/profils/a.mobileprovision" fr.lumero.projview "$MAINTENANT"
  profil "$CAS/profils/w.mobileprovision" fr.lumero.projview.widgets "$MAINTENANT"
  profil "$CAS/profils/autre.mobileprovision" fr.exemple.autre "$MAINTENANT"
  profil "$CAS/produit/embedded.mobileprovision" fr.lumero.projview $((MAINTENANT + $3 * 86400 + 60))
  profil "$CAS/produit/PlugIns/ProjviewWidgets.appex/embedded.mobileprovision" w $((MAINTENANT + $3 * 86400))
  echo "{\"result\":{\"devices\":[$(appareil simu simulated),$(appareil vrai physical)]}}" > "$CAS/appareils"
  echo false > "$CAS/verrouille"
}
lancer() { PATH="$T/bin:$PATH" PROJVIEW_ATTENTE=1 "$OUTILS/renouveler.sh" "$@" >> "$CAS/sortie" 2>&1; }
compte() { if [ -e "$CAS/$1" ]; then wc -l < "$CAS/$1" | tr -d ' '; else echo 0; fi; }
verifier() { # libellé, obtenu, attendu
  if [ "$2" = "$3" ]; then echo "ok    $(basename "$CAS") : $1"
  else echo "ÉCHEC $(basename "$CAS") : $1 (obtenu « $2 », attendu « $3 »)"; fi
}
bilan() { verifier "compilations/installations" "$(compte compilations)/$(compte installations)" "$1"; }

cas_loin() { preparer loin 72 7; lancer auto; bilan 0/0; }
cas_proche() {
  preparer proche 40 7; lancer auto; bilan 1/1
  verifier "échéance notée" "$(cat "$CAS/base/expiration")" $((MAINTENANT + 7 * 86400))
  verifier "seul le profil étranger reste en cache" "$(cat "$CAS/cache-pendant")" autre.mobileprovision
  verifier "notification" "$(compte notifs)" 1
  lancer auto; bilan 1/1
}
cas_expiree() { preparer expiree -5 7; lancer auto; bilan 1/1; }
cas_meme_date() { preparer meme_date 40 1; lancer auto; bilan 1/0; }
cas_verrouille() { preparer verrouille 40 7; echo true > "$CAS/verrouille"; lancer auto; bilan 0/0; verifier "pas d'alerte" "$(compte notifs)" 0; }
cas_verrouille_urgent() { preparer verrouille_urgent 5 7; echo true > "$CAS/verrouille"; lancer auto; lancer auto; bilan 0/0; verifier "une seule alerte" "$(compte notifs)" 1; }
cas_absent() { preparer absent 40 7; echo "{\"result\":{\"devices\":[$(appareil simu simulated)]}}" > "$CAS/appareils"; lancer auto; bilan 0/0; }
cas_deux_iphones() { preparer deux_iphones 40 7; echo "{\"result\":{\"devices\":[$(appareil a physical),$(appareil b physical)]}}" > "$CAS/appareils"; lancer auto; bilan 0/0; }
cas_signature() {
  preparer signature 40 7; touch "$CAS/signature-ko"
  lancer auto; lancer auto; lancer auto; lancer auto
  bilan 3/0
  verifier "une seule alerte" "$(compte notifs)" 1
  verifier "profils remis" "$(ls "$CAS/profils" | wc -l | tr -d ' ')" 3
  verifier "identifiant masqué" "$(grep -c ABCDE12345 "$CAS/base/journal.log")" 0
}
cas_installation() {
  preparer installation 40 7; touch "$CAS/installation-ko"; lancer auto; rm "$CAS/installation-ko"
  verifier "échéance inchangée" "$(cat "$CAS/base/expiration")" $((MAINTENANT + 40 * 3600))
  lancer auto; bilan 1/2
}
cas_source_modifiee() { preparer source_modifiee 40 7; touch "$CAS/base/src/intrus"; lancer auto; bilan 0/0; }
cas_autre_commit() { preparer autre_commit 40 7; echo 0123456 > "$CAS/base/commit"; lancer auto; bilan 0/0; }
cas_inconnue() { preparer inconnue 40 7; rm "$CAS/base/expiration"; lancer auto; bilan 0/0; echo oui | lancer installer; bilan 1/1; }
cas_refus() { preparer refus 72 7; echo non | lancer installer; bilan 0/0; }
cas_blanc() { preparer blanc 40 7; lancer a-blanc; bilan 0/0; }

for c in $(declare -F | awk '$3 ~ /^cas_/ { print $3 }'); do "$c" > "$T/$c.txt" 2>&1 & done
wait
cat "$T"/cas_*.txt
! grep -q '^ok' "$T"/cas_*.txt && exit 1
! grep -qhv '^ok' "$T"/cas_*.txt
