// Package webpush envoie des notifications Web Push (phase 10, D42).
//
// Écrit avec la seule bibliothèque standard :
//   - chiffrement du message, RFC 8291 (« aes128gcm », RFC 8188) ;
//   - identification du serveur auprès du service de push, VAPID (RFC 8292),
//     jeton JWT signé en ES256.
//
// La clé privée VAPID est un secret : elle n'apparaît jamais dans un message
// d'erreur ni dans le journal. L'adresse d'un abonnement contient elle aussi un
// identifiant propre à l'appareil : les erreurs ne donnent que son hôte.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// decodeB64 accepte le base64 « URL » avec ou sans remplissage, et le base64
// classique (certains navigateurs).
func decodeB64(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	s = strings.NewReplacer("+", "-", "/", "_").Replace(s)
	return b64.DecodeString(s)
}

// VAPID identifie projview auprès des services de push.
type VAPID struct {
	key     *ecdsa.PrivateKey
	public  string // clé publique non compressée, base64 URL
	Subject string // « https://… » ou « mailto:… »
}

// GenerateKeys fabrique une paire de clés VAPID : clé privée brute (32 octets)
// et clé publique non compressée (65 octets), en base64 URL.
func GenerateKeys() (private, public string, err error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	raw, err := k.Bytes()
	if err != nil {
		return "", "", err
	}
	pub, err := k.PublicKey.Bytes()
	if err != nil {
		return "", "", err
	}
	return b64.EncodeToString(raw), b64.EncodeToString(pub), nil
}

// ParseVAPID lit une clé privée produite par GenerateKeys. Le sujet est une
// URL https ou une adresse mailto (RFC 8292).
func ParseVAPID(private, subject string) (*VAPID, error) {
	raw, err := decodeB64(private)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("clé privée VAPID illisible (32 octets en base64 URL attendus)")
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, errors.New("clé privée VAPID invalide")
	}
	pub, err := k.PublicKey.Bytes()
	if err != nil {
		return nil, errors.New("clé privée VAPID invalide")
	}
	if !strings.HasPrefix(subject, "https://") && !strings.HasPrefix(subject, "mailto:") {
		return nil, errors.New("sujet VAPID invalide (https://… ou mailto:… attendu)")
	}
	return &VAPID{key: k, public: b64.EncodeToString(pub), Subject: subject}, nil
}

// PublicKey est la clé à donner au navigateur (applicationServerKey).
func (v *VAPID) PublicKey() string { return v.public }

// Authorization renvoie l'en-tête « vapid t=…, k=… » pour un service de push.
func (v *VAPID) Authorization(endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return "", errors.New("adresse d'abonnement invalide")
	}
	head := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host,
		"exp": now.Add(12 * time.Hour).Unix(), // 24 h au plus (RFC 8292)
		"sub": v.Subject,
	})
	if err != nil {
		return "", err
	}
	signed := head + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signed))
	r, s, err := ecdsa.Sign(rand.Reader, v.key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + signed + "." + b64.EncodeToString(sig) + ", k=" + v.public, nil
}

// verifyJWT vérifie la signature d'un jeton produit par Authorization (tests).
func verifyJWT(pub *ecdsa.PublicKey, token string) bool {
	i := strings.LastIndexByte(token, '.')
	if i < 0 {
		return false
	}
	sig, err := b64.DecodeString(token[i+1:])
	if err != nil || len(sig) != 64 {
		return false
	}
	sum := sha256.Sum256([]byte(token[:i]))
	return ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
}

// Subscription est l'abonnement d'un navigateur (PushSubscription.toJSON()).
type Subscription struct {
	Endpoint string
	P256dh   string // clé publique de l'appareil, base64 URL
	Auth     string // secret d'authentification, base64 URL
}

// recordSize est la taille d'enregistrement annoncée (un seul enregistrement).
const recordSize = 4096

// MaxPayload borne la charge en clair : un seul enregistrement de 4 096 octets,
// moins l'étiquette GCM et le délimiteur.
const MaxPayload = recordSize - 16 - 1

// Encrypt chiffre une charge pour un abonnement (RFC 8291).
func Encrypt(sub Subscription, plaintext []byte) ([]byte, error) {
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encrypt(sub, plaintext, as, salt)
}

func encrypt(sub Subscription, plaintext []byte, as *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(plaintext) > MaxPayload {
		return nil, fmt.Errorf("charge trop longue (%d octets, %d au plus)", len(plaintext), MaxPayload)
	}
	uaRaw, err := decodeB64(sub.P256dh)
	if err != nil {
		return nil, errors.New("clé p256dh illisible")
	}
	ua, err := ecdh.P256().NewPublicKey(uaRaw)
	if err != nil {
		return nil, errors.New("clé p256dh invalide")
	}
	auth, err := decodeB64(sub.Auth)
	if err != nil || len(auth) == 0 {
		return nil, errors.New("secret auth illisible")
	}
	secret, err := as.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPub := as.PublicKey().Bytes()
	keyInfo := append(append([]byte("WebPush: info\x00"), uaRaw...), asPub...)
	ikm, err := hkdf.Key(sha256.New, secret, auth, string(keyInfo), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// En-tête : sel (16), taille d'enregistrement (4), longueur de la clé (1), clé.
	var out bytes.Buffer
	out.Write(salt)
	_ = binary.Write(&out, binary.BigEndian, uint32(recordSize))
	out.WriteByte(65) // clé P-256 non compressée : toujours 65 octets
	out.Write(asPub)
	padded := append(append([]byte{}, plaintext...), 0x02) // dernier enregistrement
	return gcm.Seal(out.Bytes(), nonce, padded, nil), nil
}

// allowedHosts sont les services de push acceptés : l'adresse d'un abonnement
// vient du navigateur, le serveur ne doit pas pouvoir être envoyé ailleurs.
var allowedHosts = []string{
	"push.apple.com",            // Safari (web.push.apple.com)
	"fcm.googleapis.com",        // Chrome, Edge, Android
	"push.services.mozilla.com", // Firefox
	"notify.windows.com",        // Edge (WNS)
	"android.googleapis.com",    // ancien Chrome
}

// ValidEndpoint vérifie qu'une adresse d'abonnement désigne un service de push connu.
func ValidEndpoint(endpoint string) error {
	if len(endpoint) > 2048 {
		return errors.New("adresse d'abonnement trop longue")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return errors.New("adresse d'abonnement invalide (https attendu)")
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range allowedHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return nil
		}
	}
	return fmt.Errorf("service de push inconnu : %s", host)
}

// ErrGone : l'abonnement n'existe plus (HTTP 404 ou 410), à supprimer.
var ErrGone = errors.New("abonnement expiré ou retiré")

// StatusError est un refus du service de push.
type StatusError struct {
	Code       int
	RetryAfter time.Duration
}

func (e *StatusError) Error() string { return "service de push : HTTP " + strconv.Itoa(e.Code) }

// Temporary indique qu'un nouvel essai a un sens (429, 5xx).
func (e *StatusError) Temporary() bool {
	return e.Code == http.StatusTooManyRequests || e.Code >= 500
}

// Options d'un envoi.
type Options struct {
	TTL     time.Duration // durée de garde par le service si l'appareil est injoignable
	Urgency string        // very-low, low, normal, high
	Topic   string        // remplace un message non encore livré de même sujet
}

// Sender envoie les messages.
type Sender struct {
	VAPID  *VAPID
	Client *http.Client
	Now    func() time.Time
	// CheckEndpoint remplace ValidEndpoint (tests contre un faux service local).
	CheckEndpoint func(string) error
}

// Send chiffre et envoie une charge à un abonnement.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, o Options) error {
	check := ValidEndpoint
	if s.CheckEndpoint != nil {
		check = s.CheckEndpoint
	}
	if err := check(sub.Endpoint); err != nil {
		return err
	}
	body, err := Encrypt(sub, payload)
	if err != nil {
		return err
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	auth, err := s.VAPID.Authorization(sub.Endpoint, now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("adresse d'abonnement invalide")
	}
	ttl := o.TTL
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	if o.Urgency != "" {
		req.Header.Set("Urgency", o.Urgency)
	}
	if o.Topic != "" {
		req.Header.Set("Topic", o.Topic)
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		// *url.Error contient l'adresse de l'abonnement : on ne garde que la cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("envoi impossible vers %s : %w", req.URL.Hostname(), ue.Err)
		}
		return errors.New("envoi impossible")
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	default:
		e := &StatusError{Code: resp.StatusCode}
		if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
			e.RetryAfter = time.Duration(secs) * time.Second
		}
		return e
	}
}

// Topic fabrique un sujet valable (32 caractères base64 URL au plus) à partir
// d'une clé quelconque, par exemple l'identifiant d'une session.
func Topic(key string) string {
	sum := sha256.Sum256([]byte(key))
	return b64.EncodeToString(sum[:])[:32]
}
