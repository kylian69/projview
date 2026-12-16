// Package pin vérifie le code PIN demandé pour autoriser une commande depuis
// projview (revue du 16/12/2026, D40).
//
// Le serveur ne connaît que l'empreinte du PIN (PBKDF2-SHA256, sel aléatoire).
// Un PIN de 6 chiffres n'a qu'un million de valeurs : l'empreinte ralentit une
// recherche hors ligne sans l'empêcher, c'est donc le blocage après quelques
// erreurs, en ligne, qui protège vraiment. L'empreinte reste un secret (Vault).
package pin

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Iterations est le nombre de tours de PBKDF2 des nouvelles empreintes.
	Iterations = 600_000
	// MinIterations est le minimum accepté au démarrage du serveur.
	MinIterations = 100_000
	// MaxFailures est le nombre d'erreurs qui déclenche le blocage.
	MaxFailures = 5
	// LockFor est la durée du blocage.
	LockFor = 15 * time.Minute

	prefix  = "pbkdf2-sha256"
	keyLen  = 32
	saltLen = 16
)

var b64 = base64.RawStdEncoding

// Valid indique si p est un PIN de 6 chiffres.
func Valid(p string) bool {
	if len(p) != 6 {
		return false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Hash renvoie l'empreinte d'un PIN : pbkdf2-sha256$<tours>$<sel>$<empreinte>.
func Hash(p string) (string, error) { return HashWith(p, Iterations) }

// HashWith est Hash avec un nombre de tours donné (tests).
func HashWith(p string, iter int) (string, error) {
	if !Valid(p) {
		return "", errors.New("le PIN doit faire 6 chiffres")
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, p, salt, iter, keyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s", prefix, iter, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Checker vérifie un PIN et compte les erreurs. Un Checker nil signifie
// « aucun PIN configuré ».
type Checker struct {
	iter      int
	salt, key []byte
	Now       func() time.Time

	mu          sync.Mutex
	failures    int
	lockedUntil time.Time
}

// Parse lit une empreinte produite par Hash. minIter borne le nombre de tours.
func Parse(s string, minIter int) (*Checker, error) {
	parts := strings.Split(s, "$")
	if len(parts) != 4 || parts[0] != prefix {
		return nil, errors.New("empreinte de PIN invalide (pbkdf2-sha256$tours$sel$empreinte attendu)")
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < minIter || iter > 10_000_000 {
		return nil, fmt.Errorf("empreinte de PIN : nombre de tours invalide (%d minimum)", minIter)
	}
	salt, err1 := b64.DecodeString(parts[2])
	key, err2 := b64.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(salt) < saltLen || len(key) != keyLen {
		return nil, errors.New("empreinte de PIN : sel ou empreinte illisible")
	}
	return &Checker{iter: iter, salt: salt, key: key, Now: time.Now}, nil
}

// Result est l'issue d'une vérification.
type Result struct {
	OK bool
	// Remaining est le nombre d'essais restants avant le blocage.
	Remaining int
	// LockedUntil est la fin du blocage, s'il est en cours.
	LockedUntil time.Time
	// JustLocked indique que cette erreur vient de déclencher le blocage.
	JustLocked bool
}

// Check vérifie p. Pendant un blocage, aucun PIN n'est vérifié, même juste.
func (c *Checker) Check(p string) Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.Now()
	if now.Before(c.lockedUntil) {
		return Result{LockedUntil: c.lockedUntil}
	}
	if c.match(p) {
		c.failures = 0
		return Result{OK: true, Remaining: MaxFailures}
	}
	c.failures++
	if c.failures >= MaxFailures {
		c.failures = 0
		c.lockedUntil = now.Add(LockFor)
		return Result{LockedUntil: c.lockedUntil, JustLocked: true}
	}
	return Result{Remaining: MaxFailures - c.failures}
}

func (c *Checker) match(p string) bool {
	if !Valid(p) {
		return false
	}
	key, err := pbkdf2.Key(sha256.New, p, c.salt, c.iter, keyLen)
	return err == nil && subtle.ConstantTimeCompare(key, c.key) == 1
}
