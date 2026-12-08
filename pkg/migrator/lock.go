package migrator

import (
	"context"

	"github.com/jmoiron/sqlx"
)

const defaultPGAdvisoryLockID int64 = 782341928374123

func acquireMigrateLock(m *Migrator, db *sqlx.DB) (func(), error) {
	lockID := defaultPGAdvisoryLockID
	if m != nil {
		m.runMu.Lock()
		if m.advisoryLockID != 0 {
			lockID = m.advisoryLockID
		}
	}

	unlockMu := func() {
		if m != nil {
			m.runMu.Unlock()
		}
	}

	if db != nil && (db.DriverName() == "postgres" || db.DriverName() == "pgx") {
		ctx := context.Background()
		conn, err := db.Conn(ctx)
		if err != nil {
			unlockMu()
			return nil, err
		}
		if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", lockID); err != nil {
			_ = conn.Close()
			unlockMu()
			return nil, err
		}
		return func() {
			_, _ = conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", lockID)
			_ = conn.Close()
			unlockMu()
		}, nil
	}

	return unlockMu, nil
}
