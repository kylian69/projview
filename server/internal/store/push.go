package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

// Types de notification push, réglables par appareil (phase 10, D42).
const (
	PushWait       = "wait"       // attente d'une réponse (question, formulaire, consigne)
	PushPermission = "permission" // demande d'autorisation
	PushTurn       = "turn"       // fin de tour (Stop)
	PushLimit      = "limit"      // limite d'usage atteinte
	PushResume     = "resume"     // reprise automatique lancée
	PushError      = "error"      // session en erreur
	PushContext    = "context"    // contexte au-delà du seuil
)

// PushKinds dans l'ordre d'affichage.
var PushKinds = []string{PushPermission, PushWait, PushTurn, PushLimit, PushResume, PushError, PushContext}

// DefaultPushKinds : réglages d'un nouvel appareil, « attentes seulement »
// (choix de Kylian, 17/12/2026). Fin de tour et contexte sont à cocher.
func DefaultPushKinds() map[string]bool {
	return map[string]bool{PushPermission: true, PushWait: true, PushLimit: true, PushResume: true, PushError: true,
		PushTurn: false, PushContext: false}
}

// PushPrefs sont les réglages d'un appareil.
type PushPrefs struct {
	Kinds map[string]bool `json:"kinds"`
	// Heures de silence « HH:MM » dans le fuseau du serveur (PROJVIEW_TZ) ;
	// vides : jamais de silence.
	QuietFrom string `json:"quiet_from"`
	QuietTo   string `json:"quiet_to"`
	// Neutral : « projview : une action attend », sans projet ni agent.
	Neutral bool `json:"neutral"`
}

var hhmm = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Normalize complète les types absents par les défauts et vérifie les heures.
func (p *PushPrefs) Normalize() error {
	def := DefaultPushKinds()
	kinds := make(map[string]bool, len(def))
	for _, k := range PushKinds {
		v, ok := p.Kinds[k]
		if !ok {
			v = def[k]
		}
		kinds[k] = v
	}
	p.Kinds = kinds
	if (p.QuietFrom == "") != (p.QuietTo == "") {
		return errors.New("heures de silence : début et fin, ou aucune des deux")
	}
	if p.QuietFrom != "" && (!hhmm.MatchString(p.QuietFrom) || !hhmm.MatchString(p.QuietTo)) {
		return errors.New("heures de silence : format HH:MM attendu")
	}
	return nil
}

// Quiet indique si t tombe dans les heures de silence (fuseau de t).
func (p PushPrefs) Quiet(t time.Time) bool {
	if p.QuietFrom == "" || p.QuietFrom == p.QuietTo {
		return false
	}
	now := t.Format("15:04")
	if p.QuietFrom < p.QuietTo {
		return now >= p.QuietFrom && now < p.QuietTo
	}
	return now >= p.QuietFrom || now < p.QuietTo // à cheval sur minuit
}

// PushSubscription est un appareil abonné.
type PushSubscription struct {
	ID        int64     `json:"id"`
	Endpoint  string    `json:"-"`
	P256dh    string    `json:"-"`
	Auth      string    `json:"-"`
	Label     string    `json:"label"`
	Prefs     PushPrefs `json:"prefs"`
	CreatedAt string    `json:"created_at"`
	LastOKAt  string    `json:"last_ok_at"`
	LastError string    `json:"last_error"`
	Failures  int       `json:"failures"`
	// Host est l'hôte du service de push (web.push.apple.com…), pour l'affichage.
	Host string `json:"host"`
}

// NewPushSubscription décrit un abonnement reçu du navigateur.
type NewPushSubscription struct {
	Endpoint, P256dh, Auth, Label string
	// Prefs nil : réglages par défaut à la création, inchangés sinon.
	Prefs *PushPrefs
}

const pushCols = `id, endpoint, p256dh, auth, label, prefs, created_at, last_ok_at, last_error, failures`

func scanPush(sc interface{ Scan(...any) error }) (PushSubscription, error) {
	var p PushSubscription
	var prefs string
	if err := sc.Scan(&p.ID, &p.Endpoint, &p.P256dh, &p.Auth, &p.Label, &prefs, &p.CreatedAt,
		&p.LastOKAt, &p.LastError, &p.Failures); err != nil {
		return p, err
	}
	_ = json.Unmarshal([]byte(prefs), &p.Prefs)
	_ = p.Prefs.Normalize()
	p.Host = endpointHost(p.Endpoint)
	return p, nil
}

var hostRe = regexp.MustCompile(`^https://([^/:?#]+)`)

func endpointHost(endpoint string) string {
	if m := hostRe.FindStringSubmatch(endpoint); m != nil {
		return m[1]
	}
	return ""
}

// UpsertPushSubscription enregistre un appareil, ou met à jour ses clés s'il
// est déjà connu (même adresse).
func (s *Store) UpsertPushSubscription(ctx context.Context, n NewPushSubscription, now time.Time) (PushSubscription, error) {
	prefs := PushPrefs{}
	if n.Prefs != nil {
		prefs = *n.Prefs
	}
	if err := prefs.Normalize(); err != nil {
		return PushSubscription{}, err
	}
	raw, _ := json.Marshal(prefs)
	at := fmtTime(now)
	keepPrefs := n.Prefs == nil
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO push_subscriptions (endpoint, p256dh, auth, label, prefs, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth,
			label = excluded.label, updated_at = excluded.updated_at,
			prefs = CASE WHEN ? THEN prefs ELSE excluded.prefs END,
			failures = 0, last_error = ''
		RETURNING `+pushCols,
		n.Endpoint, n.P256dh, n.Auth, n.Label, string(raw), at, at, keepPrefs)
	return scanPush(row)
}

// ListPushSubscriptions renvoie les appareils abonnés.
func (s *Store) ListPushSubscriptions(ctx context.Context) ([]PushSubscription, error) {
	rows, err := s.ro.QueryContext(ctx, "SELECT "+pushCols+" FROM push_subscriptions ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []PushSubscription{}
	for rows.Next() {
		p, err := scanPush(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPushSubscription lit un appareil ; ErrNotFound s'il n'existe pas.
func (s *Store) GetPushSubscription(ctx context.Context, id int64) (PushSubscription, error) {
	p, err := scanPush(s.db.QueryRowContext(ctx, "SELECT "+pushCols+" FROM push_subscriptions WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// UpdatePushSubscription change les réglages et le nom d'un appareil.
func (s *Store) UpdatePushSubscription(ctx context.Context, id int64, label string, prefs PushPrefs, now time.Time) (PushSubscription, error) {
	if err := prefs.Normalize(); err != nil {
		return PushSubscription{}, err
	}
	raw, _ := json.Marshal(prefs)
	p, err := scanPush(s.db.QueryRowContext(ctx, `UPDATE push_subscriptions SET label = ?, prefs = ?, updated_at = ?
		WHERE id = ? RETURNING `+pushCols, label, string(raw), fmtTime(now), id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// DeletePushSubscription retire un appareil.
func (s *Store) DeletePushSubscription(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM push_subscriptions WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PushResult note le résultat d'un envoi (errText vide : réussi).
func (s *Store) PushResult(ctx context.Context, id int64, errText string, now time.Time) error {
	var err error
	if errText == "" {
		_, err = s.db.ExecContext(ctx,
			"UPDATE push_subscriptions SET last_ok_at = ?, last_error = '', failures = 0 WHERE id = ?", fmtTime(now), id)
	} else {
		_, err = s.db.ExecContext(ctx,
			"UPDATE push_subscriptions SET last_error = ?, failures = failures + 1 WHERE id = ?", errText, id)
	}
	return err
}

// ClaimPushDelivery réserve l'envoi d'un épisode à un appareil : faux s'il a
// déjà été envoyé (une notification par épisode et par appareil).
func (s *Store) ClaimPushDelivery(ctx context.Context, id int64, key string, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		"INSERT OR IGNORE INTO push_deliveries (subscription_id, dedup_key, sent_at) VALUES (?, ?, ?)",
		id, key, fmtTime(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ReleasePushDelivery annule une réservation après un envoi échoué.
func (s *Store) ReleasePushDelivery(ctx context.Context, id int64, key string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM push_deliveries WHERE subscription_id = ? AND dedup_key = ?", id, key)
	return err
}

// PurgePushDeliveries oublie les envois antérieurs à before.
func (s *Store) PurgePushDeliveries(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM push_deliveries WHERE sent_at < ?", fmtTime(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SilentAfter : une session sans événement depuis ce délai est « silencieuse »
// (même règle que l'interface, SILENT_AFTER_MS).
const SilentAfter = 30 * time.Minute

// TodoCount compte les sessions qui demandent une action, comme le compteur
// « à traiter » de l'interface (todoCount et effectiveState, web/src/lib) :
// en attente ou en erreur, ou en pause sur une limite sans reprise prévue.
// Il donne le badge de l'application.
func (s *Store) TodoCount(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.ro.QueryContext(ctx, `SELECT state, last_event_at, limited_until, resume_at, autoresume_cancelled
		FROM sessions WHERE state IN ('waiting', 'error', 'limited')`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	n := 0
	for rows.Next() {
		var state, last, limitedUntil, resumeAt string
		var cancelled bool
		if err := rows.Scan(&state, &last, &limitedUntil, &resumeAt, &cancelled); err != nil {
			return 0, err
		}
		if todo(state, last, limitedUntil, resumeAt, cancelled, now) {
			n++
		}
	}
	return n, rows.Err()
}

func todo(state, last, limitedUntil, resumeAt string, cancelled bool, now time.Time) bool {
	eff := state
	limitedNow := false
	if state == "limited" {
		until := parseTime(limitedUntil)
		if r := parseTime(resumeAt); r.After(until) {
			until = r
		}
		limitedNow = !until.IsZero() && now.Before(until.Add(time.Hour))
	}
	if !limitedNow {
		if l := parseTime(last); !l.IsZero() && now.Sub(l) > SilentAfter {
			eff = "silent"
		}
	}
	switch eff {
	case "limited":
		return resumeAt == "" || cancelled
	case "waiting", "error":
		return true
	}
	return false
}
