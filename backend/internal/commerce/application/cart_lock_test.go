package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type cartEditRepos struct {
	Repos
	cart *lockingCartRepo
}

func (r cartEditRepos) For(db.Executor) Repos { return r }
func (r cartEditRepos) Carts() CartRepo       { return r.cart }
func (r cartEditRepos) Products() ProductRepo { return cartEditCatalog{} }

type cartEditCatalog struct{ ProductRepo }

func (cartEditCatalog) FindByID(_ context.Context, _, id uuid.UUID) (*domain.Product, error) {
	return &domain.Product{ID: id, Status: domain.ProductActive}, nil
}

func (cartEditCatalog) ActivePrice(context.Context, uuid.UUID, uuid.UUID) (*domain.Price, error) {
	return &domain.Price{AmountMinor: 500, Currency: "IDR"}, nil
}

type lockingCartRepo struct {
	CartRepo
	t            *testing.T
	cart         *domain.Cart
	lockErr      error
	locked       bool
	lockedCartID uuid.UUID
	write        string
}

func (r *lockingCartRepo) OpenCartForUpdate(_ context.Context, tenantID, userID uuid.UUID) (*domain.Cart, error) {
	r.t.Helper()
	if r.locked || tenantID != r.cart.TenantID || userID != r.cart.UserID {
		r.t.Fatalf("unexpected cart lock for tenant %s and buyer %s", tenantID, userID)
	}
	if r.lockErr != nil {
		return nil, r.lockErr
	}
	r.locked = true
	if r.cart.Status != domain.CartOpen {
		return nil, nil
	}
	r.lockedCartID = r.cart.ID
	return r.cart, nil
}

func (r *lockingCartRepo) OpenCart(context.Context, uuid.UUID, uuid.UUID) (*domain.Cart, error) {
	r.t.Helper()
	if r.write == "" {
		r.t.Fatal("unlocked cart read used to choose a write target")
	}
	return r.cart, nil
}

func (r *lockingCartRepo) Insert(_ context.Context, c *domain.Cart) error {
	r.t.Helper()
	if !r.locked || r.lockedCartID != uuid.Nil || c.TenantID != r.cart.TenantID || c.UserID != r.cart.UserID || c.Status != domain.CartOpen || c.ID == r.cart.ID {
		r.t.Fatalf("unexpected replacement cart: %+v", c)
	}
	r.cart = c
	r.lockedCartID = c.ID
	return nil
}

func (r *lockingCartRepo) Items(context.Context, uuid.UUID, uuid.UUID) ([]domain.CartItem, error) {
	return nil, nil
}

func (r *lockingCartRepo) Item(_ context.Context, tenantID, cartID, id uuid.UUID) (*domain.CartItem, error) {
	r.checkTarget(tenantID, cartID)
	return &domain.CartItem{ID: id}, nil
}

func (r *lockingCartRepo) UpsertItem(_ context.Context, tenantID uuid.UUID, item *domain.CartItem) error {
	r.checkTarget(tenantID, item.CartID)
	r.write = "add"
	return nil
}

func (r *lockingCartRepo) UpdateQuantity(_ context.Context, tenantID, cartID, _ uuid.UUID, _ int, _ time.Time) error {
	r.checkTarget(tenantID, cartID)
	r.write = "update"
	return nil
}

func (r *lockingCartRepo) DeleteItem(_ context.Context, tenantID, cartID, _ uuid.UUID) error {
	r.checkTarget(tenantID, cartID)
	r.write = "remove"
	return nil
}

func (r *lockingCartRepo) checkTarget(tenantID, cartID uuid.UUID) {
	r.t.Helper()
	if !r.locked || tenantID != r.cart.TenantID || cartID != r.lockedCartID || r.cart.Status != domain.CartOpen || r.write != "" {
		r.t.Fatalf("write did not target the locked open cart: tenant=%s cart=%s", tenantID, cartID)
	}
}

func TestCartEditsUseCheckoutLock(t *testing.T) {
	actions := []struct {
		name string
		edit func(*Service, authn.Actor, WorkspaceAccess, uuid.UUID) (CartView, error)
	}{
		{"add", func(s *Service, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (CartView, error) {
			return s.AddCartItem(context.Background(), actor, access, id, 1)
		}},
		{"update", func(s *Service, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (CartView, error) {
			return s.UpdateCartItem(context.Background(), actor, access, id, 2)
		}},
		{"remove", func(s *Service, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (CartView, error) {
			return s.RemoveCartItem(context.Background(), actor, access, id)
		}},
	}
	lockFailure := errors.New("cart lock interrupted")
	for _, action := range actions {
		for _, scenario := range []struct {
			name    string
			status  string
			lockErr error
		}{
			{"open", domain.CartOpen, nil},
			{"converted", domain.CartConverted, nil},
			{"lock error", domain.CartOpen, lockFailure},
		} {
			t.Run(action.name+"/"+scenario.name, func(t *testing.T) {
				actor := authn.Actor{UserID: uuid.New()}
				access := WorkspaceAccess{TenantID: uuid.New()}
				originalID := uuid.New()
				repo := &lockingCartRepo{t: t, lockErr: scenario.lockErr, cart: &domain.Cart{
					ID: originalID, TenantID: access.TenantID, UserID: actor.UserID, Status: scenario.status,
				}}
				svc := NewService(cartEditRepos{cart: repo}, &boundaryTx{}, nil, boundaryGate{}, nil, nil, nil)
				view, err := action.edit(svc, actor, access, uuid.New())
				switch {
				case scenario.lockErr != nil:
					if !errors.Is(err, lockFailure) || repo.write != "" {
						t.Fatalf("lock failure should stop writes: err=%v write=%q", err, repo.write)
					}
				case scenario.status == domain.CartConverted && action.name != "add":
					typed, ok := apperror.As(err)
					if !ok || typed.Code != apperror.CodeNotFound || repo.write != "" {
						t.Fatalf("converted cart should not be edited: err=%v write=%q", err, repo.write)
					}
				default:
					if err != nil || repo.write != action.name || view.Cart == nil || view.Cart.ID != repo.cart.ID {
						t.Fatalf("expected confirmed cart edit, got %+v err=%v write=%q", view, err, repo.write)
					}
					if (view.Cart.ID == originalID) != (scenario.status == domain.CartOpen) {
						t.Fatal("add should create a new cart only when no open cart was found")
					}
				}
			})
		}
	}
}
