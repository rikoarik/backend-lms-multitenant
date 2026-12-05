package main

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/dexotic/dexotic-lms/internal/identity/infrastructure/verificationconfig"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type runnerFixture struct {
	calls  atomic.Int32
	cancel context.CancelFunc
}

func (r *runnerFixture) RunOne(context.Context) (bool, error) {
	if r.calls.Add(1) == 2 {
		r.cancel()
	}
	return false, errors.New("secret error")
}

func TestRunEmailWorkerStopsAndReportsFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &runnerFixture{cancel: cancel}
	var count int
	runEmailWorker(ctx, r, time.Millisecond, func() { count++ })
	if r.calls.Load() != 2 || count != 1 {
		t.Fatalf("calls=%d reports=%d", r.calls.Load(), count)
	}
}

func TestQueueKeyringAndDatabaseTargets(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	if keys, err := verificationconfig.ParseKeyring(`{"a":"` + key + `"}`); err != nil || len(keys) != 1 {
		t.Fatal("valid keyring rejected")
	}
	for _, raw := range []string{`{"a":"` + key + `","a":"` + key + `"}`, `{"a":"bad"}`, `{"a":"` + key + `"} {}`, `[]`} {
		if _, err := verificationconfig.ParseKeyring(raw); err == nil {
			t.Fatal("invalid keyring accepted")
		}
	}
	if !verificationconfig.SameDatabaseTarget("postgres://a@localhost:5432/lms?sslmode=disable", "postgres://b@localhost:5432/lms?sslmode=disable") {
		t.Fatal("same target rejected")
	}
	if verificationconfig.SameDatabaseTarget("postgres://a@localhost:5432/lms?sslmode=disable", "postgres://b@localhost:5432/other?sslmode=disable") {
		t.Fatal("different targets accepted")
	}
}
