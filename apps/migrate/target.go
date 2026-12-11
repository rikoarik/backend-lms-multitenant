package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const migrator = "dexotic_migrator"

var databaseName = regexp.MustCompile(`^dexotic_be00_[a-z0-9_]{1,48}$`)
var clusterID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
var databaseOID = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

const markerLimit = 4096

type target struct {
	data, socket, database, identifier, oid string
}

func privateDir(path string) error {
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return fmt.Errorf("disposable cluster requires a physical path: %s", path)
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("disposable cluster requires a private directory: %s", path)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("disposable cluster directory must be owned by the current user: %s", path)
	}
	return nil
}

func openTarget(ctx context.Context, root, database string) (target, func(), error) {
	t := target{data: filepath.Join(root, "data"), socket: filepath.Join(root, "socket"), database: database}
	if !filepath.IsAbs(root) || root != filepath.Clean(root) || !databaseName.MatchString(database) {
		return t, nil, errors.New("invalid disposable cluster path or database name")
	}
	for _, part := range []string{root, t.data, t.socket} {
		if err := privateDir(part); err != nil {
			return t, nil, err
		}
	}
	socket, err := os.Lstat(filepath.Join(t.socket, ".s.PGSQL.5432"))
	if err != nil || socket.Mode()&os.ModeSocket == 0 {
		return t, nil, errors.New("private PostgreSQL socket not found")
	}
	marker := filepath.Join(root, ".dexotic-be00")
	fd, err := syscall.Open(marker, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return t, nil, errors.New("disposable cluster marker not found")
	}
	file := os.NewFile(uintptr(fd), marker)
	cleanup := func() { _ = file.Close() }
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		cleanup()
		return t, nil, errors.New("invalid disposable cluster marker")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		cleanup()
		return t, nil, errors.New("disposable cluster marker must be privately owned")
	}
	if err := lockMarker(ctx, fd); err != nil {
		cleanup()
		return t, nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, markerLimit+1))
	if err != nil || len(raw) > markerLimit {
		cleanup()
		return t, nil, errors.New("could not read disposable cluster marker")
	}
	t.identifier, t.oid, err = parseMarker(string(raw), database)
	if err != nil {
		cleanup()
		return t, nil, err
	}
	return t, cleanup, nil
}

func parseMarker(raw, wanted string) (string, string, error) {
	id, records, ok := strings.Cut(strings.TrimSuffix(raw, "\n"), "\n")
	if !ok || !clusterID.MatchString(id) {
		return "", "", errors.New("invalid disposable cluster system identifier")
	}
	databases := make(map[string]string)
	oids := make(map[string]bool)
	for record := range strings.SplitSeq(records, "\n") {
		name, oid, found := strings.Cut(record, " ")
		if !found || !databaseName.MatchString(name) || !databaseOID.MatchString(oid) ||
			databases[name] != "" || oids[oid] {
			return "", "", errors.New("invalid disposable database identity in marker")
		}
		databases[name], oids[oid] = oid, true
	}
	if databases[wanted] == "" {
		return "", "", errors.New("requested database is not listed in the disposable cluster marker")
	}
	return id, databases[wanted], nil
}

// Hold the marker lock across both Goose's initial version-table check and migration execution.
func lockMarker(ctx context.Context, fd int) error {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return fmt.Errorf("lock disposable cluster marker: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (t target) connect() (*sql.DB, error) {
	for _, env := range os.Environ() {
		name, _, _ := strings.Cut(env, "=")
		if strings.HasPrefix(name, "PG") {
			return nil, errors.New("unset all PG-prefixed environment variables before running the migration tool")
		}
	}
	// Parse only fixed, inert settings; the validated socket is assigned as a field, never interpolated into a DSN.
	cfg, err := pgx.ParseConfig("host=/nonexistent user=dexotic_migrator sslmode=disable passfile=/dev/null")
	if err != nil {
		return nil, errors.New("could not construct isolated PostgreSQL configuration")
	}
	cfg.Host, cfg.Port, cfg.Database = t.socket, 5432, t.database
	cfg.ConnectTimeout = 5 * time.Second
	cfg.RuntimeParams = map[string]string{
		"application_name":            "dexotic_be00",
		"search_path":                 "public, pg_temp",
		"standard_conforming_strings": "on",
		"session_replication_role":    "origin",
	}
	db := stdlib.OpenDB(*cfg, stdlib.OptionAfterConnect(t.verify))
	db.SetMaxOpenConns(1)
	return db, nil
}

func (t target) verify(ctx context.Context, conn *pgx.Conn) error {
	const query = `SELECT current_database(), session_user, current_user, pg_catalog.inet_server_addr() IS NULL,
		pg_catalog.current_setting('data_directory'), pg_catalog.current_setting('listen_addresses'),
		pg_catalog.current_setting('unix_socket_directories'), pg_catalog.current_setting('is_superuser') = 'on',
		(SELECT system_identifier::text FROM pg_catalog.pg_control_system()),
		(SELECT oid::text FROM pg_catalog.pg_database WHERE datname = current_database())`
	var db, login, role, data, listen, sockets, id, oid string
	var unix, superuser bool
	if err := conn.QueryRow(ctx, query).
		Scan(&db, &login, &role, &unix, &data, &listen, &sockets, &superuser, &id, &oid); err != nil {
		return errors.New("could not verify disposable PostgreSQL cluster")
	}
	if db != t.database || login != migrator || role != migrator || !unix || !superuser ||
		data != t.data || listen != "" || sockets != t.socket || id != t.identifier || oid != t.oid {
		return errors.New("PostgreSQL connection does not match the disposable cluster marker")
	}
	return nil
}
