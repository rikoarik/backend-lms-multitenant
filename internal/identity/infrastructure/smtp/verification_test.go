package smtp

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func smtpFixture(t *testing.T, mode TLSMode, advertiseTLS bool) (string, *x509.CertPool, <-chan string) {
	t.Helper()
	https := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	certificate := https.TLS.Certificates[0]
	https.Close()
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	messages := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		serverTLS := &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
		if mode == ImplicitTLS {
			conn = tls.Server(conn, serverTLS)
			if err := conn.(*tls.Conn).Handshake(); err != nil {
				return
			}
		}
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		reply := func(s string) { _, _ = writer.WriteString(s); _ = writer.Flush() }
		reply("220 localhost SMTP\r\n")
		secure := mode == ImplicitTLS
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO "):
				if !secure && advertiseTLS {
					reply("250-localhost\r\n250 STARTTLS\r\n")
				} else {
					reply("250-localhost\r\n250 AUTH PLAIN\r\n")
				}
			case command == "STARTTLS":
				reply("220 ready\r\n")
				conn = tls.Server(conn, serverTLS)
				if err := conn.(*tls.Conn).Handshake(); err != nil {
					return
				}
				secure = true
				reader = bufio.NewReader(conn)
				writer = bufio.NewWriter(conn)
			case strings.HasPrefix(command, "AUTH PLAIN "):
				reply("235 authenticated\r\n")
			case strings.HasPrefix(command, "RCPT TO:<REJECTED@"):
				reply("550 provider-secret-diagnostic\r\n")
			case strings.HasPrefix(command, "MAIL FROM:"), strings.HasPrefix(command, "RCPT TO:"):
				reply("250 ok\r\n")
			case command == "DATA":
				reply("354 end with dot\r\n")
				var body strings.Builder
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if line == ".\r\n" {
						break
					}
					body.WriteString(line)
				}
				messages <- body.String()
				reply("250 accepted\r\n")
			case command == "QUIT":
				reply("221 bye\r\n")
				return
			default:
				reply("500 unexpected\r\n")
			}
		}
	}()
	return listener.Addr().String(), roots, messages
}

func TestVerificationSenderRequiresTLSAndDeliversCode(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	for _, mode := range []TLSMode{ImplicitTLS, StartTLS} {
		t.Run(string(mode), func(t *testing.T) {
			address, roots, messages := smtpFixture(t, mode, true)
			sender, err := NewVerificationSender(Config{Address: address, From: "sender@example.test", Mode: mode, Timeout: 2 * time.Second, Subject: "Verifikasi", Preamble: "Masukkan kode berikut:", Username: "user", Password: "secret", RootCAs: roots})
			if err != nil {
				t.Fatal(err)
			}
			if err := sender.SendVerification(context.Background(), "person@example.test", token, time.Now().Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			select {
			case message := <-messages:
				if !strings.Contains(message, "To: person@example.test\r\n") || !strings.Contains(message, "\r\n\r\n"+token+"\r\n") || strings.Contains(message, "secret") {
					t.Fatal("unexpected message contents")
				}
			case <-time.After(time.Second):
				t.Fatal("message not received")
			}
		})
	}
}

func TestVerificationSenderRejectsUnsafeTransportAndInput(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	for _, test := range []struct {
		name             string
		mode             TLSMode
		advertise, trust bool
	}{
		{name: "no STARTTLS", mode: StartTLS, advertise: false, trust: true},
		{name: "untrusted certificate", mode: ImplicitTLS, advertise: true, trust: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			address, roots, _ := smtpFixture(t, test.mode, test.advertise)
			if !test.trust {
				roots = x509.NewCertPool()
			}
			sender, err := NewVerificationSender(Config{Address: address, From: "sender@example.test", Mode: test.mode, Timeout: time.Second, Subject: "Verify", Preamble: "Code:", RootCAs: roots})
			if err != nil {
				t.Fatal(err)
			}
			if err := sender.SendVerification(context.Background(), "person@example.test", token, time.Now().Add(time.Minute)); err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatal("unsafe transport accepted")
			}
		})
	}
	if _, err := NewVerificationSender(Config{Address: "localhost:25", From: "sender@example.test", Mode: StartTLS, Timeout: time.Second, Subject: "bad\r\nBcc: victim@example.test", Preamble: "Code:"}); err == nil {
		t.Fatal("header injection accepted")
	}
	sender, err := NewVerificationSender(Config{Address: "localhost:25", From: "sender@example.test", Mode: StartTLS, Timeout: time.Second, Subject: "Verify", Preamble: "Code:"})
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"x@example.test\r\nBcc: victim@example.test", "<x@example.test>", "日本@example.test"} {
		if err := sender.SendVerification(context.Background(), address, token, time.Now().Add(time.Minute)); err == nil {
			t.Fatal("invalid recipient accepted")
		}
	}
	if err := sender.SendVerification(context.Background(), "person@example.test", token, time.Now().Add(-time.Second)); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestVerificationSenderHonorsCancellation(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.Copy(io.Discard, conn)
	}()
	sender, err := NewVerificationSender(Config{Address: listener.Addr().String(), From: "sender@example.test", Mode: StartTLS, Timeout: time.Second, Subject: "Verify", Preamble: "Code:"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	token := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	if err := sender.SendVerification(ctx, "person@example.test", token, time.Now().Add(time.Minute)); err == nil {
		t.Fatal("cancelled request succeeded")
	}
}

func TestVerificationSenderRedactsProviderErrors(t *testing.T) {
	address, roots, _ := smtpFixture(t, ImplicitTLS, true)
	sender, err := NewVerificationSender(Config{Address: address, From: "sender@example.test", Mode: ImplicitTLS, Timeout: time.Second, Subject: "Verify", Preamble: "Code:", RootCAs: roots})
	if err != nil {
		t.Fatal(err)
	}
	token := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	err = sender.SendVerification(context.Background(), "rejected@example.test", token, time.Now().Add(time.Minute))
	if err == nil || strings.Contains(err.Error(), "provider-secret-diagnostic") || strings.Contains(err.Error(), token) {
		t.Fatal("provider error was not safely mapped")
	}
}
