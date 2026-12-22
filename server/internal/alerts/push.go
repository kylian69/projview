package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/server/internal/store"
	"github.com/kylian69/projview/server/internal/webpush"
)

// Pusher envoie les notifications Web Push aux appareils abonnés (phase 10,
// D42). Une notification ne contient jamais de commande, de prompt, de chemin
// ni de détail d'attente : seulement le projet, l'agent et le type d'événement,
// ou un texte neutre selon le réglage de l'appareil.
type Pusher struct {
	Store     *store.Store
	Sender    *webpush.Sender
	PublicURL string
	Location  *time.Location // fuseau des heures de silence
	Log       *slog.Logger
	Now       func() time.Time
	// backoff entre deux essais ; remplacé dans les tests.
	backoff func(attempt int) time.Duration
}

// Enabled indique si le push est configuré (clé VAPID).
func (p *Pusher) Enabled() bool { return p != nil && p.Sender != nil && p.Sender.VAPID != nil }

func (p *Pusher) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Pusher) log() *slog.Logger {
	if p.Log != nil {
		return p.Log
	}
	return slog.Default()
}

// PushNote décrit un épisode à notifier.
type PushNote struct {
	Kind    string // store.PushWait, store.PushPermission…
	Session store.Session
	Key     string // épisode : une notification par clé et par appareil
}

// Payload est la charge envoyée, au format « Declarative Web Push » de WebKit,
// que le service worker de projview lit aussi (web/public/sw.js).
type Payload struct {
	WebPush      int          `json:"web_push"`
	Notification Notification `json:"notification"`
}

// Notification est le contenu affiché.
type Notification struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Navigate string `json:"navigate"`
	Tag      string `json:"tag,omitempty"`
	Lang     string `json:"lang"`
	// AppBadge : nombre d'actions en attente, en texte comme dans l'exemple
	// de WebKit ; le service worker accepte aussi un nombre.
	AppBadge string         `json:"app_badge,omitempty"`
	Data     map[string]any `json:"data,omitempty"`
}

var pushWhat = map[string]string{
	store.PushPermission: "attend ta permission",
	store.PushWait:       "attend ta réponse",
	store.PushTurn:       "a terminé son tour",
	store.PushLimit:      "limite d'usage atteinte",
	store.PushResume:     "reprise automatique lancée",
	store.PushError:      "en erreur",
	store.PushContext:    "contexte au-delà du seuil",
}

var pushNeutral = map[string]string{
	store.PushPermission: "Une action attend",
	store.PushWait:       "Une action attend",
	store.PushTurn:       "Un tour est terminé",
	store.PushLimit:      "Une session est en pause",
	store.PushResume:     "Une session a repris",
	store.PushError:      "Une session est en erreur",
	store.PushContext:    "Une session approche de la limite de contexte",
}

// BuildPayload compose la notification d'un épisode pour un appareil.
func BuildPayload(n PushNote, neutral bool, badge int, publicURL string) Payload {
	s := n.Session
	nav := "/#/"
	if s.ID != "" {
		nav = "/#/session/" + url.PathEscape(s.ID)
	}
	if publicURL != "" {
		nav = strings.TrimRight(publicURL, "/") + nav
	}
	body := pushNeutral[n.Kind]
	if body == "" {
		body = "Une action attend"
	}
	title := "projview"
	if !neutral {
		agent := "Claude Code"
		if strings.HasPrefix(s.ID, "codex-") {
			agent = "Codex"
		}
		name := s.ProjectName
		if name == "" {
			// Nom du dossier seulement, jamais le chemin.
			name = path.Base(strings.ReplaceAll(s.Cwd, `\`, "/"))
			if name == "." || name == "/" {
				name = ""
			}
		}
		what := pushWhat[n.Kind]
		if what == "" {
			what = "attend ton action"
		}
		if name != "" {
			title = hookdata.Truncate(clean(name), 60)
		}
		body = agent + " · " + what
	}
	p := Payload{WebPush: 8030, Notification: Notification{
		Title: title, Body: body, Navigate: nav, Lang: "fr",
		Data: map[string]any{"kind": n.Kind},
	}}
	if s.ID != "" {
		p.Notification.Tag = "session-" + s.ID
		p.Notification.Data["session_id"] = s.ID
	}
	if badge >= 0 {
		p.Notification.AppBadge = strconv.Itoa(badge)
	}
	return p
}

// pushOptions : urgence haute pour ce qui attend une action ; durée de garde
// courte, une notification vieille de plusieurs heures n'a plus de sens.
func pushOptions(n PushNote) webpush.Options {
	o := webpush.Options{TTL: 6 * time.Hour, Urgency: "normal"}
	switch n.Kind {
	case store.PushPermission, store.PushWait, store.PushError, store.PushLimit:
		o.Urgency = "high"
	}
	if n.Session.ID != "" {
		o.Topic = webpush.Topic(n.Session.ID)
	}
	return o
}

// Dispatch envoie un épisode à chaque appareil qui l'a choisi, hors heures de
// silence, une seule fois par appareil. Renvoie le nombre d'appareils servis.
func (p *Pusher) Dispatch(ctx context.Context, n PushNote) (sent int) {
	if !p.Enabled() {
		return 0
	}
	subs, err := p.Store.ListPushSubscriptions(ctx)
	if err != nil {
		p.log().Error("push : lecture des appareils", "err", err)
		return 0
	}
	if len(subs) == 0 {
		return 0
	}
	now := p.now()
	loc := p.Location
	if loc == nil {
		loc = time.Local
	}
	badge, err := p.Store.TodoCount(ctx, now)
	if err != nil {
		badge = -1
	}
	for _, sub := range subs {
		if !sub.Prefs.Kinds[n.Kind] || sub.Prefs.Quiet(now.In(loc)) {
			continue
		}
		ok, err := p.Store.ClaimPushDelivery(ctx, sub.ID, n.Key, now)
		if err != nil || !ok {
			continue
		}
		if err := p.send(ctx, sub, BuildPayload(n, sub.Prefs.Neutral, badge, p.PublicURL), pushOptions(n)); err != nil {
			_ = p.Store.ReleasePushDelivery(ctx, sub.ID, n.Key)
			continue
		}
		sent++
		p.log().Info("notification push envoyée", "appareil", sub.ID, "session", n.Session.ID, "type", n.Kind)
	}
	return sent
}

// Test envoie une notification d'essai à un appareil, sans tenir compte de
// ses réglages.
func (p *Pusher) Test(ctx context.Context, sub store.PushSubscription) error {
	if !p.Enabled() {
		return errors.New("notifications push non configurées (PROJVIEW_VAPID_PRIVATE_KEY)")
	}
	badge, err := p.Store.TodoCount(ctx, p.now())
	if err != nil {
		badge = -1
	}
	pl := BuildPayload(PushNote{Kind: "test"}, true, badge, p.PublicURL)
	pl.Notification.Body = "Notification d'essai : tout fonctionne."
	pl.Notification.Tag = "test"
	return p.send(ctx, sub, pl, webpush.Options{TTL: 10 * time.Minute, Urgency: "high"})
}

// send chiffre et envoie, avec de nouveaux essais sur 429 et 5xx ; un
// abonnement expiré (404, 410) est supprimé.
func (p *Pusher) send(ctx context.Context, sub store.PushSubscription, pl Payload, o webpush.Options) error {
	body, err := json.Marshal(pl)
	if err != nil {
		return err
	}
	target := webpush.Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}
	backoff := p.backoff
	if backoff == nil {
		backoff = func(n int) time.Duration { return time.Duration(n) * 2 * time.Second }
	}
	const attempts = 3
	for attempt := 1; ; attempt++ {
		err = p.Sender.Send(ctx, target, body, o)
		if err == nil {
			_ = p.Store.PushResult(ctx, sub.ID, "", p.now())
			return nil
		}
		if errors.Is(err, webpush.ErrGone) {
			p.log().Info("push : abonnement expiré, appareil retiré", "appareil", sub.ID, "hôte", sub.Host)
			_ = p.Store.DeletePushSubscription(ctx, sub.ID)
			return err
		}
		var se *webpush.StatusError
		if !errors.As(err, &se) || !se.Temporary() || attempt == attempts {
			break
		}
		wait := se.RetryAfter
		if wait <= 0 || wait > 30*time.Second {
			wait = backoff(attempt)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	p.log().Error("notification push non envoyée", "appareil", sub.ID, "hôte", sub.Host, "err", err)
	_ = p.Store.PushResult(ctx, sub.ID, hookdata.Truncate(err.Error(), 200), p.now())
	return err
}
