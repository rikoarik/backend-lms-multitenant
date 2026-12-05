//go:build integration

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identitydb "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Test only: no external SMTP server or non-fixture email is contacted.
func TestRegistrationAndVerificationAcrossProcesses(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	dbName := "lms_e2e_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	dbIdent := pgx.Identifier{dbName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+dbIdent); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+dbIdent+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
	})
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + dbName
	testDSN := parsed.String()
	database, err := pgxpool.New(ctx, testDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(database.Close)
	files, err := filepath.Glob("../../db/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("migration files unavailable")
	}
	for _, path := range files {
		sql, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("migration %s failed: %v", filepath.Base(path), err)
		}
	}
	makeRole := func(grants string) string {
		t.Helper()
		name := "lms_e2e_" + uuid.NewString()[:8]
		ident := pgx.Identifier{name}.Sanitize()
		if _, err := database.Exec(ctx, "CREATE ROLE "+ident+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
			t.Fatal(err)
		}
		deferCleanup := func() {
			if _, err := database.Exec(context.Background(), "DROP OWNED BY "+ident); err != nil {
				t.Error(err)
			}
			if _, err := database.Exec(context.Background(), "DROP ROLE "+ident); err != nil {
				t.Error(err)
			}
		}
		t.Cleanup(deferCleanup)
		if _, err := database.Exec(ctx, strings.ReplaceAll(grants, "$ROLE", ident)); err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(testDSN)
		if err != nil {
			t.Fatal(err)
		}
		u.User = url.User(name)
		return u.String()
	}
	base := makeRole("GRANT EXECUTE ON FUNCTION public.register_unverified_user(uuid,text,text,text) TO $ROLE")
	basePool, err := pgxpool.New(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(basePool.Close)
	if _, err := basePool.Exec(ctx, "SELECT * FROM public.users"); err == nil {
		t.Fatal("registration role can read identity table directly")
	}
	probe := identityapp.NewUserService(identitydb.NewUserRepo(basePool), nil, clock.SystemClock{})
	if _, err := probe.Register(ctx, identityapp.RegisterInput{Email: uuid.NewString() + "@example.test", DisplayName: "Test", Password: "Example123"}); err != nil {
		t.Fatalf("registration database probe: %v", err)
	}
	writer := makeRole("GRANT EXECUTE ON FUNCTION public.enqueue_email_delivery(uuid,text,bytea,timestamptz) TO $ROLE")
	consumer := makeRole("GRANT EXECUTE ON FUNCTION public.consume_email_challenge(text) TO $ROLE")
	limiter := makeRole("GRANT EXECUTE ON FUNCTION public.charge_identity_attempts(text[],integer[],bigint[]) TO $ROLE")
	issuer := makeRole("GRANT EXECUTE ON FUNCTION public.issue_email_challenge(text,text,timestamptz) TO $ROLE")
	workerDB := makeRole("GRANT EXECUTE ON FUNCTION public.claim_email_delivery(bigint,integer),public.ack_email_delivery(uuid,uuid),public.fail_email_delivery(uuid,uuid,bigint,integer) TO $ROLE")
	binDir := t.TempDir()
	apiBin := filepath.Join(binDir, "api")
	workerBin := filepath.Join(binDir, "worker")
	for _, entry := range []struct{ out, pkg string }{{apiBin, "."}, {workerBin, "../worker"}} {
		cmd := exec.CommandContext(ctx, "go", "build", "-o", entry.out, entry.pkg)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build failed: %v %s", err, output)
		}
	}
	smtpAddress, caFile, messages := processSMTPFixture(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	apiAddress := listener.Addr().String()
	listener.Close()
	keyID := "e2e_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	queueKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("q", 32)))
	limitKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("l", 32)))
	common := []string{"LMS_DATABASE_URL=" + base, "LMS_ENV=test", "LMS_LOG_LEVEL=info", "LMS_EMAIL_QUEUE_ACTIVE_KEY_ID=" + keyID, "LMS_EMAIL_QUEUE_KEYS_JSON={\"" + keyID + "\":\"" + queueKey + "\"}", "LMS_PROVISIONING_POLICY_JSON="}
	apiEnv := append(append([]string{}, common...), "LMS_API_ADDR="+apiAddress, "LMS_EMAIL_API_ENABLED=true", "LMS_EMAIL_API_WRITER_DATABASE_URL="+writer, "LMS_EMAIL_API_CONSUMER_DATABASE_URL="+consumer, "LMS_EMAIL_API_LIMITER_DATABASE_URL="+limiter, "LMS_EMAIL_LIMITER_KEY_BASE64="+limitKey, "LMS_EMAIL_API_NETWORK_MODE=direct", "LMS_EMAIL_API_IPV4_PREFIX=32", "LMS_EMAIL_API_IPV6_PREFIX=128", "LMS_EMAIL_QUEUE_TTL=1m", "LMS_EMAIL_INGRESS_LIMIT=20", "LMS_EMAIL_INGRESS_WINDOW=1m", "LMS_EMAIL_REQUEST_ADDRESS_LIMIT=5", "LMS_EMAIL_REQUEST_ADDRESS_WINDOW=1m", "LMS_EMAIL_REQUEST_NETWORK_LIMIT=10", "LMS_EMAIL_REQUEST_NETWORK_WINDOW=1m", "LMS_EMAIL_CONFIRM_NETWORK_LIMIT=10", "LMS_EMAIL_CONFIRM_NETWORK_WINDOW=1m")
	workerEnv := append(append([]string{}, common...), "LMS_EMAIL_WORKER_ENABLED=true", "LMS_EMAIL_QUEUE_DATABASE_URL="+workerDB, "LMS_EMAIL_ISSUER_DATABASE_URL="+issuer, "LMS_EMAIL_SMTP_ADDRESS="+smtpAddress, "LMS_EMAIL_SMTP_FROM=sender@example.test", "LMS_EMAIL_SMTP_TLS_MODE=implicit", "LMS_EMAIL_SMTP_USERNAME=", "LMS_EMAIL_SMTP_PASSWORD=", "LMS_EMAIL_SMTP_SUBJECT=Verify", "LMS_EMAIL_SMTP_PREAMBLE=Code:", "LMS_EMAIL_SMTP_TIMEOUT=2s", "LMS_EMAIL_CHALLENGE_TTL=1m", "LMS_EMAIL_WORKER_LEASE=10s", "LMS_EMAIL_WORKER_RETRY_DELAY=1s", "LMS_EMAIL_WORKER_POLL_INTERVAL=20ms", "LMS_EMAIL_WORKER_MAX_ATTEMPTS=2", "SSL_CERT_FILE="+caFile)
	start := func(binary string, env []string) func() {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary)
		cmd.Env = append(os.Environ(), env...)
		var logs bytes.Buffer
		cmd.Stdout = &logs
		cmd.Stderr = &logs
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		return func() {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				_ = cmd.Process.Kill()
				<-done
			}
			if t.Failed() {
				t.Logf("process output: %s", logs.String())
			}
		}
	}
	stopAPI := start(apiBin, apiEnv)
	defer stopAPI()
	stopWorker := start(workerBin, workerEnv)
	defer stopWorker()
	client := &http.Client{Timeout: 2 * time.Second}
	root := "http://" + apiAddress + "/api/v1"
	ready := false
	for i := 0; i < 100; i++ {
		resp, err := client.Get(root + "/healthz")
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("startup timed out")
		case <-time.After(30 * time.Millisecond):
		}
	}
	if !ready {
		t.Fatal("API did not start")
	}
	post := func(path, body string) int {
		t.Helper()
		resp, err := client.Post(root+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}
	email := uuid.NewString() + "@example.test"
	if status := post("/auth/register", `{"email":"`+email+`","displayName":"Test User","password":"Example123"}`); status != http.StatusAccepted {
		t.Fatalf("registration status %d", status)
	}
	var verified bool
	if err := database.QueryRow(ctx, "SELECT email_verified FROM users WHERE email=$1", email).Scan(&verified); err != nil || verified {
		t.Fatalf("initial verification state %v", err)
	}
	var message string
	select {
	case message = <-messages:
	case <-time.After(10 * time.Second):
		t.Fatal("local email not received")
	}
	if !strings.Contains(message, "To: "+email+"\r\n") {
		t.Fatal("wrong recipient")
	}
	var token string
	for _, line := range strings.Split(message, "\r\n") {
		if decoded, err := base64.RawURLEncoding.DecodeString(line); err == nil && len(decoded) == 32 {
			token = line
		}
	}
	if token == "" {
		t.Fatal("verification code not received")
	}
	if status := post("/auth/email-verification/confirm", `{"token":"`+token+`"}`); status != http.StatusNoContent {
		t.Fatalf("confirmation status %d", status)
	}
	if status := post("/auth/email-verification/confirm", `{"token":"`+token+`"}`); status != http.StatusForbidden {
		t.Fatalf("replay status %d", status)
	}
	if err := database.QueryRow(ctx, "SELECT email_verified FROM users WHERE email=$1", email).Scan(&verified); err != nil || !verified {
		t.Fatalf("verified state %v", err)
	}
	var before string
	if err := database.QueryRow(ctx, "SELECT password_hash FROM users WHERE email=$1", email).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if status := post("/auth/register", `{"email":"`+email+`","displayName":"Other","password":"Different123"}`); status != http.StatusAccepted {
		t.Fatalf("repeat registration status %d", status)
	}
	var after string
	if err := database.QueryRow(ctx, "SELECT password_hash FROM users WHERE email=$1", email).Scan(&after); err != nil || before != after {
		t.Fatal("duplicate registration changed existing credentials")
	}
}

func processSMTPFixture(t *testing.T) (string, string, <-chan string) {
	t.Helper()
	https := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	cert := https.TLS.Certificates[0]
	https.Close()
	caFile := filepath.Join(t.TempDir(), "smtp-ca.pem")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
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
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		reply := func(s string) { _, _ = writer.WriteString(s); _ = writer.Flush() }
		reply("220 localhost SMTP\r\n")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			command := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(command, "EHLO "):
				reply("250 localhost\r\n")
			case strings.HasPrefix(command, "MAIL FROM:"), strings.HasPrefix(command, "RCPT TO:"):
				reply("250 ok\r\n")
			case command == "DATA":
				reply("354 end\r\n")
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
	return listener.Addr().String(), caFile, messages
}
