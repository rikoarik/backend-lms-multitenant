// Package smtp implements provider-independent verification delivery over TLS.
package smtp

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	stdsmtp "net/smtp"
	"strings"
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type TLSMode string

const (
	ImplicitTLS TLSMode = "implicit"
	StartTLS    TLSMode = "starttls"
)

// Config must come from server configuration and secret storage. Subject and
// Preamble are application-owned localized text, not user-supplied headers.
type Config struct {
	Address, From, Username, Password string
	Mode                              TLSMode
	Timeout                           time.Duration
	Subject, Preamble                 string
	RootCAs                           *x509.CertPool
}

type VerificationSender struct {
	config Config
	host   string
}

func NewVerificationSender(config Config) (*VerificationSender, error) {
	host, port, err := net.SplitHostPort(config.Address)
	if err != nil || host == "" || port == "" || (config.Mode != ImplicitTLS && config.Mode != StartTLS) || config.Timeout <= 0 || !validAddress(config.From) || strings.TrimSpace(config.Subject) == "" || strings.ContainsAny(config.Subject, "\r\n") || strings.TrimSpace(config.Preamble) == "" || (config.Username == "") != (config.Password == "") {
		return nil, apperror.New(apperror.CodeUnavailable, "email delivery configuration unavailable")
	}
	if config.RootCAs != nil {
		config.RootCAs = config.RootCAs.Clone()
	}
	return &VerificationSender{config: config, host: host}, nil
}

func validAddress(raw string) bool {
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	for _, r := range raw {
		if r > 127 {
			return false
		}
	}
	address, err := mail.ParseAddress(raw)
	return err == nil && address.Name == "" && address.Address == raw && !strings.ContainsAny(raw, "<>")
}

// SendVerification transmits a code on its own line; no credential is placed
// in a URL. Provider responses and credentials are never returned to callers.
func (s *VerificationSender) SendVerification(ctx context.Context, email, token string, expires time.Time) error {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if !validAddress(email) || err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != token || !time.Now().Before(expires) {
		return apperror.New(apperror.CodeValidation, "invalid verification delivery")
	}
	if err := s.send(ctx, email, token, expires); err != nil {
		return apperror.New(apperror.CodeUnavailable, "email delivery unavailable")
	}
	return nil
}

func (s *VerificationSender) send(ctx context.Context, email, token string, expires time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.config.Address)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	tlsConfig := &tls.Config{ServerName: s.host, RootCAs: s.config.RootCAs, MinVersion: tls.VersionTLS12}
	if s.config.Mode == ImplicitTLS {
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return err
		}
		conn = tlsConn
	}
	client, err := stdsmtp.NewClient(conn, s.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if s.config.Mode == StartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("STARTTLS unavailable")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if s.config.Username != "" {
		if ok, _ := client.Extension("AUTH"); !ok {
			return fmt.Errorf("SMTP authentication unavailable")
		}
		if err := client.Auth(stdsmtp.PlainAuth("", s.config.Username, s.config.Password, s.host)); err != nil {
			return err
		}
	}
	if !time.Now().Before(expires) {
		return fmt.Errorf("challenge expired")
	}
	if err := client.Mail(s.config.From); err != nil {
		return err
	}
	if err := client.Rcpt(email); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	preamble := strings.ReplaceAll(strings.ReplaceAll(s.config.Preamble, "\r\n", "\n"), "\r", "\n")
	preamble = strings.ReplaceAll(preamble, "\n", "\r\n")
	var body bytes.Buffer
	encoder := quotedprintable.NewWriter(&body)
	if _, err := fmt.Fprintf(encoder, "%s\r\n\r\n%s\r\n", preamble, token); err != nil {
		return err
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n%s", s.config.From, email, mime.QEncoding.Encode("UTF-8", s.config.Subject), body.String())
	if _, err := w.Write([]byte(message)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// Acceptance after DATA is the delivery boundary; QUIT failure does not
	// mean the server rejected the message and must not trigger blind resend.
	_ = client.Quit()
	return nil
}
