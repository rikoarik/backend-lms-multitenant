package application

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/media/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/mimedetect"
)

// Service implements signed upload, media processing, playback and embed use
// cases. All business rules live here and in the domain package.
type Service struct {
	repos      RepoFactory
	tx         Transactor
	clock      Clock
	storage    Storage
	scanner    Scanner
	transcoder Transcoder
	quota      Quota
}

func NewService(repos RepoFactory, tx Transactor, clock Clock, storage Storage, scanner Scanner, transcoder Transcoder, quota Quota) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, storage: storage, scanner: scanner, transcoder: transcoder, quota: quota}
}

// CanUpload reports whether a tenant role may upload or retry media.
func CanUpload(role string) bool {
	switch role {
	case "owner", "admin", "instructor":
		return true
	default:
		return false
	}
}

// CanManage reports whether a tenant role may change the embed allowlist.
func CanManage(role string) bool {
	return role == "owner" || role == "admin"
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock.Now()
	}
	return time.Now()
}

// UploadInput is the client-supplied upload intent.
type UploadInput struct {
	Name      string
	Kind      domain.Kind
	SizeBytes int64
	BranchID  *uuid.UUID
}

// CreatedUpload is the one-time upload authorization.
type CreatedUpload struct {
	Asset     domain.Asset
	Token     string
	UploadURL string
	ExpiresAt time.Time
}

// Library is the tenant media list with quota and embed hosts.
type Library struct {
	Assets     []domain.Asset
	Variants   map[uuid.UUID][]domain.Variant
	Usage      domain.Usage
	EmbedHosts []domain.EmbedHost
}

// Playback is a scoped playback authorization.
type Playback struct {
	Token     string
	URL       string
	ExpiresAt time.Time
	Asset     domain.Asset
}

// ResolvedPlayback is the public playback read result.
type ResolvedPlayback struct {
	Asset    domain.Asset
	Variants []domain.Variant
}

func storagePrefix(tenantID, assetID uuid.UUID) string {
	return domain.StorageKey(tenantID, assetID)
}

func originalKey(a domain.Asset) string {
	return a.StorageKey + "/original" + strings.ToLower(filepath.Ext(a.Name))
}

// CreateUpload validates the intent, enforces quota and creates a one-time
// upload session.
func (s *Service) CreateUpload(ctx context.Context, actorID, tenantID uuid.UUID, role string, in UploadInput) (CreatedUpload, error) {
	if !CanUpload(role) {
		return CreatedUpload{}, apperror.New(apperror.CodeDenied, "uploading media requires instructor or organization administration")
	}
	kind, mime, err := domain.ValidateUpload(in.Name, in.Kind, in.SizeBytes)
	if err != nil {
		return CreatedUpload{}, err
	}
	limit, err := s.storageLimit(ctx, actorID, tenantID)
	if err != nil {
		return CreatedUpload{}, err
	}
	assetID := uuid.New()
	asset := domain.Asset{
		ID: assetID, TenantID: tenantID, Name: strings.TrimSpace(in.Name), Kind: kind,
		Mime: mime, SizeBytes: in.SizeBytes, State: domain.StateUploading,
		StorageKey: storagePrefix(tenantID, assetID), UploadedBy: actorID, BranchID: in.BranchID,
	}
	raw, hash, err := domain.NewScopedToken(tenantID)
	if err != nil {
		return CreatedUpload{}, err
	}
	session := domain.UploadSession{
		ID: uuid.New(), TenantID: tenantID, AssetID: asset.ID, TokenHash: hash,
		MaxBytes: in.SizeBytes, CreatedBy: actorID,
	}
	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assets := repos.Assets()
		if err := assets.LockUploadReservations(ctx, tenantID); err != nil {
			return err
		}
		if limit != nil {
			used, err := assets.SumBytes(ctx, tenantID)
			if err != nil {
				return apperror.New(apperror.CodeUnavailable, "workspace storage usage unavailable")
			}
			if in.SizeBytes > *limit || used > *limit-in.SizeBytes {
				return apperror.New(apperror.CodeConflict, "workspace storage quota would be exceeded")
			}
		}
		now := s.now()
		asset.CreatedAt, asset.UpdatedAt = now, now
		session.CreatedAt, session.ExpiresAt = now, now.Add(domain.UploadTTL)
		if err := assets.Create(ctx, &asset); err != nil {
			return err
		}
		return repos.Uploads().Create(ctx, &session)
	})
	if err != nil {
		return CreatedUpload{}, err
	}
	return CreatedUpload{
		Asset: asset, Token: raw, ExpiresAt: session.ExpiresAt,
		UploadURL: "/api/v1/media/uploads/" + raw,
	}, nil
}

// UploadBody consumes the one-time token and stores the body. The tenant prefix
// in the token resolves the RLS scope before the token row is read.
func (s *Service) UploadBody(ctx context.Context, raw string, body io.Reader) (domain.Asset, error) {
	tenantID, err := domain.TenantFromToken(raw)
	if err != nil {
		return domain.Asset{}, err
	}
	hash := domain.HashToken(raw)
	var out domain.Asset
	err = s.tx.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Uploads().LockByHash(ctx, hash)
		if err != nil {
			return err
		}
		now := s.now()
		if session.ConsumedAt != nil {
			return apperror.New(apperror.CodeConflict, "upload session already used")
		}
		if !now.Before(session.ExpiresAt) {
			return apperror.New(apperror.CodeConflict, "upload session expired")
		}
		asset, err := repos.Assets().Get(ctx, tenantID, session.AssetID)
		if err != nil {
			return err
		}
		if asset.State != domain.StateUploading {
			return apperror.New(apperror.CodeConflict, "asset is not awaiting an upload")
		}
		br := bufio.NewReader(body)
		head, _ := br.Peek(512)
		sniffed := mimedetect.Detect(head)
		if !domain.MimeMatches(asset.Mime, sniffed) {
			return apperror.New(apperror.CodeValidation, "uploaded content does not match the declared media type")
		}
		hasher := sha256.New()
		// Older reservations stored the per-kind limit rather than the reserved size.
		maxBytes := min(session.MaxBytes, asset.SizeBytes)
		written, err := s.storage.Put(ctx, originalKey(*asset), io.TeeReader(br, hasher), maxBytes)
		if err != nil {
			if errors.Is(err, errTooLarge) {
				return apperror.New(apperror.CodeValidation, "uploaded body exceeds the allowed size")
			}
			return err
		}
		asset.SizeBytes = written
		asset.Checksum = hex.EncodeToString(hasher.Sum(nil))
		if err := asset.Transition(domain.StateScanning); err != nil {
			return err
		}
		asset.UpdatedAt = now
		if err := repos.Assets().Update(ctx, asset); err != nil {
			return err
		}
		if err := s.enqueueExec(ctx, repos, tenantID, asset.ID, "scan"); err != nil {
			return err
		}
		out = *asset
		return repos.Uploads().Consume(ctx, session.ID, now)
	})
	return out, err
}

func (s *Service) storageLimit(ctx context.Context, actorID, tenantID uuid.UUID) (*int64, error) {
	if s.quota != nil {
		limit, err := s.quota.StorageLimitBytes(ctx, actorID, tenantID)
		if err == nil && (limit == nil || *limit >= 0) {
			return limit, nil
		}
	}
	return nil, apperror.New(apperror.CodeUnavailable, "workspace storage quota unavailable")
}

// Library lists assets, variants, quota usage and the embed allowlist.
func (s *Service) Library(ctx context.Context, actorID, tenantID uuid.UUID) (Library, error) {
	limit, err := s.storageLimit(ctx, actorID, tenantID)
	if err != nil {
		return Library{}, err
	}
	out := Library{Variants: map[uuid.UUID][]domain.Variant{}}
	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assets, err := repos.Assets().ListForTenant(ctx, tenantID)
		if err != nil {
			return err
		}
		used, err := repos.Assets().SumBytes(ctx, tenantID)
		if err != nil {
			return err
		}
		hosts, err := repos.Embed().List(ctx, tenantID)
		if err != nil {
			return err
		}
		for _, asset := range assets {
			variants, verr := repos.Variants().ListForAsset(ctx, tenantID, asset.ID)
			if verr != nil {
				return verr
			}
			out.Variants[asset.ID] = variants
		}
		out.Assets, out.EmbedHosts = assets, hosts
		out.Usage = domain.UsageFor(used, limit)
		return nil
	})
	return out, err
}

// Retry re-queues a failed asset after the operator fixes the cause.
func (s *Service) Retry(ctx context.Context, actorID, tenantID uuid.UUID, role string, assetID uuid.UUID) (domain.Asset, error) {
	if !CanUpload(role) {
		return domain.Asset{}, apperror.New(apperror.CodeDenied, "retrying media requires instructor or organization administration")
	}
	now := s.now()
	var out domain.Asset
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		asset, err := repos.Assets().Get(ctx, tenantID, assetID)
		if err != nil {
			return err
		}
		if asset.State != domain.StateFailed {
			return apperror.New(apperror.CodeConflict, "only a failed asset can be retried")
		}
		if err := asset.Transition(domain.StateScanning); err != nil {
			return err
		}
		asset.Error, asset.UpdatedAt = "", now
		if err := repos.Assets().Update(ctx, asset); err != nil {
			return err
		}
		out = *asset
		return s.enqueueExec(ctx, repos, tenantID, assetID, "scan")
	})
	return out, err
}

// Playback authorizes a ready asset.
func (s *Service) Playback(ctx context.Context, actorID, tenantID uuid.UUID, assetID uuid.UUID) (Playback, error) {
	now := s.now()
	raw, hash, err := domain.NewScopedToken(tenantID)
	if err != nil {
		return Playback{}, err
	}
	var asset domain.Asset
	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assets().Get(ctx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.State != domain.StateReady {
			return apperror.New(apperror.CodeConflict, "asset is not ready for playback")
		}
		asset = *a
		token := &domain.PlaybackToken{
			ID: uuid.New(), TenantID: tenantID, AssetID: assetID, TokenHash: hash,
			Purpose: "playback", ExpiresAt: now.Add(domain.PlaybackTTL), CreatedBy: actorID, CreatedAt: now,
		}
		return repos.Tokens().Create(ctx, token)
	})
	if err != nil {
		return Playback{}, err
	}
	return Playback{
		Token: raw, ExpiresAt: now.Add(domain.PlaybackTTL), Asset: asset,
		URL: "/api/v1/media/playback/" + raw + "/" + defaultFile(asset),
	}, nil
}

func defaultFile(a domain.Asset) string {
	switch a.Kind {
	case domain.KindVideo, domain.KindAudio:
		return "index.m3u8"
	case domain.KindImage:
		return "thumbnail.jpg"
	default:
		return "original" + strings.ToLower(filepath.Ext(a.Name))
	}
}

// ResolvePlayback validates a playback/embed token and returns the asset.
func (s *Service) ResolvePlayback(ctx context.Context, raw string) (ResolvedPlayback, error) {
	tenantID, err := domain.TenantFromToken(raw)
	if err != nil {
		return ResolvedPlayback{}, err
	}
	now := s.now()
	var out ResolvedPlayback
	err = s.tx.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		token, err := repos.Tokens().GetByHash(ctx, domain.HashToken(raw))
		if err != nil {
			return apperror.New(apperror.CodeNotFound, "playback token not found")
		}
		if now.After(token.ExpiresAt) {
			return apperror.New(apperror.CodeDenied, "playback token expired")
		}
		asset, err := repos.Assets().Get(ctx, tenantID, token.AssetID)
		if err != nil {
			return err
		}
		if asset.State != domain.StateReady {
			return apperror.New(apperror.CodeConflict, "asset is not ready")
		}
		variants, err := repos.Variants().ListForAsset(ctx, tenantID, asset.ID)
		if err != nil {
			return err
		}
		out = ResolvedPlayback{Asset: *asset, Variants: variants}
		return nil
	})
	return out, err
}

// OpenPlayback resolves a playback token and opens one published file. Only a
// variant of the authorized asset, an HLS segment of its own playlist, or the
// stored PDF original may be read. The token remains the sole credential.
func (s *Service) OpenPlayback(ctx context.Context, raw, file string) (io.ReadCloser, string, error) {
	name, err := safePlaybackFile(file)
	if err != nil {
		return nil, "", err
	}
	resolved, err := s.ResolvePlayback(ctx, raw)
	if err != nil {
		return nil, "", err
	}
	key, ok := playbackKey(resolved, name)
	if !ok {
		return nil, "", apperror.New(apperror.CodeNotFound, "playback file not found")
	}
	reader, err := s.storage.Read(ctx, key)
	if err != nil {
		return nil, "", err
	}
	return reader, contentTypeFor(name), nil
}

// safePlaybackFile accepts a single, non-traversal file name.
func safePlaybackFile(file string) (string, error) {
	clean := strings.TrimSpace(file)
	if clean == "" || clean == "." || strings.ContainsAny(clean, "/\\") || strings.Contains(clean, "..") {
		return "", apperror.New(apperror.CodeValidation, "invalid playback file")
	}
	return clean, nil
}

// playbackKey maps a requested file to an authorized storage key. HLS segments
// are produced by the transcoder but are not persisted as variant rows, so a
// segment of the asset's own playlist is allowed explicitly.
func playbackKey(resolved ResolvedPlayback, name string) (string, bool) {
	base := func(key string) string {
		if idx := strings.LastIndex(key, "/"); idx >= 0 {
			return key[idx+1:]
		}
		return key
	}
	for _, v := range resolved.Variants {
		if base(v.StorageKey) == name {
			return v.StorageKey, true
		}
	}
	switch resolved.Asset.Kind {
	case domain.KindVideo, domain.KindAudio:
		if hlsSegment(name) {
			return resolved.Asset.StorageKey + "/" + name, true
		}
	case domain.KindPDF:
		if name == defaultFile(resolved.Asset) {
			return originalKey(resolved.Asset), true
		}
	}
	return "", false
}

// hlsSegment reports whether a name is a transcoder-produced HLS segment.
func hlsSegment(name string) bool {
	if !strings.HasSuffix(name, ".ts") && !strings.HasSuffix(name, ".m4s") {
		return false
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(name, ".ts"), ".m4s")
	if !strings.HasPrefix(stem, "seg_") {
		return false
	}
	digits := strings.TrimPrefix(stem, "seg_")
	if digits == "" {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// contentTypeFor returns the response type for a published file name.
func contentTypeFor(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".m3u8"):
		return "application/vnd.apple.mpegurl"
	case strings.HasSuffix(lower, ".ts"):
		return "video/mp2t"
	case strings.HasSuffix(lower, ".m4s"):
		return "video/iso.segment"
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	case strings.HasSuffix(lower, ".pdf"):
		return "application/pdf"
	case strings.HasSuffix(lower, ".mp4"):
		return "video/mp4"
	case strings.HasSuffix(lower, ".m4a"):
		return "audio/mp4"
	case strings.HasSuffix(lower, ".mp3"):
		return "audio/mpeg"
	case strings.HasSuffix(lower, ".wav"):
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}

// AssetStatus is the readiness information other modules may read without
// touching media tables. Captions are not modelled yet (false).
type AssetStatus struct {
	State    string
	Captions bool
}

// Statuses resolves readiness for a set of tenant assets. Missing ids are
// simply absent from the result, so callers must treat absence as unavailable.
func (s *Service) Statuses(ctx context.Context, actorID, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]AssetStatus, error) {
	out := map[uuid.UUID]AssetStatus{}
	if len(ids) == 0 {
		return out, nil
	}
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		assets, err := s.repos.For(exec).Assets().ListByIDs(ctx, tenantID, ids)
		if err != nil {
			return err
		}
		for _, a := range assets {
			out[a.ID] = AssetStatus{State: string(a.State)}
		}
		return nil
	})
	return out, err
}

// EmbedAllowed reports whether a hostname is in the tenant embed allowlist.
func (s *Service) EmbedAllowed(ctx context.Context, actorID, tenantID uuid.UUID, host string) (bool, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false, nil
	}
	allowed := false
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		hosts, err := s.repos.For(exec).Embed().List(ctx, tenantID)
		if err != nil {
			return err
		}
		for _, h := range hosts {
			if h.Host == host {
				allowed = true
				break
			}
		}
		return nil
	})
	return allowed, err
}

// EmbedHosts lists the allowlist.
func (s *Service) EmbedHosts(ctx context.Context, actorID, tenantID uuid.UUID) ([]domain.EmbedHost, error) {
	var out []domain.EmbedHost
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		var err error
		out, err = s.repos.For(exec).Embed().List(ctx, tenantID)
		return err
	})
	return out, err
}

// AddEmbedHost adds one hostname to the allowlist.
func (s *Service) AddEmbedHost(ctx context.Context, actorID, tenantID uuid.UUID, role, raw string) ([]domain.EmbedHost, error) {
	if !CanManage(role) {
		return nil, apperror.New(apperror.CodeDenied, "changing the embed allowlist requires organization administration")
	}
	host, err := domain.NormalizeEmbedHost(raw)
	if err != nil {
		return nil, err
	}
	var out []domain.EmbedHost
	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if err := repos.Embed().Add(ctx, &domain.EmbedHost{TenantID: tenantID, Host: host, CreatedBy: actorID, CreatedAt: s.now()}); err != nil {
			return err
		}
		var err error
		out, err = repos.Embed().List(ctx, tenantID)
		return err
	})
	return out, err
}

// RemoveEmbedHost removes one hostname from the allowlist.
func (s *Service) RemoveEmbedHost(ctx context.Context, actorID, tenantID uuid.UUID, role, raw string) ([]domain.EmbedHost, error) {
	if !CanManage(role) {
		return nil, apperror.New(apperror.CodeDenied, "changing the embed allowlist requires organization administration")
	}
	host, err := domain.NormalizeEmbedHost(raw)
	if err != nil {
		return nil, err
	}
	var out []domain.EmbedHost
	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if err := repos.Embed().Remove(ctx, tenantID, host); err != nil {
			return err
		}
		var err error
		out, err = repos.Embed().List(ctx, tenantID)
		return err
	})
	return out, err
}

// EmbedToken authorizes playback for an allowlisted embedder origin.
func (s *Service) EmbedToken(ctx context.Context, actorID, tenantID uuid.UUID, assetID uuid.UUID, origin string) (Playback, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return Playback{}, apperror.New(apperror.CodeValidation, "a valid embedder origin is required")
	}
	host, err := domain.NormalizeEmbedHost(u.Hostname())
	if err != nil {
		return Playback{}, err
	}
	now := s.now()
	raw, hash, err := domain.NewScopedToken(tenantID)
	if err != nil {
		return Playback{}, err
	}
	var asset domain.Asset
	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		hosts, err := repos.Embed().List(ctx, tenantID)
		if err != nil {
			return err
		}
		allowed := false
		for _, h := range hosts {
			if h.Host == host {
				allowed = true
				break
			}
		}
		if !allowed {
			return apperror.New(apperror.CodeDenied, "origin is not on the embed allowlist")
		}
		a, err := repos.Assets().Get(ctx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.State != domain.StateReady {
			return apperror.New(apperror.CodeConflict, "asset is not ready for playback")
		}
		asset = *a
		return repos.Tokens().Create(ctx, &domain.PlaybackToken{
			ID: uuid.New(), TenantID: tenantID, AssetID: assetID, TokenHash: hash,
			Purpose: "embed", ExpiresAt: now.Add(domain.PlaybackTTL), CreatedBy: actorID, CreatedAt: now,
		})
	})
	if err != nil {
		return Playback{}, err
	}
	return Playback{
		Token: raw, ExpiresAt: now.Add(domain.PlaybackTTL), Asset: asset,
		URL: "/api/v1/media/playback/" + raw + "/" + defaultFile(asset),
	}, nil
}

// ProcessNext claims and processes one scan/transcode job. It is called by the
// worker loop; the API never runs it inline with a request.
func (s *Service) ProcessNext(ctx context.Context) (bool, error) {
	var job *domain.Job
	if err := s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		var err error
		job, err = s.repos.For(exec).Jobs().ClaimNext(ctx)
		return err
	}); err != nil {
		return false, err
	}
	if job == nil {
		return false, nil
	}
	err := s.tx.Do(ctx, db.Scope{TenantID: job.TenantID}, func(exec db.Executor) error {
		return s.process(ctx, s.repos.For(exec), job)
	})
	return true, err
}

func (s *Service) process(ctx context.Context, repos Repos, job *domain.Job) error {
	asset, err := repos.Assets().Get(ctx, job.TenantID, job.AssetID)
	if err != nil {
		return repos.Jobs().Fail(ctx, job.ID, "asset unavailable", s.now(), true)
	}
	switch job.Kind {
	case "scan":
		return s.runScan(ctx, repos, job, asset)
	case "transcode":
		return s.runTranscode(ctx, repos, job, asset)
	default:
		return repos.Jobs().Fail(ctx, job.ID, "unknown job kind", s.now(), true)
	}
}

func (s *Service) failJob(ctx context.Context, repos Repos, job *domain.Job, asset *domain.Asset, message string) error {
	terminal := job.Attempts >= 3
	if terminal {
		asset.State = domain.StateFailed
		asset.Error = message
		asset.UpdatedAt = s.now()
		if err := repos.Assets().Update(ctx, asset); err != nil {
			return err
		}
	}
	retryAt := s.now().Add(time.Duration(job.Attempts) * 30 * time.Second)
	return repos.Jobs().Fail(ctx, job.ID, message, retryAt, terminal)
}

func (s *Service) runScan(ctx context.Context, repos Repos, job *domain.Job, asset *domain.Asset) error {
	path, cleanup, err := s.storage.Materialize(ctx, originalKey(*asset))
	if err != nil {
		return s.failJob(ctx, repos, job, asset, "source file unavailable")
	}
	defer cleanup()
	scanErr := s.scanner.Scan(ctx, path, asset.Mime)
	if errors.Is(scanErr, ErrQuarantined) {
		asset.State = domain.StateQuarantined
		asset.Error = "scan rejected the file"
		asset.UpdatedAt = s.now()
		if err := repos.Assets().Update(ctx, asset); err != nil {
			return err
		}
		return repos.Jobs().Complete(ctx, job.ID)
	}
	if scanErr != nil {
		return s.failJob(ctx, repos, job, asset, "scan failed: "+scanErr.Error())
	}
	if err := asset.Transition(domain.StateProcessing); err != nil {
		return err
	}
	asset.UpdatedAt = s.now()
	if err := repos.Assets().Update(ctx, asset); err != nil {
		return err
	}
	if err := s.enqueueExec(ctx, repos, job.TenantID, job.AssetID, "transcode"); err != nil {
		return err
	}
	return repos.Jobs().Complete(ctx, job.ID)
}

// enqueueExec enqueues through an already-scoped repository set.
func (s *Service) enqueueExec(ctx context.Context, repos Repos, tenantID, assetID uuid.UUID, kind string) error {
	return repos.Jobs().Enqueue(ctx, &domain.Job{
		ID: uuid.New(), TenantID: tenantID, AssetID: assetID, Kind: kind,
		Status: "queued", RunAfter: s.now(),
	})
}

func (s *Service) runTranscode(ctx context.Context, repos Repos, job *domain.Job, asset *domain.Asset) error {
	path, cleanup, err := s.storage.Materialize(ctx, originalKey(*asset))
	if err != nil {
		return s.failJob(ctx, repos, job, asset, "source file unavailable")
	}
	defer cleanup()
	dir, dirCleanup, err := s.storage.WorkDir(ctx, asset.StorageKey)
	if err != nil {
		return s.failJob(ctx, repos, job, asset, "working directory unavailable")
	}
	defer dirCleanup()
	specs, err := s.transcoder.Process(ctx, path, dir, asset.Kind)
	if err != nil {
		return s.failJob(ctx, repos, job, asset, "transcode failed: "+err.Error())
	}
	if _, err := s.storage.Promote(ctx, dir, asset.StorageKey); err != nil {
		return s.failJob(ctx, repos, job, asset, "publishing variants failed")
	}
	for _, spec := range specs {
		variant := &domain.Variant{
			ID: uuid.New(), TenantID: job.TenantID, AssetID: asset.ID,
			Kind: spec.Kind, StorageKey: asset.StorageKey + "/" + spec.File,
			Width: spec.Width, Height: spec.Height, DurationSeconds: spec.DurationSeconds,
			CreatedAt: s.now(),
		}
		if err := repos.Variants().Insert(ctx, variant); err != nil {
			return err
		}
	}
	asset.State = domain.StateReady
	asset.Error = ""
	asset.ReadyAt = ptrTime(s.now())
	asset.UpdatedAt = s.now()
	if err := repos.Assets().Update(ctx, asset); err != nil {
		return err
	}
	return repos.Jobs().Complete(ctx, job.ID)
}

func ptrTime(t time.Time) *time.Time { return &t }

// errTooLarge is matched by the local storage adapter.
var errTooLarge = errors.New("object exceeds allowed size")

// ErrTooLarge is exported so storage adapters can signal the same condition.
var ErrTooLarge = errTooLarge
