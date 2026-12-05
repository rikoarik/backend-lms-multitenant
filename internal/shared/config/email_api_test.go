package config

import "testing"

func TestEmailAPIRequiresExplicitPolicies(t *testing.T) {
	t.Setenv("LMS_EMAIL_API_ENABLED", "")
	if c, err := LoadEmailAPI(); err != nil || c.Enabled {
		t.Fatal("API should default disabled")
	}
	t.Setenv("LMS_EMAIL_API_ENABLED", "true")
	values := map[string]string{"LMS_EMAIL_API_WRITER_DATABASE_URL": "postgres://writer@localhost/test", "LMS_EMAIL_API_CONSUMER_DATABASE_URL": "postgres://consumer@localhost/test", "LMS_EMAIL_API_LIMITER_DATABASE_URL": "postgres://limiter@localhost/test", "LMS_EMAIL_QUEUE_ACTIVE_KEY_ID": "key", "LMS_EMAIL_QUEUE_KEYS_JSON": "{}", "LMS_EMAIL_LIMITER_KEY_BASE64": "placeholder", "LMS_EMAIL_API_NETWORK_MODE": "direct", "LMS_EMAIL_API_IPV4_PREFIX": "24", "LMS_EMAIL_API_IPV6_PREFIX": "64", "LMS_EMAIL_QUEUE_TTL": "2m", "LMS_EMAIL_INGRESS_LIMIT": "10", "LMS_EMAIL_INGRESS_WINDOW": "1m", "LMS_EMAIL_REQUEST_ADDRESS_LIMIT": "3", "LMS_EMAIL_REQUEST_ADDRESS_WINDOW": "1m", "LMS_EMAIL_REQUEST_NETWORK_LIMIT": "5", "LMS_EMAIL_REQUEST_NETWORK_WINDOW": "1m", "LMS_EMAIL_CONFIRM_NETWORK_LIMIT": "5", "LMS_EMAIL_CONFIRM_NETWORK_WINDOW": "1m"}
	for k, v := range values {
		t.Setenv(k, v)
	}
	if c, err := LoadEmailAPI(); err != nil || !c.Enabled {
		t.Fatalf("valid config rejected: %v", err)
	}
	t.Setenv("LMS_EMAIL_REQUEST_ADDRESS_LIMIT", "")
	if _, err := LoadEmailAPI(); err == nil {
		t.Fatal("missing policy accepted")
	}
	t.Setenv("LMS_EMAIL_REQUEST_ADDRESS_LIMIT", "3")
	t.Setenv("LMS_EMAIL_API_NETWORK_MODE", "forwarded")
	if _, err := LoadEmailAPI(); err == nil {
		t.Fatal("untrusted forwarding mode accepted")
	}
}
