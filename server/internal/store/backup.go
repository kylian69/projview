package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
)

// Backup copie la base src dans dst (fichier neuf) par VACUUM INTO : copie
// cohérente même pendant que le serveur écrit (WAL), sans appliquer de
// migration. Sert à deploy.sh avant d'essayer une nouvelle image.
func Backup(ctx context.Context, src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("base introuvable : %w", err)
	}
	if _, err := os.Stat(dst); err == nil {
		return errors.New("la destination existe déjà")
	}
	q := url.Values{}
	for _, p := range []string{"busy_timeout(5000)", "temp_store(MEMORY)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", "file:"+src+"?"+q.Encode())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return fmt.Errorf("copie : %w", err)
	}
	var ok string
	check, err := sql.Open("sqlite", "file:"+dst+"?mode=ro")
	if err != nil {
		return err
	}
	defer func() { _ = check.Close() }()
	if err := check.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&ok); err != nil {
		return fmt.Errorf("vérification de la copie : %w", err)
	}
	if ok != "ok" {
		return fmt.Errorf("copie invalide : %q", ok)
	}
	return nil
}
