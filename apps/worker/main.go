package main

import (
	"context"
	"crypto/x509"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identitydb "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	identitysmtp "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/smtp"
	verificationconfig "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/verificationconfig"
	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/internal/shared/config"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/joho/godotenv"
)

const Version = "v0.0.0-wp01-provisional"

type emailRunner interface {
	RunOne(context.Context) (bool, error)
}

func main() {
	_ = godotenv.Load()
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration unavailable")
	}
	emailCfg, err := config.LoadEmailWorker()
	if err != nil {
		log.Fatalf("email worker configuration: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !emailCfg.Enabled {
		log.Printf("worker idle: email delivery disabled env=%s version=%s", cfg.Env, Version)
		<-ctx.Done()
		return
	}
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	worker, cleanup, err := buildEmailWorker(startup, emailCfg, nil)
	if err != nil {
		log.Fatalf("email worker startup: %v", err)
	}
	defer cleanup()
	log.Printf("email worker started env=%s version=%s", cfg.Env, Version)
	runEmailWorker(ctx, worker, emailCfg.PollInterval, func() { log.Print("email job processing failed") })
}

func runEmailWorker(ctx context.Context, worker emailRunner, interval time.Duration, reportFailure func()) {
	for ctx.Err() == nil {
		worked, err := worker.RunOne(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			reportFailure()
		}
		if !worked || err != nil {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}
}

func buildEmailWorker(ctx context.Context, c config.EmailWorker, roots *x509.CertPool) (*identityapp.EmailDeliveryWorker, func(), error) {
	if !verificationconfig.SameDatabaseTarget(c.QueueDatabaseURL, c.IssuerDatabaseURL) {
		return nil, nil, errors.New("database targets differ")
	}
	keys, err := verificationconfig.ParseKeyring(c.QueueKeysJSON)
	if err != nil {
		return nil, nil, err
	}
	cipher, err := identityapp.NewEmailQueueCipher(c.ActiveKeyID, keys)
	if err != nil {
		return nil, nil, err
	}
	sender, err := identitysmtp.NewVerificationSender(identitysmtp.Config{Address: c.SMTPAddress, From: c.SMTPFrom, Mode: identitysmtp.TLSMode(c.SMTPMode), Username: c.SMTPUsername, Password: c.SMTPPassword, Timeout: c.SMTPTimeout, Subject: c.SMTPSubject, Preamble: c.SMTPPreamble, RootCAs: roots})
	if err != nil {
		return nil, nil, err
	}
	queuePool, err := db.Connect(ctx, c.QueueDatabaseURL)
	if err != nil {
		return nil, nil, errors.New("queue database unavailable")
	}
	issuerPool, err := db.Connect(ctx, c.IssuerDatabaseURL)
	if err != nil {
		queuePool.Close()
		return nil, nil, errors.New("issuer database unavailable")
	}
	cleanup := func() { issuerPool.Close(); queuePool.Close() }
	if err := identitydb.ValidateEmailWorkerRoles(ctx, queuePool.Inner(), issuerPool.Inner()); err != nil {
		cleanup()
		return nil, nil, err
	}
	challenge, err := identityapp.NewEmailChallengeService(identitydb.NewEmailChallengeStore(issuerPool.Inner(), nil), sender, clock.SystemClock{}, c.ChallengeTTL)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	worker, err := identityapp.NewEmailDeliveryWorker(identitydb.NewEmailDeliveryQueue(nil, queuePool.Inner()), cipher, challenge, identityapp.EmailDeliveryPolicy{Lease: c.Lease, RetryDelay: c.RetryDelay, MaxAttempts: c.MaxAttempts})
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return worker, cleanup, nil
}
