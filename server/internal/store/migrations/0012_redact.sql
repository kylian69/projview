-- Revue du 16/12/2026 : masquage complété (DB_PASS, --password valeur,
-- mysql -p, curl -u, JWT, Stripe, npm, PyPI, webhooks Slack). Aucun
-- changement de schéma : la reprise en Go (backfillRedact) repasse le nouveau
-- masquage sur le texte déjà en base, historique compris, et corrige les
-- messages fabriqués par Claude Code (modèle « synthetic » : coût nul, pas le
-- modèle de la session ; fixSynthetic).
SELECT 1;
