// Package storage guarda os torneios num SQLite local do dispositivo.
//
// O driver é modernc.org/sqlite, escrito em Go puro: não usa cgo, o que evita
// um cross-compile com NDK só para ter banco de dados no Android.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

var ErrNotFound = errors.New("torneio não encontrado")

// DB é a porta de entrada da persistência. Além de segurar a conexão, é ele que
// implementa o repositório do agregado Tournament (ver repo.go).
type DB struct {
	sql *sql.DB
}

// Open abre (ou cria) o banco no caminho informado e aplica as migrations
// pendentes.
func Open(path string) (*DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := ensureDir(dir); err != nil {
			return nil, err
		}
	}

	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.ToSlash(path))

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrindo o banco: %w", err)
	}

	// Uma única conexão. O app é monousuário e local, então não há ganho em
	// concorrência — e isso garante que os PRAGMAs valem para toda operação,
	// além de eliminar SQLITE_BUSY.
	sqlDB.SetMaxOpenConns(1)

	db := &DB{sql: sqlDB}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Cinto e suspensório: se o PRAGMA por DSN não pegar, este exec garante.
	if _, err := sqlDB.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("habilitando foreign keys: %w", err)
	}
	if err := db.migrate(ctx); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return db, nil
}

func (db *DB) Close() error { return db.sql.Close() }

// ForeignKeysEnabled existe para que os testes possam provar que a exclusão em
// cascata realmente vai funcionar no dispositivo.
func (db *DB) ForeignKeysEnabled(ctx context.Context) (bool, error) {
	var on int
	err := db.sql.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&on)
	return on == 1, err
}

// ---------------------------------------------------------------- migrations

type migration struct {
	version int
	name    string
	sql     string
}

func (db *DB) migrate(ctx context.Context) error {
	if _, err := db.sql.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at TEXT NOT NULL
		)`); err != nil {
		return fmt.Errorf("criando schema_migrations: %w", err)
	}

	var current int
	if err := db.sql.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&current); err != nil {
		return fmt.Errorf("lendo a versão do esquema: %w", err)
	}

	pending, err := loadMigrations()
	if err != nil {
		return err
	}

	for _, m := range pending {
		if m.version <= current {
			continue
		}
		if err := db.applyMigration(ctx, m); err != nil {
			return fmt.Errorf("migration %04d_%s: %w", m.version, m.name, err)
		}
	}
	return nil
}

// applyMigration roda a migration inteira numa transação: ou o esquema avança
// por completo ou o banco fica como estava.
func (db *DB) applyMigration(ctx context.Context, m migration) error {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
		m.version, m.name, formatTime(time.Now().UTC())); err != nil {
		return err
	}
	return tx.Commit()
}

// loadMigrations lê os .sql embutidos no binário. O nome segue
// "0001_descricao.sql" e a ordem de aplicação é a numérica.
func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("lendo migrations embutidas: %w", err)
	}

	out := make([]migration, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		base := strings.TrimSuffix(e.Name(), ".sql")
		numPart, namePart, found := strings.Cut(base, "_")
		if !found {
			return nil, fmt.Errorf("migration %q não segue o padrão NNNN_nome.sql", e.Name())
		}
		version, err := strconv.Atoi(numPart)
		if err != nil {
			return nil, fmt.Errorf("migration %q tem versão inválida: %w", e.Name(), err)
		}
		body, err := migrationFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: version, name: namePart, sql: string(body)})
	}

	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

// ---------------------------------------------------------------- auxiliares

// tx roda fn dentro de uma transação, desfazendo tudo em caso de erro.
func (db *DB) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	t, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(t); err != nil {
		t.Rollback()
		return err
	}
	return t.Commit()
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("criando o diretório do banco: %w", err)
	}
	return nil
}

const timeLayout = time.RFC3339Nano

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(timeLayout, s)
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTime(*t)
}

func nullID(id *int64) any {
	if id == nil {
		return nil
	}
	return *id
}

func idFrom(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func intFrom(n sql.NullInt64) int {
	if !n.Valid {
		return 0
	}
	return int(n.Int64)
}
