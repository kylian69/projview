# Application iOS : rapport de l'étude de faisabilité (phase 11.1)

À la reprise sur le MacBook, commencer par `docs/ios-a-faire-macbook.md` (tâches notées le 22/12/2026).

Étude menée le 18/12/2026 sur le MacBook (macOS 27.3, Xcode 27.3) et l'iPhone Duo de Kylian (iPhone pliant, `iPhone19,4`, iOS 27.3), avec le compte Apple gratuit. Code de la preuve de concept : dossier `ios/`, branche `claude/phase-11`. Le journal détaillé des essais est dans `docs/ios-etude.md`.

Rien n'a été changé sur le serveur, dans Cloudflare Access ni dans Vault. Les données venaient d'un résumé fictif servi depuis le MacBook sur le Wi-Fi.

## En bref

| Point de 11.1 | Résultat |
|---|---|
| Signature et installation, compte gratuit | Marche, en Wi-Fi sans câble ; profils de 7 jours |
| Extension et limite de 3 applications | L'extension n'apparaît pas comme application à part |
| Widgets (6 formats) | Marchent, plié et déplié ; ouverture de la bonne session au toucher |
| Live Activity locale | Marche, avec deux pièges (péremption, réinstallation) |
| Dynamic Island de l'iPhone Duo | Présente sur les deux écrans, en capsule verticale étroite |
| App Group et trousseau partagé | Marchent, secret lu par l'app et par le widget |
| Authentification | Choix de Kylian : réseau local par défaut, jeton de service Access en déplacement |
| Arrière-plan | Environ 6 réveils par jour, aucun la nuit (démenti par le relevé du 22 au 25/12, voir « Fréquence du 18/12 ») ; widgets relus toutes les 15 min environ |
| Ouverture depuis un widget ou l'activité | Marche par le schéma `projview://session/<id>` |

Aucune incompatibilité bloquante : la phase 11 peut continuer, avec les ajustements de la dernière section.

## Signature et installation

**Marche**

- Le projet Xcode est écrit à la main (`project.pbxproj` à dossiers synchronisés, format Xcode 16+), sans outil tiers. `xcodebuild` compile, teste sur le simulateur « iPhone Duo » et signe pour l'iPhone avec `-allowProvisioningUpdates`.
- L'équipe (Team ID) est dans `ios/Config/Local.xcconfig`, ignoré par Git ; `Local.xcconfig.example` sert de modèle.
- Deux cibles, donc deux identifiants d'application consommés sur les 10 autorisés par 7 jours : `fr.lumero.projview` (application) et `fr.lumero.projview.widgets` (extension des widgets et de la Live Activity).
- Les profils gratuits durent **7 jours** (créés le 18/12 à 11 h 57, expirent le 25/12 à 11 h 57), un par cible.
- Installation et réinstallation en Wi-Fi par `xcrun devicectl device install app`, sans câble.
- Limite de 3 applications par appareil : seule `projview` est listée comme application de développeur, l'extension n'est pas comptée à part. Ce n'est pas prouvé au-delà de cet affichage.

**À savoir**

- Le premier lancement est refusé tant que Kylian n'a pas approuvé le certificat (Réglages > Général > VPN et gestion de l'appareil).
- Chaque réinstallation supprime la Live Activity en cours (voir plus bas).
- `devicectl` ne peut pas copier le dossier de l'App Group (accès refusé). L'app recopie donc son journal dans `Documents/journal.txt`, que l'on récupère avec :

```
xcrun devicectl device copy from --device <UDID> --domain-type appDataContainer \
  --domain-identifier fr.lumero.projview --source Documents/journal.txt --destination journal.txt
```

## Partage de données entre l'app et l'extension

**Marche**

- App Group `group.fr.lumero.projview` : le résumé (`summary.json`, protégé jusqu'au premier déverrouillage), les réglages et le journal y sont partagés.
- Trousseau partagé `<préfixe d'équipe>fr.lumero.projview.shared`, accessible après le premier déverrouillage et sur cet appareil seulement. Le nom réel du groupe est passé aux deux cibles par la clé `ProjviewKeychainGroup` de leur `Info.plist`.
- Le bouton « actualiser » du widget a lu le résumé **avec le secret** du trousseau (3 lectures, 35 à 423 ms) : l'extension accède bien au trousseau partagé, y compris écran verrouillé après le premier déverrouillage.
- Le journal horodaté (JSON Lines, 5 000 lignes au plus) est écrit par l'app, les réveils en arrière-plan et le widget, sous coordination de fichiers.

## Widgets

**Marche**

- Six formats : petit, moyen et grand sur l'écran d'accueil ; circulaire, rectangulaire et en ligne sur l'écran verrouillé. Corrects plié et déplié.
- Les chronomètres et les comptes à rebours (`Text(timerInterval:)`, `Text(date, style: .relative)`) avancent sans actualisation du widget. « Lu il y a … » indique l'âge des données.
- Bouton « actualiser » par App Intent (`Button(intent:)`) : lecture du serveur depuis l'extension, puis nouvelle chronologie. Bouton « suivre » qui lance une Live Activity depuis le widget (`LiveActivityIntent`).
- Chaque `getTimeline` est noté dans le journal, avec le format. iOS en demande une toutes les 15 min environ quand la politique est `.after(+15 min)`, et aussi à chaque ajout ou rechargement.
- Une variante « réseau » (petit et moyen) lit elle-même le serveur à chaque chronologie, sans passer par l'app.

**À savoir**

- Le widget en ligne ne se place pas sous l'heure avec les deux autres, mais sur la date, au-dessus de l'heure : peu évident à trouver.
- Le grand widget de la preuve n'est que le moyen avec 7 lignes au lieu de 3.

**Fréquence observée du 19 au 21/12** (usage normal, sans réinstallation) : la variante « réseau » a demandé une chronologie 145 fois, avec un écart médian de 16 min, et le widget ordinaire 157 fois (écart médian de 15 min). Ces demandes continuent la nuit à un rythme réduit (une à trois par heure, presque aucune entre 3 h et 5 h, avec des trous jusqu'à 11 h). Le widget lit donc le serveur bien plus souvent que l'app en arrière-plan. La plupart des lectures ont échoué parce que le MacBook qui servait le résumé d'essai était en veille : cela ne dit rien du serveur réel.

## Live Activity

**Marche**

- Lancement depuis l'app au premier plan et depuis un bouton de widget (`LiveActivityIntent`, compilée dans les deux cibles).
- Carte de l'écran verrouillé : jusqu'à 3 sessions, état, agent, chronomètre, compte à rebours avant reprise, jauge de contexte, heure de la donnée.
- Une activité de la vue globale, ou une par session ; relancer « suivre » sur la même cible met à jour l'activité existante au lieu d'en créer une seconde.
- Mise à jour au passage au premier plan, après une lecture manuelle et pendant les réveils en arrière-plan. Pas de notification push (impossible sans compte payant), donc pas de temps réel quand l'app est suspendue.
- Données périmées : la carte affiche « Données périmées, du HH:MM » et l'îlot un symbole dédié, quand la `staleDate` est passée ou que la donnée a plus de 15 min.

**Pièges relevés sur l'appareil**

- Une `staleDate` déjà passée au lancement donne une activité acceptée (état `active`) mais **affichée nulle part**. La `staleDate` vaut donc l'heure de la donnée + 15 min, et jamais moins d'une minute dans le futur ; la vue signale elle-même une donnée vieille.
- Après une réinstallation, l'activité précédente reste listée dans `Activity.activities` avec l'état « terminée ». Il faut filtrer sur les états `active` et `stale`, et relancer l'activité après chaque réinstallation (donc au moins tous les 7 jours).
- Le simulateur crée et rend l'activité, mais n'affiche pas de Dynamic Island sur l'iPhone Duo : seul l'appareil tranche.

**Durée de vie (nuit du 18 au 19/12)** : activité lancée à 22 h 59, mise à jour en arrière-plan à 23 h 15, 23 h 30 et 23 h 45, puis plus rien (aucun réveil accordé avant 11 h 37). À 8 h 15, la carte n'était plus sur l'écran verrouillé, soit moins de 9 h 16 après le lancement : bien avant les 12 h au plus annoncées (8 h, puis 4 h sur l'écran verrouillé). Le 21/12, iOS ne connaissait plus l'activité du tout, pas même comme terminée. L'heure exacte de disparition n'est pas connue : l'app ne voit rien tant qu'elle est suspendue. Il faut donc compter sur une activité qui ne passe pas la nuit.

## Dynamic Island de l'iPhone Duo

- **Écran extérieur (plié)** : l'îlot compact est une capsule verticale étroite dans la bande de droite. Un texte court comme « 63% » y est tronqué (« 6… »). La partie droite de l'îlot compact n'affiche donc que des symboles et des jauges rondes : un compte à rebours de reprise (`ProgressView(timerInterval:)`), sinon la jauge de contexte, sinon le nombre de sessions. L'îlot étendu occupe toute la largeur en haut de l'écran.
- **Écran intérieur (déplié)** : l'îlot existe aussi, en capsule verticale dans une bande à droite, et s'étend en panneau en haut à droite.
- Les affichages minimal, compact et étendu sont donc tous à concevoir pour une **largeur très faible** : pas de texte dans l'îlot compact.

## Authentification derrière Cloudflare Access

Essais du 18/12 vers 14 h, depuis l'app sur l'iPhone, en Wi-Fi puis en 4G :

| Essai | Wi-Fi | 4G |
|---|---|---|
| Réseau local, `http://192.168.1.21:8090/api/health` | HTTP 200, 21 ms | échec immédiat |
| Tunnel sans connexion, `https://projview.lumero.fr/api/health` | 302 vers la page Access | 302 vers la page Access |
| Tunnel après connexion par le navigateur intégré | 302 | 302 |

- **Réseau local** : marche en Wi-Fi grâce à l'exception `NSAllowsLocalNetworking` d'ATS. La toute première requête échoue pendant que iOS demande l'autorisation « réseau local » ; les suivantes passent (20 à 90 ms). En 4G, rien.
- **Navigateur intégré** (`ASWebAuthenticationSession`, session partagée avec Safari) : Access ne sait pas rappeler `projview://`, la fenêtre ne se ferme que par « Annuler ». L'app ne reçoit ensuite que le cookie `CF_AppSession` (affinité), jamais `CF_Authorization`. La connexion reste dans le navigateur : ni l'app, ni le widget, ni les réveils en arrière-plan ne peuvent s'en servir. **Écartée.**
- **Jeton de service Access** : étudié sur documentation, pas essayé. Une application Access propre au chemin du résumé, avec une politique « Service Auth » ; l'app envoie `CF-Access-Client-Id` et `CF-Access-Client-Secret`. Marche par principe en 4G, depuis le widget et en arrière-plan, puisque ce sont de simples en-têtes. Il faut le faire expirer et le révoquer si l'iPhone est perdu.

**Choix de Kylian (18/12)** : solution mixte.

- Par défaut, le réseau local, avec un délai court.
- En cas d'échec, le tunnel avec un jeton de service Access, rangé dans le trousseau partagé.
- Le jeton et sa politique sont créés par Kylian en 11.2, limités au chemin du résumé, avec une durée de validité. Le secret projview du résumé reste exigé en plus par le serveur.

## Actualisation en arrière-plan

**Marche**

- `BGAppRefreshTask` (`fr.lumero.projview.refresh`) : la demande est acceptée sur l'iPhone (refusée sur le simulateur). Chaque passage en arrière-plan redemande un réveil au plus tôt dans 15 min.
- Premier réveil observé le 18/12 à 13 h 12, 15 min après la demande : résumé lu en 189 ms avec le secret, Live Activity et widgets mis à jour. Un réveil précédent avait échoué sur le délai de 10 s.
- Les widgets demandent une nouvelle chronologie toutes les 15 min environ tant que l'iPhone est utilisé.

**Fréquence du 18/12 au soir au 21/12** : 21 réveils accordés en 3 jours, soit 6 par jour environ. Ils arrivent par grappes, vers 11 h 30-14 h 30 (réveils espacés de 15 à 90 min) et vers 22 h 30, et **jamais entre minuit et 11 h**. Le réveil dure assez pour lire le résumé et mettre à jour la Live Activity et les widgets. L'arrière-plan de l'app ne suffit donc pas à garder une Live Activity fraîche : seuls le premier plan et les widgets donnent un rythme régulier.

**Démenti par le relevé suivant, du 22/12 à 1 h 06 au 25/12 à 10 h 19** : 37 réveils accordés, soit environ 11 par jour, dont 17 entre minuit et 11 h (14 entre minuit et 7 h, 3 entre 7 h et 11 h). L'absence de réveil la nuit n'est donc pas une règle d'iOS ; le rythme reste irrégulier. Par ailleurs, les widgets ne peuvent pas rafraîchir la Live Activity (constaté le 26/12) : seule l'app le fait.

## Ouverture depuis un widget ou une activité

- Les liens universels étant indisponibles avec le compte gratuit, un toucher passe par le schéma d'URL `projview://session/<id>` (identifiants de 1 à 128 caractères, `A-Z a-z 0-9 - _ .`, tout le reste refusé).
- Vérifié sur l'appareil : le petit widget ouvre la session la plus urgente, chaque ligne du grand widget ouvre sa session, le widget rectangulaire de l'écran verrouillé ouvre l'app ; chaque ouverture est notée dans le journal. Le toucher sur la carte de la Live Activity n'a pas été noté dans le journal le 18/12 au soir : non vérifié, à refaire en 11.3.
- L'app ouvre une page minimale de session : état, agent, chronomètre, compte à rebours, bouton « Suivre cette session » (Live Activity) et bouton « Ouvrir dans projview » vers `https://projview.lumero.fr/#/session/<id>` dans Safari.
- Safari garde ses propres cookies, distincts de la PWA installée sur l'écran d'accueil : depuis Safari, il faut une connexion Access à part. Vérifié le 18/12 : le bouton ouvre Safari, pas la PWA installée sur l'écran d'accueil. La page s'est affichée sans demande de connexion, car Safari avait déjà une connexion Access valide (dont celle faite par le navigateur intégré à 14 h, qui partage les cookies de Safari) ; à son expiration, Safari redemandera la connexion.

## Limites du compte gratuit

- Profils de 7 jours : passé ce délai, l'app ne s'ouvre plus jusqu'à la réinstallation depuis le MacBook. Une réinstallation supprime la Live Activity en cours, mais garde l'App Group, le trousseau et les widgets posés.
- 10 identifiants d'application par 7 jours (2 utilisés), 3 applications de développeur par appareil (1 utilisée).
- Pas de notifications push : ni notification distante, ni mise à jour distante des Live Activities. Les alertes en temps réel restent à la PWA (Web Push, D43).
- Pas de liens universels, pas de distribution par TestFlight ni par l'App Store.
- App Groups, trousseau partagé, widgets, App Intents, Live Activities et tâches d'arrière-plan sont **disponibles** avec le compte gratuit.

## Ce qui change pour 11.2 à 11.4

**11.2 — Widgets personnalisés**

- Accès au serveur selon le choix de Kylian : réseau local, puis tunnel avec le jeton de service Access ; une seule fonction de lecture partagée par l'app, le widget et les réveils.
- Création du jeton et de la politique « Service Auth » par Kylian, avant le développement de cette partie.
- Côté serveur : `GET /api/mobile/summary` au format de `ios/Shared/Summary.swift` (pire cas d'environ 2,9 Ko pour 8 sessions, sous la limite de 4 Ko des Live Activities).
- Vraie mise en page pour le grand widget, au lieu d'une liste plus longue.
- Fréquence d'actualisation : référence de l'étude, une chronologie toutes les 15 à 16 min environ, moins la nuit. Le widget peut lire le serveur lui-même (variante « réseau ») plutôt que dépendre des réveils de l'app, rares et absents la nuit.

**11.3 — Live Activities et Dynamic Island**

- Îlot compact sans texte sur l'iPhone Duo : symboles et jauges seulement, sur les deux écrans.
- `staleDate` jamais dans le passé au lancement ; signalement de données vieilles fait aussi par la vue.
- Relancer l'activité après chaque réinstallation ; filtrer les activités terminées.
- Relance au-delà de 8 h : impossible sans l'app au premier plan (pas de push, aucun réveil la nuit). Proposition : ne pas relancer automatiquement ; l'app relance ou propose de relancer le suivi quand Kylian l'ouvre et qu'aucune activité ne tourne.

**11.4 — Installation et renouvellement**

- La procédure de l'étude marche sans câble : `xcodebuild -allowProvisioningUpdates` puis `xcrun devicectl device install app`.
- Le renouvellement tous les 7 jours doit aussi relancer la Live Activity (ou le rappeler à Kylian).
- Pour suivre l'état de l'app sans Xcode, garder la copie du journal dans `Documents/`.

## Reste à vérifier en 11.3

- Ouverture de l'app par un toucher sur la carte de la Live Activity.
- Heure exacte de disparition de l'activité : le relevé note désormais « aucune connue d'iOS » quand elle a disparu, mais l'app ne voit rien tant qu'elle est suspendue.

## 11.2 — Widgets configurables, partie iOS (21/12/2026)

Le rapport ci-dessus décrit la 11.1. Les indications suivantes s'appliquent à la nouvelle version. La route serveur et l'essai réel en déplacement restent à faire.

### Connexion

Dans projview, ouvrir Réglages. Les adresses autorisées sont celles de la compilation. Utiliser « Rétablir les adresses autorisées » pour remplacer une ancienne adresse de l'étude.

- Réseau local par défaut — `https://192.168.1.21:8443/api/mobile/summary` (2,5 s), clé du serveur épinglée (voir « HTTPS local à clé épinglée »).
- Tunnel — `https://projview.lumero.fr/api/mobile/summary` (8 s).
- Saisir le jeton mobile projview (`PROJVIEW_MOBILE_TOKEN` du serveur, accepté sur `/api/mobile/summary` seulement ; le jeton de lecture y est refusé en 401, et la route répond 404 tant que le jeton mobile n'est pas configuré sur le serveur). Pour le tunnel, renseigner aussi les deux champs Access, une fois que Kylian aura configuré Service Auth sur le chemin du résumé. Les laisser vides pour le réseau local seul.
- « Essayer » teste les valeurs saisies sans remplacer les réglages ni le résumé. La réponse indique la voie, les octets, les sessions et le temps total. Au premier accès local, autoriser le réseau puis réessayer si nécessaire.
- « Enregistrer » place les trois valeurs sensibles dans le trousseau partagé et déclenche une lecture. Les adresses et le dernier résumé valide sont dans l'App Group. Le journal ne contient ni en-têtes ni corps de réponse.

L'app, le widget, le bouton et les réveils utilisent SummaryClient.fetch. Le jeton Bearer est transmis aux deux destinations, toujours en HTTPS. Le client valide aussi le port et le chemin. Les en-têtes CF-Access-Client-Id et CF-Access-Client-Secret sont réservés au tunnel HTTPS. Les redirections ne sont pas suivies.

Une erreur de transport, un serveur local non reconnu ou une réponse inexploitable déclenche le repli si Access est configuré. Un 401 ou 403 local est signalé directement. Une annulation ou une erreur d'écriture du cache ne déclenche pas de deuxième requête. Le dernier résumé valide reste disponible. Contrat inchangé dans `ios/Shared/Summary.swift`, huit sessions au maximum, moins de 4 096 octets, dates RFC 3339 avec ou sans fractions.

### Essai sans secrets sur le MacBook

Depuis `ios/`, servir uniquement le dossier d'essai sur l'interface Wi-Fi. Adapter l'IP du Mac dans les deux commandes si elle change, sur le sous-réseau 192.168.1.x.

```sh
python3 -m http.server 8000 --bind 192.168.1.28 --directory fixtures
```

Dans un autre terminal, depuis `ios/`, lancer le test d'intégration dédié.

```sh
xcodebuild -project Projview.xcodeproj -scheme ProjviewApp \
  -configuration Debug -destination 'platform=iOS Simulator,name=iPhone Duo' \
  INFOPLIST_PREPROCESSOR_DEFINITIONS=PROJVIEW_LOCAL_IP=192.168.1.28 \
  -only-testing:ProjviewTests/FixtureTests test
```

Pour l'iPhone, appliquer le même argument de préprocesseur à la compilation Debug signée. Ce mode utilise le fichier /summary.json sur le port 8000, en HTTP, sans jeton ni repli. C'est la seule compilation qui contient une exception ATS, limitée à l'IP du MacBook. La compilation normale rétablit l'adresse du serveur. Arrêter le serveur temporaire après les essais.

### Utilisation et contrôles sur l'iPhone Duo

1. Ouvrir l'app, essayer puis enregistrer. Vérifier les quatre sessions et l'attente. Ajouter « Sessions projview ». Remplacer l'ancienne variante expérimentale « projview (réseau) » si elle était installée.
2. Appui long, « Modifier le widget », puis « Suivre ». Choisir toutes les sessions, les épinglées, un projet ou une session. Les choix proviennent du dernier résumé. Les projets sont regroupés par nom, les sessions par identifiant. Une cible absente reste sélectionnée. Les compteurs filtrés portent uniquement sur les lignes reçues.
3. Vérifier petit, moyen et grand, plié puis déplié, avec et sans teinte. Vérifier l'ouverture de la bonne session, les boutons, la carte prioritaire du grand format et l'absence de coût Codex. Signaler toute troncature avec le format et une capture.
4. Sur l'écran verrouillé, placer le cercle et le rectangle sous l'heure, la ligne sur la date. Vérifier les symboles monochromes. Sélectionner une session avec contexte pour la jauge circulaire.
5. Les dates du fichier sont fixes. Le symbole d'ancienneté est attendu au-delà de 15 minutes. La galerie utilise Summary.preview avec une reprise future. Pour essayer le décompte en réseau, servir une copie temporaire du fichier avec des dates décalées, sans modifier la référence.
6. Arrêter le serveur et actualiser. Vérifier le maintien du cache avec signal d'échec. Relancer le serveur, actualiser et vérifier la reprise. Laisser ensuite le Mac éveillé et l'app en arrière-plan. Exporter le journal après plusieurs heures en indiquant les plages de veille.

Chaque chronologie demande une nouvelle lecture, sauf succès datant de moins de cinq secondes. Le bouton déclenche directement une lecture. La prochaine chronologie est demandée après 15 minutes, à la discrétion d'iOS. Comparer les lignes getTimeline par famille et les réussites réseau séparément. La médiane de 16 minutes mesurée en 11.1 reste une référence historique.

### Résultats au 21/12

Les 20 tests initiaux passent sur le simulateur iPhone Duo. Huit nouveaux tests couvrent notamment dates, destinations, repli et confidentialité, ATS, cache, filtres et présentation. Un test supplémentaire réservé à la configuration Mac a reçu 1 484 octets par le réseau local, avec un serveur temporaire refusant les trois en-têtes d'authentification. Le tunnel a été simulé. Le rendu physique, la fréquence de cette version et les données réelles restent à valider.

### Installation et essais sur données réelles (22/12/2026)

Branche `claude/phase-11-2-installation`, depuis `main` (`0b91957`), serveur en production (`sha-2f8ae7e`) avec le jeton mobile configuré. 33 tests Swift verts sur le simulateur « iPhone Duo ». Installation en Wi-Fi à 0 h 25, puis deux réinstallations de correctifs d'affichage (0 h 41 et 0 h 58). Profils gratuits valables jusqu'au 25/12 à 11 h 57.

- **Connexion** : un premier essai a reçu « HTTP 401 · jeton mobile refusé » (jeton mal collé), le suivant « Réseau local · 547 octets · 2 sessions · 15 ms ». L'exception ATS sur `192.168.1.21` fonctionne sur l'iPhone, sans invite bloquante ; aucun repli vers `NSAllowsLocalNetworking` n'a été nécessaire. Le journal ne contient ni le jeton ni les en-têtes. Champs Access laissés vides (réseau local seul).
- **Écran d'accueil** (petit, moyen, grand) : vraies sessions (Claude Code et Codex, contexte, tokens, coût pour Claude seulement, « Lu à … »). Le bouton d'actualisation relit le serveur en 23 à 34 ms. Chaque toucher ouvre la bonne session (journal : `ouverture de la session …` pour la session Codex puis la session Claude).
- **Écran verrouillé** (rond, rectangle, ligne) : corrects ; le rectangle et le rond ouvrent la session.
- **Configuration « Suivre »** : la liste propose « Toutes les sessions », « Sessions épinglées », un choix par projet et un par session du dernier résumé. « Sessions épinglées » sans épingle affiche « Aucune épingle » ; un projet ou une session ne montrent que la session choisie. Les choix ne contiennent que les projets et sessions présents au moment de la configuration.
- Deux widgets lus à une minute d'écart peuvent différer (l'un « travaille », l'autre « tour fini ») : chacun lit le serveur de son côté.

Corrections faites pendant l'essai :

- l'en-tête « ✋ 0 2 actives » devient « ✋ 0 à traiter · 2 actives », avec l'accord « 1 active », « 1 session » partout (widgets, Live Activity, journal) ;
- le chronomètre depuis le début (« 253:08:40 » pour une session ouverte depuis plus de 10 jours) n'est affiché que pour une session en cours (travail, attente, erreur) depuis moins de 24 h ; sinon l'heure du dernier événement, ou sa date ;
- « Tour Fini » devient « Tour fini ».

Point remonté au serveur : « 407 M tok » pour une session Claude Code, sans doute parce que le total compte les lectures du cache ; exact mais peu parlant à côté du coût.

**Relevé de fréquence des widgets** : début le 22/12/2026 à 1 h 05, usage normal, sans réinstallation, jusqu'au 25/12 au matin (expiration des profils). Comparer les lignes `getTimeline` par format et les lectures `Réseau local` du journal.

**Résultat, du 22/12 à 1 h 06 au 25/12 à 10 h 19** (journal exporté par Kylian).

Méthode : journée = 7 h à minuit, soit environ 54 h sur la période. Pour chaque format, les lignes `getTimeline` à moins de 60 s de la première forment une seule actualisation. Celles qui suivent de 10 s au plus une activité de l'app ou un bouton sont écartées. Actualisations et écarts portent sur ce même ensemble, les écarts entre deux actualisations du même jour.

| Format | Lignes brutes en journée | Actualisations en journée | Écart médian | Moitié centrale des écarts | Écart maximal |
|---|---|---|---|---|---|
| Petit | 420 | 224 | 15 min | 7 à 16 min | 52 min |
| Moyen | 224 | 125 | 15 min | 15 à 18 min | 7 h 32 |
| Grand | 416 | 223 | 15 min | 7 à 16 min | 52 min |
| Circulaire | 315 | 224 | 15 min | 7 à 16 min | 52 min |
| Rectangulaire | 315 | 224 | 15 min | 7 à 16 min | 52 min |
| En ligne | 630 | 224 | 15 min | 7 à 16 min | 52 min |

- Une actualisation donne souvent plusieurs lignes, toujours au moins deux pour le format en ligne. Le journal ne nomme pas le widget : impossible de dire s'il s'agit de plusieurs widgets du même format ou de demandes répétées par iOS. Les écarts sont donc ceux du format, pas d'un widget précis.
- Le widget demande une relecture 15 min après la précédente : iOS suit cette cadence la plupart du temps, sans la garantir.
- Le format moyen a eu trois longs trous le 24/12 (7 h 32, 2 h 44 et 2 h 37), pendant que les autres formats continuaient. Le journal ne dit pas pourquoi.
- Lectures réussies par les widgets : 479, dont 338 par le réseau local (médiane 33 ms) et 141 par le tunnel (282 ms). 38 lectures ont échoué, soit 7 % ; le dernier résumé valide reste alors affiché.
- Les demandes continuent la nuit, avec des trous variables (aucune entre 4 h et 5 h le 22/12).
- Réveils de l'app en arrière-plan : 37 en un peu plus de 3 jours, par grappes. Ils ne suffisent pas à rafraîchir les données.

**Limites à retenir** : données vieilles de 15 min en temps normal, jusqu'à près d'une heure par moments, et plusieurs heures pour le format moyen le 24/12 ; aucune mise à jour immédiate possible sans ouvrir l'app ou toucher « Actualiser ». Pour une alerte, compter sur les notifications de la PWA.

### HTTPS local à clé épinglée (22/12/2026, D46)

Branche `claude/phase-11-2-https`. Pas encore installée sur l'iPhone.

- **Adresse** : `https://192.168.1.21:8443/api/mobile/summary`, pour l'app et l'extension. Aucune requête en HTTP, sauf le résumé d'essai des compilations Debug.
- **Empreinte** : `XhxT7vM86BQYjB49mba4+xA4b722EFtKrk+h/NYV7tc=` (`Connection.localPin`). C'est le SHA-256, en base64, de la clé publique P-256 au format DER SubjectPublicKeyInfo. Elle est publique. Changer la clé du serveur oblige à changer cette constante et à réinstaller l'app. Pour la vérifier sans jeton (réponse attendue : 401) :

```sh
curl -sk -o /dev/null -w '%{http_code}\n' \
  --pinnedpubkey 'sha256//XhxT7vM86BQYjB49mba4+xA4b722EFtKrk+h/NYV7tc=' \
  https://192.168.1.21:8443/api/mobile/summary
```

- **Contrôle** : `SummarySessionDelegate` (`ios/Shared/LocalPinning.swift`) compare la clé pendant la négociation TLS, pour cette adresse et ce port seulement. Autre clé : connexion annulée avant l'envoi de la requête et du jeton, « Serveur local non reconnu », puis tunnel s'il est configuré. Le tunnel garde la vérification normale d'iOS. Le nom et les dates du certificat local ne sont pas vérifiés : il est refait à chaque démarrage, seule la clé compte.
- **Migration** : l'ancienne adresse `http://192.168.1.21:8090/…` de l'App Group est remplacée à la première lecture des réglages, par l'app ou par un widget. Le jeton reste dans le trousseau.
- **ATS** : aucune exception n'est nécessaire, elle est retirée des deux cibles. Essai sur le simulateur « iPhone Duo » (iOS 27.3) contre le vrai serveur : 401 avec la bonne empreinte, refus avec une autre, avec ou sans exception. À confirmer sur l'iPhone à l'installation.
- **Tests** : `PinnedTLSTests` lance un vrai serveur TLS sur la boucle locale et vérifie qu'il ne reçoit rien quand la clé n'est pas la bonne. L'essai contre le serveur de production, sans jeton, est désactivé par défaut ; préfixer la commande de test par `TEST_RUNNER_PROJVIEW_LIVE=1` pour l'activer.

## 11.3 — Live Activity (22/12/2026)

Branche `claude/phase-11-3`. Codée et testée sur le simulateur, pas encore installée sur l'iPhone.

### À l'ouverture de l'app

L'app relit le serveur, puis traite chaque suivi mémorisé dans l'App Group (`ActivityFollow`), et recharge les widgets.

| Situation | Effet |
|---|---|
| Carte en cours, moins de 4 h | Mise à jour |
| Carte en cours, 4 h ou plus | Remplacée par une neuve |
| Arrêtée par iOS (`ended`), 8 h passées ou réinstallation | Relancée ; l'ancienne carte est retirée |
| Disparue avant 8 h | Sans doute retirée à la main : « Reprendre le suivi » |
| À relancer, mais session absente du résumé | « Reprendre le suivi », pas de carte vide |

- « Relancer automatiquement », coupé : les relances deviennent « Reprendre le suivi ». Une carte en cours de plus de 4 h est quand même remplacée.
- « Arrêter » efface les suivis mémorisés et retire toutes les cartes.
- D'après Apple, `dismissed` veut dire « retirée par une personne ou par le système ». Avant 8 h, on suppose un retrait à la main ; après, un arrêt par iOS. Une carte figée retirée à la main après 8 h est donc relancée à l'ouverture suivante.
- La carte neuve est demandée avant le retrait de l'ancienne : si iOS la refuse, l'ancienne reste.

### Carte et îlot

- Chaque session : projet, durée ou compte à rebours, jauge ; puis agent, état ou motif d'attente, branche. La carte à trois sessions mesure 156 points (rendu hors écran, 340 points de large), pour 160 permis. La taille du texte y est donc limitée à la taille standard.
- Bouton « Actualiser » sur la carte et dans l'îlot étendu (`RefreshActivityIntent`) : relit le serveur, met à jour la carte et les widgets.
- Îlot compact : symboles et jauges seulement.
- Session suivie absente du résumé : dernier état connu, « Plus dans le résumé », sans chronomètre.
- Un toucher ouvre la session (celle de la ligne en vue globale). Le journal ajoute « (Live Activity) » à l'ouverture.

### À vérifier sur l'iPhone

- **Limite constatée le 26/12 : les widgets ne peuvent pas mettre la carte à jour.** iOS ne montre aucune Live Activity à leur extension (journal de 13 h 07 à 18 h 45 : 0 activité visible à chaque essai) ; le code d'essai est retiré. Seule l'app met la carte à jour : à l'ouverture, par le bouton « Actualiser » et lors des réveils accordés par iOS en arrière-plan (9 le 26/12 entre 13 h 39 et 17 h 55, espacés de 15 à 56 min, rythme non garanti).
- Retrait effectif d'une carte déjà arrêtée par iOS : une seule carte doit rester.
- Bouton « Actualiser », écran verrouillé compris ; toucher sur la carte et sur une ligne.
- Détection de la réinstallation, fondée sur le changement du dossier de l'app.

## Phase 13 — Ouvrir la session dans Claude ou ChatGPT (22/12/2026, D49)

Branche `claude/phase-13-ios`. Codée et testée sur le simulateur, pas encore installée sur l'iPhone.

- Page de session, au-dessus d'« Ouvrir dans projview » : « Ouvrir dans Claude » ou « Ouvrir dans ChatGPT ».
  - Claude : `https://claude.ai/code/<remote_id>`, pour une session ouverte par Remote Control.
  - Codex : `https://chatgpt.com/codex/open-app?codex_thread_id=<uuid>`.
- Pas de bouton sans identifiant valide (terminal Claude sans Remote Control, par exemple) ou si la session n'est plus dans le résumé.
- L'adresse s'ouvre dans l'app Claude ou ChatGPT (option `universalLinksOnly`), sinon dans Safari. Le journal note « ouverture dans Claude : app » ou « app absente, Safari ».
- Si la page claude.ai s'ouvre alors que l'app est installée, iOS a retenu le navigateur pour ce site : appui long sur « Ouvrir dans Claude » dans projview (la PWA ou le site), puis « Ouvrir dans “Claude” ».

À vérifier sur l'iPhone : une session Claude et une session Codex s'ouvrent dans la bonne app, sur la bonne conversation.

## 11.4 — Installation et renouvellement (23/12/2026)

Avec un compte Apple gratuit, l'app cesse de s'ouvrir 7 jours après la création de son profil de signature. La PWA n'est pas concernée.

### Constats

- Xcode réutilise le profil en cache tant qu'il est valide : recompiler et réinstaller ne repousse donc pas l'échéance (vu le 22/12, date restée au 25/12).
- Écarter les deux profils de projview (app et widgets) avant de compiler donne des profils neufs de 7 jours, même avant l'expiration. Essayé le 23/12 sans installation : échéance passée du 25/12 11 h 57 au 30/12 12 h 28.
- Première installation réelle par le script le 26/12, app déjà expirée : 29 s en Wi-Fi, échéance le 02/01/2027 à 13 h 05. L'app s'ouvre normalement.
- Premier renouvellement automatique le 31/12, avant l'expiration : lancé par `launchd` à 13 h 09, peu après l'allumage du Mac, 29 s en Wi-Fi (commit 7bc5285). Échéance passée du 02/01 à 13 h 05 au 07/01/2027 à 13 h 10, sans interruption. Kylian signale ensuite que tout fonctionne sur l'iPhone. Le serveur a reçu la nouvelle échéance à 13 h 10, par l'en-tête de l'app ou d'un widget.
- Confirmé par Kylian le 31/12 : rappel Discord reçu ; carte en cours avant la réinstallation, repartie seule à l'ouverture de l'app ; carte laissée plus de 8 h ou une nuit, puis une seule carte, à jour, à l'ouverture (11.3).
- Limite : ce renouvellement dépend du Mac allumé et de l'iPhone déverrouillé à côté dans les 48 h avant l'échéance. Le rappel Discord (D54) sert à y penser ; un oubli arrête l'app et ses widgets jusqu'au passage suivant, pas la PWA.

### Première installation

1. Xcode > Réglages > Comptes : connecter le compte Apple. Copier `ios/Config/Local.xcconfig.example` en `Local.xcconfig` et y mettre le Team ID (fichier ignoré par Git).
2. Relier l'iPhone par câble, le déverrouiller et toucher « Se fier ». L'association sert ensuite en Wi-Fi, sur le même réseau.
3. iPhone : Réglages > Confidentialité et sécurité > Mode développeur, activer, redémarrer, confirmer.
4. Compiler et installer (ci-dessous).
5. Si iOS refuse d'ouvrir l'app : Réglages > Général > VPN et gestion de l'appareil, faire confiance au certificat de développement.

### Renouvellement manuel

Suffit à lui seul si l'automatisation n'est pas fiable. iPhone déverrouillé, sur le même Wi-Fi.

1. Mettre de côté les profils dont le nom contient `fr.lumero.projview`, dans `~/Library/Developer/Xcode/UserData/Provisioning Profiles`. Les déplacer, sans les supprimer.
2. Depuis `ios/`, sur `main` à jour, avec un `<UDID>` lu par `xcrun devicectl list devices` :

```sh
xcodebuild -project Projview.xcodeproj -scheme ProjviewApp -configuration Debug \
  -destination 'generic/platform=iOS' -derivedDataPath build/dd -allowProvisioningUpdates build
security cms -D -i build/dd/Build/Products/Debug-iphoneos/ProjviewApp.app/embedded.mobileprovision \
  | plutil -extract ExpirationDate raw -
xcrun devicectl device install app --device <UDID> build/dd/Build/Products/Debug-iphoneos/ProjviewApp.app
```

3. Vérifier la date avant d'installer. Ouvrir ensuite l'app pour relancer la Live Activity, que la réinstallation arrête.

### Script `ios/outils/renouveler.sh`

| Commande | Effet |
|---|---|
| `valider <commit>` | Enregistre le commit à installer. Refusé s'il n'est pas dans `origin/main` |
| `a-blanc` | Vérifie l'échéance, la source et l'iPhone, sans signer ni installer |
| `installer` | Signe et installe après confirmation, quelle que soit l'échéance. Nécessaire la première fois |
| `auto` | Renouvelle s'il reste moins de 48 h. Appelé par `launchd` |
| `activer`, `desactiver` | Pose ou retire la tâche automatique |
| `etat` | Échéance, commit, tâche et dernières lignes du journal |

- Tout est dans `~/Library/Application Support/projview-renouvellement` : copie du dépôt, script, journal. Une tâche de fond peut se voir refuser l'accès à `Documents`. Après une modification du script ou un nouveau commit à installer, relancer `valider`.
- La tâche passe toutes les 15 min ; un passage manqué en veille est rattrapé au réveil. Rien ne tourne si le Mac est éteint ou la session fermée.
- Un iPhone absent ou verrouillé fait attendre le passage suivant, avec une alerte s'il reste moins de 24 h. Trois signatures par jour au plus. Une alerte par jour et par motif.
- Si le nouveau profil n'expire pas plus tard que l'ancien, rien n'est installé. En cas d'échec, les profils mis de côté sont remis.
- L'échéance connue du script est celle de sa dernière installation : une installation faite à la main ne la met pas à jour.
- Essais simulés, sans signature ni iPhone : `ios/outils/essais.sh`.

### Rappel dans l'app

L'app lit la date de son profil, l'affiche dans Réglages et programme une notification locale 24 h avant. Elle la remplace à chaque ouverture et à chaque réveil d'arrière-plan. iOS demande l'autorisation à la première ouverture. Après un renouvellement, l'ancien rappel peut encore apparaître tant que l'app n'a pas été ouverte.

### Date transmise au serveur

À chaque lecture du résumé, l'app et les widgets envoient la fin de validité de leur profil dans l'en-tête `X-Projview-App-Expires` (RFC 3339, UTC, par exemple `2027-01-02T12:05:00Z`), par le réseau local comme par le tunnel. Aucun identifiant n'y figure. L'en-tête est absent si le profil est illisible (simulateur) et en mode d'essai sur le MacBook. Il sert au rappel Discord du serveur : allumer le MacBook quand l'échéance approche.

La tâche `launchd` est active sur le MacBook depuis le 26/12. Le MacBook n'étant pas utilisé chaque semaine, elle ne suffit pas seule : il faut l'allumer dans les 48 h avant l'échéance, session ouverte, iPhone déverrouillé sur le même Wi-Fi.

### Pannes courantes

| Signe | À faire |
|---|---|
| « No Account » ou « No profiles » | Reconnecter le compte Apple dans Xcode > Réglages > Comptes |
| `errSecInternalComponent` | Déverrouiller le trousseau : ouvrir la session du Mac, puis recommencer |
| iPhone introuvable | Même Wi-Fi, iPhone déverrouillé ; sinon le relier par câble |
| Deux iPhone associés | Le script s'arrête ; installer à la main |
| « App non disponible » sur l'iPhone | Profil expiré : renouveler |
