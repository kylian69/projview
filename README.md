# projview

Tableau de bord auto-hébergé qui montre, pour n'importe quel projet, son état et sa progression, ainsi que les sessions Claude Code qui travaillent dessus, en direct.

- Plan du projet : [PLAN.md](PLAN.md)
- Consignes pour Claude Code : [CLAUDE.md](CLAUDE.md)
- Installation et API : [docs/installation.md](docs/installation.md)
- Décisions d'architecture : [docs/decisions.md](docs/decisions.md)
- Avancement : [docs/avancement.md](docs/avancement.md)

État : phases 1 (sessions en direct), 2 (contexte et consommation), 3 (projets) et 3 bis (épingles et sons) terminées : hooks Claude Code installés sur la VM .27, sessions en direct sur http://192.168.1.21:8090 avec jauge de contexte, courbe de tokens et coût, alertes Discord ; pages Projet (stack, frise, avancement, carte du dépôt) créées par la commande `projview`. Sessions épinglables, sons réglables par navigateur. Prochaine étape : phase 4 (interprétation).
