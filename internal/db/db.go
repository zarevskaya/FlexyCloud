package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Open ouvre SQLite en mode WAL (pur Go, sans CGO) et applique les migrations embarquées.
func Open(ctx context.Context, dbPath string) (*SQLiteRepo, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("création dossier BDD : %w", err)
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)", dbPath)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("ouverture SQLite : %w", err)
	}
	// Une seule connexion d'écriture simultanée élimine les erreurs SQLITE_BUSY tout en gardant de très bonnes performances en WAL.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping SQLite : %w", err)
	}
	_ = os.Chmod(dbPath, 0o600)
	if err := migrate(ctx, sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}

	// Pool lecture dédié en mode WAL pour ne pas bloquer les lectures derrière une écriture ou un VACUUM INTO.
	var readDB *sql.DB
	if dbPath != ":memory:" {
		readDSN := fmt.Sprintf("file:%s?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(ON)", dbPath)
		if rdb, rerr := sql.Open("sqlite", readDSN); rerr == nil {
			rdb.SetMaxOpenConns(4)
			rdb.SetMaxIdleConns(4)
			if perr := rdb.PingContext(ctx); perr == nil {
				readDB = rdb
			} else {
				_ = rdb.Close()
			}
		}
	}
	return &SQLiteRepo{db: sqlDB, rdb: readDB}, nil
}

func migrate(ctx context.Context, sqlDB *sql.DB) error {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("lecture migrations : %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, sub, goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return fmt.Errorf("initialisation migrations : %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("application migrations : %w", err)
	}
	return nil
}

// BackupTo crée une sauvegarde SQLite autonome et cohérente à chaud (VACUUM INTO),
// compatible avec le mode WAL actif.
func (r *SQLiteRepo) BackupTo(ctx context.Context, destPath string) error {
	_, err := r.db.ExecContext(ctx, `VACUUM INTO ?`, destPath)
	return err
}
