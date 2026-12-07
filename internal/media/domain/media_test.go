package domain

import (
	"strings"
	"testing"
)

func TestValidateUpload(t *testing.T) {
	cases := []struct {
		name    string
		kind    Kind
		size    int64
		wantErr bool
		want    Kind
	}{
		{"clip.mp4", KindVideo, 1024, false, KindVideo},
		{"clip.mp4", KindAudio, 1024, true, ""},
		{"clip.exe", KindVideo, 1024, true, ""},
		{"../escape.mp4", KindVideo, 1024, true, ""},
		{"", KindImage, 10, true, ""},
		{"photo.png", KindImage, MaxImageBytes + 1, true, ""},
		{"doc.pdf", KindPDF, MaxPDFBytes, false, KindPDF},
	}
	for _, tc := range cases {
		got, _, err := ValidateUpload(tc.name, tc.kind, tc.size)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q: expected error", tc.name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: unexpected error %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("%q: kind=%s want %s", tc.name, got, tc.want)
		}
	}
}

func TestTransitions(t *testing.T) {
	a := Asset{State: StateUploading}
	if err := a.Transition(StateScanning); err != nil {
		t.Fatalf("uploading->scanning: %v", err)
	}
	a.State = StateScanning
	if err := a.Transition(StateReady); err == nil {
		t.Fatal("scanning->ready must be rejected")
	}
	if err := a.Transition(StateProcessing); err != nil {
		t.Fatalf("scanning->processing: %v", err)
	}
	a.State = StateReady
	if err := a.Transition(StateScanning); err == nil {
		t.Fatal("ready->scanning must be rejected")
	}
}

func TestTokensAndHosts(t *testing.T) {
	raw, hash, err := NewToken()
	if err != nil || raw == "" || len(hash) != 64 {
		t.Fatalf("token: raw=%q hash=%q err=%v", raw, hash, err)
	}
	if HashToken(raw) != hash {
		t.Fatal("hash mismatch")
	}
	for _, host := range []string{"player.example.com", "learn.School.id"} {
		got, err := NormalizeEmbedHost(host)
		if err != nil || got != strings.ToLower(host) {
			t.Fatalf("host %q -> %q %v", host, got, err)
		}
	}
	for _, host := range []string{"https://x.test", "x.test:8443", "localhost", "*"} {
		if _, err := NormalizeEmbedHost(host); err == nil {
			t.Fatalf("host %q should be rejected", host)
		}
	}
}

func TestUsagePercent(t *testing.T) {
	if got := UsageFor(50, 100).Percent(); got != 50 {
		t.Fatalf("percent=%d", got)
	}
	if got := UsageFor(150, 100).Percent(); got != 100 {
		t.Fatalf("clamp=%d", got)
	}
	u := UsageFor(10, 0)
	if !u.Unlimited || u.Percent() != 0 {
		t.Fatalf("unlimited: %+v", u)
	}
}
