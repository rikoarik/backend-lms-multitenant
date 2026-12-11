package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	"github.com/google/uuid"
)

func TestHTTPProvider(t *testing.T) {
	id := uuid.New()
	message := application.IdentityMessage{Recipient: "person@example.com", Token: "secret", Purpose: "email_verification"}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Idempotency-Key") != id.String() {
			t.Error("incorrect provider headers")
		}
		var got application.IdentityMessage
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got != message {
			t.Errorf("payload=%+v error=%v", got, err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	provider, err := NewHTTPProvider(server.URL, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	provider.Client = server.Client()
	if err := provider.SendOnce(context.Background(), id, message); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPProviderRequiresHTTPS(t *testing.T) {
	if _, err := NewHTTPProvider("http://example.test", "key"); err == nil {
		t.Fatal("accepted insecure provider")
	}
}
