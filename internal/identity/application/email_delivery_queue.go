package application

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/google/uuid"
)

type EmailDeliveryJob struct {
	ID, Lease             uuid.UUID
	KeyID                 string
	Ciphertext            []byte
	Attempt               int
	Exhausted             bool
	ExpiresAt, LeaseUntil time.Time
}
type EmailDeliveryQueue interface {
	Enqueue(context.Context, uuid.UUID, string, []byte, time.Time) error
	Claim(context.Context, time.Duration, int) (*EmailDeliveryJob, error)
	Acknowledge(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	Fail(context.Context, uuid.UUID, uuid.UUID, time.Duration, int) (bool, error)
}
type EmailChallengeProcessor interface {
	Request(context.Context, string) error
	Confirm(context.Context, string) error
}
type EmailChallengeConfirmation interface {
	Confirm(context.Context, string) error
}

// EmailQueueCipher uses independently configured AES-256-GCM keys. Key IDs
// allow in-flight jobs to survive rotation while old keys are retained.
type EmailQueueCipher struct {
	active string
	keys   map[string][]byte
}

func NewEmailQueueCipher(active string, keys map[string][]byte) (*EmailQueueCipher, error) {
	if !validEmailKeyID(active) {
		return nil, apperror.New(apperror.CodeUnavailable, "email queue key unavailable")
	}
	cloned := make(map[string][]byte, len(keys))
	for id, key := range keys {
		if !validEmailKeyID(id) || len(key) != 32 {
			return nil, apperror.New(apperror.CodeUnavailable, "email queue key unavailable")
		}
		cloned[id] = append([]byte(nil), key...)
	}
	if _, ok := cloned[active]; !ok {
		return nil, apperror.New(apperror.CodeUnavailable, "email queue key unavailable")
	}
	return &EmailQueueCipher{active: active, keys: cloned}, nil
}
func validEmailKeyID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
func (c *EmailQueueCipher) seal(id uuid.UUID, email string) (string, []byte, error) {
	block, err := aes.NewCipher(c.keys[c.active])
	if err != nil {
		return "", nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", nil, err
	}
	return c.active, gcm.Seal(nonce, nonce, []byte(email), []byte(id.String()+":"+c.active)), nil
}
func (c *EmailQueueCipher) open(id uuid.UUID, keyID string, data []byte) (string, error) {
	key, ok := c.keys[keyID]
	if !ok {
		return "", errors.New("email queue key unavailable")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("invalid encrypted email job")
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], []byte(id.String()+":"+keyID))
	if err != nil {
		return "", errors.New("invalid encrypted email job")
	}
	email := string(plain)
	if domain.ValidateEmail(email) != nil {
		return "", errors.New("invalid encrypted email job")
	}
	return email, nil
}

type QueuedEmailChallenges struct {
	queue        EmailDeliveryQueue
	cipher       *EmailQueueCipher
	clock        Clock
	ttl          time.Duration
	confirmation EmailChallengeConfirmation
}

func NewQueuedEmailChallenges(queue EmailDeliveryQueue, cipher *EmailQueueCipher, clock Clock, ttl time.Duration, confirmation EmailChallengeConfirmation) (*QueuedEmailChallenges, error) {
	if queue == nil || cipher == nil || clock == nil || ttl <= 0 || confirmation == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "email queue unavailable")
	}
	return &QueuedEmailChallenges{queue, cipher, clock, ttl, confirmation}, nil
}
func (s *QueuedEmailChallenges) Request(ctx context.Context, rawEmail string) error {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if err := domain.ValidateEmail(email); err != nil {
		return err
	}
	id := uuid.New()
	keyID, payload, err := s.cipher.seal(id, email)
	if err != nil {
		return apperror.New(apperror.CodeUnavailable, "email queue unavailable")
	}
	return s.queue.Enqueue(ctx, id, keyID, payload, s.clock.Now().UTC().Add(s.ttl))
}
func (s *QueuedEmailChallenges) Confirm(ctx context.Context, token string) error {
	return s.confirmation.Confirm(ctx, token)
}

type EmailDeliveryPolicy struct {
	Lease, RetryDelay time.Duration
	MaxAttempts       int
}
type EmailDeliveryWorker struct {
	queue     EmailDeliveryQueue
	cipher    *EmailQueueCipher
	processor EmailChallengeProcessor
	policy    EmailDeliveryPolicy
}

func NewEmailDeliveryWorker(queue EmailDeliveryQueue, cipher *EmailQueueCipher, processor EmailChallengeProcessor, policy EmailDeliveryPolicy) (*EmailDeliveryWorker, error) {
	valid := func(d time.Duration) bool {
		return d >= time.Millisecond && d <= 24*time.Hour && d%time.Millisecond == 0
	}
	if queue == nil || cipher == nil || processor == nil || !valid(policy.Lease) || !valid(policy.RetryDelay) || policy.MaxAttempts <= 0 || int64(policy.MaxAttempts) > 2147483647 {
		return nil, apperror.New(apperror.CodeUnavailable, "email worker unavailable")
	}
	return &EmailDeliveryWorker{queue, cipher, processor, policy}, nil
}

// RunOne has at-least-once delivery semantics: an acknowledgement failure
// after SMTP acceptance can cause another message on retry.
func (w *EmailDeliveryWorker) RunOne(ctx context.Context) (bool, error) {
	job, err := w.queue.Claim(ctx, w.policy.Lease, w.policy.MaxAttempts)
	if err != nil {
		return false, err
	}
	if job == nil {
		return false, nil
	}
	if job.Exhausted {
		return true, errors.New("email job expired or attempts exhausted")
	}
	if job.ID == uuid.Nil || job.Lease == uuid.Nil || job.Attempt <= 0 {
		return true, errors.New("invalid email job")
	}
	deadline := job.ExpiresAt
	if job.LeaseUntil.Before(deadline) {
		deadline = job.LeaseUntil
	}
	if deadline.IsZero() {
		return true, errors.New("invalid email job")
	}
	jobCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	email, err := w.cipher.open(job.ID, job.KeyID, job.Ciphertext)
	if err == nil {
		if err = jobCtx.Err(); err == nil {
			err = w.processor.Request(jobCtx, email)
		}
	}
	if err != nil {
		ok, failErr := w.queue.Fail(ctx, job.ID, job.Lease, w.policy.RetryDelay, w.policy.MaxAttempts)
		if failErr != nil {
			return true, failErr
		}
		if !ok {
			return true, errors.New("email job lease lost")
		}
		return true, errors.New("email job processing failed")
	}
	ok, err := w.queue.Acknowledge(ctx, job.ID, job.Lease)
	if err != nil {
		return true, err
	}
	if !ok {
		return true, errors.New("email job lease lost")
	}
	return true, nil
}
