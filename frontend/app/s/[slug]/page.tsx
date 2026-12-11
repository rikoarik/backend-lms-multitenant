import { StorefrontScreen } from "@/features/commerce/screens";

/**
 * CO-01 public storefront route (`/s/:slug`).
 *
 * The demo renders the commerce storefront with the active demo session; resolving an anonymous
 * visitor to a tenant by slug is a back-end responsibility and is recorded as a named gap in
 * `docs/frontend/known-partials.md`.
 */
export default function Screen() {
  return <StorefrontScreen />;
}
