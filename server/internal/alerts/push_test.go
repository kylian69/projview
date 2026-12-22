package alerts

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/store"
	"github.com/kylian69/projview/server/internal/webpush"
)

// fakePush joue le service de push : il compte les messages par appareil.
type fakePush struct {
	mu     sync.Mutex
	hits   map[string]int
	status map[string]int // réponse forcée par appareil
}

func (f *fakePush) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hits[r.URL.Path]++
	if r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid ") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if s := f.status[r.URL.Path]; s != 0 {
		w.WriteHeader(s)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (f *fakePush) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[path]
}

func device(t *testing.T, st *store.Store, base, name string, prefs *store.PushPrefs) store.PushSubscription {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	b64 := base64.RawURLEncoding
	sub, err := st.UpsertPushSubscription(context.Background(), store.NewPushSubscription{Endpoint: base + "/" + name,
		P256dh: b64.EncodeToString(k.PublicKey().Bytes()), Auth: b64.EncodeToString(auth), Label: name, Prefs: prefs},
		time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func setupPush(t *testing.T) (*Alerter, *store.Store, *fakePush, string) {
	t.Helper()
	fp := &fakePush{hits: map[string]int{}, status: map[string]int{}}
	srv := httptest.NewServer(fp)
	t.Cleanup(srv.Close)
	priv, _, err := webpush.GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	v, err := webpush.ParseVAPID(priv, "https://pv.example")
	if err != nil {
		t.Fatal(err)
	}
	a, st, _, _ := setupWith(t, func(a *Alerter) {
		a.Webhook = "" // push seul
		a.Push = &Pusher{Store: a.Store, PublicURL: "https://pv.example", Location: time.UTC,
			Sender:  &webpush.Sender{VAPID: v, Client: srv.Client(), CheckEndpoint: func(string) error { return nil }},
			backoff: func(int) time.Duration { return 10 * time.Millisecond }}
	})
	return a, st, fp, srv.URL
}

func TestPushWaitOncePerDevice(t *testing.T) {
	a, st, fp, base := setupPush(t)
	off := store.PushPrefs{Kinds: map[string]bool{store.PushPermission: false}}
	device(t, st, base, "iphone", nil)
	device(t, st, base, "pc", &off)
	gone := device(t, st, base, "ancien", nil)
	fp.status["/ancien"] = http.StatusGone

	r := ingest(t, st, "PermissionRequest", time.Now(), map[string]any{"tool_name": "Bash"})
	a.Notify(r.Session)
	a.Notify(r.Session) // même épisode
	waitFor(t, func() bool { return fp.count("/iphone") >= 1 && fp.count("/ancien") >= 1 })
	time.Sleep(150 * time.Millisecond)
	if n := fp.count("/iphone"); n != 1 {
		t.Fatalf("iphone : %d notifications", n)
	}
	if n := fp.count("/pc"); n != 0 {
		t.Fatalf("pc (type coupé) : %d notifications", n)
	}
	if _, err := st.GetPushSubscription(context.Background(), gone.ID); err == nil {
		t.Fatal("abonnement expiré (410) gardé")
	}
}

func TestPushOnlyKindsAndQuiet(t *testing.T) {
	a, st, fp, base := setupPush(t)
	turnOn := store.PushPrefs{Kinds: map[string]bool{store.PushTurn: true}}
	quiet := store.PushPrefs{Kinds: map[string]bool{store.PushTurn: true}, QuietFrom: "00:00", QuietTo: "23:59"}
	device(t, st, base, "defaut", nil) // fin de tour décochée par défaut
	device(t, st, base, "tour", &turnOn)
	device(t, st, base, "nuit", &quiet)

	now := time.Now()
	ingest(t, st, "UserPromptSubmit", now, nil)
	r := ingest(t, st, "Stop", now.Add(time.Second), nil)
	if !r.Change.EndedTurn {
		t.Fatal("Stop sans fin de tour")
	}
	a.NotifyPush(r.Session, store.PushTurn)
	a.NotifyPush(r.Session, store.PushTurn)
	waitFor(t, func() bool { return fp.count("/tour") >= 1 })
	time.Sleep(150 * time.Millisecond)
	if fp.count("/tour") != 1 || fp.count("/defaut") != 0 {
		t.Fatalf("tour=%d defaut=%d", fp.count("/tour"), fp.count("/defaut"))
	}
	// Heures de silence de 00:00 à 23:59 (UTC) : seule la dernière minute passe.
	if now.UTC().Format("15:04") != "23:59" && fp.count("/nuit") != 0 {
		t.Fatalf("heures de silence ignorées : %d", fp.count("/nuit"))
	}
}

// La notification ne montre ni commande, ni chemin, ni détail d'attente.
func TestBuildPayloadNoSecrets(t *testing.T) {
	s := store.Session{ID: "codex-0123456789abcdef", Cwd: "/home/dev/secret-projet", ProjectName: "",
		WaitingReason: "permission", WaitingDetail: "Bash: curl -H 'Authorization: Bearer xyz' https://interne"}
	p := BuildPayload(PushNote{Kind: store.PushPermission, Session: s}, false, 3, "https://pv.example/")
	raw, _ := json.Marshal(p)
	for _, bad := range []string{"curl", "Bearer", "/home/dev", "interne"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("%q dans la charge : %s", bad, raw)
		}
	}
	n := p.Notification
	if p.WebPush != 8030 || n.Title != "secret-projet" || n.Body != "Codex · attend ta permission" ||
		n.Navigate != "https://pv.example/#/session/codex-0123456789abcdef" || n.AppBadge != "3" ||
		n.Tag != "session-codex-0123456789abcdef" {
		t.Fatalf("charge : %s", raw)
	}
	neutral := BuildPayload(PushNote{Kind: store.PushPermission, Session: s}, true, 0, "")
	if neutral.Notification.Title != "projview" || neutral.Notification.Body != "Une action attend" ||
		strings.Contains(neutral.Notification.Body, "Codex") || neutral.Notification.Navigate != "/#/session/codex-0123456789abcdef" {
		t.Fatalf("neutre : %+v", neutral.Notification)
	}
	s.ProjectName = "projview"
	s.ID = "abcdef"
	if p := BuildPayload(PushNote{Kind: store.PushTurn, Session: s}, false, -1, ""); p.Notification.Title != "projview" ||
		p.Notification.Body != "Claude Code · a terminé son tour" || p.Notification.AppBadge != "" {
		t.Fatalf("Claude : %+v", p.Notification)
	}
}

// Un épisode envoyé à deux appareils et à Discord ne fait qu'une notification ;
// rien n'est gardé si aucun canal ne l'a reçu.
func TestNotificationRecorded(t *testing.T) {
	a, st, fp, base := setupPush(t)
	discord := &fakeDiscord{}
	srv := httptest.NewServer(discord)
	t.Cleanup(srv.Close)
	ctx := context.Background()
	b := &Alerter{Store: st, Webhook: srv.URL, Push: a.Push, Reasons: a.Reasons, Log: a.Log, Client: srv.Client()}
	var got []store.Notification
	b.OnNotification = func(n store.Notification) { got = append(got, n) }
	b.init()

	r := ingest(t, st, "PermissionRequest", time.Now(), map[string]any{"tool_name": "Bash"})
	turn := job{sessionID: r.Session.ID, pushOnly: store.PushTurn, stateAt: "t"}
	b.handle(ctx, turn)
	if len(got) != 0 {
		t.Fatalf("notification sans destinataire : %+v", got)
	}
	device(t, st, base, "iphone", nil)
	device(t, st, base, "pc", nil)
	b.handle(ctx, job{sessionID: r.Session.ID, waitingSince: r.Session.WaitingSince})
	if fp.count("/iphone") != 1 || fp.count("/pc") != 1 || discord.count() != 1 {
		t.Fatal("canaux", fp.count("/iphone"), fp.count("/pc"), discord.count())
	}
	if len(got) != 1 || got[0].Kind != store.PushPermission || got[0].ReadAt != "" {
		t.Fatalf("%+v", got)
	}
}
