// Package hook implémente « projview hook », appelé par Claude Code à chaque
// événement (hook command asynchrone).
//
// Règles impératives (CLAUDE.md) : ne jamais bloquer ni faire échouer la
// session, délai réseau de 2 s au plus, aucune panique non rattrapée, rien
// d'envoyé si PROJVIEW_DISABLE=1 ou si le dossier est exclu.
package hook

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/queue"
	"github.com/kylian69/projview/internal/hookdata"
)

const (
	// MaxInput est la taille maximale lue sur stdin.
	MaxInput = 4 << 20
	// Budget est le délai total accordé à l'envoi.
	Budget = 2 * time.Second
	// MaxBatch est le nombre maximal d'événements en file envoyés avec l'événement courant.
	MaxBatch = 200
	// MaxBatchBytes est la taille maximale d'un lot envoyé.
	MaxBatchBytes = 4 << 20
)

// Options regroupe les dépendances du hook.
type Options struct {
	Cfg    config.Config
	Queue  *queue.Queue
	Log    *Logger
	Client *http.Client
	Now    func() time.Time
	Getenv func(string) string
	Budget time.Duration
}

func (o *Options) defaults() {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	if o.Budget == 0 {
		o.Budget = Budget
	}
	if o.Client == nil {
		o.Client = &http.Client{}
	}
}

// Run traite un événement lu sur stdin. Elle ne panique jamais et ne renvoie
// rien : le code de sortie de « projview hook » est toujours 0.
func Run(stdin io.Reader, o Options) {
	defer func() {
		if r := recover(); r != nil {
			o.Log.Printf("panique rattrapée : %v", r)
		}
	}()
	o.defaults()
	if o.Getenv("PROJVIEW_DISABLE") == "1" {
		return
	}
	start := o.Now()
	ctx, cancel := context.WithTimeout(context.Background(), o.Budget)
	defer cancel()

	raw, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
	if err != nil || len(raw) == 0 {
		o.Log.Printf("entrée illisible ou vide")
		return
	}
	if len(raw) > MaxInput {
		o.Log.Printf("événement de plus de %d octets ignoré", MaxInput)
		return
	}
	ev, data, err := hookdata.Prepare(raw)
	if err != nil {
		o.Log.Printf("événement invalide : %v", err)
		return
	}
	if hookdata.Str(ev, "session_id") == "" || hookdata.Str(ev, "hook_event_name") == "" {
		o.Log.Printf("événement sans session_id ou hook_event_name")
		return
	}
	cwd := hookdata.Str(ev, "cwd")
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if o.Cfg.Excluded(cwd) {
		return
	}
	env, err := json.Marshal(hookdata.Envelope{
		UID: newUID(), Machine: o.Cfg.Machine, User: o.Cfg.User,
		SentAt: start.UTC().Format("2006-01-02T15:04:05.000Z07:00"), Event: data,
	})
	if err != nil {
		o.Log.Printf("enveloppe : %v", err)
		return
	}
	if err := Deliver(ctx, o, env); err != nil {
		o.Log.Printf("envoi différé : %v", err)
	}
}

// Deliver envoie l'événement courant (peut être nil) avec les événements en
// file, en un seul lot. En cas d'échec, l'événement courant est mis en file et
// les événements réclamés y sont remis.
func Deliver(ctx context.Context, o Options, current []byte) error {
	o.defaults()
	budget := MaxBatchBytes - len(current)
	items := o.Queue.Claim(MaxBatch, max(budget, 0))
	batch := make([][]byte, 0, len(items)+1)
	for _, it := range items {
		batch = append(batch, it.Data)
	}
	if current != nil {
		batch = append(batch, current)
	}
	if len(batch) == 0 {
		return nil
	}
	err := send(ctx, o, batch)
	if err == nil {
		o.Queue.Done(items)
		return nil
	}
	var bad badRequestError
	if errors.As(err, &bad) {
		// Lot refusé en bloc : ne pas le renvoyer indéfiniment.
		o.Queue.Done(items)
		return err
	}
	o.Queue.Release(items)
	if current != nil {
		dropped, qerr := o.Queue.Put(current, uidOf(current))
		if qerr != nil {
			return fmt.Errorf("%w ; mise en file impossible : %w", err, qerr)
		}
		if dropped > 0 {
			o.Log.Printf("file pleine : %d événements anciens supprimés", dropped)
		}
	}
	return err
}

type badRequestError struct{ code int }

func (e badRequestError) Error() string { return fmt.Sprintf("lot refusé (HTTP %d)", e.code) }

type batchResult struct {
	Accepted   int `json:"accepted"`
	Duplicates int `json:"duplicates"`
	Rejected   []struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	} `json:"rejected"`
}

func send(ctx context.Context, o Options, batch [][]byte) error {
	if o.Cfg.URL == "" || o.Cfg.Token == "" {
		return errors.New("PROJVIEW_URL ou PROJVIEW_TOKEN absent (~/.config/projview/env)")
	}
	var body bytes.Buffer
	body.WriteString(`{"events":[`)
	for i, b := range batch {
		if i > 0 {
			body.WriteByte(',')
		}
		body.Write(b)
	}
	body.WriteString(`]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.Cfg.URL+"/api/events/batch", &body)
	if err != nil {
		return errors.New("PROJVIEW_URL invalide")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.Cfg.Token)
	resp, err := o.Client.Do(req)
	if err != nil {
		return errors.New("serveur injoignable")
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch resp.StatusCode {
	case http.StatusOK:
		var r batchResult
		if json.Unmarshal(raw, &r) == nil {
			for _, rej := range r.Rejected {
				o.Log.Printf("événement refusé par le serveur : %s", rej.Error)
			}
		}
		return nil
	case http.StatusBadRequest:
		return badRequestError{resp.StatusCode}
	case http.StatusUnauthorized:
		return errors.New("jeton refusé par le serveur (HTTP 401)")
	default:
		return fmt.Errorf("réponse HTTP %d", resp.StatusCode)
	}
}

func newUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func uidOf(env []byte) string {
	var e struct {
		UID string `json:"uid"`
	}
	_ = json.Unmarshal(env, &e)
	return e.UID
}

// Flush envoie la file par lots jusqu'à la vider ou au premier échec ; renvoie
// le nombre de lots envoyés.
func Flush(ctx context.Context, o Options) (int, error) {
	o.defaults()
	n := 0
	for left := o.Queue.Len(); left > 0 && n < 100; n++ {
		if err := Deliver(ctx, o, nil); err != nil {
			return n, err
		}
		now := o.Queue.Len()
		if now >= left { // fichiers réclamés par un autre processus
			break
		}
		left = now
	}
	return n, nil
}
