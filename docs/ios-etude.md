# Étude de faisabilité iOS (phase 11.1) — plan approuvé le 18/12/2026

Suivi : étapes 1 à 5 faites (`ios/` ; modèle du résumé et test des 4 Ko, pire cas ≈ 2,9 Ko pour 8 sessions ; page de l’application, trousseau partagé, App Group, journal horodaté, `BGAppRefreshTask`, schéma `projview://session/<id>` ; widgets petit, moyen, grand, circulaire, rectangulaire et en ligne, variante réseau, bouton App Intent « actualiser », chaque `getTimeline` noté dans le journal ; Live Activity locale, carte de l’écran verrouillé et Dynamic Island minimale, compacte et étendue, `staleDate` à +15 min, lancement depuis l’app ou par `LiveActivityIntent` depuis un widget ; 19 tests verts sur le simulateur « iPhone Duo »). Simulateur : activité créée et rendue d’après les journaux système, mais aucune Dynamic Island visible dans la bande latérale de l’écran extérieur, et écran intérieur noir ; à trancher sur l’iPhone (étape 8). Le rapport final ira dans `docs/ios.md`.


## Contexte

D42 prévoit une application native gratuite (compte Apple gratuit, Xcode, sans App Store) avec widgets et Live Activities, en complément de la PWA. Avant de développer (11.2 à 11.4), il faut une preuve de concept sur le MacBook et l'iPhone Duo de Kylian (iOS 27.3), qui vérifie chaque limite connue. Il faut aussi faire choisir à Kylian la méthode d'authentification derrière Cloudflare Access. Livrable : `docs/ios.md`, point par point (marche / ne marche pas / ce qui change pour 11.2 à 11.4).

État au 18/12 : Xcode 27.3 et macOS 27.3. Compte Apple gratuit ajouté à Xcode (Personal Team, Team ID dans `ios/Config/Local.xcconfig`, non versionné). iPhone associé en Wi-Fi, mode développeur activé, iOS 27.3, modèle `iPhone19,4`. Pas encore de certificat de signature : Xcode le créera à la première installation (étape 6).

Cadre : branche `claude/phase-11` sur le MacBook, poussée. **Aucun changement du serveur, de Cloudflare Access ni de Vault.** `PLAN.md`, `avancement.md` et `decisions.md` ne sont pas modifiés : les textes proposés iront dans le résumé final.

## Ce que je code (dossier `ios/`, preuve de concept jetable mais propre)

1. **Projet Xcode écrit à la main, outils Apple seulement** (pas de XcodeGen) : un `project.pbxproj` minimal à dossiers synchronisés (format Xcode 16+), donc court et lisible. Si `xcodebuild -list` ou la compilation pour le simulateur échoue, Kylian crée le projet depuis le modèle Xcode et j'y place les sources.
   - Cibles : `ProjviewApp` (`fr.lumero.projview`) et `ProjviewWidgets` (`fr.lumero.projview.widgets`, WidgetKit + ActivityKit). Il y a donc 2 identifiants d'application sur les 10 par 7 jours, et je ne crée aucun identifiant de plus.
   - App Group `group.fr.lumero.projview` et groupe de trousseau partagé.
   - L'équipe (Team ID) va dans `ios/Local.xcconfig`, ignoré par Git, avec un `Local.xcconfig.example` sans valeur.
2. **Modèle de résumé** (`Shared/Summary.swift`) : le format envisagé pour la future `GET /api/mobile/summary` (sessions actives et en attente, agent Claude/Codex, projet, état, contexte en %, tokens et coût, échéance de reprise, `generated_at`). Un test vérifie qu'un résumé de 8 sessions reste sous 4 Ko en JSON.
3. **Application** (SwiftUI, une page) :
   - URL du résumé et secret saisis dans l'app. Le secret va dans le trousseau partagé, les données dans l'App Group.
   - Boutons : actualiser, démarrer, mettre à jour ou arrêter une Live Activity, recharger les widgets.
   - `BGAppRefreshTask` enregistrée ; chaque réveil est horodaté dans un journal de l'App Group, affiché dans l'app et exportable. C'est la base de la fréquence observée.
   - Schéma d'URL `projview://session/<id>`, qui ouvre une page minimale de session, avec un bouton « Ouvrir dans projview » vers Safari ou la PWA.
4. **Widgets** : petit, moyen et grand ; rectangulaire, circulaire et en ligne pour l'écran verrouillé.
   - Données lues dans l'App Group, plus une variante qui fait sa propre requête réseau.
   - Bouton App Intent « actualiser » ; `Text(timerInterval:)` pour le compte à rebours de reprise ; heure de la dernière donnée.
   - Chaque `getTimeline` est noté dans le journal.
5. **Live Activity** : carte de l'écran verrouillé et Dynamic Island en affichage minimal, compact et étendu.
   - `staleDate` à +15 min, chronomètre local.
   - Démarrage depuis l'app, et essai d'un démarrage par `LiveActivityIntent` depuis un bouton du widget.
6. **Source de données de la preuve** : un fichier `ios/fixtures/summary.json` réaliste (anonymisé), servi depuis le MacBook sur le Wi-Fi (`python3 -m http.server`). Il n'y a pas de vraies données ni de jeton projview dans cette étape. L'usage du jeton de lecture réel par le LAN serait une option, seulement avec ton accord.

## Essais d'authentification (sans toucher à Access)

- **LAN** : depuis l'iPhone en Wi-Fi, `http://192.168.1.21:8090/api/health`. Points à vérifier : l'exception ATS `NSAllowsLocalNetworking`, l'invite « réseau local », et le comportement en 4G (échec attendu, à mesurer).
- **Access par `ASWebAuthenticationSession`** : connexion à `https://projview.lumero.fr`. Il faut vérifier si le cookie `CF_Authorization` est récupérable pour `URLSession`. On s'attend à ce qu'il ne le soit pas, puisque les cookies de cette session sont à part. Ensuite : ce que voient un widget et une tâche d'arrière-plan, et la durée de 24 h.
- **Jeton de service Access** : analyse sur documentation seulement (il faudrait une application Access propre à `/api/mobile/*`, une politique « Service Auth », plus le secret projview par appareil). Je n'en crée aucun. Si tu veux l'essayer, c'est toi qui le crées, plus tard.
- Le rapport compare les trois pistes (sécurité, 4G, widgets en arrière-plan, effort, révocation), avec une recommandation. **Le choix t'appartient.**

## Ce qui te revient (sur l'iPhone et dans Xcode)

1. Xcode > Réglages > Comptes : ajouter ton identifiant Apple (Personal Team), puis me donner le Team ID ou le mettre dans `Local.xcconfig`.
2. Associer l'iPhone (sans fil, iOS 27), activer le mode développeur, faire confiance au certificat après la première installation.
3. Observer et photographier sur l'iPhone Duo, plié et déplié : widgets, carte de l'écran verrouillé, Dynamic Island minimale, compacte et étendue sur les deux écrans. Device Hub sert en complément.
4. Garder l'app installée 3 à 4 jours, puis m'envoyer l'export du journal (réveils en arrière-plan, actualisations des widgets).
5. Choisir la méthode d'authentification.

## Étapes, une à la fois, chacune commitée et poussée

1. Créer la branche, puis le squelette Xcode et `.gitignore`. Vérifier `xcodebuild -list` et la compilation pour le simulateur.
2. Modèle, fixture et test des 4 Ko (`xcodebuild test` sur le simulateur).
3. Application : page, trousseau, App Group, journal, `BGAppRefreshTask`, schéma d'URL.
4. Widgets de chaque format et bouton d'actualisation.
5. Live Activity et Dynamic Island, avec un premier essai dans le simulateur (iPhone avec Dynamic Island).
6. Première installation sur l'iPhone (avec toi) : signature, limite de 3 apps (est-ce que l'extension compte ?), identifiants consommés, durée affichée du profil (`security cms -D` sur le profil embarqué).
7. Essais d'authentification LAN et `ASWebAuthenticationSession`.
8. Essais sur l'appareil (Dynamic Island, plié et déplié, ouverture depuis le widget et l'activité, Live Activity au-delà de 8 h lancée le soir).
9. Rédaction de `docs/ios.md` en plusieurs passes de moins de 150 lignes. La fréquence d'arrière-plan y est complétée après les jours d'observation.
10. Résumé final, avec les textes proposés pour `PLAN.md` (corrections éventuelles de 11.2 à 11.4), `avancement.md` et `decisions.md` (D44 : méthode d'authentification et conclusions de l'étude).

## Vérification

- `xcodebuild -scheme ProjviewApp -destination 'platform=iOS Simulator,…' build test` vert à chaque étape.
- Sur l'appareil : `xcrun devicectl device install app` puis lancement. Les captures et le journal exporté servent de preuves dans `docs/ios.md`.
- Fini quand : `docs/ios.md` couvre chaque puce de 11.1 (marche, ne marche pas, impact) et tu as choisi l'authentification.

## Risques déjà identifiés

- Sans pbxproj valide, il faudra passer par le modèle Xcode (5 min de ta part).
- `ASWebAuthenticationSession` ne partage probablement pas ses cookies : cette piste ne conviendrait sans doute pas aux widgets en arrière-plan.
- La Dynamic Island de l'iPhone Duo n'est pas documentée sur l'écran intérieur : seul l'essai réel tranche.

## Constats sur l'iPhone Duo (18/12/2026, à reprendre dans `docs/ios.md`)

- Signature avec le compte gratuit : sans erreur. Profils de 7 jours (créés le 18/12 à 11 h 57, expirent le 25/12 à 11 h 57), un par cible ; 2 identifiants d'application consommés. App Group et trousseau partagé accordés aux deux cibles.
- Installation et réinstallation en Wi-Fi par `xcrun devicectl device install app`, sans câble. Premier lancement refusé tant que le certificat n'est pas approuvé (Réglages > Général > VPN et gestion de l'appareil).
- Limite de 3 applications : seule `projview` apparaît comme application de développeur, l'extension n'est pas listée à part (non prouvé au-delà).
- `devicectl` ne peut pas copier le dossier de l'App Group (accès refusé) ; le journal est donc recopié dans `Documents/journal.txt`.
- Trousseau partagé : groupe résolu, secret lu par l'application et par l'extension (bouton « actualiser » du widget : 3 lectures « avec secret », 35 à 423 ms, chacune suivie d'un `getTimeline`).
- Réseau local : la première requête échoue pendant que iOS demande l'autorisation « réseau local », la suivante passe (40 à 90 ms en Wi-Fi).
- `BGAppRefreshTask` : la demande est acceptée sur l'iPhone (refusée sur le simulateur). Fréquence réelle : à mesurer sur plusieurs jours.
- Live Activity :
  - carte de l'écran verrouillé correcte (sessions, chronomètres, compte à rebours, jauges) ;
  - une `staleDate` déjà passée au lancement donne une activité acceptée (état `active`) mais affichée nulle part : l'échéance est désormais au moins dans 15 min et la vue signale elle-même une donnée vieille ;
  - chaque réinstallation de l'application supprime l'activité en cours, qui reste listée comme terminée dans `Activity.activities` : il faut la relancer (donc après chaque renouvellement de 7 jours).
- Dynamic Island de l'iPhone Duo :
  - écran extérieur (plié) : îlot compact en capsule verticale dans la bande de droite ; un texte comme « 63% » y est tronqué (« 6… »), d'où des symboles et des jauges seulement ; îlot étendu en largeur pleine en haut de l'écran ;
  - écran intérieur (déplié) : l'îlot existe aussi, en capsule verticale dans une bande à droite, et s'étend en panneau en haut à droite.
- Widget moyen : correct plié et déplié ; mêmes données, « Lu il y a … », boutons Live Activity et actualiser présents.
- Accès au serveur (étape 7, 18/12 vers 14 h, sans rien changer au serveur ni à Access) :
  - réseau local en Wi-Fi : `/api/health` en HTTP 200, 21 ms ; en 4G : échec immédiat (6 ms), comme prévu ;
  - tunnel sans connexion : HTTP 302 vers la page de connexion Cloudflare Access, en Wi-Fi (192 ms) comme en 4G (224 ms) ;
  - connexion par le navigateur intégré (`ASWebAuthenticationSession`, session partagée avec Safari) : Access ne sait pas rappeler `projview://`, la fenêtre se ferme seulement par « Annuler » ; ensuite l'app n'a reçu que le cookie `CF_AppSession` (cookie d'affinité posé sur la redirection), pas `CF_Authorization`, et la requête suivante repart en 302. La connexion faite dans le navigateur ne sert donc ni à l'app, ni a fortiori au widget ni aux réveils en arrière-plan ;
  - premier réveil en arrière-plan observé : accordé 15 min après la demande, résumé lu en 189 ms ; un réveil précédent a échoué sur délai dépassé (10 s).

## Choix de l'authentification (18/12/2026)

Kylian choisit la solution mixte, à mettre en œuvre en 11.2 :

- par défaut, le réseau local (`http://192.168.1.21:8090`), sans rien exposer de plus ;
- en déplacement, le tunnel `projview.lumero.fr` avec un jeton de service Cloudflare Access (en-têtes `CF-Access-Client-Id` et `CF-Access-Client-Secret`), rangé dans le trousseau partagé pour servir aussi au widget et aux réveils en arrière-plan ;
- ordre d'essai : réseau local d'abord (délai court), puis le tunnel avec le jeton ;
- le jeton et sa règle « Service Auth » sont créés par Kylian dans Access, limités à l'adresse du résumé, avec une durée de validité ; aucune création par Claude, et rien dans le dépôt, les journaux ou Vault sans accord.
- Ouverture depuis les widgets (étape 8, 18/12 vers 14 h 45) : chaque toucher est noté « ouverture de la session <id> » dans le journal, l'app s'ouvre sur la page de la session. Vérifié pour le petit widget (session la plus urgente), les lignes du grand widget (deux sessions différentes) et le widget rectangulaire de l'écran verrouillé. Une ouverture d'iOS crée une ligne `link` immédiatement suivie de « premier plan ».
- Le grand widget n'est que le moyen avec 7 lignes au lieu de 3 : en 11.2, prévoir une vraie mise en page (chronomètres, reprise après limite, actions).
- Widgets de l'écran verrouillé : rond et rectangle placés sous l'heure ; la ligne (`accessoryInline`) se place à part, sur la date au-dessus de l'heure, ce qui n'est pas évident.

## Résumé final et textes proposés pour la session principale (18/12/2026)

Branche `claude/phase-11` : dossier `ios/` (preuve de concept : app, extension des widgets et de la Live Activity, 20 tests Swift sur le simulateur « iPhone Duo »), `docs/ios.md` (rapport), `docs/ios-etude.md` (plan et journal des essais). Rien de changé sur le serveur, dans Access ni dans Vault. `ios/Config/Local.xcconfig` (Team ID) n'est pas versionné. À compléter après la fusion, sans bloquer 11.2 : durée de vie de la Live Activity (nuit du 18 au 19/12) et fréquence d'arrière-plan sur 3 ou 4 jours.

**`docs/avancement.md`, phase 11** : cocher « 11.1 Étude de faisabilité » avec la date du 18/12/2026, et ajouter : « Rapport `docs/ios.md`. Tout marche avec le compte gratuit (signature 7 jours, installation en Wi-Fi, widgets des 6 formats, Live Activity, Dynamic Island sur les deux écrans de l'iPhone Duo, App Group et trousseau partagé, réveils en arrière-plan, ouverture par `projview://session/<id>`). Authentification choisie par Kylian : réseau local, puis jeton de service Access en déplacement (D44). Durée de vie de la Live Activity et fréquence d'arrière-plan sur plusieurs jours à compléter. »

**`docs/decisions.md`** :

> ### D44 — Authentification et conclusions de l'étude iOS (18/12/2026)
>
> - Contexte : étude 11.1 (D42) sur l'iPhone Duo, compte Apple gratuit. La connexion Access faite dans le navigateur intégré (`ASWebAuthenticationSession`) reste dans Safari : l'app ne reçoit pas `CF_Authorization` et retombe en 302, donc ni le widget ni les réveils en arrière-plan ne peuvent s'en servir.
> - Choix :
>   - lecture du résumé par le réseau local d'abord (délai court), puis par le tunnel avec un jeton de service Cloudflare Access en déplacement ; une application Access propre au chemin du résumé, politique « Service Auth », jeton créé par Kylian avec une durée de validité, rangé dans le trousseau partagé de l'iPhone ; le secret projview du résumé reste exigé en plus ;
>   - l'îlot compact de la Dynamic Island n'affiche aucun texte (capsule verticale étroite sur les deux écrans de l'iPhone Duo) ;
>   - la `staleDate` d'une Live Activity n'est jamais dans le passé au lancement, et la vue signale elle-même une donnée de plus de 15 min ;
>   - un toucher sur un widget ou l'activité ouvre une page de session native ; « Ouvrir dans projview » mène à Safari, pas à la PWA.
> - Raisons : seule méthode qui marche en 4G depuis le widget et en arrière-plan sans modifier le serveur ni affaiblir Access ; le réseau local évite de dépendre du tunnel à la maison. Les choix d'affichage viennent des essais sur l'appareil (texte tronqué, activité invisible avec une échéance passée).

Ligne du tableau de `PLAN.md` (section 5) : `| D44 | Authentification iOS | réseau local d'abord, puis tunnel avec un jeton de service Access créé par Kylian et gardé dans le trousseau partagé ; îlot compact sans texte, staleDate jamais passée, page de session native |`

**`PLAN.md`, sous-parties de la phase 11** :

- 11.1 : ajouter « Faite le 18/12/2026, rapport `docs/ios.md`, D44. »
- 11.2 : ajouter les puces « Lecture du résumé : réseau local, puis tunnel avec le jeton de service Access (D44), une seule fonction partagée par l'app, le widget et les réveils » ; « Le jeton et l'application Access du chemin du résumé sont créés par Kylian avant les essais en déplacement » ; « Côté serveur : `GET /api/mobile/summary` au format de `ios/Shared/Summary.swift` (moins de 4 Ko pour 8 sessions) » ; « Vraie mise en page du grand widget ».
- 11.3 : ajouter « Îlot compact sans texte sur l'iPhone Duo (symboles et jauges) ; `staleDate` jamais passée au lancement ; relancer l'activité après chaque réinstallation » ; « Page de session native comme cible des touchers ; Safari en secours, avec sa propre connexion Access ».
- 11.4 : ajouter « Le renouvellement des 7 jours supprime la Live Activity : la relancer ou le rappeler » et « Procédure vérifiée : `xcodebuild -allowProvisioningUpdates` puis `xcrun devicectl device install app`, en Wi-Fi ».
