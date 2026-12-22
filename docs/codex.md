# Suivre Codex CLI dans projview

Testé les 16 et 22 décembre 2026 avec Codex CLI 0.178.0 sous Linux. Les conversations de
l’application ChatGPT sans processus Codex sur la machine ne remontent pas.

## Activer après fusion

La session principale déploie le serveur et son interface depuis main, puis
installe le client sur la VM .27 sous le compte homelab. Conserver les réglages
Claude Code existants. Vérifier le diff avant de confirmer l'écriture.

```sh
make install-client
projview install --codex --permissions --dry-run
projview install --codex --permissions
```

- Sans `--permissions`, l'installation active seulement le suivi. Réinstaller
  sans cette option rend les décisions au terminal.
- Le client fusionne les groupes dans `$CODEX_HOME/hooks.json` (par défaut
  `~/.codex/hooks.json`) et crée une sauvegarde horodatée à chaque modification
  d'un fichier existant. Il ne modifie ni config.toml ni les réglages de Claude.
- Dans une nouvelle session interactive Codex, ouvrir `/hooks`, examiner les
  commandes du binaire installé et valider uniquement les groupes projview.
  Refaire cette revue en cas de changement. Relancer Codex pour tester le démarrage.
- Les autorisations exigent également `PROJVIEW_PERMISSIONS=1` sur la machine
  (fichier env du client, mode 600) et le réglage de la page Projet. Ces deux
  réglages sont partagés avec Claude. Ne pas les modifier pour désactiver
  uniquement Codex. L'accès distant reste derrière Cloudflare Access et la
  connexion projview. Le PIN du serveur est requis pour autoriser.
- Pour retirer les hooks, vérifier `projview uninstall --codex --dry-run` puis
  lancer `projview uninstall --codex`. Redémarrer la session.

## Utilisation

La carte et la page de session portent la mention Codex. L'identifiant transmis
est préfixé par `codex-` et le rattachement au projet utilise le dossier de
travail et le dépôt habituels. Les outils, les prompts et les transitions
sont transmis par le client avec les exclusions, la file et le masquage
existants. Seuls les compteurs, le modèle et les identifiants de mesure sont
extraits de la transcription locale. Ni le fichier, ni son chemin, ni les
résultats d'outils ne sont envoyés. Le contrôle de transcription Claude reste
séparé.

### Démarrer et fermer une session

Depuis le dossier du projet sur la VM, lancer `projview codex` (équivalent à
`codex --no-daemon`, plus la variable qui autorise les réponses depuis le
téléphone). Cette sous-commande remplace l'ancienne forme `projview DOSSIER`
pour un dossier nommé `codex` : utiliser alors `projview ./codex`. Pour reprendre une session, utiliser
`projview codex resume`. Un lanceur SSH Windows peut terminer sa commande
distante par `exec projview codex` après installation du nouveau client.

Le terminal dispose de son propre serveur, sans arrêter le serveur partagé.
`Stop` termine le tour. Une sortie normale par `/exit` déclenche `SessionEnd`
et ferme la carte. Avec `codex` seul, un fil peut rester ouvert côté serveur
partagé après la déconnexion du terminal. Ne pas déduire une fermeture d'un
simple silence : la conversation peut encore être ouverte sur un autre client.
Un arrêt brutal du processus ne garantit pas la livraison de SessionEnd.

### Ouvrir le fil dans ChatGPT

La page Session propose « Ouvrir dans ChatGPT », pour un fil partagé comme pour
un terminal indépendant. Voir `docs/installation.md` (phase 13).

### Compteurs

Sous Codex 0.178.0, les relevés `token_usage_record` et
`event_msg/token_count` peuvent décrire la même réponse. Le cumul d'entrée
et de sortie de la session sert de clé stable. On additionne les compteurs
de chaque réponse une seule fois. L'entrée hors cache exclut le cache lu et
écrit. Le raisonnement fait déjà partie des sorties. La jauge rapporte les
tokens de la dernière réponse, entrée comprise, à la fenêtre indiquée par
Codex. Le total de la carte cumule les réponses de la session. Sans tarif
connu, le détail ne présente pas un coût nul comme un montant facturé.

Le coût est un équivalent API, au tarif public d'OpenAI relevé le
22 décembre 2026 : ce n'est pas ce que facture l'abonnement. Au-delà de
272 000 tokens d'entrée, le tarif long s'applique. `codex-auto-review` n'a pas
de tarif publié et reste sans coût. Au démarrage, le serveur calcule le coût des
réponses déjà enregistrées dont le modèle a reçu un tarif.

Les quotas 5 h et 7 jours viennent des mêmes relevés et s'affichent sur la page
Session, comme pour Claude Code.

### Fichiers modifiés

La page Session et l'historique listent les fichiers touchés par `apply_patch`.
Les fichiers modifiés par une commande shell n'y figurent pas, et les sessions
antérieures au client de la phase 12 restent sans liste. Pour le suivi, le
client n'envoie que les chemins et une empreinte SHA-256 du patch, sans les
chemins des dossiers exclus.

La lecture incrémentale reste limitée aux fichiers réguliers
`$CODEX_HOME/sessions/**/rollout-*-<session_id>.jsonl` sans lien symbolique.
Les sessions éphémères sans trace ne fournissent pas de compteurs. Le format
local peut évoluer. Une ligne incomplète attend la lecture suivante.

### Autorisations

Une demande Bash compatible affiche la machine, le dossier et la commande.
Relire la commande en entier. Confirmer le refus ou saisir le PIN pour autoriser
la demande courante. Une demande remplacée nécessite une nouvelle sélection.
Les commandes trop longues, à caractères de contrôle ambigus ou modifiées par
le masquage et les demandes MCP restent locales.

Une demande `apply_patch` affiche les fichiers et le patch entier. Elle reste
dans Codex si le patch dépasse 8 Kio, contient une ligne de plus de
2 000 caractères, un secret reconnu ou un caractère invisible, ou touche un
dossier exclu. Le serveur efface le contenu du patch dès que la demande est
close ; celui d'une demande abandonnée part à la purge suivante.

Par défaut, seul le lanceur `projview codex` propose ces demandes au
téléphone (D41). Il pose `PROJVIEW_CODEX_TERMINAL=1` pour son processus.
Ne pas exporter cette variable globalement.

#### Option pour les fils partagés (phase 9 ter)

Après installation du client mis à jour, ajouter `PROJVIEW_CODEX_SHARED=1`
dans le fichier privé `~/.config/projview/env` de la machine. Les deux
interrupteurs existants (machine et projet), le groupe approuvé
`PermissionRequest` avec `--permissions` et le PIN restent nécessaires.
Le client relit le réglage à chaque appel. Retirer la ligne ou passer à
`0` désactive le partage pour les prochaines demandes sans modifier les
hooks, Claude Code ou le lanceur dédié.

Sur Codex CLI 0.178.0, le client vérifie localement l'identifiant du fil
et le tour racine correspondant au `turn_id` du hook. Le fil peut changer
d'appareil. Son origine seule ne suffit pas pour distinguer une reprise
par `codex exec`. Les marqueurs observés sont `composer`, `remote_ios`
et `user` (terminal). Avec le démon partagé, un terminal classique peut
porter `source: vscode` au lieu de `cli`. Les deux sources sont admises
pour un tour racine déclenché par `user`. Les essais sur la .27 ont donné
`exec` pour une exécution non interactive et pour la reprise d'un fil
terminal par `codex exec resume`. Les deux restent hors du partage.
Le champ `turn_trigger` est déclaratif et ne remplace
ni les contrôles d'accès ni le PIN. Dans cette procédure, Desktop et Web
désignent uniquement les fils servis par la VM .27. Un fil exécuté dans le
Cloud ou sur une autre machine ne passe pas par les hooks de la .27.

Le client examine l'en-tête (256 Kio maximum) et cherche le début du tour
et son dernier `turn_context` dans les 4 derniers Mio de la trace validée.
Il retient uniquement les contextes dont `payload.turn_id` correspond au
`turn_id` de la demande. Seul `approvals_reviewer: "user"` dans le dernier
contexte permet le transfert d'une demande partagée. Ces métadonnées
restent locales.

Le suivi des alertes fonctionne même quand le partage est désactivé.
Si le dernier contexte désigne explicitement un autre approbateur
(par exemple `auto_review`), le client ignore cet événement
`PermissionRequest` et sort avec le code 0 sans rendre de décision.
La session conserve son état et cette demande ne déclenche aucune
alerte Discord. Les autres événements restent suivis. Si le contexte ou
le champ manque, ou si la trace est illisible, le client conserve
l'événement et donc l'alerte éventuelle. Codex garde alors la décision
pour les fils partagés.

Une trace absente, exclue, incomplète ou de format inconnu, un sous-agent,
un tour `exec` ou un déclencheur inconnu laissent la décision à Codex.
Le format des traces peut évoluer. Un client qui ne déclenche pas
`PermissionRequest` ne peut pas être piloté par ce mécanisme.

Le hook PermissionRequest de Codex s'exécute avant la confirmation interactive.
Pendant l'attente, la confirmation native de l'application ou du terminal
est retardée jusqu'à 600 secondes. Les deux interfaces ne proposent donc
pas la décision en parallèle. Si la demande est désactivée, expire ou si le
serveur ne répond pas, le hook ne renvoie aucune décision.
Codex poursuit alors son circuit normal. Le terminal peut donc afficher la
demande après le délai. Une demande en file d'attente ne peut jamais autoriser
une commande par rejeu. Les modes sans interaction comme codex exec ne
garantissent aucun retour au terminal. Les hooks ne créent pas de demande
pour une action que la politique Codex autorise déjà.

Codex n'est pas bloqué pendant l'attente. Le modèle peut lancer d'autres
commandes, par exemple une vérification `test -d`. Côté projview, pour les
sessions Codex :
- ces commandes laissent la session « En attente » ;
- seule la fin de la commande demandée clôt sa demande, comme une réponse
  donnée dans le terminal.

### Limite d'usage et reprise

Codex n'envoie pas de `Stop` quand une limite d'usage arrête un tour. Le hook
`PostModelRequest` la signale : la session passe « En pause » jusqu'à l'heure
annoncée et les alertes habituelles partent.

La reprise automatique est désactivée par défaut. Pour l'activer, ajouter
`PROJVIEW_CODEX_AUTORESUME=1` dans `~/.config/projview/env`. Le hook attend la
levée (plus 1 min), vérifie que la reprise n'a pas été annulée dans projview,
puis lance `codex queue --thread <id> --message <consigne> --resume`. Les
limites sont celles de Claude Code : 3 reprises de suite et 24 h d'attente au
plus. Une heure illisible donne un essai après 30 min. Si le fil a repris
entre-temps, la relance est abandonnée.

Essayé le 22 décembre 2026 avec un faux serveur de modèle : `codex queue`
relance un fil du démon partagé et un terminal `--no-daemon` ; la chaîne
complète a été suivie sur le terminal `--no-daemon`. Dans ce second cas, Codex
écrit un avertissement (« already has an active writer »), puis le terminal
traite le message en quelques secondes. Fermer le terminal annule l'attente.
Une vraie limite d'usage n'a pas encore été observée.

## Recette

1. Vérifier `go test -v ./server/internal/api -run TestCodexMobile` sous Linux.
   Le binaire est compilé et relié à un serveur temporaire avec une base isolée.
   Vérifier les réglages désactivés, le rejet du mauvais PIN, l'autorisation
   et le refus. Lancer ensuite `make check` et `make build`.
2. Depuis le téléphone en 4G, ouvrir le projet de test et lancer `projview codex` dans
   celui-ci. Demander une commande inoffensive nécessitant une confirmation.
   Vérifier le lien Discord, la carte, le détail et le compte à rebours.
3. Refuser une première demande. Autoriser une nouvelle demande avec le PIN.
   Contrôler le résultat dans le terminal. Laisser expirer une troisième demande
   et vérifier la reprise locale. Ne jamais coller le PIN dans la conversation.
4. Vérifier qu'une session Claude simultanée reste distincte et que la fin
   d'un tour Codex apparaît. Après deux tours, vérifier les totaux puis utiliser
   `/exit` et contrôler la fermeture. Sur la VM .27, deux réponses simulées de
   120 tokens en entrée dont 40 en cache et de 20 en sortie ont produit deux
   mesures, 280 tokens au total et un seul événement SessionEnd.
5. Sur une machine de recette avec le partage activé, répéter les étapes 2
   et 3 depuis le terminal classique, Desktop, iPhone et Web, sur un fil neuf
   puis repris depuis un autre appareil. Vérifier la commande et son résultat,
   une seule décision par demande et le retour natif après expiration.
   En revue automatique, vérifier que Codex traite la demande sans carte
   d'autorisation mobile, changement d'état ni alerte Discord, même si la
   revue dépasse le délai d'alerte. Répéter avec le partage désactivé.
   En revue utilisateur, vérifier l'attente et l'alerte après le délai.
6. Vérifier aussi le retour natif si le réglage est coupé ou si le serveur
   est inaccessible à la création. Vérifier qu'un nouveau `codex exec` ne
   crée aucune demande mobile et ne subit pas l'attente de 10 minutes.
7. Demander une petite modification de fichier par patch. Vérifier la liste des
   fichiers et le patch affiché, un mauvais PIN, puis le bon. Refuser un second
   patch et vérifier que rien n'est écrit.
8. Créer un fil de test depuis le terminal classique avec `codex`, puis le
   fermer et le reprendre avec `codex exec resume <ID_DU_FIL> "<consigne>"`.
   Demander une commande inoffensive nécessitant une confirmation. Relever
   localement le `turn_attribution.turn_trigger` du nouveau `task_started`,
   sans copier la trace. Vérifier que la reprise ne crée aucune demande
   mobile et n'attend pas 10 minutes, même si le fil initial était interactif.
   Ne pas utiliser de secrets pour ces essais.

Référence : [Hooks Codex et PermissionRequest](https://developers.openai.com/codex/hooks/).
