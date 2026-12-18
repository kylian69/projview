# Application iOS : rapport de l'étude de faisabilité (phase 11.1)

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
| Arrière-plan | Réveils accordés ; fréquence sur plusieurs jours à compléter |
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

**Fréquence de la variante « réseau »** : à compléter après l'observation du 19/12.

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

**Durée de vie (limite de 8 h)** : à compléter avec l'essai de la nuit du 18 au 19/12. L'app note l'état et l'âge de chaque activité à chaque passage au premier plan.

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

**Fréquence sur plusieurs jours** : à compléter avec le journal exporté après 3 ou 4 jours d'usage normal, sans réinstallation.

## Ouverture depuis un widget ou une activité

- Les liens universels étant indisponibles avec le compte gratuit, un toucher passe par le schéma d'URL `projview://session/<id>` (identifiants de 1 à 128 caractères, `A-Z a-z 0-9 - _ .`, tout le reste refusé).
- Vérifié sur l'appareil : le petit widget ouvre la session la plus urgente, chaque ligne du grand widget ouvre sa session, le widget rectangulaire de l'écran verrouillé ouvre l'app ; chaque ouverture est notée dans le journal. Le toucher sur la carte de la Live Activity est à vérifier le 18/12 au soir.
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
- Fréquence d'actualisation : celle mesurée pendant l'étude sert de référence au critère « Fini quand ».

**11.3 — Live Activities et Dynamic Island**

- Îlot compact sans texte sur l'iPhone Duo : symboles et jauges seulement, sur les deux écrans.
- `staleDate` jamais dans le passé au lancement ; signalement de données vieilles fait aussi par la vue.
- Relancer l'activité après chaque réinstallation ; filtrer les activités terminées.
- Relance au-delà de 8 h : à décider avec la durée de vie mesurée dans la nuit du 18 au 19/12.

**11.4 — Installation et renouvellement**

- La procédure de l'étude marche sans câble : `xcodebuild -allowProvisioningUpdates` puis `xcrun devicectl device install app`.
- Le renouvellement tous les 7 jours doit aussi relancer la Live Activity (ou le rappeler à Kylian).
- Pour suivre l'état de l'app sans Xcode, garder la copie du journal dans `Documents/`.

## Reste à compléter

- Durée de vie de la Live Activity et ouverture depuis la carte (nuit du 18 au 19/12).
- Fréquence de la variante « réseau » du widget et des réveils `BGAppRefreshTask`, sur 3 ou 4 jours.
