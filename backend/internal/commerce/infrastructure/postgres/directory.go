package postgres

import (
	"context"

	"github.com/google/uuid"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Directory resolves the public identity of a storefront tenant by slug. It
// calls a narrow SECURITY DEFINER projection (`public_tenant_by_slug`) because
// `tenants` is protected by RLS and an anonymous buyer has no membership. The
// projection returns only id, slug and name for a live tenant.
type Directory struct{ pool *db.Pool }

// NewDirectory builds the public storefront directory over the shared pool.
func NewDirectory(pool *db.Pool) *Directory { return &Directory{pool: pool} }

// TenantBySlug implements commerce application.StorefrontDirectory.
func (d *Directory) TenantBySlug(ctx context.Context, slug string) (commerceApp.StorefrontTenant, error) {
	var (
		id        uuid.UUID
		foundSlug string
		name      string
	)
	err := d.pool.Do(ctx, db.Scope{}, func(exec db.Executor) error {
		return exec.QueryRow(ctx,
			`SELECT tenant_id, slug, name FROM public_tenant_by_slug($1)`, slug,
		).Scan(&id, &foundSlug, &name)
	})
	if err != nil {
		return commerceApp.StorefrontTenant{}, db.MapError(err, "storefront not found")
	}
	return commerceApp.StorefrontTenant{TenantID: id, Slug: foundSlug, Name: name}, nil
}
