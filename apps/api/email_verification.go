package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identitydb "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/internal/identity/infrastructure/verificationconfig"
	identityhttp "github.com/dexotic/dexotic-lms/internal/identity/transport/http"
	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/internal/shared/config"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

type directVerificationNetwork struct{ ipv4, ipv6 int }

func (n directVerificationNetwork) ResolveNetwork(r *http.Request) (string, error) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "", errors.New("network identity unavailable")
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || ip.Zone() != "" {
		return "", errors.New("network identity unavailable")
	}
	ip = ip.Unmap()
	bits := n.ipv6
	if ip.Is4() {
		bits = n.ipv4
	}
	if bits < 0 || bits > ip.BitLen() {
		return "", errors.New("network identity unavailable")
	}
	return netip.PrefixFrom(ip, bits).Masked().String(), nil
}

type verificationFailureLog struct{}

func (verificationFailureLog) VerificationRequestFailed(context.Context) {
	log.Print("email verification request could not be queued")
}
func (verificationFailureLog) RegistrationFailed(context.Context) { log.Print("registration failed") }

func buildEmailAPI(ctx context.Context, baseDB string, c config.EmailAPI) (*identityhttp.EmailVerificationHandler, func(), error) {
	if c.NetworkMode != "direct" || c.IPv4Prefix < 0 || c.IPv4Prefix > 32 || c.IPv6Prefix < 0 || c.IPv6Prefix > 128 {
		return nil, nil, errors.New("email network configuration unavailable")
	}
	if !verificationconfig.SameDatabaseTarget(baseDB, c.WriterDatabaseURL) || !verificationconfig.SameDatabaseTarget(baseDB, c.ConsumerDatabaseURL) || !verificationconfig.SameDatabaseTarget(baseDB, c.LimiterDatabaseURL) {
		return nil, nil, errors.New("email API database targets differ")
	}
	keys, err := verificationconfig.ParseKeyring(c.QueueKeysJSON)
	if err != nil {
		return nil, nil, err
	}
	cipher, err := identityapp.NewEmailQueueCipher(c.ActiveKeyID, keys)
	if err != nil {
		return nil, nil, err
	}
	limiterKey, err := base64.StdEncoding.Strict().DecodeString(c.LimiterKeyBase64)
	if err != nil || len(limiterKey) < 32 {
		return nil, nil, errors.New("email limiter key unavailable")
	}
	for _, key := range keys {
		if subtle.ConstantTimeCompare(key, limiterKey) == 1 {
			return nil, nil, errors.New("email limiter key must be separate")
		}
	}
	writer, err := db.Connect(ctx, c.WriterDatabaseURL)
	if err != nil {
		return nil, nil, errors.New("email writer database unavailable")
	}
	consumer, err := db.Connect(ctx, c.ConsumerDatabaseURL)
	if err != nil {
		writer.Close()
		return nil, nil, errors.New("email consumer database unavailable")
	}
	limiterPool, err := db.Connect(ctx, c.LimiterDatabaseURL)
	if err != nil {
		consumer.Close()
		writer.Close()
		return nil, nil, errors.New("email limiter database unavailable")
	}
	cleanup := func() { limiterPool.Close(); consumer.Close(); writer.Close() }
	if err := identitydb.ValidateEmailAPIRoles(ctx, writer.Inner(), consumer.Inner(), limiterPool.Inner()); err != nil {
		cleanup()
		return nil, nil, err
	}
	confirmer, err := identityapp.NewEmailChallengeConfirmer(identitydb.NewEmailChallengeStore(nil, consumer.Inner()))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	queued, err := identityapp.NewQueuedEmailChallenges(identitydb.NewEmailDeliveryQueue(writer.Inner(), nil), cipher, clock.SystemClock{}, c.QueueTTL, confirmer)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	limiter, err := identityapp.NewAttemptLimiter(identitydb.NewAttemptStore(limiterPool.Inner()), limiterKey)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	convert := func(p config.EmailAPIPolicy) identityapp.AttemptPolicy {
		return identityapp.AttemptPolicy{Limit: p.Limit, Window: p.Window}
	}
	guard, err := identityapp.NewGuardedEmailChallenges(queued, limiter, identityapp.EmailChallengePolicies{RequestEmail: convert(c.RequestEmail), RequestNetwork: convert(c.RequestNetwork), ConfirmNetwork: convert(c.ConfirmNetwork)})
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	handler, err := identityhttp.NewEmailVerificationHandler(guard, limiter, directVerificationNetwork{c.IPv4Prefix, c.IPv6Prefix}, verificationFailureLog{}, convert(c.Ingress))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return handler, cleanup, nil
}
