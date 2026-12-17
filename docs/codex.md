# Suivre Codex CLI dans projview

Testé le 16 décembre 2026 avec Codex CLI 0.178.0 sous Linux. Les conversations de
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

### Compteurs

Sous Codex 0.178.0, les relevés `token_usage_record` et
`event_msg/token_count` peuvent décrire la même réponse. Le cumul d'entrée
et de sortie de la session sert de clé stable. On additionne les compteurs
de chaque réponse une seule fois. L'entrée hors cache exclut le cache lu et
écrit. Le raisonnement fait déjà partie des sorties. La jauge rapporte les
tokens de la dernière réponse, entrée comprise, à la fenêtre indiquée par
Codex. Le total de la carte cumule les réponses de la session. Sans tarif
connu, le détail ne présente pas un coût nul comme un montant facturé.

La lecture incrémentale reste limitée aux fichiers réguliers
`$CODEX_HOME/sessions/**/rollout-*-<session_id>.jsonl` sans lien symbolique.
Les sessions éphémères sans trace ne fournissent pas de compteurs. Le format
local peut évoluer. Une ligne incomplète attend la lecture suivante.

### Autorisations

Une demande Bash compatible affiche la machine, le dossier et la commande.
Relire la commande en entier. Confirmer le refus ou saisir le PIN pour autoriser
la demande courante. Une demande remplacée nécessite une nouvelle sélection.
Les commandes trop longues, à caractères de contrôle ambigus ou modifiées par
le masquage, les demandes MCP et les modifications par patch restent locales.

Seules les sessions lancées par `projview codex` proposent leurs demandes au
téléphone : le lanceur pose `PROJVIEW_CODEX_TERMINAL=1`, que les hooks de ce
terminal héritent. Les fils du serveur Codex partagé (app ChatGPT sur iPhone ou
Desktop, `codex` seul, `codex exec`) n'ont pas cette variable : ils restent
suivis dans projview, mais leurs demandes vont directement à Codex, sans
l'attente de 10 minutes (D41).

Le hook PermissionRequest de Codex s'exécute avant la confirmation interactive.
Il attend la réponse jusqu'à 600 secondes. Si la demande est désactivée, si
elle expire ou si le serveur ne répond pas, le hook ne renvoie aucune décision.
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

Référence : [Hooks Codex et PermissionRequest](https://developers.openai.com/codex/hooks/).
