# WP07 next integration slice: bind checkout to the displayed cart

Status: implemented in [cart-revision-checkpoint.md](cart-revision-checkpoint.md). This file is the pre-implementation review that defined the slice.

Source review only. The live checkout maps the Go cart ID into the existing quote view and uses that ID to derive an idempotency key. It sends neither the displayed workspace nor a cart precondition to Go. The live adapter resolves the active workspace again, and the Go checkout locks the buyer's currently open cart and recomputes its prices. Consequently the order need not match the cart or prices the buyer just reviewed. The current pending-order message also does not distinguish an idempotent retry of an already settled order.

Next actionable slice: carry the displayed workspace and a server-issued cart precondition through the existing form. Go must validate that precondition against the locked cart and authoritative prices before creating an order or calling a provider. Preserve idempotent retries of the same submitted cart; reject reuse of the key for a different cart or revision. Render the state from the Go receipt, not a blanket pending message. Keep the existing UI and demo behavior. Verify stale-cart, repricing, workspace switch and retry paths with isolated tests before attempting database or provider checks.

No checkout code or contract was changed in this review. A real gateway, settlement/KYB decisions, durable provider reconciliation and payment sandbox evidence remain open.
