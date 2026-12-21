# projview — consignes pour Codex

Ce fichier reprend pour Codex les règles de `CLAUDE.md`, qui reste la référence : le lire en entier, ainsi que `PLAN.md`. En cas de doute ou de contradiction, `CLAUDE.md` et `PLAN.md` l'emportent, et on demande à Kylian.

## Façon de travailler

- Une phase à la fois, dans l'ordre de `PLAN.md`. Chaque partie commence par un plan détaillé présenté à Kylian ; ne pas coder avant son accord.
- Une tâche à la fois : la terminer, la vérifier, la commiter, puis passer à la suivante.
- Si une hypothèse du plan s'avère fausse (limite d'iOS, format, outil), le dire et proposer une correction plutôt que la contourner en silence.
- Ne pas écrire de fichier de plus de 150 lignes d'un coup : procéder en plusieurs passes.

## Branches et fichiers réservés

- Sur le MacBook, travailler sur une branche dédiée (par exemple `codex/phase-11-2`), jamais sur `main`. Terminer en poussant la branche (`git push -u origin <branche>`) et en résumant ce qu'elle contient.
- La fusion dans `main` et le déploiement se font depuis la session principale, sur la VM 192.168.1.27, et nulle part ailleurs.
- `PLAN.md`, `docs/avancement.md` et `docs/decisions.md` sont modifiés par la session principale seulement : proposer leurs changements dans le résumé final, sans les écrire.
- Le serveur et le client (Go : `server/`, `client/`, `internal/`) et l'interface web (`web/`) sont du ressort de la session principale. Sur le MacBook, ne toucher qu'à `ios/` et à la documentation iOS (`docs/ios.md`).

## Règles impératives

- Aucun secret dans le dépôt, les journaux ou la base : ni jeton, ni secret de résumé, ni jeton de service Access, ni Team ID. Le Team ID est dans `ios/Config/Local.xcconfig`, ignoré par Git ; ne jamais le recopier dans un fichier versionné ni dans la documentation. Ne pas écrire non plus l'identifiant (UDID) de l'iPhone dans le dépôt.
- Le serveur n'est joignable depuis Internet que par le tunnel Cloudflare `projview.lumero.fr`, derrière Cloudflare Access (D34). Ne rien changer à Cloudflare Access, ne créer aucun jeton de service, ne rien exposer d'autre : c'est Kylian qui crée le jeton de service Access (D44).
- Ne pas écrire dans Vault (192.168.1.201) sans accord.
- Ne jamais écraser `~/.claude/settings.json` ni la configuration de Codex.
- Messages de commit en français, à l'impératif, courts.

## Application iOS (`ios/`)

État : étude de faisabilité 11.1 terminée ; rapport dans `docs/ios.md`, journal des essais dans `docs/ios-etude.md`, décisions D42 et D44. Les lire avant de commencer la 11.2 ou la 11.3.

- Projet Xcode écrit à la main (`ios/Projview.xcodeproj`, dossiers synchronisés) : un fichier ajouté dans un dossier de cible est compilé sans toucher au `project.pbxproj`. `ios/Shared/` est compilé dans l'app et dans l'extension.
- Cibles : `ProjviewApp` (`fr.lumero.projview`), `ProjviewWidgets` (`fr.lumero.projview.widgets`, widgets et Live Activity), `ProjviewTests` (Swift Testing). Ne pas créer d'autre identifiant d'application : le compte Apple gratuit en limite le nombre.
- App Group `group.fr.lumero.projview` ; trousseau partagé, groupe lu dans la clé `ProjviewKeychainGroup` de l'`Info.plist`.
- Accès au serveur (D44) : réseau local d'abord, avec un délai court, puis le tunnel avec le jeton de service Access gardé dans le trousseau partagé.

### Commandes

```
cd ios
# Tests sur le simulateur (doivent rester verts à chaque commit)
xcodebuild -project Projview.xcodeproj -scheme ProjviewApp \
  -destination 'platform=iOS Simulator,name=iPhone Duo' test
# Compilation signée pour l'iPhone (compte gratuit)
xcrun devicectl list devices          # donne l'UDID de l'iPhone
xcodebuild -project Projview.xcodeproj -scheme ProjviewApp -configuration Debug \
  -destination 'id=<UDID>' -derivedDataPath build/dd -allowProvisioningUpdates build
# Installation en Wi-Fi, sans câble
xcrun devicectl device install app --device <UDID> \
  build/dd/Build/Products/Debug-iphoneos/ProjviewApp.app
# Journal de l'app (recopié à chaque passage au premier plan)
xcrun devicectl device copy from --device <UDID> --domain-type appDataContainer \
  --domain-identifier fr.lumero.projview --source Documents/journal.txt --destination journal.txt
```

- Si le simulateur vient de démarrer, attendre `xcrun simctl bootstatus <id> -b` avant les tests.
- L'iPhone doit être déverrouillé, sur le même Wi-Fi que le MacBook, pour l'installation et la copie du journal.
- `xcodebuild` (signature, trousseau du Mac) et `devicectl` (réseau local) ont besoin d'un accès hors du bac à sable de Codex : demander l'autorisation pour ces commandes.

### Pièges relevés pendant l'étude

- Profils gratuits valables 7 jours ; chaque réinstallation supprime la Live Activity en cours.
- `staleDate` jamais dans le passé au lancement d'une Live Activity, sinon elle est acceptée mais affichée nulle part.
- Filtrer `Activity.activities` sur les états `active` et `stale` : les activités terminées y restent listées.
- Îlot compact de la Dynamic Island de l'iPhone Duo : capsule verticale étroite, aucun texte (symboles et jauges seulement).
- Une Live Activity ne passe pas la nuit, et iOS ne réveille pas l'app entre minuit et 11 h environ : seuls le premier plan et les widgets donnent un rythme régulier.
- `devicectl` ne peut pas lire le dossier de l'App Group : garder la copie du journal dans `Documents/`.
- Un essai sur l'iPhone demande Kylian : lui dire précisément quoi faire, quoi regarder et quoi rapporter.
