package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	identityDomain "github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// --- fakes ------------------------------------------------------------------

type fakeTransactor struct{ calls int }

func (f *fakeTransactor) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	f.calls++
	return fn(nil)
}

type fakeUserRepo struct {
	byEmail      map[string]*identityDomain.User
	byID         map[uuid.UUID]*identityDomain.User
	create       func(*identityDomain.User) error
	update       func(*identityDomain.User) error
	lockID       func(uuid.UUID)
	lockEmail    func(string)
	lockIDErr    error
	lockEmailErr error
	findIDErr    error
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{
		byEmail: map[string]*identityDomain.User{},
		byID:    map[uuid.UUID]*identityDomain.User{},
	}
}

func (f *fakeUserRepo) put(u *identityDomain.User) {
	f.byEmail[u.Email] = u
	f.byID[u.ID] = u
}

func (f *fakeUserRepo) FindByID(_ context.Context, id uuid.UUID) (*identityDomain.User, error) {
	if f.findIDErr != nil {
		return nil, f.findIDErr
	}
	if u, ok := f.byID[id]; ok {
		return u, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "user not found")
}

func (f *fakeUserRepo) FindByEmail(_ context.Context, email string) (*identityDomain.User, error) {
	if u, ok := f.byEmail[email]; ok {
		return u, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "user not found")
}

func (f *fakeUserRepo) LockByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error) {
	if f.lockIDErr != nil {
		return nil, f.lockIDErr
	}
	if f.lockID != nil {
		f.lockID(id)
	}
	return f.FindByID(ctx, id)
}

func (f *fakeUserRepo) LockByEmail(ctx context.Context, email string) (*identityDomain.User, error) {
	if f.lockEmailErr != nil {
		return nil, f.lockEmailErr
	}
	if f.lockEmail != nil {
		f.lockEmail(email)
	}
	return f.FindByEmail(ctx, email)
}

func (f *fakeUserRepo) Create(_ context.Context, u *identityDomain.User) error {
	if f.create != nil {
		return f.create(u)
	}
	f.put(u)
	return nil
}

func (f *fakeUserRepo) SetPassword(_ context.Context, id uuid.UUID, hash string, at time.Time) error {
	u, ok := f.byID[id]
	if !ok {
		return apperror.New(apperror.CodeNotFound, "user not found")
	}
	if f.update != nil {
		return f.update(u)
	}
	u.PasswordHash = hash
	u.UpdatedAt = at
	return nil
}

func (f *fakeUserRepo) SetMFAEnabled(_ context.Context, id uuid.UUID, enabled bool, at time.Time) error {
	u, ok := f.byID[id]
	if !ok {
		return apperror.New(apperror.CodeNotFound, "user not found")
	}
	u.MFAEnabled = enabled
	u.UpdatedAt = at
	return nil
}

type fakeSessionRepo struct {
	revokeByUserErr error
	findTokenErr    error
	touchErr        error
	sessions        map[string]*identityDomain.Session
	byID            map[uuid.UUID]*identityDomain.Session
	revoked         []uuid.UUID
	workspace       func(id uuid.UUID, tenantID *uuid.UUID, branchID, mode string)
}

func newFakeSessionRepo() *fakeSessionRepo {
	return &fakeSessionRepo{
		sessions: map[string]*identityDomain.Session{},
		byID:     map[uuid.UUID]*identityDomain.Session{},
	}
}

func (f *fakeSessionRepo) Create(_ context.Context, s *identityDomain.Session) error {
	f.sessions[s.TokenHash] = s
	f.byID[s.ID] = s
	return nil
}

func (f *fakeSessionRepo) FindByID(_ context.Context, id uuid.UUID) (*identityDomain.Session, error) {
	if s, ok := f.byID[id]; ok {
		return s, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "session not found")
}

func (f *fakeSessionRepo) FindByTokenHash(_ context.Context, hash string) (*identityDomain.Session, error) {
	if f.findTokenErr != nil {
		return nil, f.findTokenErr
	}
	if s, ok := f.sessions[hash]; ok {
		return s, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "session not found")
}

func (f *fakeSessionRepo) ListByUser(_ context.Context, userID uuid.UUID) ([]*identityDomain.Session, error) {
	out := make([]*identityDomain.Session, 0, len(f.byID))
	for _, s := range f.byID {
		if s.UserID == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeSessionRepo) Revoke(_ context.Context, id uuid.UUID, at time.Time) error {
	f.revoked = append(f.revoked, id)
	if s, ok := f.byID[id]; ok {
		s.RevokedAt = &at
	}
	return nil
}

func (f *fakeSessionRepo) RevokeByUser(_ context.Context, userID uuid.UUID, at time.Time) error {
	if f.revokeByUserErr != nil {
		return f.revokeByUserErr
	}
	for _, s := range f.byID {
		if s.UserID == userID {
			s.RevokedAt = &at
		}
	}
	return nil
}

func (f *fakeSessionRepo) Touch(context.Context, uuid.UUID, time.Time) error { return f.touchErr }

func (f *fakeSessionRepo) UpdateWorkspace(_ context.Context, id uuid.UUID, tenantID *uuid.UUID, branchID, mode string) error {
	if f.workspace != nil {
		f.workspace(id, tenantID, branchID, mode)
	}
	if s, ok := f.byID[id]; ok {
		s.ActiveTenantID = tenantID
		s.ActiveBranchID = branchID
		s.Mode = mode
	}
	return nil
}

type fakeResetRepo struct {
	byHash  map[string]*identityDomain.PasswordReset
	used    []uuid.UUID
	claim   func(uuid.UUID, time.Time) (bool, error)
	lock    func(uuid.UUID) (*identityDomain.PasswordReset, error)
	findErr error
}

func newFakeResetRepo() *fakeResetRepo {
	return &fakeResetRepo{byHash: map[string]*identityDomain.PasswordReset{}}
}

func (f *fakeResetRepo) Create(_ context.Context, p *identityDomain.PasswordReset) error {
	f.byHash[p.TokenHash] = p
	return nil
}

func (f *fakeResetRepo) FindByTokenHash(_ context.Context, hash string) (*identityDomain.PasswordReset, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	if p, ok := f.byHash[hash]; ok {
		return p, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "reset not found")
}

func (f *fakeResetRepo) LockByID(_ context.Context, id uuid.UUID) (*identityDomain.PasswordReset, error) {
	if f.lock != nil {
		return f.lock(id)
	}
	for _, p := range f.byHash {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "reset not found")
}

func (f *fakeResetRepo) Claim(_ context.Context, id uuid.UUID, at time.Time) (bool, error) {
	if f.claim != nil {
		return f.claim(id, at)
	}
	for _, p := range f.byHash {
		if p.ID == id && p.IsUsable(at) {
			p.UsedAt = &at
			f.used = append(f.used, id)
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeResetRepo) InvalidateOutstanding(_ context.Context, userID uuid.UUID, at time.Time) error {
	for _, reset := range f.byHash {
		if reset.UserID == userID && reset.IsUsable(at) {
			reset.UsedAt = &at
		}
	}
	return nil
}

type fakePreferenceRepo struct {
	byUser map[uuid.UUID]*identityDomain.Preferences
}

func newFakePreferenceRepo() *fakePreferenceRepo {
	return &fakePreferenceRepo{byUser: map[uuid.UUID]*identityDomain.Preferences{}}
}

func (f *fakePreferenceRepo) Get(_ context.Context, userID uuid.UUID) (*identityDomain.Preferences, error) {
	if p, ok := f.byUser[userID]; ok {
		return p, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "preferences not set")
}

func (f *fakePreferenceRepo) Upsert(_ context.Context, p *identityDomain.Preferences) error {
	f.byUser[p.UserID] = p
	return nil
}

type fakeDeletionRepo struct {
	rows []*identityDomain.DeletionRequest
}

func (f *fakeDeletionRepo) Create(_ context.Context, r *identityDomain.DeletionRequest) error {
	for _, existing := range f.rows {
		if existing.UserID == r.UserID && (existing.Status == "pending_verification" || existing.Status == "scheduled") {
			return apperror.New(apperror.CodeConflict, "record already exists")
		}
	}
	f.rows = append(f.rows, r)
	return nil
}

func (f *fakeDeletionRepo) LatestByUser(_ context.Context, userID uuid.UUID) (*identityDomain.DeletionRequest, error) {
	for i := len(f.rows) - 1; i >= 0; i-- {
		if f.rows[i].UserID == userID {
			return f.rows[i], nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "no deletion request")
}

type fakeRepos struct {
	users    *fakeUserRepo
	session  *fakeSessionRepo
	reset    *fakeResetRepo
	prefs    *fakePreferenceRepo
	deletion *fakeDeletionRepo
}

func (f fakeRepos) Users() UserRepo                       { return f.users }
func (f fakeRepos) Sessions() SessionRepo                 { return f.session }
func (f fakeRepos) PasswordResets() PasswordResetRepo     { return f.reset }
func (f fakeRepos) Preferences() PreferenceRepo           { return f.prefs }
func (f fakeRepos) DeletionRequests() DeletionRequestRepo { return f.deletion }

type fakeFactory struct{ repos fakeRepos }

func (f fakeFactory) For(db.Executor) Repos { return f.repos }

type fakeTenantAccess struct {
	err   error
	calls int
}

func (f *fakeTenantAccess) ActorCanAccessTenant(context.Context, uuid.UUID, uuid.UUID) error {
	f.calls++
	return f.err
}

func (f *fakeTenantAccess) ActorCanAccessBranch(context.Context, uuid.UUID, uuid.UUID, string) error {
	return f.err
}

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

type harness struct {
	users    *fakeUserRepo
	sessions *fakeSessionRepo
	resets   *fakeResetRepo
	prefs    *fakePreferenceRepo
	deletion *fakeDeletionRepo
	tenants  *fakeTenantAccess
	tx       *fakeTransactor
	svc      *UserService
}

func newHarness() *harness {
	h := &harness{
		users:    newFakeUserRepo(),
		sessions: newFakeSessionRepo(),
		resets:   newFakeResetRepo(),
		prefs:    newFakePreferenceRepo(),
		deletion: &fakeDeletionRepo{},
		tenants:  &fakeTenantAccess{},
		tx:       &fakeTransactor{},
	}
	repos := fakeRepos{users: h.users, session: h.sessions, reset: h.resets, prefs: h.prefs, deletion: h.deletion}
	h.svc = NewUserService(fakeFactory{repos: repos}, h.tx, h.tenants,
		fixedClock{at: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)})
	return h
}

func (h *harness) registeredUser(t *testing.T, email, password string) *identityDomain.User {
	t.Helper()
	out, err := h.svc.Register(context.Background(), RegisterInput{
		Email: email, DisplayName: "Ada Lovelace", Password: password,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	return out.User
}

// --- Register ---------------------------------------------------------------

func TestRegisterCreatesNormalizedUser(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "  Owner@Example.COM ", "correct1horse")
	if u.Email != "owner@example.com" {
		t.Fatalf("email = %q, want normalized lowercase", u.Email)
	}
	if u.PasswordHash == "" || u.PasswordHash == "correct1horse" {
		t.Fatal("password was not hashed")
	}
	if u.EmailVerified {
		t.Fatal("new account must not be email-verified without provider evidence")
	}
}

func TestRegisterRejectsInvalidInputBeforeTransaction(t *testing.T) {
	h := newHarness()
	cases := []RegisterInput{
		{Email: "not-an-email", DisplayName: "A", Password: "correct1horse"},
		{Email: "a@example.com", DisplayName: "", Password: "correct1horse"},
		{Email: "a@example.com", DisplayName: "A", Password: "short"},
	}
	for _, in := range cases {
		if _, err := h.svc.Register(context.Background(), in); err == nil {
			t.Fatalf("Register(%+v) accepted invalid input", in)
		}
	}
	if h.tx.calls != 0 {
		t.Fatalf("Register opened %d transactions for invalid input, want 0", h.tx.calls)
	}
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	_, err := h.svc.Register(context.Background(), RegisterInput{
		Email: "owner@example.com", DisplayName: "Other", Password: "correct1horse",
	})
	if err == nil {
		t.Fatal("Register accepted a duplicate email")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeConflict {
		t.Fatalf("Register error = %v, want conflict", err)
	}
}

// --- SignIn / ResolveSession ------------------------------------------------

func TestSignInIssuesUsableSession(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	out, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if out.Token == "" {
		t.Fatal("SignIn returned an empty token")
	}
	if _, ok := h.sessions.sessions[identityDomain.HashToken(out.Token)]; !ok {
		t.Fatal("session was not stored under the token hash")
	}
	actor, err := h.svc.ResolveSession(context.Background(), out.Token)
	if err != nil {
		t.Fatalf("ResolveSession: %v", err)
	}
	if actor.Email != "owner@example.com" || actor.SessionID != out.User.ID && actor.SessionID == uuid.Nil {
		t.Fatalf("resolved actor = %+v", actor)
	}
	if actor.EmailVerified {
		t.Fatal("new account unexpectedly has a verified email")
	}
	h.users.byID[out.User.ID].EmailVerified = true
	actor, err = h.svc.ResolveSession(context.Background(), out.Token)
	if err != nil || !actor.EmailVerified {
		t.Fatalf("verified account state not reflected in actor: %+v, %v", actor, err)
	}
}

func TestSignInRejectsWrongPassword(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	if _, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "wrong1horse"}); err == nil {
		t.Fatal("SignIn accepted the wrong password")
	}
	if len(h.sessions.sessions) != 0 {
		t.Fatal("SignIn created a session for invalid credentials")
	}
}

func TestMFAEnabledAccountRejectsPasswordOnlySessions(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	in := SignInInput{Email: "owner@example.com", Password: "correct1horse"}
	h.registeredUser(t, in.Email, in.Password)
	previous, err := h.svc.SignIn(ctx, in)
	if err != nil {
		t.Fatalf("create existing session: %v", err)
	}
	h.users.byEmail[in.Email].MFAEnabled = true
	newSession, err := h.svc.SignIn(ctx, in)
	if err == nil || newSession != nil || len(h.sessions.sessions) != 1 {
		t.Fatal("SignIn issued a password-only session for an MFA-enabled account")
	}
	if _, err := h.svc.ResolveSession(ctx, previous.Token); err == nil {
		t.Fatal("ResolveSession authorized an existing password-only session for an MFA-enabled account")
	}
}

func TestSignInDoesNotRevealUnknownAccount(t *testing.T) {
	h := newHarness()
	_, knownErr := h.svc.SignIn(context.Background(), SignInInput{Email: "nobody@example.com", Password: "correct1horse"})
	h.registeredUser(t, "owner@example.com", "correct1horse")
	_, wrongErr := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "wrong1horse"})
	if knownErr == nil || wrongErr == nil {
		t.Fatal("expected both invalid-credential paths to fail")
	}
	if knownErr.Error() != wrongErr.Error() {
		t.Fatalf("credential errors differ (%q vs %q), enabling account enumeration", knownErr, wrongErr)
	}
}

func TestResolveSessionRejectsUnknownAndRevoked(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	out, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if _, err := h.svc.ResolveSession(context.Background(), "unknown-token"); err == nil {
		t.Fatal("ResolveSession accepted an unknown token")
	}
	if err := h.svc.SignOut(context.Background(), authn.Actor{UserID: out.User.ID, SessionID: h.sessions.sessions[identityDomain.HashToken(out.Token)].ID}); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	if _, err := h.svc.ResolveSession(context.Background(), out.Token); err == nil {
		t.Fatal("ResolveSession accepted a revoked session")
	}
}

func TestResolveSessionPropagatesOperationalErrors(t *testing.T) {
	for _, stage := range []string{"session lookup", "user lookup", "touch"} {
		t.Run(stage, func(t *testing.T) {
			h := newHarness()
			h.registeredUser(t, "owner@example.com", "correct1horse")
			out, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
			if err != nil {
				t.Fatal(err)
			}
			failure := apperror.New(apperror.CodeInternal, "database operation failed")
			switch stage {
			case "session lookup":
				h.sessions.findTokenErr = failure
			case "user lookup":
				h.users.findIDErr = failure
			case "touch":
				h.sessions.touchErr = failure
			}
			actor, err := h.svc.ResolveSession(context.Background(), out.Token)
			if !errors.Is(err, failure) || actor.UserID != uuid.Nil {
				t.Fatalf("actor=%+v error=%v", actor, err)
			}
		})
	}
}

func TestResolveSessionRejectsExpired(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	out, _ := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
	session := h.sessions.sessions[identityDomain.HashToken(out.Token)]
	session.ExpiresAt = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := h.svc.ResolveSession(context.Background(), out.Token); err == nil {
		t.Fatal("ResolveSession accepted an expired session")
	}
}

// --- SetWorkspace -----------------------------------------------------------

func TestSetWorkspaceChecksTenantAccess(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	session := &identityDomain.Session{ID: uuid.New(), UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour)}
	h.sessions.byID[session.ID] = session
	actor := authn.Actor{UserID: u.ID, Email: u.Email, SessionID: session.ID}

	tenantID := uuid.New()
	if err := h.svc.SetWorkspace(context.Background(), actor, &tenantID, "all", identityDomain.ModeManage); err != nil {
		t.Fatalf("SetWorkspace: %v", err)
	}
	if h.tenants.calls != 1 {
		t.Fatalf("tenant access checked %d times, want 1", h.tenants.calls)
	}

	h.tenants.err = apperror.New(apperror.CodeDenied, "not a member")
	if err := h.svc.SetWorkspace(context.Background(), actor, &tenantID, "all", identityDomain.ModeManage); err == nil {
		t.Fatal("SetWorkspace accepted a tenant the actor cannot access")
	}
}

func TestSetWorkspaceRejectsUnknownMode(t *testing.T) {
	h := newHarness()
	actor := authn.Actor{UserID: uuid.New(), SessionID: uuid.New()}
	if err := h.svc.SetWorkspace(context.Background(), actor, nil, "all", "admin"); err == nil {
		t.Fatal("SetWorkspace accepted an unknown mode")
	}
}

func TestSetWorkspaceRequiresSession(t *testing.T) {
	h := newHarness()
	if err := h.svc.SetWorkspace(context.Background(), authn.Actor{UserID: uuid.New()}, nil, "all", identityDomain.ModeLearn); err == nil {
		t.Fatal("SetWorkspace accepted an actor without a session")
	}
}

// --- Password reset ---------------------------------------------------------

func TestRequestPasswordResetIsGenericForUnknownEmail(t *testing.T) {
	h := newHarness()
	out, err := h.svc.RequestPasswordReset(context.Background(), "nobody@example.com", true)
	if err != nil {
		t.Fatalf("RequestPasswordReset: %v", err)
	}
	if out.DevToken != "" {
		t.Fatal("reset token was issued for an unknown email")
	}
}

func TestRequestPasswordResetFailsClosedWithoutDelivery(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	out, err := h.svc.RequestPasswordReset(context.Background(), "owner@example.com", false)
	if err == nil || out != nil || len(h.resets.byHash) != 0 {
		t.Fatalf("unavailable delivery: output=%v error=%v stored=%d", out, err, len(h.resets.byHash))
	}
}

func TestCompletePasswordResetRotatesAndRevokes(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	signIn, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	reset, err := h.svc.RequestPasswordReset(context.Background(), "owner@example.com", true)
	if err != nil || reset.DevToken == "" {
		t.Fatalf("RequestPasswordReset: %v", err)
	}
	second, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
	if err != nil || second.DevToken == "" {
		t.Fatalf("second reset issuance: %v", err)
	}
	if err := h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: reset.DevToken, Password: "newpass1word", Confirm: "newpass1word",
	}); err != nil {
		t.Fatalf("CompletePasswordReset: %v", err)
	}
	pr := h.resets.byHash[identityDomain.HashToken(reset.DevToken)]
	if pr == nil || pr.UsedAt == nil {
		t.Fatal("reset token was not marked used")
	}
	if err := h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: second.DevToken, Password: "other1password", Confirm: "other1password",
	}); err == nil {
		t.Fatal("an outstanding reset token remained usable after password rotation")
	}
	if revoked := h.sessions.sessions[identityDomain.HashToken(signIn.Token)].RevokedAt; revoked == nil {
		t.Fatal("existing session was not revoked after password reset")
	}
	if _, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"}); err == nil {
		t.Fatal("old password still works after reset")
	}
	newSession, err := h.svc.SignIn(context.Background(), SignInInput{Email: u.Email, Password: "newpass1word"})
	if err != nil || newSession == nil || newSession.Token == "" {
		t.Fatalf("new password sign-in: %v", err)
	}
}

func TestCompletePasswordResetClaimFailureHasNoSideEffects(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "already claimed"},
		{name: "repository error", err: errors.New("claim failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness()
			u := h.registeredUser(t, "owner@example.com", "correct1horse")
			reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
			if err != nil {
				t.Fatal(err)
			}
			oldHash := u.PasswordHash
			updates := 0
			h.users.update = func(*identityDomain.User) error { updates++; return nil }
			h.resets.claim = func(uuid.UUID, time.Time) (bool, error) { return false, tc.err }
			err = h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
				Token: reset.DevToken, Password: "another1password", Confirm: "another1password",
			})
			if tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatalf("error = %v, want claim error", err)
			}
			if tc.err == nil {
				appErr, ok := apperror.As(err)
				if !ok || appErr.Code != apperror.CodeInvalidRecoveryToken {
					t.Fatalf("error = %v, want validation error", err)
				}
			}
			if updates != 0 || u.PasswordHash != oldHash {
				t.Fatal("password changed after failed claim")
			}
		})
	}
}

type resetRollbackTransactor struct {
	user  *identityDomain.User
	reset *identityDomain.PasswordReset
}

func (tx resetRollbackTransactor) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	userBefore, resetBefore := *tx.user, *tx.reset
	if err := fn(nil); err != nil {
		*tx.user, *tx.reset = userBefore, resetBefore
		return err
	}
	return nil
}

func TestCompletePasswordResetRollsBackClaimOnFailure(t *testing.T) {
	for _, stage := range []string{"password update", "session revocation"} {
		t.Run(stage, func(t *testing.T) {
			h := newHarness()
			u := h.registeredUser(t, "owner@example.com", "correct1horse")
			reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
			if err != nil {
				t.Fatal(err)
			}
			pr := h.resets.byHash[identityDomain.HashToken(reset.DevToken)]
			oldHash := u.PasswordHash
			failure := errors.New("injected failure")
			if stage == "password update" {
				h.users.update = func(*identityDomain.User) error { return failure }
			} else {
				h.sessions.revokeByUserErr = failure
			}
			h.svc.tx = resetRollbackTransactor{user: u, reset: pr}
			err = h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
				Token: reset.DevToken, Password: "another1password", Confirm: "another1password",
			})
			if !errors.Is(err, failure) {
				t.Fatalf("error = %v, want injected failure", err)
			}
			if pr.UsedAt != nil || u.PasswordHash != oldHash {
				t.Fatal("claim or password persisted after transaction failure")
			}
		})
	}
}

func TestAuthenticationLookupErrors(t *testing.T) {
	failure := apperror.New(apperror.CodeInternal, "database operation failed")
	t.Run("sign-in lock", func(t *testing.T) {
		h := newHarness()
		h.users.lockEmailErr = failure
		_, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
		if !errors.Is(err, failure) || len(h.sessions.byID) != 0 {
			t.Fatalf("error=%v sessions=%d", err, len(h.sessions.byID))
		}
	})
	t.Run("reset request lock", func(t *testing.T) {
		h := newHarness()
		h.users.lockEmailErr = failure
		out, err := h.svc.RequestPasswordReset(context.Background(), "owner@example.com", true)
		if !errors.Is(err, failure) || out != nil || len(h.resets.byHash) != 0 {
			t.Fatalf("error=%v output=%v", err, out)
		}
	})
	for _, stage := range []string{"token lookup", "user lock"} {
		t.Run("reset completion "+stage, func(t *testing.T) {
			h := newHarness()
			u := h.registeredUser(t, "owner@example.com", "correct1horse")
			reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
			if err != nil {
				t.Fatal(err)
			}
			pr := h.resets.byHash[identityDomain.HashToken(reset.DevToken)]
			oldHash := u.PasswordHash
			if stage == "token lookup" {
				h.resets.findErr = failure
			} else {
				h.users.lockIDErr = failure
			}
			err = h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{Token: reset.DevToken, Password: "another1password", Confirm: "another1password"})
			if !errors.Is(err, failure) || pr.UsedAt != nil || u.PasswordHash != oldHash {
				t.Fatalf("error=%v used=%v", err, pr.UsedAt)
			}
		})
	}
}

func TestResetMissingUserIsGeneric(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
	if err != nil {
		t.Fatal(err)
	}
	delete(h.users.byID, u.ID)
	err = h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{Token: reset.DevToken, Password: "another1password", Confirm: "another1password"})
	appErr, ok := apperror.As(err)
	if !ok || appErr.Code != apperror.CodeInvalidRecoveryToken || h.resets.byHash[identityDomain.HashToken(reset.DevToken)].UsedAt != nil {
		t.Fatalf("missing user: %v", err)
	}
}

func TestResetRequestSamplesClockAfterLock(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	issuedAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	h.users.lockEmail = func(string) { h.svc.clock = fixedClock{at: issuedAt} }
	out, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
	if err != nil {
		t.Fatal(err)
	}
	pr := h.resets.byHash[identityDomain.HashToken(out.DevToken)]
	if pr == nil || !pr.CreatedAt.Equal(issuedAt) || !pr.ExpiresAt.Equal(issuedAt.Add(PasswordResetTTL)) {
		t.Fatalf("reset issuance time: %+v", pr)
	}
}

func TestResetChecksExpiryAfterUserLock(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
	if err != nil {
		t.Fatal(err)
	}
	pr := h.resets.byHash[identityDomain.HashToken(reset.DevToken)]
	oldHash := u.PasswordHash
	h.users.lockID = func(uuid.UUID) { h.svc.clock = fixedClock{at: pr.ExpiresAt} }
	err = h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: reset.DevToken, Password: "another1password", Confirm: "another1password",
	})
	appErr, ok := apperror.As(err)
	if !ok || appErr.Code != apperror.CodeInvalidRecoveryToken || pr.UsedAt != nil || u.PasswordHash != oldHash {
		t.Fatalf("expired reset: error=%v used=%v password changed=%v", err, pr.UsedAt, u.PasswordHash != oldHash)
	}
}

func TestResetChecksExpiryAfterTokenLock(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
	if err != nil {
		t.Fatal(err)
	}
	pr := h.resets.byHash[identityDomain.HashToken(reset.DevToken)]
	oldHash := u.PasswordHash
	h.resets.lock = func(id uuid.UUID) (*identityDomain.PasswordReset, error) {
		if id != pr.ID {
			t.Fatal("wrong token locked")
		}
		h.svc.clock = fixedClock{at: pr.ExpiresAt}
		return pr, nil
	}
	err = h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: reset.DevToken, Password: "another1password", Confirm: "another1password",
	})
	appErr, ok := apperror.As(err)
	if !ok || appErr.Code != apperror.CodeInvalidRecoveryToken || pr.UsedAt != nil || u.PasswordHash != oldHash {
		t.Fatalf("expired reset: error=%v used=%v password changed=%v", err, pr.UsedAt, u.PasswordHash != oldHash)
	}
}

func TestSecurityOperationsLockUserBeforeChanges(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	locked := false
	h.users.lockEmail = func(string) { locked = true }
	if _, err := h.svc.SignIn(context.Background(), SignInInput{Email: u.Email, Password: "correct1horse"}); err != nil || !locked {
		t.Fatalf("sign-in: error=%v locked=%v", err, locked)
	}
	locked = false
	h.users.lockID = func(uuid.UUID) { locked = true }
	if err := h.svc.SetMFAEnabled(context.Background(), authn.Actor{UserID: u.ID}, true); err != nil || !locked {
		t.Fatalf("MFA: error=%v locked=%v", err, locked)
	}
}

func TestSecurityOperationsRecheckStateAfterLock(t *testing.T) {
	t.Run("sign-in observes password reset", func(t *testing.T) {
		h := newHarness()
		u := h.registeredUser(t, "owner@example.com", "correct1horse")
		newHash, err := identityDomain.HashPassword("another1password")
		if err != nil {
			t.Fatal(err)
		}
		h.users.lockEmail = func(string) { u.PasswordHash = newHash }
		if _, err := h.svc.SignIn(context.Background(), SignInInput{Email: u.Email, Password: "correct1horse"}); err == nil {
			t.Fatal("old password accepted after reset")
		}
		if len(h.sessions.byID) != 0 {
			t.Fatal("session created from old credentials")
		}
	})
	t.Run("reset observes MFA enrollment", func(t *testing.T) {
		h := newHarness()
		u := h.registeredUser(t, "owner@example.com", "correct1horse")
		reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
		if err != nil {
			t.Fatal(err)
		}
		oldHash := u.PasswordHash
		h.users.lockID = func(uuid.UUID) { u.MFAEnabled = true }
		err = h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{Token: reset.DevToken, Password: "another1password", Confirm: "another1password"})
		appErr, ok := apperror.As(err)
		if !ok || appErr.Code != apperror.CodeDenied || u.PasswordHash != oldHash || h.resets.byHash[identityDomain.HashToken(reset.DevToken)].UsedAt != nil {
			t.Fatalf("reset after MFA enrollment: %v", err)
		}
	})
}

func TestResetDoesNotOverwriteProfile(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	reset, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
	if err != nil {
		t.Fatal(err)
	}
	h.resets.claim = func(id uuid.UUID, at time.Time) (bool, error) {
		u.DisplayName = "Updated profile"
		return true, nil
	}
	if err := h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: reset.DevToken, Password: "another1password", Confirm: "another1password",
	}); err != nil {
		t.Fatal(err)
	}
	if u.DisplayName != "Updated profile" {
		t.Fatalf("profile overwritten: %q", u.DisplayName)
	}
}

func TestCompletePasswordResetRejectsReuseAndMismatch(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	reset, _ := h.svc.RequestPasswordReset(context.Background(), "owner@example.com", true)
	if err := h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: reset.DevToken, Password: "newpass1word", Confirm: "different1word",
	}); err == nil {
		t.Fatal("CompletePasswordReset accepted a mismatched confirmation")
	}
	if err := h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: "unknown", Password: "newpass1word", Confirm: "newpass1word",
	}); err == nil {
		t.Fatal("CompletePasswordReset accepted an unknown token")
	}
	if err := h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: reset.DevToken, Password: "newpass1word", Confirm: "newpass1word",
	}); err != nil {
		t.Fatalf("CompletePasswordReset: %v", err)
	}
	if err := h.svc.CompletePasswordReset(context.Background(), CompletePasswordResetInput{
		Token: reset.DevToken, Password: "otherpass1word", Confirm: "otherpass1word",
	}); err == nil {
		t.Fatal("CompletePasswordReset accepted a token twice")
	}
}

// --- WP16 audit regressions -------------------------------------------------

func TestSignInUnknownAccountPaysPasswordCompareCost(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	h.registeredUser(t, "owner@example.com", "correct1horse")

	// A wrong password for a known account always pays the bcrypt cost. An
	// unknown account must not answer in microseconds, otherwise response time
	// reveals which emails are registered.
	start := time.Now()
	_, _ = h.svc.SignIn(ctx, SignInInput{Email: "nobody@example.com", Password: "wrong1horse"})
	elapsed := time.Since(start)
	if elapsed < 5*time.Millisecond {
		t.Fatalf("unknown-account sign-in returned in %v; bcrypt work was skipped", elapsed)
	}
}

func TestPasswordResetRefusesMFAAccount(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	in := SignInInput{Email: "owner@example.com", Password: "correct1horse"}
	u := h.registeredUser(t, in.Email, in.Password)
	out, err := h.svc.SignIn(ctx, in)
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	// A token requested just before enrolment must not become a way around the
	// MFA gate afterwards.
	reset, err := h.svc.RequestPasswordReset(ctx, in.Email, true)
	if err != nil || reset.DevToken == "" {
		t.Fatalf("RequestPasswordReset: %v token=%q", err, reset.DevToken)
	}
	hashBefore := u.PasswordHash
	session := h.sessions.sessions[identityDomain.HashToken(out.Token)]
	u.MFAEnabled = true

	again, err := h.svc.RequestPasswordReset(ctx, in.Email, true)
	if err != nil {
		t.Fatalf("RequestPasswordReset (MFA): %v", err)
	}
	if again.DevToken != "" || len(h.resets.byHash) != 1 {
		t.Fatal("reset token issued for an MFA-enabled account")
	}

	err = h.svc.CompletePasswordReset(ctx, CompletePasswordResetInput{
		Token: reset.DevToken, Password: "brandnew1pass", Confirm: "brandnew1pass",
	})
	if err == nil {
		t.Fatal("CompletePasswordReset succeeded for an MFA-enabled account")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied {
		t.Fatalf("CompletePasswordReset error = %v, want denied", err)
	}
	if u.PasswordHash != hashBefore {
		t.Fatal("password rotated despite the refused reset")
	}
	if session.RevokedAt != nil {
		t.Fatal("refused reset still revoked the existing session")
	}
}

func TestSetMFAEnabledRevokesExistingSessions(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	in := SignInInput{Email: "owner@example.com", Password: "correct1horse"}
	u := h.registeredUser(t, in.Email, in.Password)
	out, err := h.svc.SignIn(ctx, in)
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	actor := authn.Actor{UserID: u.ID, Email: u.Email}
	if err := h.svc.SetMFAEnabled(ctx, actor, true); err != nil {
		t.Fatalf("SetMFAEnabled(enable): %v", err)
	}
	if !u.MFAEnabled {
		t.Fatal("MFA flag was not persisted")
	}
	session := h.sessions.sessions[identityDomain.HashToken(out.Token)]
	if session.RevokedAt == nil {
		t.Fatal("pre-enrolment session was not revoked on enable")
	}
	if err := h.svc.SetMFAEnabled(ctx, actor, false); err != nil {
		t.Fatalf("SetMFAEnabled(disable): %v", err)
	}
	if _, err := h.svc.ResolveSession(ctx, out.Token); err == nil {
		t.Fatal("revoked session came back after MFA was disabled")
	}
}

func TestSetMFAEnabledRequiresActor(t *testing.T) {
	h := newHarness()
	if err := h.svc.SetMFAEnabled(context.Background(), authn.Actor{}, true); err == nil {
		t.Fatal("SetMFAEnabled accepted an anonymous actor")
	}
}

func TestResolveSessionRejectsSoftDeletedUser(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	in := SignInInput{Email: "owner@example.com", Password: "correct1horse"}
	u := h.registeredUser(t, in.Email, in.Password)
	out, err := h.svc.SignIn(ctx, in)
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	deletedAt := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	u.DeletedAt = &deletedAt
	if _, err := h.svc.ResolveSession(ctx, out.Token); err == nil {
		t.Fatal("soft-deleted user's session is still authorized")
	}
}
