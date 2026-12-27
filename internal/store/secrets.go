package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
)

// vaultCheck is a setting that only opens with the right key.
const vaultCheck = "vault-check"

// vaultClean is a setting that says that no secret is left in clear in the file.
const vaultClean = "vault-clean"

const acmeAccount = "acme-account " // the start of the setting, before the address of the authority

func settingUse(key string) string              { return "setting " + key }
func instanceUse(instanceID string) string      { return "instance " + instanceID }
func certificateUse(entryID string) string      { return "certificate " + entryID }
func (s *SQLite) sealText(use, v string) string { return s.vault.Seal(use, []byte(v)) }

// Secret reads a setting that is encrypted, empty when there is none.
func (s *SQLite) Secret(ctx context.Context, key string) (string, error) {
	var sealed string
	if err := s.Setting(ctx, key, &sealed); err != nil || sealed == "" {
		return "", err
	}
	secret, err := s.vault.Open(settingUse(key), sealed)
	return string(secret), err
}

// SetSecret writes a setting encrypted.
func (s *SQLite) SetSecret(ctx context.Context, key, secret string) error {
	return s.SetSetting(ctx, key, s.sealText(settingUse(key), secret))
}

// seal gets the vault and checks its key. The first time, it encrypts the
// secrets that an older version wrote in clear, then removes what is left of them
// in the file.
func (s *SQLite) seal(ctx context.Context, unlock Unlock) error {
	var check string
	if err := s.Setting(ctx, vaultCheck, &check); err != nil {
		return err
	}
	var err error
	if s.vault, err = unlock(check != ""); err != nil {
		return err
	}
	if check == "" {
		if err := s.sealAll(ctx); err != nil {
			return fmt.Errorf("encrypt the secrets: %w", err)
		}
	} else if _, err := s.vault.Open(vaultCheck, check); err != nil {
		return errors.New("its secrets were encrypted with another key: put back the secret.key file that goes with this database")
	}
	return s.clean(ctx)
}

func (s *SQLite) sealAll(ctx context.Context) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := s.sealColumn(ctx, tx, `SELECT id, spec FROM instances`, `UPDATE instances SET spec = ? WHERE id = ?`,
			func(id, spec string) (string, error) { return s.sealText(instanceUse(id), spec), nil })
		if err != nil {
			return err
		}
		err = s.sealColumn(ctx, tx, `SELECT entrypoint_id, key FROM certificates`, `UPDATE certificates SET key = ? WHERE entrypoint_id = ?`,
			func(id, key string) (string, error) { return s.sealText(certificateUse(id), key), nil })
		if err != nil {
			return err
		}
		err = s.sealColumn(ctx, tx, `SELECT key, value FROM settings WHERE key LIKE '`+acmeAccount+`%'`, `UPDATE settings SET value = ? WHERE key = ?`,
			func(key, value string) (string, error) {
				var secret string
				if err := json.Unmarshal([]byte(value), &secret); err != nil {
					return "", err
				}
				data, err := json.Marshal(s.sealText(settingUse(key), secret))
				return string(data), err
			})
		if err != nil {
			return err
		}
		data, err := json.Marshal(s.sealText(vaultCheck, "virtualfleet"))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)`, vaultCheck, string(data))
		return err
	})
}

// clean removes what was in clear from the free pages and from the WAL file. It
// starts again next time if it could not end.
func (s *SQLite) clean(ctx context.Context) error {
	var done bool
	if err := s.Setting(ctx, vaultClean, &done); err != nil || done {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM`); err != nil {
		return fmt.Errorf("clean the state: %w", err)
	}
	var busy, pages, moved int
	if err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &pages, &moved); err != nil {
		return fmt.Errorf("clean the state: %w", err)
	}
	if busy != 0 {
		return errors.New("clean the state: another program reads it")
	}
	return s.SetSetting(ctx, vaultClean, true)
}

// firstSealed is the version of the state from which its secrets are encrypted.
const firstSealed = 4

// ClearCopies returns the copies of the state, made before a migration, that
// hold secrets in clear.
func ClearCopies(path string) []string {
	var out []string
	for version := 1; version <= firstSealed; version++ {
		found, _ := filepath.Glob(fmt.Sprintf("%s.before-%04d-*", path, version)) // the pattern is right
		out = append(out, found...)
	}
	return out
}

// sealColumn rewrites the values, given with their key, that are still in clear.
func (s *SQLite) sealColumn(ctx context.Context, tx *sql.Tx, read, write string, change func(id, value string) (string, error)) error {
	rows, err := tx.QueryContext(ctx, read)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	found := map[string]string{}
	for rows.Next() {
		var id, value string
		if err := rows.Scan(&id, &value); err != nil {
			return err
		}
		found[id] = value
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for id, value := range found {
		sealed, err := change(id, value)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, write, sealed, id); err != nil {
			return err
		}
	}
	return nil
}
