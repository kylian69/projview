-- Phase 10 (D42) : notifications Web Push. Un abonnement par appareil
-- (navigateur ou application de l'écran d'accueil), avec ses réglages.
-- L'adresse (endpoint) et les clés viennent du navigateur ; elles ne donnent
-- que le droit d'envoyer un message chiffré à cet appareil.
CREATE TABLE push_subscriptions (
    id          INTEGER PRIMARY KEY,
    endpoint    TEXT    NOT NULL UNIQUE,
    p256dh      TEXT    NOT NULL,
    auth        TEXT    NOT NULL,
    label       TEXT    NOT NULL DEFAULT '',
    prefs       TEXT    NOT NULL DEFAULT '{}',
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    last_ok_at  TEXT    NOT NULL DEFAULT '',
    last_error  TEXT    NOT NULL DEFAULT '',
    failures    INTEGER NOT NULL DEFAULT 0
);

-- Une notification par épisode et par appareil : la clé décrit l'épisode
-- (« wait:<session>:<début de l'attente> », « turn:<session>:<heure> »…).
CREATE TABLE push_deliveries (
    subscription_id INTEGER NOT NULL REFERENCES push_subscriptions(id) ON DELETE CASCADE,
    dedup_key       TEXT    NOT NULL,
    sent_at         TEXT    NOT NULL,
    PRIMARY KEY (subscription_id, dedup_key)
);
CREATE INDEX push_deliveries_sent ON push_deliveries(sent_at);
