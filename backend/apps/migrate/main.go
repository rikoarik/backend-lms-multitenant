package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dexotic/dexotic-lms/backend/db/canonical"
)

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	root := flags.String("cluster", "", "absolute path to the disposable PostgreSQL cluster")
	database := flags.String("database", "", "disposable database name (dexotic_be00_ prefix)")
	to := flags.Int64("to", 0, "last canonical version to apply (default: latest)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || !databaseName.MatchString(*database) || *root == "" {
		return errors.New("--cluster and a dexotic_be00_ database are required; positional arguments are not accepted")
	}
	entries, sqlFiles, err := canonical.Load()
	if err != nil {
		return err
	}
	latest := int64(len(entries))
	if *to == 0 {
		*to = latest
	}
	if *to < 1 || *to > latest {
		return fmt.Errorf("--to must be a canonical version from 1 to %d", latest)
	}
	t, cleanup, err := openTarget(ctx, *root, *database)
	if err != nil {
		return err
	}
	defer cleanup()
	db, err := t.connect()
	if err != nil {
		return err
	}
	defer db.Close()
	applied, err := apply(ctx, db, entries, sqlFiles, *to)
	if err != nil {
		return err
	}
	fmt.Printf("canonical version %d verified (%d migration(s) applied)\n", *to, applied)
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
