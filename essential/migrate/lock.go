package migrate

import (
	"context"
	"sync"

	"github.com/jmoiron/sqlx"
)

const pgAdvisoryLockID int64 = 782341928374123

var migrateMu sync.Mutex

func acquireMigrateLock(db *sqlx.DB) (func(), error) {
	migrateMu.Lock()

	if db != nil && (db.DriverName() == "postgres" || db.DriverName() == "pgx") {
		ctx := context.Background()
		conn, err := db.Conn(ctx)
		if err != nil {
			migrateMu.Unlock()
			return nil, err
		}
		if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", pgAdvisoryLockID); err != nil {
			_ = conn.Close()
			migrateMu.Unlock()
			return nil, err
		}
		return func() {
			_, _ = conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", pgAdvisoryLockID)
			_ = conn.Close()
			migrateMu.Unlock()
		}, nil
	}

	return func() {
		migrateMu.Unlock()
	}, nil
}
