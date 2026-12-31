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
	"path/filepath"
	"regexp"
	"time"

	"github.com/kylian69/projview/client/internal/config"
	"github.com/kylian69/projview/client/internal/queue"
	"github.com/kylian69/projview/client/internal/remote"
	"github.com/kylian69/projview/client/internal/transcript"
	"github.com/kylian69/projview/internal/hookdata"
	"github.com/kylian69/projview/internal/usagedata"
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
	// Transcripts lit la consommation dans les transcriptions ; nil pour ne
	// pas les lire.
	Transcripts     *transcript.Reader
	LocalTranscript string // chemin local, jamais inclus dans l’enveloppe
	// SettleQuiet et SettleMax règlent l'attente de la fin d'écriture de la
	// transcription à Stop et PostCompact (voir transcript.WaitWrites) ; 0 pour
	// ne pas attendre.
	SettleQuiet, SettleMax time.Duration
	// Snapshots active les instantanés de projet ; nil pour ne pas en prendre.
	Snapshots *Snapshots
	// ResumeDir contient les compteurs de reprises automatiques (D32) : celui
	// de la session est effacé à la fin d'un tour réussi (Stop). L'attente en
	// cours (<session_id>.wait) l'est dès que la conversation a repris.
	ResumeDir string
	// SessionsDir est le dossier « sessions » de Claude Code, où lire
	// l'identifiant Remote Control ; vide pour ne pas le chercher.
	SessionsDir string
	// Analyse lance l'analyse automatique du projet à SessionEnd (D33),
	// détachée : elle doit rendre la main tout de suite. nil, ou
	// Cfg.AnalyseAuto faux, pour ne rien lancer.
	Analyse func(cwd string) error
}

// safeID valide un identifiant de session utilisé comme nom de fichier.
var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// dropWait annule l'attente de reprise de la session (D32), sauf si elle est
// plus récente que l'événement traité : les hooks sont asynchrones, et celui du
// dernier outil peut finir après l'arrêt sur la limite.
func dropWait(dir, sid string, began time.Time) {
	wait := filepath.Join(dir, sid+".wait")
	if fi, err := os.Stat(wait); err == nil && fi.ModTime().Before(began) {
		_ = os.Remove(wait)
	}
}

// readTriggers sont les événements après lesquels la transcription est relue.
var readTriggers = map[string]bool{
	"SessionStart": true, "UserPromptSubmit": true, "PostToolUse": true,
	"Stop": true, "SubagentStop": true, "PreCompact": true, "PostCompact": true,
	"SessionEnd": true,
}

// settleTriggers sont les événements déclenchés avant que Claude Code ait
// écrit leur ligne dans la transcription (réponse finale, frontière de
// compaction) : le hook attend la fin de l'écriture avant de lire.
var settleTriggers = map[string]bool{"Stop": true, "PostCompact": true}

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
		o.Client = o.Cfg.HTTPClient()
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
	start, began := o.Now(), time.Now()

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
	if sid := hookdata.Str(ev, "session_id"); o.ResumeDir != "" && safeID.MatchString(sid) {
		switch hookdata.Str(ev, "hook_event_name") {
		case "Stop":
			_ = os.Remove(filepath.Join(o.ResumeDir, sid))
			dropWait(o.ResumeDir, sid, began)
		case "PostToolUse":
			// Un sous-agent peut finir un outil après l'arrêt du fil principal.
			if hookdata.Str(ev, "agent_id") == "" {
				dropWait(o.ResumeDir, sid, began)
			}
		}
	}
	sentAt := start.UTC().Format("2006-01-02T15:04:05.000Z07:00")
	head := o.header(sentAt, data)
	if readTriggers[hookdata.Str(ev, "hook_event_name")] {
		head.RemoteID = remote.ID(o.SessionsDir, hookdata.Str(ev, "session_id"))
	}
	env, err := json.Marshal(head)
	if err != nil {
		o.Log.Printf("enveloppe : %v", err)
		return
	}
	batch := [][]byte{env}
	var res *transcript.Result
	if o.Transcripts != nil && readTriggers[hookdata.Str(ev, "hook_event_name")] {
		res, batch = o.readTranscript(ev, cwd, sentAt, batch)
	}
	batch = o.snapshot(ev, cwd, sentAt, batch)
	// Le délai réseau court à partir d'ici : l'attente de la transcription
	// (Stop) ne l'entame pas.
	ctx, cancel := context.WithTimeout(context.Background(), o.Budget)
	defer cancel()
	if err := Deliver(ctx, o, batch...); err != nil {
		o.Log.Printf("envoi différé : %v", err)
	}
	// Envoyés ou mis en file : la position de lecture peut avancer.
	if err := res.Commit(); err != nil {
		o.Log.Printf("état de lecture de la transcription : %v", err)
	}
	if o.Analyse != nil && o.Cfg.AnalyseAuto && hookdata.Str(ev, "hook_event_name") == "SessionEnd" {
		if err := o.Analyse(cwd); err != nil {
			o.Log.Printf("analyse automatique : %v", err)
		}
	}
}

// Envelope construit l'enveloppe d'un événement.
func (o *Options) Envelope(sentAt string, data []byte) ([]byte, error) {
	return o.envelope(sentAt, data)
}

func (o *Options) envelope(sentAt string, data []byte) ([]byte, error) {
	return json.Marshal(o.header(sentAt, data))
}

func (o *Options) header(sentAt string, data []byte) hookdata.Envelope {
	return hookdata.Envelope{
		UID: newUID(), Machine: o.Cfg.Machine, User: o.Cfg.User, SentAt: sentAt, Event: data,
	}
}

// readTranscript ajoute au lot la consommation lue dans la transcription.
func (o *Options) readTranscript(ev map[string]any, cwd, sentAt string, batch [][]byte) (*transcript.Result, [][]byte) {
	path := o.LocalTranscript
	if path == "" {
		path = hookdata.Str(ev, "transcript_path")
	}
	if settleTriggers[hookdata.Str(ev, "hook_event_name")] && o.SettleMax > 0 {
		transcript.WaitWrites(path, o.SettleQuiet, o.SettleMax)
	}
	res, err := o.Transcripts.Read(hookdata.Str(ev, "session_id"), path, cwd)
	if err != nil {
		if !errors.Is(err, transcript.ErrLocked) {
			o.Log.Printf("transcription : %v", err)
		}
		return nil, batch
	}
	add := func(v any) {
		data, err := json.Marshal(v)
		if err != nil {
			return
		}
		if env, err := o.envelope(sentAt, data); err == nil {
			batch = append(batch, env)
		}
	}
	for _, u := range res.Usages {
		add(u)
	}
	for _, c := range res.Compacts {
		add(c)
	}
	if res.Status != nil {
		add(res.Status)
	}
	if res.Unreadable > 0 {
		add(usagedata.Health{Event: usagedata.EventHealth, SessionID: hookdata.Str(ev, "session_id"), Cwd: cwd,
			TS: sentAt, Version: res.Version, Read: res.Read, Unreadable: res.Unreadable})
	}
	return res, batch
}

// Deliver envoie les événements courants (éventuellement aucun) avec les
// événements en file, en un seul lot. En cas d'échec, les événements courants
// sont mis en file et les événements réclamés y sont remis.
func Deliver(ctx context.Context, o Options, current ...[]byte) error {
	o.defaults()
	size := 0
	for _, c := range current {
		size += len(c)
	}
	items := o.Queue.Claim(max(MaxBatch-len(current), 0), max(MaxBatchBytes-size, 0))
	batch := make([][]byte, 0, len(items)+len(current))
	for _, it := range items {
		batch = append(batch, it.Data)
	}
	batch = append(batch, current...)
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
	for _, c := range current {
		dropped, qerr := o.Queue.Put(c, uidOf(c))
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
	Accepted   *int `json:"accepted"`
	Duplicates int  `json:"duplicates"`
	Rejected   []struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	} `json:"rejected"`
}

// Send envoie un lot d'enveloppes au serveur, sans file d'attente.
func Send(ctx context.Context, o Options, batch [][]byte) error {
	o.defaults()
	return send(ctx, o, batch)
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
	switch {
	case errors.Is(err, config.ErrAccessIncomplete):
		return config.ErrAccessIncomplete
	case errors.Is(err, config.ErrAccessInsecure):
		return config.ErrAccessInsecure
	case err != nil:
		return errors.New("serveur injoignable")
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch resp.StatusCode {
	case http.StatusOK:
		var r batchResult
		// Une page de connexion ou un portail Wi-Fi peut aussi répondre 200 :
		// sans la réponse attendue, les événements restent en file.
		if json.Unmarshal(raw, &r) != nil || r.Accepted == nil {
			return errors.New("réponse inattendue (HTTP 200), pas celle de projview")
		}
		for _, rej := range r.Rejected {
			o.Log.Printf("événement refusé par le serveur : %s", rej.Error)
		}
		return nil
	case http.StatusBadRequest:
		return badRequestError{resp.StatusCode}
	case http.StatusUnauthorized:
		return errors.New("jeton refusé par le serveur (HTTP 401)")
	case http.StatusFound, http.StatusForbidden:
		if o.Cfg.Access() {
			return fmt.Errorf("accès refusé par Cloudflare Access (HTTP %d)", resp.StatusCode)
		}
	}
	return fmt.Errorf("réponse HTTP %d", resp.StatusCode)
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
		if err := Deliver(ctx, o); err != nil {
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
