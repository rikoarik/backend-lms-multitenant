package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// EmailWorker holds server-only configuration. It must never be logged.
type EmailWorker struct {
	Enabled                                                                                bool
	QueueDatabaseURL, IssuerDatabaseURL                                                    string
	ActiveKeyID, QueueKeysJSON                                                             string
	SMTPAddress, SMTPFrom, SMTPMode, SMTPUsername, SMTPPassword, SMTPSubject, SMTPPreamble string
	SMTPTimeout, ChallengeTTL, Lease, RetryDelay, PollInterval                             time.Duration
	MaxAttempts                                                                            int
}

func LoadEmailWorker() (EmailWorker, error) {
	var c EmailWorker
	raw := strings.TrimSpace(os.Getenv("LMS_EMAIL_WORKER_ENABLED"))
	switch raw {
	case "", "false":
		return c, nil
	case "true":
		c.Enabled = true
	default:
		return c, fmt.Errorf("LMS_EMAIL_WORKER_ENABLED must be true or false")
	}
	get := func(name string) string { return strings.TrimSpace(os.Getenv(name)) }
	c.QueueDatabaseURL = get("LMS_EMAIL_QUEUE_DATABASE_URL")
	c.IssuerDatabaseURL = get("LMS_EMAIL_ISSUER_DATABASE_URL")
	c.ActiveKeyID = get("LMS_EMAIL_QUEUE_ACTIVE_KEY_ID")
	c.QueueKeysJSON = get("LMS_EMAIL_QUEUE_KEYS_JSON")
	c.SMTPAddress = get("LMS_EMAIL_SMTP_ADDRESS")
	c.SMTPFrom = get("LMS_EMAIL_SMTP_FROM")
	c.SMTPMode = get("LMS_EMAIL_SMTP_TLS_MODE")
	c.SMTPUsername = get("LMS_EMAIL_SMTP_USERNAME")
	c.SMTPPassword = os.Getenv("LMS_EMAIL_SMTP_PASSWORD")
	c.SMTPSubject = get("LMS_EMAIL_SMTP_SUBJECT")
	c.SMTPPreamble = get("LMS_EMAIL_SMTP_PREAMBLE")
	for _, item := range []struct{ name, value string }{
		{"LMS_EMAIL_QUEUE_DATABASE_URL", c.QueueDatabaseURL}, {"LMS_EMAIL_ISSUER_DATABASE_URL", c.IssuerDatabaseURL},
		{"LMS_EMAIL_QUEUE_ACTIVE_KEY_ID", c.ActiveKeyID}, {"LMS_EMAIL_QUEUE_KEYS_JSON", c.QueueKeysJSON},
		{"LMS_EMAIL_SMTP_ADDRESS", c.SMTPAddress}, {"LMS_EMAIL_SMTP_FROM", c.SMTPFrom}, {"LMS_EMAIL_SMTP_TLS_MODE", c.SMTPMode},
		{"LMS_EMAIL_SMTP_SUBJECT", c.SMTPSubject}, {"LMS_EMAIL_SMTP_PREAMBLE", c.SMTPPreamble},
	} {
		if item.value == "" {
			return EmailWorker{}, fmt.Errorf("%s is required", item.name)
		}
	}
	if (c.SMTPUsername == "") != (c.SMTPPassword == "") {
		return EmailWorker{}, fmt.Errorf("SMTP username and password must be supplied together")
	}
	for _, item := range []struct {
		name   string
		target *time.Duration
	}{
		{"LMS_EMAIL_SMTP_TIMEOUT", &c.SMTPTimeout}, {"LMS_EMAIL_CHALLENGE_TTL", &c.ChallengeTTL},
		{"LMS_EMAIL_WORKER_LEASE", &c.Lease}, {"LMS_EMAIL_WORKER_RETRY_DELAY", &c.RetryDelay}, {"LMS_EMAIL_WORKER_POLL_INTERVAL", &c.PollInterval},
	} {
		value, err := time.ParseDuration(get(item.name))
		if err != nil || value <= 0 {
			return EmailWorker{}, fmt.Errorf("%s must be a positive duration", item.name)
		}
		*item.target = value
	}
	count, err := strconv.Atoi(get("LMS_EMAIL_WORKER_MAX_ATTEMPTS"))
	if err != nil || count <= 0 {
		return EmailWorker{}, fmt.Errorf("LMS_EMAIL_WORKER_MAX_ATTEMPTS must be positive")
	}
	c.MaxAttempts = count
	if c.SMTPTimeout >= c.Lease || c.SMTPTimeout >= c.ChallengeTTL {
		return EmailWorker{}, fmt.Errorf("SMTP timeout must be shorter than lease and challenge lifetime")
	}
	return c, nil
}
