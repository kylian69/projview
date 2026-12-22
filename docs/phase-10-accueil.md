# Phase 10 — Retrouver les conversations et repérer les notifications

Périmètre validé par Kylian le 17 décembre 2026 pour l’Accueil de projview, sur téléphone et ordinateur. Ce complément au [plan](../PLAN.md#4-phases) concerne les sessions Claude Code et Codex.

## Accueil

Dans l’ordre, afficher « À traiter », « Notifications récentes », « Épinglées », « Toutes les conversations » et « Projets ». Conserver les épingles et leur ordre actuel. Les filtres de la liste complète ne doivent jamais masquer une action en attente dans « À traiter ».

## Filtrer et trier

Au-dessus de « Toutes les conversations », proposer une recherche par titre et des commandes compactes sur téléphone.

- Combiner les filtres par projet, agent (Claude Code ou Codex), état, machine et présence d’une notification non lue.
- Trier par dernière activité, dernière notification, date de création, titre ou priorité d’intervention. Pour le tri par notification, garder les conversations sans notification en fin de liste.
- Mémoriser les filtres et le tri dans le navigateur. Afficher les filtres actifs et permettre de tout réinitialiser en un geste, même si la liste est vide. Revenir alors au classement actuel qui donne priorité aux actions en attente.

## Notifications récentes

Afficher le nombre de conversations avec une notification non lue. Pour chacune, montrer le projet, l’agent, le motif et le temps écoulé depuis la dernière notification, de la plus récente à la plus ancienne. Un point bleu, une bordure discrète et un libellé accessible « Non lue » signalent aussi la conversation dans les autres listes.

- Une nouvelle notification remplace la précédente pour cette conversation. Un même événement envoyé sur plusieurs appareils ou canaux ne compte qu’une fois.
- Ouvrir la conversation depuis une carte ou une notification marque la notification consultée comme lue. « Tout marquer comme lu » s’applique aux notifications déjà présentes. Une alerte arrivée entre-temps reste non lue.
- Partager l’état de lecture via le serveur entre téléphone et ordinateur, y compris après reconnexion.
- La lecture retire la conversation des notifications non lues. Elle ne répond à aucune demande. Tant qu’une autorisation reste en attente, elle figure dans « À traiter » et compte dans le badge d’actions de la PWA.

## Fini quand

- Sur téléphone, retrouver une session par son titre avec plusieurs filtres, changer le tri, recharger puis réinitialiser la liste. Vérifier les cinq tris et le cas sans résultat.
- Déclencher deux notifications pour une conversation et une pour une autre. Vérifier que seules deux entrées apparaissent et que la plus récente passe en tête, même si une autre session a eu de l’activité depuis.
- Ouvrir une demande depuis le téléphone. Vérifier sur ordinateur que le marqueur disparaît et que la demande reste à traiter, même avec un filtre qui exclut cette session.
- Marquer toutes les notifications comme lues, puis vérifier qu’une nouvelle notification de la même conversation réapparaît sur les deux appareils. Couvrir aussi une arrivée simultanée et la reconnexion.
- Couvrir la lecture partagée et les doublons par des tests Go, les filtres, les tris et les indicateurs par Vitest. Réaliser la recette avec Claude Code et Codex.
