package application

import (
	"context"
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
	byEmail map[string]*identityDomain.User
	byID    map[uuid.UUID]*identityDomain.User
	create  func(*identityDomain.User) error
	update  func(*identityDomain.User) error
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

func (f *fakeUserRepo) Create(_ context.Context, u *identityDomain.User) error {
	if f.create != nil {
		return f.create(u)
	}
	f.put(u)
	return nil
}

func (f *fakeUserRepo) Update(_ context.Context, u *identityDomain.User) error {
	if f.update != nil {
		return f.update(u)
	}
	f.put(u)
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
	sessions  map[string]*identityDomain.Session
	byID      map[uuid.UUID]*identityDomain.Session
	revoked   []uuid.UUID
	workspace func(id uuid.UUID, tenantID *uuid.UUID, branchID, mode string)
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
	for _, s := range f.byID {
		if s.UserID == userID {
			s.RevokedAt = &at
		}
	}
	return nil
}

func (f *fakeSessionRepo) Touch(context.Context, uuid.UUID, time.Time) error { return nil }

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
	byHash map[string]*identityDomain.PasswordReset
	used   []uuid.UUID
}

func newFakeResetRepo() *fakeResetRepo {
	return &fakeResetRepo{byHash: map[string]*identityDomain.PasswordReset{}}
}

func (f *fakeResetRepo) Create(_ context.Context, p *identityDomain.PasswordReset) error {
	f.byHash[p.TokenHash] = p
	return nil
}

func (f *fakeResetRepo) FindByTokenHash(_ context.Context, hash string) (*identityDomain.PasswordReset, error) {
	if p, ok := f.byHash[hash]; ok {
		return p, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "reset not found")
}

func (f *fakeResetRepo) MarkUsed(_ context.Context, id uuid.UUID, at time.Time) error {
	f.used = append(f.used, id)
	for _, p := range f.byHash {
		if p.ID == id {
			p.UsedAt = &at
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

func TestRequestPasswordResetDoesNotExposeTokenInProductionMode(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	out, err := h.svc.RequestPasswordReset(context.Background(), "owner@example.com", false)
	if err != nil {
		t.Fatalf("RequestPasswordReset: %v", err)
	}
	if out.DevToken != "" {
		t.Fatal("dev token leaked when exposeDevToken is false")
	}
	if len(h.resets.byHash) != 1 {
		t.Fatalf("stored reset tokens = %d, want 1", len(h.resets.byHash))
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
		t.Fatalf("RequestPasswordReset: %v token=%q", err, reset.DevToken)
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
	if revoked := h.sessions.sessions[identityDomain.HashToken(signIn.Token)].RevokedAt; revoked == nil {
		t.Fatal("existing session was not revoked after password reset")
	}
	if _, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"}); err == nil {
		t.Fatal("old password still works after reset")
	}
	_ = u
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
