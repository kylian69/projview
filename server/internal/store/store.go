// Package store gère la base SQLite du serveur : ouverture, migrations et requêtes.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pilote SQLite en pur Go (sans CGO)
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// TimeFormat est le format des horodatages stockés (UTC, millisecondes).
const TimeFormat = "2006-01-02T15:04:05.000Z"

// Store enveloppe la connexion à la base.
type Store struct {
	// db est la connexion d'écriture, unique : envois, migrations, et toute
	// méthode qui lit et écrit ensemble.
	db *sql.DB
	// ro sert aux lectures seules (interface, résumé, alertes). En mode WAL,
	// une lecture lente n'y retient plus les envois (23/12/2026).
	ro *sql.DB
	// ckpt ne sert qu'à Checkpoint : le travail disque se fait ainsi hors de
	// la connexion des envois.
	ckpt *sql.DB
	loc  *time.Location // fuseau des jours et des heures des statistiques
}

// Option règle l'ouverture de la base.
type Option func(*Store)

// WithLocation fixe le fuseau des statistiques (Europe/Paris par défaut).
func WithLocation(loc *time.Location) Option {
	return func(s *Store) {
		if loc != nil {
			s.loc = loc
		}
	}
}

// DefaultLocation renvoie Europe/Paris, ou UTC si la base des fuseaux manque.
func DefaultLocation() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		return time.UTC
	}
	return loc
}

// Location renvoie le fuseau des statistiques.
func (s *Store) Location() *time.Location { return s.loc }

// Open ouvre (ou crée) la base au chemin donné et applique les migrations.
func Open(ctx context.Context, path string, opts ...Option) (*Store, error) {
	// temp_store(MEMORY) : tris et tables temporaires en mémoire. Le
	// conteneur est en lecture seule (sans /tmp accessible) : un fichier
	// temporaire y fait échouer la requête (SQLITE_IOERR_GETTEMPPATH, 6410).
	// wal_autocheckpoint : par défaut, SQLite recopie le journal WAL dans la
	// base tous les 1 000 blocs, pendant un envoi ; sur un disque saturé, tous
	// les envois attendaient alors plus de 2 s (22/12/2026). Checkpoint s'en
	// charge à part ; ce seuil élevé n'est qu'un filet de sécurité.
	db, err := openDB(path, "journal_mode(WAL)", "foreign_keys(1)", "busy_timeout(5000)", "synchronous(NORMAL)",
		"temp_store(MEMORY)", "wal_autocheckpoint("+strconv.Itoa(maxWALPages)+")")
	if err != nil {
		return nil, fmt.Errorf("ouverture de la base : %w", err)
	}
	// Une seule connexion d'écriture : aucune contention (SQLITE_BUSY).
	db.SetMaxOpenConns(1)
	// Ouverte au premier Checkpoint seulement (sql.Open ne se connecte pas).
	ckpt, err := openDB(path, "busy_timeout(5000)", "synchronous(NORMAL)")
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ouverture de la base : %w", err)
	}
	ckpt.SetMaxOpenConns(1)
	// Ouverte à la première lecture, donc après les migrations. query_only :
	// une écriture y échoue au lieu de concurrencer la connexion d'écriture.
	ro, err := openDB(path, "busy_timeout(5000)", "query_only(1)", "temp_store(MEMORY)")
	if err != nil {
		_ = db.Close()
		_ = ckpt.Close()
		return nil, fmt.Errorf("ouverture de la base : %w", err)
	}
	ro.SetMaxOpenConns(maxReaders)
	ro.SetMaxIdleConns(maxReaders)
	s := &Store{db: db, ro: ro, ckpt: ckpt, loc: DefaultLocation()}
	for _, o := range opts {
		o(s)
	}
	if err := s.Ping(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	if err := s.migrate(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

// maxWALPages borne le journal WAL (64 Mo en blocs de 4 Ko) si Checkpoint ne
// passe plus : au-delà, SQLite le recopie lui-même pendant un envoi.
const maxWALPages = 16000

// maxReaders borne les lectures simultanées ; chaque connexion garde environ
// 2 Mo de cache.
const maxReaders = 4

func openDB(path string, pragmas ...string) (*sql.DB, error) {
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	return sql.Open("sqlite", "file:"+path+"?"+q.Encode())
}

// Checkpoint recopie le journal WAL dans la base, sur sa propre connexion :
// lectures et écritures continuent pendant ce temps (mode PASSIVE). Renvoie le
// nombre de blocs du journal et le nombre de blocs recopiés.
func (s *Store) Checkpoint(ctx context.Context) (pages, copied int, err error) {
	var busy int
	if err := s.ckpt.QueryRowContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)").Scan(&busy, &pages, &copied); err != nil {
		return 0, 0, fmt.Errorf("recopie du journal : %w", err)
	}
	return pages, copied, nil
}

// Close ferme la base.
func (s *Store) Close() error {
	_ = s.ro.Close()
	_ = s.ckpt.Close()
	return s.db.Close()
}

// Ping vérifie que la connexion d'écriture répond : c'est elle dont dépendent
// les envois. Une lecture lente ne la retient pas.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	if err := s.db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("base injoignable : %w", err)
	}
	return nil
}

// SchemaVersion renvoie la dernière migration appliquée.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT MAX(version) FROM schema_migrations").Scan(&v)
	return int(v.Int64), err
}

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	var ms []migration
	for _, e := range entries {
		name := e.Name()
		num, _, ok := strings.Cut(name, "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || !strings.HasSuffix(name, ".sql") {
			return nil, fmt.Errorf("nom de migration invalide : %s", name)
		}
		b, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		ms = append(ms, migration{version: v, name: name, sql: string(b)})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].version < ms[j].version })
	for i := 1; i < len(ms); i++ {
		if ms[i].version == ms[i-1].version {
			return nil, fmt.Errorf("deux migrations portent le numéro %d", ms[i].version)
		}
	}
	return ms, nil
}

// migrate applique, dans l'ordre et chacune dans une transaction, les
// migrations embarquées qui ne l'ont pas encore été.
func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("table des migrations : %w", err)
	}
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	current, err := s.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.version <= current {
			continue
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s : %w", m.name, err)
		}
		if fill := backfills[m.version]; fill != nil {
			if err := fill(ctx, tx, s.loc); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("migration %s, reprise : %w", m.name, err)
			}
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
			m.version, m.name, time.Now().UTC().Format(TimeFormat)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migration %s : %w", m.name, err)
		}
	}
	return nil
}
