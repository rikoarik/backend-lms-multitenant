package domain

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// DomainStatus is the derived custom-domain state.
type DomainStatus string

const (
	DomainStatusVerified   DomainStatus = "verified"
	DomainStatusPending    DomainStatus = "pending"
	DomainStatusUnverified DomainStatus = "unverified"
)

var domainLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var tldRe = regexp.MustCompile(`^[a-z]{2,63}$`)

// CustomDomain is one tenant host mapping. `verified` is set only after a
// successful DNS challenge check; a requested-but-unchecked host stays pending.
type CustomDomain struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	Host              string
	Verified          bool
	VerificationToken string
	CheckedAt         *time.Time
	LastError         string
	RequestedBy       uuid.UUID
	CreatedAt         time.Time
}

// Status derives the display state; it never upgrades a host without evidence.
func (d CustomDomain) Status() DomainStatus {
	if d.Verified {
		return DomainStatusVerified
	}
	if d.VerificationToken != "" {
		return DomainStatusPending
	}
	return DomainStatusUnverified
}

// NormalizeHost validates and normalizes a customer-supplied host. Schemes,
// ports, paths, wildcards, IP addresses and trailing dots are rejected rather
// than silently rewritten into a different domain.
func NormalizeHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", apperror.New(apperror.CodeValidation, "domain is required")
	}
	if len(host) > 253 {
		return "", apperror.New(apperror.CodeValidation, "domain is too long")
	}
	if strings.ContainsAny(host, "/:@*?#\\ ") {
		return "", apperror.New(apperror.CodeValidation, "enter a hostname only, without scheme, path or port")
	}
	if net.ParseIP(host) != nil {
		return "", apperror.New(apperror.CodeValidation, "IP addresses are not supported custom domains")
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", apperror.New(apperror.CodeValidation, "domain must contain a public suffix")
	}
	for _, label := range labels {
		if !domainLabelRe.MatchString(label) {
			return "", apperror.New(apperror.CodeValidation, "invalid domain label: "+label)
		}
	}
	if !tldRe.MatchString(labels[len(labels)-1]) {
		return "", apperror.New(apperror.CodeValidation, "invalid domain suffix")
	}
	return host, nil
}

// NewVerificationToken returns a random challenge value. It is stored hashed?
// No: a DNS TXT challenge is public by design, so plaintext is safe and must be
// readable to the tenant administrator.
func NewVerificationToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", apperror.New(apperror.CodeInternal, "failed to generate verification token")
	}
	return hex.EncodeToString(b), nil
}

// VerificationRecord returns the TXT record name and value the tenant must
// publish. The value is namespaced so unrelated TXT records cannot satisfy it.
func VerificationRecord(host, token string) (name, value string) {
	return "_dexotic-verify." + host, "dexotic-site-verification=" + token
}

// VerificationMatches compares a discovered TXT record value with the expected
// challenge. Comparison is exact after trimming whitespace and optional quotes.
func VerificationMatches(record, token string) bool {
	want := "dexotic-site-verification=" + token
	got := strings.TrimSpace(record)
	got = strings.Trim(got, `"`)
	return token != "" && got == want
}
