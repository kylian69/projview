// Package alerts envoie une alerte Discord, et une notification Web Push aux
// appareils abonnés (phase 10), quand une session attend une action.
//
// Une alerte part si la session attend toujours après Delay (une permission
// accordée tout de suite ne déclenche rien), une seule fois par épisode
// d'attente. L'URL du webhook est un secret : elle n'apparaît jamais dans le
// journal.
package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/redact"
	"github.com/kylian69/projview/server/internal/store"
)

// AllReasons est la liste des motifs d'attente qui déclenchent une alerte par défaut.
var AllReasons = []string{"permission", "input", "elicitation", "idle"}

// Alerter planifie et envoie les alertes.
type Alerter struct {
	Store     *store.Store
	Webhook   string
	PublicURL string
	Delay     time.Duration
	Reasons   map[string]bool
	// Push envoie les notifications Web Push (nil ou sans clé : désactivé).
	Push   *Pusher
	Client *http.Client
	Log    *slog.Logger
	// OnNotification est appelée quand une conversation a une nouvelle
	// notification (diffusion aux navigateurs) ; facultative.
	OnNotification func(store.Notification)
	// MaxAttempts est le nombre d'essais d'envoi (3 par défaut).
	MaxAttempts int
	// backoff entre deux essais ; remplacé dans les tests.
	backoff func(attempt int) time.Duration

	jobs chan job
	once sync.Once
}

type job struct {
	sessionID    string
	waitingSince string
	// contextPct non nul : alerte de contexte (seuil franchi).
	contextPct float64
	// resume non vide : alerte de reprise automatique (D32).
	resume string
	// text non vide : alerte toute faite (D37), envoyée une fois par clé.
	text, reason, key string
	// pushOnly non vide : notification push seule (fin de tour, erreur, limite).
	pushOnly string
	stateAt  string
}

// Alertes de reprise automatique.
const (
	ResumePlanned = "planned" // limite atteinte, reprise prévue
	ResumeFired   = "fired"   // reprise lancée
)

// Enabled indique si un canal est configuré (webhook Discord ou push).
func (a *Alerter) Enabled() bool { return a != nil && (a.Webhook != "" || a.Push.Enabled()) }

// PushEnabled indique si les notifications push sont configurées.
func (a *Alerter) PushEnabled() bool { return a != nil && a.Push.Enabled() }

// discord indique si le webhook Discord est configuré.
func (a *Alerter) discord() bool { return a != nil && a.Webhook != "" }

func (a *Alerter) enqueue(j job, id string) {
	select {
	case a.jobs <- j:
	default:
		a.Log.Warn("file d'alertes pleine, alerte abandonnée", "session", id)
	}
}

func (a *Alerter) init() {
	a.once.Do(func() {
		a.jobs = make(chan job, 256)
		if a.Client == nil {
			a.Client = &http.Client{Timeout: 5 * time.Second}
		}
		if a.Log == nil {
			a.Log = slog.Default()
		}
		if a.MaxAttempts <= 0 {
			a.MaxAttempts = 3
		}
		if a.backoff == nil {
			a.backoff = func(n int) time.Duration { return time.Duration(n) * 2 * time.Second }
		}
	})
}

// Run traite les alertes jusqu'à l'annulation du contexte.
func (a *Alerter) Run(ctx context.Context) {
	if !a.Enabled() {
		return
	}
	a.init()
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-a.jobs:
			a.handle(ctx, j)
		}
	}
}

// Notify est appelé quand une session commence à attendre : l'alerte est
// examinée après Delay.
func (a *Alerter) Notify(s store.Session) {
	if !a.Enabled() || !a.Reasons[s.WaitingReason] {
		return
	}
	a.init()
	j := job{sessionID: s.ID, waitingSince: s.WaitingSince}
	time.AfterFunc(a.Delay, func() {
		select {
		case a.jobs <- j:
		default:
			a.Log.Warn("file d'alertes pleine, alerte abandonnée", "session", s.ID)
		}
	})
}

// NotifyContext est appelé quand le contexte d'une session franchit le seuil
// d'alerte ; l'appelant garantit une seule alerte par franchissement.
func (a *Alerter) NotifyContext(s store.Session, pct float64) {
	if !a.Enabled() {
		return
	}
	a.init()
	select {
	case a.jobs <- job{sessionID: s.ID, contextPct: pct}:
	default:
		a.Log.Warn("file d'alertes pleine, alerte abandonnée", "session", s.ID)
	}
}

// NotifyText envoie une alerte déjà rédigée, une seule fois par session et
// par clé ; elle est enregistrée avec le motif donné.
func (a *Alerter) NotifyText(sessionID, reason, key, text string) {
	if !a.discord() {
		return
	}
	a.init()
	select {
	case a.jobs <- job{sessionID: sessionID, text: text, reason: reason, key: key}:
	default:
		a.Log.Warn("file d'alertes pleine, alerte abandonnée", "session", sessionID)
	}
}

// NotifyResume annonce une reprise automatique prévue ou lancée (D32) : une
// alerte par événement projview:resume.
func (a *Alerter) NotifyResume(s store.Session, kind string) {
	if !a.Enabled() {
		return
	}
	a.init()
	select {
	case a.jobs <- job{sessionID: s.ID, resume: kind}:
	default:
		a.Log.Warn("file d'alertes pleine, alerte abandonnée", "session", s.ID)
	}
}

// NotifyPush envoie une notification push seule pour un épisode que Discord
// ne signale pas : fin de tour, passage en erreur, limite atteinte.
func (a *Alerter) NotifyPush(s store.Session, kind string) {
	if !a.PushEnabled() {
		return
	}
	a.init()
	a.enqueue(job{sessionID: s.ID, pushOnly: kind, stateAt: s.StateAt}, s.ID)
}

// record garde la notification d'une conversation, une fois partie sur un
// canal. Le même épisode sur un autre canal ne compte pas de nouveau.
func (a *Alerter) record(ctx context.Context, sessionID, kind, key string) {
	n, fresh, err := a.Store.RecordNotification(ctx, sessionID, kind, key, time.Now())
	if err != nil {
		a.Log.Error("notification : enregistrement", "session", sessionID, "err", err)
		return
	}
	if fresh && a.OnNotification != nil {
		a.OnNotification(n)
	}
}

// push envoie une notification aux appareils et l'enregistre si l'un d'eux l'a reçue.
func (a *Alerter) push(ctx context.Context, n PushNote) {
	if a.Push.Dispatch(ctx, n) > 0 {
		a.record(ctx, n.Session.ID, n.Kind, n.Key)
	}
}

func (a *Alerter) handle(ctx context.Context, j job) {
	if j.text != "" {
		if sent, err := a.Store.AlertSent(ctx, j.sessionID, j.key); err != nil || sent {
			return
		}
		if err := a.send(ctx, j.text); err != nil {
			a.Log.Error("alerte Discord non envoyée", "session", j.sessionID, "err", err)
			return
		}
		if err := a.Store.InsertAlert(ctx, store.Alert{SessionID: j.sessionID, Reason: j.reason,
			WaitingSince: j.key, SentAt: time.Now()}); err != nil {
			a.Log.Error("alerte : enregistrement", "err", err)
		}
		kind := store.NoteTranscript
		if j.reason == "pin_locked" {
			kind = store.NotePIN
		}
		a.record(ctx, j.sessionID, kind, j.key)
		a.Log.Info("alerte Discord envoyée", "session", j.sessionID, "motif", j.reason)
		return
	}
	s, err := a.Store.GetSession(ctx, j.sessionID)
	if err != nil {
		a.Log.Error("alerte : lecture de la session", "err", err)
		return
	}
	if j.pushOnly != "" {
		a.push(ctx, PushNote{Kind: j.pushOnly, Session: s, Key: j.pushOnly + ":" + s.ID + ":" + j.stateAt})
		return
	}
	if j.resume != "" {
		// La reprise prévue annonce la limite : même épisode que le push « limit ».
		note := PushNote{Kind: store.PushLimit, Session: s, Key: store.PushLimit + ":" + s.ID + ":" + s.StateAt}
		if j.resume == ResumeFired {
			note.Kind, note.Key = store.PushResume, "resume:"+s.ID+":"+s.StateAt
			a.push(ctx, note)
		}
		if !a.discord() {
			return
		}
		if err := a.send(ctx, ResumeMessage(s, j.resume, a.PublicURL, time.Local)); err != nil {
			a.Log.Error("alerte Discord non envoyée", "session", s.ID, "err", err)
			return
		}
		a.record(ctx, s.ID, note.Kind, note.Key)
		if err := a.Store.InsertAlert(ctx, store.Alert{SessionID: s.ID, Reason: "resume", Detail: j.resume,
			WaitingSince: s.StateAt, SentAt: time.Now()}); err != nil {
			a.Log.Error("alerte : enregistrement", "err", err)
		}
		return
	}
	if j.contextPct > 0 {
		note := PushNote{Kind: store.PushContext, Session: s, Key: "context:" + s.ID + ":" + s.ContextAt}
		a.push(ctx, note)
		if !a.discord() {
			return
		}
		if err := a.send(ctx, ContextMessage(s, j.contextPct, a.PublicURL)); err != nil {
			a.Log.Error("alerte Discord non envoyée", "session", s.ID, "err", err)
			return
		}
		a.record(ctx, s.ID, note.Kind, note.Key)
		if err := a.Store.InsertAlert(ctx, store.Alert{SessionID: s.ID, Reason: "context",
			Detail: fmt.Sprintf("%.0f %%", j.contextPct), WaitingSince: s.ContextAt, SentAt: time.Now()}); err != nil {
			a.Log.Error("alerte : enregistrement", "err", err)
		}
		a.Log.Info("alerte Discord envoyée", "session", s.ID, "motif", "context")
		return
	}
	// Toujours le même épisode d'attente ?
	if s.State != "waiting" || s.WaitingSince != j.waitingSince {
		return
	}
	permission := false
	if s.WaitingReason == "permission" {
		if ok, err := a.Store.HasPendingPermission(ctx, s.ID, time.Now()); err == nil && ok {
			permission = true
		}
	}
	kind := store.PushWait
	if s.WaitingReason == "permission" {
		kind = store.PushPermission
	}
	note := PushNote{Kind: kind, Session: s, Key: "wait:" + s.ID + ":" + s.WaitingSince}
	a.push(ctx, note)
	if !a.discord() {
		return
	}
	if sent, err := a.Store.AlertSent(ctx, s.ID, s.WaitingSince); err != nil || sent {
		return
	}
	msg := Message(s, a.PublicURL)
	if permission {
		msg = PermissionMessage(s, a.PublicURL)
	}
	if err := a.send(ctx, msg); err != nil {
		a.Log.Error("alerte Discord non envoyée", "session", s.ID, "err", err)
		return
	}
	a.record(ctx, s.ID, note.Kind, note.Key)
	if err := a.Store.InsertAlert(ctx, store.Alert{SessionID: s.ID, Reason: s.WaitingReason,
		Detail: s.WaitingDetail, WaitingSince: s.WaitingSince, SentAt: time.Now()}); err != nil {
		a.Log.Error("alerte : enregistrement", "err", err)
	}
	a.Log.Info("alerte Discord envoyée", "session", s.ID, "motif", s.WaitingReason)
}

var reasonText = map[string]string{
	"permission":  "attend ta permission",
	"input":       "attend ta réponse",
	"elicitation": "attend une réponse à un formulaire",
	"idle":        "attend ta prochaine consigne",
}

// Message compose le texte de l'alerte (masqué, tronqué, sans mention).
func Message(s store.Session, publicURL string) string {
	return message(s, publicURL, "")
}

// PermissionMessage est l'alerte d'une demande à laquelle on peut répondre
// depuis projview (D36).
func PermissionMessage(s store.Session, publicURL string) string {
	return message(s, publicURL, "\n👉 Autoriser ou refuser sur projview :")
}

func message(s store.Session, publicURL, answer string) string {
	short := shortID(s.ID)
	folder := path.Base(strings.ReplaceAll(s.Cwd, `\`, "/"))
	if folder == "." || folder == "/" {
		folder = s.Cwd
	}
	what := reasonText[s.WaitingReason]
	if what == "" {
		what = "attend ton action"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "⏳ Session %s (%s, %s) %s", code(short), code(folder), clean(s.Machine), what)
	if d := strings.TrimSpace(s.WaitingDetail); d != "" && s.WaitingReason == "permission" {
		fmt.Fprintf(&b, " pour : %s", code(redact.String(hookdata.Truncate(d, 300))))
	}
	if publicURL != "" {
		b.WriteString(answer)
		fmt.Fprintf(&b, "\n%s/#/session/%s", strings.TrimRight(publicURL, "/"), url.PathEscape(s.ID))
	}
	return hookdata.Truncate(b.String(), 1900)
}

// ContextMessage compose l'alerte de contexte.
func ContextMessage(s store.Session, pct float64, publicURL string) string {
	short := shortID(s.ID)
	folder := path.Base(strings.ReplaceAll(s.Cwd, `\`, "/"))
	if folder == "." || folder == "/" {
		folder = s.Cwd
	}
	var b strings.Builder
	fmt.Fprintf(&b, "📈 Session %s (%s, %s) : contexte à %.0f %%", code(short), code(folder), clean(s.Machine), pct)
	if publicURL != "" {
		fmt.Fprintf(&b, "\n%s/#/session/%s", strings.TrimRight(publicURL, "/"), url.PathEscape(s.ID))
	}
	return hookdata.Truncate(b.String(), 1900)
}

// ResumeMessage compose l'alerte de reprise automatique.
func ResumeMessage(s store.Session, kind, publicURL string, loc *time.Location) string {
	short := shortID(s.ID)
	folder := path.Base(strings.ReplaceAll(s.Cwd, `\`, "/"))
	if folder == "." || folder == "/" {
		folder = s.Cwd
	}
	name := code(folder)
	if s.ProjectName != "" {
		name = code(s.ProjectName)
	}
	var b strings.Builder
	switch kind {
	case ResumePlanned:
		at := "à une heure inconnue"
		if t, err := time.Parse(time.RFC3339Nano, s.ResumeAt); err == nil {
			at = "à " + t.In(loc).Format("15:04 MST")
		}
		fmt.Fprintf(&b, "⏸️ Session %s (%s, %s) : limite d'usage atteinte, reprise automatique prévue %s",
			code(short), name, clean(s.Machine), at)
	default:
		fmt.Fprintf(&b, "▶️ Session %s (%s, %s) : limite levée, reprise automatique lancée", code(short), name, clean(s.Machine))
	}
	if publicURL != "" {
		fmt.Fprintf(&b, "\n%s/#/session/%s", strings.TrimRight(publicURL, "/"), url.PathEscape(s.ID))
	}
	return hookdata.Truncate(b.String(), 1900)
}

// shortID abrège l'identifiant d'une session, en nommant Codex.
func shortID(id string) string {
	short, codex := strings.CutPrefix(id, "codex-")
	if len(short) > 8 {
		short = short[:8]
	}
	if codex {
		short = "Codex " + short
	}
	return short
}

// code entoure de backticks, sans permettre d'en sortir.
func code(s string) string {
	return "`" + strings.ReplaceAll(clean(s), "`", "ʹ") + "`"
}

func clean(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

type payload struct {
	Content         string `json:"content"`
	AllowedMentions struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
}

func (a *Alerter) send(ctx context.Context, content string) error {
	a.init()
	p := payload{Content: content}
	p.AllowedMentions.Parse = []string{}
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	var last error
	for attempt := 1; attempt <= a.MaxAttempts; attempt++ {
		wait, err := a.post(ctx, body)
		if err == nil {
			return nil
		}
		last = err
		var perm permanentError
		if errors.As(err, &perm) || attempt == a.MaxAttempts {
			break
		}
		if wait <= 0 {
			wait = a.backoff(attempt)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return last
}

type permanentError struct{ code int }

func (e permanentError) Error() string { return "refus de Discord : HTTP " + strconv.Itoa(e.code) }

// post envoie une fois ; renvoie le délai demandé par Discord en cas de 429.
func (a *Alerter) post(ctx context.Context, body []byte) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Webhook, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("URL du webhook invalide")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.Client.Do(req)
	if err != nil {
		// *url.Error contient l'URL du webhook (secret) : on ne garde que la cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			return 0, fmt.Errorf("envoi impossible : %w", ue.Err)
		}
		return 0, errors.New("envoi impossible")
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return 0, nil
	case resp.StatusCode == http.StatusTooManyRequests:
		return retryAfter(resp.Header.Get("Retry-After"), raw), fmt.Errorf("HTTP 429")
	case resp.StatusCode >= 500:
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	default:
		return 0, permanentError{resp.StatusCode}
	}
}

func retryAfter(header string, body []byte) time.Duration {
	var secs float64
	var b struct {
		RetryAfter float64 `json:"retry_after"`
	}
	if json.Unmarshal(body, &b) == nil && b.RetryAfter > 0 {
		secs = b.RetryAfter
	} else if f, err := strconv.ParseFloat(header, 64); err == nil {
		secs = f
	}
	d := time.Duration(secs * float64(time.Second))
	return min(max(d, 500*time.Millisecond), 30*time.Second)
}

// sessionLabel donne « `abcd1234` (`dossier`, machine) » pour une alerte.
func sessionLabel(s store.Session) string {
	short := shortID(s.ID)
	folder := path.Base(strings.ReplaceAll(s.Cwd, `\`, "/"))
	if folder == "." || folder == "/" {
		folder = s.Cwd
	}
	return fmt.Sprintf("%s (%s, %s)", code(short), code(folder), clean(s.Machine))
}

func sessionLink(s store.Session, publicURL string) string {
	if publicURL == "" {
		return ""
	}
	return fmt.Sprintf("\n%s/#/session/%s", strings.TrimRight(publicURL, "/"), url.PathEscape(s.ID))
}

// FormatMessage annonce des lignes de transcription illisibles pour une
// version de Claude Code (D37).
func FormatMessage(s store.Session, version string, unreadable int64, publicURL string) string {
	msg := fmt.Sprintf("⚠️ Claude Code %s : %d ligne(s) de la transcription non lue(s), session %s. "+
		"Le format a peut-être changé : la consommation affichée par projview peut être fausse.",
		code(version), unreadable, sessionLabel(s))
	return hookdata.Truncate(msg+sessionLink(s, publicURL), 1900)
}

// SilenceMessage annonce une session dont aucune consommation n'arrive plus (D37).
func SilenceMessage(s store.Session, stops int, publicURL string) string {
	msg := fmt.Sprintf("⚠️ Session %s : %d fins de tour sans aucune consommation lue. "+
		"La lecture de la transcription est peut-être cassée (format ou emplacement changé).",
		sessionLabel(s), stops)
	return hookdata.Truncate(msg+sessionLink(s, publicURL), 1900)
}
