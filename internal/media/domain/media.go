// Package domain holds the WP03 media rules: upload validation, the asset
// state machine, opaque token handling, quota math and embed-host validation.
// No transport, SQL or vendor SDK is imported here.
package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// Kind is the coarse media category used by the library and player.
type Kind string

const (
	KindVideo Kind = "video"
	KindAudio Kind = "audio"
	KindImage Kind = "image"
	KindPDF   Kind = "pdf"
)

// State is the persisted processing state. It never skips backward except an
// explicit retry from failed to scanning.
type State string

const (
	StateUploading  State = "uploading"
	StateScanning   State = "scanning"
	StateProcessing State = "processing"
	StateReady      State = "ready"
	StateFailed     State = "failed"
	StateQuarantined State = "quarantined"
	StateArchived   State = "archived"
)

// UploadTTL and PlaybackTTL are provisional named constants (ADR-005).
const (
	UploadTTL   = 30 * time.Minute
	PlaybackTTL = 15 * time.Minute
)

// Per-kind size ceilings. They are provisional platform defaults, not tenant
// quota; a plan limit key `storage_mb` bounds the tenant total when present.
const (
	MaxVideoBytes int64 = 2 << 30
	MaxAudioBytes int64 = 512 << 20
	MaxImageBytes int64 = 25 << 20
	MaxPDFBytes   int64 = 50 << 20
)

type mimeRule struct {
	mime string
	kind Kind
	exts []string
}

var mimeRules = []mimeRule{
	{"video/mp4", KindVideo, []string{".mp4"}},
	{"video/webm", KindVideo, []string{".webm"}},
	{"audio/mpeg", KindAudio, []string{".mp3"}},
	{"audio/mp4", KindAudio, []string{".m4a"}},
	{"audio/wav", KindAudio, []string{".wav"}},
	{"image/png", KindImage, []string{".png"}},
	{"image/jpeg", KindImage, []string{".jpg", ".jpeg"}},
	{"image/webp", KindImage, []string{".webp"}},
	{"application/pdf", KindPDF, []string{".pdf"}},
}

var (
	// Host validation: lowercase DNS name, no scheme, port, path or wildcard.
	embedHostRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
	nameBadRe   = regexp.MustCompile("[\\x00-\\x1f/\\\\]")
)

// Asset is one uploaded object and its processing state.
type Asset struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	BranchID    *uuid.UUID
	Name        string
	Kind        Kind
	Mime        string
	SizeBytes   int64
	Checksum    string
	State       State
	StorageKey  string
	Error       string
	UploadedBy  uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ReadyAt     *time.Time
}

// UploadSession authorizes exactly one body upload for one asset.
type UploadSession struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	AssetID    uuid.UUID
	TokenHash  string
	MaxBytes   int64
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedBy  uuid.UUID
	CreatedAt  time.Time
}

// Variant is a derived file (HLS playlist, thumbnail, poster).
type Variant struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	AssetID         uuid.UUID
	Kind            string
	StorageKey      string
	Width           int
	Height          int
	DurationSeconds int
	CreatedAt       time.Time
}

// VariantSpec is a derived file produced by the transcoder before persistence.
type VariantSpec struct {
	Kind            string
	File            string
	Width           int
	Height          int
	DurationSeconds int
}

// Job is a durable scan or transcode task.
type Job struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	AssetID   uuid.UUID
	Kind      string
	Status    string
	Attempts  int
	LastError string
	RunAfter  time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PlaybackToken authorizes a scoped read of ready variants.
type PlaybackToken struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	AssetID   uuid.UUID
	TokenHash string
	Purpose   string
	ExpiresAt time.Time
	CreatedBy uuid.UUID
	CreatedAt time.Time
}

// EmbedHost is one hostname allowed to embed tenant media.
type EmbedHost struct {
	TenantID  uuid.UUID
	Host      string
	CreatedBy uuid.UUID
	CreatedAt time.Time
}

// Usage reports tenant storage consumption against an optional plan limit.
type Usage struct {
	UsedBytes  int64
	LimitBytes int64 // 0 means no published limit
	Unlimited  bool
}

// DetectKind validates a declared kind against the extension and returns the
// canonical MIME. The actual body is still sniffed during upload.
func DetectKind(name string, declared Kind) (Kind, string, error) {
	lower := strings.ToLower(name)
	for _, rule := range mimeRules {
		for _, ext := range rule.exts {
			if strings.HasSuffix(lower, ext) {
				if declared != "" && declared != rule.kind {
					return "", "", apperror.New(apperror.CodeValidation, "file extension does not match the declared media kind")
				}
				return rule.kind, rule.mime, nil
			}
		}
	}
	return "", "", apperror.New(apperror.CodeValidation, "unsupported file type; accepted: mp4, webm, mp3, m4a, wav, png, jpg, webp, pdf")
}

// MaxBytes returns the per-kind upload ceiling.
func MaxBytes(kind Kind) int64 {
	switch kind {
	case KindVideo:
		return MaxVideoBytes
	case KindAudio:
		return MaxAudioBytes
	case KindImage:
		return MaxImageBytes
	case KindPDF:
		return MaxPDFBytes
	default:
		return 0
	}
}

// ValidateUpload checks the display name, declared kind, size and MIME match.
func ValidateUpload(name string, declared Kind, sizeBytes int64) (Kind, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 200 {
		return "", "", apperror.New(apperror.CodeValidation, "file name is required and must be at most 200 characters")
	}
	if nameBadRe.MatchString(name) {
		return "", "", apperror.New(apperror.CodeValidation, "file name contains unsupported characters")
	}
	kind, mime, err := DetectKind(name, declared)
	if err != nil {
		return "", "", err
	}
	if sizeBytes <= 0 {
		return "", "", apperror.New(apperror.CodeValidation, "file size must be positive")
	}
	if max := MaxBytes(kind); sizeBytes > max {
		return "", "", apperror.New(apperror.CodeValidation, "file exceeds the "+string(kind)+" size limit")
	}
	return kind, mime, nil
}

// MimeMatches reports whether a sniffed content type is consistent with the
// declared MIME. Structural scanning uses this before ffmpeg sees the file.
func MimeMatches(declared, sniffed string) bool {
	declared = strings.ToLower(strings.TrimSpace(declared))
	sniffed = strings.ToLower(strings.TrimSpace(sniffed))
	if declared == "" || sniffed == "" {
		return false
	}
	return declared == sniffed || strings.HasPrefix(sniffed, declared+";") || strings.HasPrefix(declared, sniffed)
}

var transitions = map[State][]State{
	StateUploading:  {StateScanning},
	StateScanning:   {StateProcessing, StateQuarantined, StateFailed},
	StateProcessing: {StateReady, StateFailed},
	StateReady:      {StateArchived},
	StateFailed:     {StateScanning, StateArchived},
	StateQuarantined: {StateArchived},
	StateArchived:   {},
}

// Transition advances the asset state or rejects the change. It mutates the
// receiver so callers can persist the asset and get the new state.
func (a *Asset) Transition(next State) error {
	for _, allowed := range transitions[a.State] {
		if allowed == next {
			a.State = next
			return nil
		}
	}
	return apperror.New(apperror.CodeConflict, "media asset cannot move from "+string(a.State)+" to "+string(next))
}

// NewToken returns a 256-bit opaque token and its SHA-256 hash. Only the hash
// is persisted; the raw value is returned to the caller once.
func NewToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", apperror.New(apperror.CodeInternal, "token generation unavailable")
	}
	raw := hex.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// NewScopedToken prefixes the raw token with the tenant id so an unauthenticated
// upload/playback request can resolve the RLS scope before reading the token
// row. The prefix is not secret and never replaces the token check.
func NewScopedToken(tenantID uuid.UUID) (string, string, error) {
	raw, _, err := NewToken()
	if err != nil {
		return "", "", err
	}
	scoped := tenantID.String() + "." + raw
	return scoped, HashToken(scoped), nil
}

// TenantFromToken extracts the tenant prefix of a scoped token. It validates
// the UUID shape only; possession of the token is still proven by the hash.
func TenantFromToken(raw string) (uuid.UUID, error) {
	prefix, rest, ok := strings.Cut(raw, ".")
	if !ok || rest == "" {
		return uuid.Nil, apperror.New(apperror.CodeValidation, "invalid media token")
	}
	id, err := uuid.Parse(prefix)
	if err != nil {
		return uuid.Nil, apperror.New(apperror.CodeValidation, "invalid media token")
	}
	return id, nil
}

// HashToken returns the stable hex digest persisted for an opaque token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// NormalizeEmbedHost validates one embedder hostname.
func NormalizeEmbedHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if host == "" || len(host) > 253 {
		return "", apperror.New(apperror.CodeValidation, "host is required")
	}
	if strings.ContainsAny(host, "/:@*?#\\ ") || !embedHostRe.MatchString(host) {
		return "", apperror.New(apperror.CodeValidation, "enter a hostname only, without scheme, path or port")
	}
	return host, nil
}

// StorageKey returns the deterministic object key prefix for an asset.
func StorageKey(tenantID, assetID uuid.UUID) string {
	return tenantID.String() + "/" + assetID.String()
}

// UsageFor computes quota presentation values. A zero limit means the plan has
// not published a storage limit; the UI must not invent one.
func UsageFor(used, limit int64) Usage {
	u := Usage{UsedBytes: used, LimitBytes: limit}
	if limit <= 0 {
		u.Unlimited = true
		u.LimitBytes = 0
	}
	return u
}

// Percent returns the rounded integer percentage used by the quota meter. With
// no published limit it returns 0 and the caller renders "not published".
func (u Usage) Percent() int {
	if u.Unlimited || u.LimitBytes <= 0 {
		return 0
	}
	if u.UsedBytes <= 0 {
		return 0
	}
	p := int((u.UsedBytes*100 + u.LimitBytes - 1) / u.LimitBytes)
	if p > 100 {
		p = 100
	}
	return p
}
