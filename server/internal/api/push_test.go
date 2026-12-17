package api

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kylian69/projview/server/internal/alerts"
	"github.com/kylian69/projview/server/internal/store"
	"github.com/kylian69/projview/server/internal/webpush"
)

func uiJSON(t *testing.T, method, url string, body any, write bool) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, url, r)
	req.Header.Set("Authorization", "Bearer "+readTok)
	if write {
		req.Header.Set(HeaderUIWrite, "1")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m
}

func browserKeys(t *testing.T) (string, string) {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(auth)
}

func TestPushAPI(t *testing.T) {
	var sent atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent.Add(1)
		w.WriteHeader(http.StatusCreated)
	}))
	defer fake.Close()
	priv, pub, _ := webpush.GenerateKeys()
	v, _ := webpush.ParseVAPID(priv, "https://pv.example")
	var st *store.Store
	ts := newTestServerWith(t, func(s *Server) {
		st = s.Store
		s.Alerts = &alerts.Alerter{Store: s.Store, Log: discardLogger(), Push: &alerts.Pusher{Store: s.Store,
			Sender: &webpush.Sender{VAPID: v, Client: fake.Client(),
				// Le faux service est local : seule l'adresse de l'appareil d'essai passe.
				CheckEndpoint: func(e string) error {
					if strings.HasPrefix(e, fake.URL) {
						return nil
					}
					return webpush.ValidEndpoint(e)
				}}}}
	})

	code, info := uiJSON(t, "GET", ts.URL+"/api/push", nil, false)
	if code != 200 || info["enabled"] != true || info["public_key"] != pub {
		t.Fatalf("info : %d %v", code, info)
	}

	p256, auth := browserKeys(t)
	body := map[string]any{"endpoint": "https://web.push.apple.com/QGuQ-appareil",
		"keys": map[string]string{"p256dh": p256, "auth": auth}, "label": "iPhone"}
	if code, _ := uiJSON(t, "POST", ts.URL+"/api/push/subscriptions", body, false); code != 403 {
		t.Fatalf("sans X-Projview : %d", code)
	}
	code, m := uiJSON(t, "POST", ts.URL+"/api/push/subscriptions", body, true)
	if code != 200 {
		t.Fatalf("abonnement : %d %v", code, m)
	}
	dev := m["device"].(map[string]any)
	if dev["label"] != "iPhone" || dev["host"] != "web.push.apple.com" {
		t.Fatalf("appareil : %v", dev)
	}
	if raw, _ := json.Marshal(dev); strings.Contains(string(raw), "QGuQ") || strings.Contains(string(raw), auth) {
		t.Fatalf("adresse ou secret renvoyés : %s", raw)
	}
	kinds := dev["prefs"].(map[string]any)["kinds"].(map[string]any)
	if kinds["permission"] != true || kinds["turn"] != false {
		t.Fatalf("défauts : %v", kinds)
	}

	// Adresse hors des services de push : refusée (le serveur n'appelle pas n'importe qui).
	bad := map[string]any{"endpoint": "https://192.168.1.21:8090/api/events",
		"keys": map[string]string{"p256dh": p256, "auth": auth}}
	if code, _ := uiJSON(t, "POST", ts.URL+"/api/push/subscriptions", bad, true); code != 400 {
		t.Fatalf("adresse locale : %d", code)
	}
	bad = map[string]any{"endpoint": "https://web.push.apple.com/x", "keys": map[string]string{"p256dh": "AAAA", "auth": auth}}
	if code, _ := uiJSON(t, "POST", ts.URL+"/api/push/subscriptions", bad, true); code != 400 {
		t.Fatalf("clé invalide : %d", code)
	}

	id := int(dev["id"].(float64))
	devURL := ts.URL + "/api/push/subscriptions/" + strconv.Itoa(id)
	upd := map[string]any{"label": "iPhone de Kylian", "prefs": map[string]any{"kinds": map[string]bool{"turn": true},
		"quiet_from": "22:00", "quiet_to": "07:00", "neutral": true}}
	code, m = uiJSON(t, "PUT", devURL, upd, true)
	if code != 200 || m["device"].(map[string]any)["prefs"].(map[string]any)["neutral"] != true {
		t.Fatalf("réglages : %d %v", code, m)
	}
	upd["prefs"] = map[string]any{"quiet_from": "22:00"}
	if code, _ := uiJSON(t, "PUT", devURL, upd, true); code != 400 {
		t.Fatalf("heures incomplètes : %d", code)
	}

	// L'abonnement passe toujours par ValidEndpoint : le faux service local est refusé.
	p2, a2 := browserKeys(t)
	if code, _ := uiJSON(t, "POST", ts.URL+"/api/push/subscriptions", map[string]any{"endpoint": fake.URL + "/x",
		"keys": map[string]string{"p256dh": p2, "auth": a2}}, true); code != 400 {
		t.Fatalf("faux service accepté à l'abonnement : %d", code)
	}
	// Notification d'essai vers un appareil du faux service, inséré directement.
	local, err := st.UpsertPushSubscription(t.Context(), store.NewPushSubscription{Endpoint: fake.URL + "/x",
		P256dh: p2, Auth: a2, Label: "essai"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if code, m := uiJSON(t, "POST", ts.URL+"/api/push/subscriptions/"+strconv.FormatInt(local.ID, 10)+"/test", nil, true); code != 200 || sent.Load() != 1 {
		t.Fatalf("essai : %d %v, %d envoi(s)", code, m, sent.Load())
	}

	if code, _ := uiJSON(t, "DELETE", devURL, nil, true); code != 200 {
		t.Fatalf("retrait : %d", code)
	}
	if code, _ := uiJSON(t, "DELETE", devURL, nil, true); code != 404 {
		t.Fatalf("double retrait : %d", code)
	}
	if code, m := uiJSON(t, "GET", ts.URL+"/api/badge", nil, false); code != 200 || m["todo"] != float64(0) {
		t.Fatalf("badge : %d %v", code, m)
	}
}

func TestPushDisabled(t *testing.T) {
	ts := newTestServer(t)
	code, info := uiJSON(t, "GET", ts.URL+"/api/push", nil, false)
	if code != 200 || info["enabled"] != false || info["public_key"] != nil {
		t.Fatalf("info : %d %v", code, info)
	}
	p256, auth := browserKeys(t)
	body := map[string]any{"endpoint": "https://web.push.apple.com/x", "keys": map[string]string{"p256dh": p256, "auth": auth}}
	if code, _ := uiJSON(t, "POST", ts.URL+"/api/push/subscriptions", body, true); code != 409 {
		t.Fatalf("abonnement sans clé VAPID : %d", code)
	}
}

func TestSessionWorkRoutes(t *testing.T) {
	ts := newTestServer(t)
	postAt(t, ts.URL, "s1", "SessionStart", time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
	for _, p := range []string{"/files", "/commits"} {
		code, m := uiJSON(t, "GET", ts.URL+"/api/sessions/s1"+p, nil, false)
		if code != 200 || m[p[1:]] == nil {
			t.Fatalf("%s : %d %v", p, code, m)
		}
		if code, _ := uiJSON(t, "GET", ts.URL+"/api/sessions/inconnue"+p, nil, false); code != 404 {
			t.Fatalf("%s inconnue : %d", p, code)
		}
	}
}
