package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Vecteur de l'annexe A de la RFC 8291.
const (
	rfcPlain   = "When I grow up, I want to be a watermelon"
	rfcASPriv  = "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"
	rfcUAPriv  = "q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"
	rfcUAPub   = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	rfcSalt    = "DGv6ra1nlYgDCS1FRnbzlw"
	rfcAuth    = "BTBZMqHH6r4Tts7J_aSIgg"
	rfcMessage = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
)

func mustB64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := decodeB64(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEncryptRFC8291(t *testing.T) {
	as, err := ecdh.P256().NewPrivateKey(mustB64(t, rfcASPriv))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt(Subscription{P256dh: rfcUAPub, Auth: rfcAuth}, []byte(rfcPlain), as, mustB64(t, rfcSalt))
	if err != nil {
		t.Fatal(err)
	}
	if b64.EncodeToString(got) != rfcMessage {
		t.Fatalf("message chiffré différent de la RFC :\n%s\n%s", b64.EncodeToString(got), rfcMessage)
	}
}

// decrypt fait le travail du navigateur, indépendamment de encrypt.
func decrypt(t *testing.T, ua *ecdh.PrivateKey, auth, msg []byte) []byte {
	t.Helper()
	salt, rs, idlen := msg[:16], binary.BigEndian.Uint32(msg[16:20]), int(msg[20])
	if rs != recordSize || idlen != 65 {
		t.Fatalf("en-tête : rs=%d idlen=%d", rs, idlen)
	}
	asPub, err := ecdh.P256().NewPublicKey(msg[21 : 21+idlen])
	if err != nil {
		t.Fatal(err)
	}
	secret, err := ua.ECDH(asPub)
	if err != nil {
		t.Fatal(err)
	}
	info := "WebPush: info\x00" + string(ua.PublicKey().Bytes()) + string(asPub.Bytes())
	ikm, _ := hkdf.Key(sha256.New, secret, auth, info, 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, msg[21+idlen:], nil)
	if err != nil {
		t.Fatalf("déchiffrement : %v", err)
	}
	if plain[len(plain)-1] != 0x02 {
		t.Fatalf("délimiteur absent")
	}
	return plain[:len(plain)-1]
}

func TestEncryptRoundTrip(t *testing.T) {
	ua, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	sub := Subscription{P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(auth)}
	msg, err := Encrypt(sub, []byte(`{"web_push":8030}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := decrypt(t, ua, auth, msg); string(got) != `{"web_push":8030}` {
		t.Fatalf("relu : %q", got)
	}
	// Vecteur de la RFC relu par le déchiffrement indépendant.
	uaRFC, _ := ecdh.P256().NewPrivateKey(mustB64(t, rfcUAPriv))
	if got := decrypt(t, uaRFC, mustB64(t, rfcAuth), mustB64(t, rfcMessage)); string(got) != rfcPlain {
		t.Fatalf("vecteur RFC relu : %q", got)
	}
	if _, err := Encrypt(sub, make([]byte, MaxPayload+1)); err == nil {
		t.Fatal("charge trop longue acceptée")
	}
	if _, err := Encrypt(Subscription{P256dh: "xx", Auth: "yy"}, nil); err == nil {
		t.Fatal("clé invalide acceptée")
	}
}

func TestVAPID(t *testing.T) {
	priv, pub, err := GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseVAPID(priv, "ftp://x"); err == nil {
		t.Fatal("sujet invalide accepté")
	}
	if _, err := ParseVAPID("abc", "https://projview.example"); err == nil {
		t.Fatal("clé invalide acceptée")
	} else if strings.Contains(err.Error(), "abc") {
		t.Fatal("la clé apparaît dans l'erreur")
	}
	v, err := ParseVAPID(priv, "https://projview.example")
	if err != nil {
		t.Fatal(err)
	}
	if v.PublicKey() != pub {
		t.Fatalf("clé publique : %s, attendu %s", v.PublicKey(), pub)
	}
	now := time.Unix(1_800_000_000, 0)
	h, err := v.Authorization("https://web.push.apple.com/QGuQ…?x=1", now)
	if err != nil {
		t.Fatal(err)
	}
	tok, k, ok := strings.Cut(strings.TrimPrefix(h, "vapid t="), ", k=")
	if !ok || k != pub {
		t.Fatalf("en-tête : %s", h)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("jeton : %s", tok)
	}
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	raw, _ := b64.DecodeString(parts[1])
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Aud != "https://web.push.apple.com" || claims.Sub != "https://projview.example" ||
		claims.Exp != now.Add(12*time.Hour).Unix() {
		t.Fatalf("revendications : %+v", claims)
	}
	pk, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), mustB64(t, pub))
	if err != nil {
		t.Fatal(err)
	}
	if !verifyJWT(pk, tok) {
		t.Fatal("signature ES256 invalide")
	}
}

func TestValidEndpoint(t *testing.T) {
	for _, ok := range []string{
		"https://web.push.apple.com/QGuQyavXutnMH",
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://db5p.notify.windows.com/w/?token=abc",
	} {
		if err := ValidEndpoint(ok); err != nil {
			t.Errorf("%s refusée : %v", ok, err)
		}
	}
	for _, bad := range []string{
		"http://web.push.apple.com/x",
		"https://evil.example/x",
		"https://push.apple.com.evil.example/x",
		"https://web.push.apple.com:8443/x",
		"https://user:pw@fcm.googleapis.com/x",
		"https://192.168.1.21:8090/api/events",
		"pas une url",
	} {
		if ValidEndpoint(bad) == nil {
			t.Errorf("%s acceptée", bad)
		}
	}
}

func TestSend(t *testing.T) {
	priv, _, _ := GenerateKeys()
	v, _ := ParseVAPID(priv, "https://projview.example")
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)

	status := http.StatusCreated
	var got []byte
	var hdr http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr = r.Header.Clone()
		got, _ = io.ReadAll(r.Body)
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "7")
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	s := &Sender{VAPID: v, Client: srv.Client(), CheckEndpoint: func(string) error { return nil }}
	sub := Subscription{Endpoint: srv.URL + "/push/secret-id", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()),
		Auth: b64.EncodeToString(auth)}
	ctx := context.Background()

	if err := s.Send(ctx, sub, []byte("bonjour"), Options{TTL: time.Hour, Urgency: "high", Topic: Topic("s1")}); err != nil {
		t.Fatal(err)
	}
	if string(decrypt(t, ua, auth, got)) != "bonjour" {
		t.Fatal("charge reçue illisible")
	}
	for k, want := range map[string]string{"Content-Encoding": "aes128gcm", "TTL": "3600", "Urgency": "high"} {
		if hdr.Get(k) != want {
			t.Errorf("%s = %q", k, hdr.Get(k))
		}
	}
	if len(hdr.Get("Topic")) != 32 || !strings.HasPrefix(hdr.Get("Authorization"), "vapid t=") {
		t.Errorf("en-têtes : %v", hdr)
	}

	status = http.StatusGone
	if err := s.Send(ctx, sub, []byte("x"), Options{}); !errors.Is(err, ErrGone) {
		t.Fatalf("410 : %v", err)
	}
	status = http.StatusTooManyRequests
	var se *StatusError
	if err := s.Send(ctx, sub, []byte("x"), Options{}); !errors.As(err, &se) || !se.Temporary() || se.RetryAfter != 7*time.Second {
		t.Fatalf("429 : %v", err)
	}
	status = http.StatusBadRequest
	if err := s.Send(ctx, sub, []byte("x"), Options{}); !errors.As(err, &se) || se.Temporary() {
		t.Fatalf("400 : %v", err)
	}
	// Une erreur réseau ne révèle pas l'adresse de l'abonnement.
	srv.Close()
	err := s.Send(ctx, sub, []byte("x"), Options{})
	if err == nil || strings.Contains(err.Error(), "secret-id") {
		t.Fatalf("erreur réseau : %v", err)
	}
	// Sans remplacement, l'adresse locale est refusée.
	if err := (&Sender{VAPID: v}).Send(ctx, sub, []byte("x"), Options{}); err == nil {
		t.Fatal("adresse locale acceptée")
	}
}
