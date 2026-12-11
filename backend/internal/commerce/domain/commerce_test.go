package domain

import (
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

func mustCode(t *testing.T, err error, want apperror.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s error, got nil", want)
	}
	typed, ok := apperror.As(err)
	if !ok {
		t.Fatalf("expected typed error, got %T: %v", err, err)
	}
	if typed.Code != want {
		t.Fatalf("expected code %s, got %s (%s)", want, typed.Code, typed.Message)
	}
}

func TestLineAmountAndOrderTotal(t *testing.T) {
	line, err := LineAmount(150_000, 3)
	if err != nil {
		t.Fatalf("line amount: %v", err)
	}
	if line != 450_000 {
		t.Fatalf("line amount = %d, want 450000", line)
	}
	total, err := OrderTotal([]OrderItem{
		{LineAmountMinor: 450_000},
		{LineAmountMinor: 50_000},
	})
	if err != nil {
		t.Fatalf("order total: %v", err)
	}
	if total != 500_000 {
		t.Fatalf("order total = %d, want 500000", total)
	}
}

func TestLineAmountRejectsNegativeAndBadQuantity(t *testing.T) {
	mustCode(t, func() error { _, err := LineAmount(-1, 1); return err }(), apperror.CodeValidation)
	mustCode(t, func() error { _, err := LineAmount(1, 0); return err }(), apperror.CodeValidation)
	mustCode(t, func() error { _, err := LineAmount(1, 1000); return err }(), apperror.CodeValidation)
}

func TestOrderTotalRejectsEmptyAndOverflow(t *testing.T) {
	mustCode(t, func() error { _, err := OrderTotal(nil); return err }(), apperror.CodeValidation)
	mustCode(t, func() error { _, err := OrderTotal([]OrderItem{{LineAmountMinor: -5}}); return err }(), apperror.CodeValidation)
	mustCode(t, func() error {
		_, err := OrderTotal([]OrderItem{
			{LineAmountMinor: 1<<62 + 1},
			{LineAmountMinor: 1<<62 + 1},
		})
		return err
	}(), apperror.CodeValidation)
}

// TestPriceSnapshotIsIndependentOfLaterCatalogEdits proves that an order keeps
// its snapshotted line amount when the catalog price changes afterwards.
func TestPriceSnapshotIsIndependentOfLaterCatalogEdits(t *testing.T) {
	price, err := NewPrice(200_000, "idr")
	if err != nil {
		t.Fatalf("new price: %v", err)
	}
	if price.Currency != "IDR" || price.AmountMinor != 200_000 {
		t.Fatalf("price = %+v", price)
	}
	item := OrderItem{UnitAmountMinor: price.AmountMinor, Quantity: 2}
	line, err := LineAmount(item.UnitAmountMinor, item.Quantity)
	if err != nil {
		t.Fatalf("line: %v", err)
	}
	item.LineAmountMinor = line

	// A later catalog edit changes the price row only.
	edited, err := NewPrice(999_000, "IDR")
	if err != nil {
		t.Fatalf("edited price: %v", err)
	}
	if item.UnitAmountMinor != 200_000 || item.LineAmountMinor != 400_000 {
		t.Fatalf("snapshot was rewritten: %+v (catalog now %d)", item, edited.AmountMinor)
	}
}

func TestNewPriceRejectsFloatingStyleAndUnknownCurrency(t *testing.T) {
	mustCode(t, func() error { _, err := NewPrice(-1, "IDR"); return err }(), apperror.CodeValidation)
	mustCode(t, func() error { _, err := NewPrice(1, "USD"); return err }(), apperror.CodeValidation)
	mustCode(t, func() error { _, err := NewPrice(1, ""); return err }(), apperror.CodeValidation)
}

func TestOrderStateMachine(t *testing.T) {
	legal := [][2]string{
		{OrderPending, OrderPaid},
		{OrderPending, OrderCanceled},
		{OrderPaid, OrderFulfilled},
		{OrderPaid, OrderPartiallyRefunded},
		{OrderPaid, OrderRefunded},
		{OrderFulfilled, OrderPartiallyRefunded},
		{OrderFulfilled, OrderRefunded},
		{OrderPartiallyRefunded, OrderRefunded},
	}
	for _, pair := range legal {
		if err := ValidateTransition(pair[0], pair[1]); err != nil {
			t.Fatalf("expected %s -> %s legal: %v", pair[0], pair[1], err)
		}
	}
	illegal := [][2]string{
		{OrderPending, OrderFulfilled},
		{OrderPaid, OrderCanceled},
		{OrderFulfilled, OrderPaid},
		{OrderRefunded, OrderPartiallyRefunded},
		{OrderCanceled, OrderPaid},
		{OrderPending, OrderRefunded},
	}
	for _, pair := range illegal {
		mustCode(t, ValidateTransition(pair[0], pair[1]), apperror.CodeConflict)
	}
	mustCode(t, ValidateTransition("unknown", OrderPaid), apperror.CodeValidation)
}

func TestRefundArithmeticAndOverRefund(t *testing.T) {
	if err := ValidateRefund(500_000, 0, 200_000); err != nil {
		t.Fatalf("partial refund: %v", err)
	}
	if got := RemainingRefundable(500_000, 200_000); got != 300_000 {
		t.Fatalf("remaining = %d, want 300000", got)
	}
	if err := ValidateRefund(500_000, 200_000, 300_000); err != nil {
		t.Fatalf("exact remainder: %v", err)
	}
	if got := RemainingRefundable(500_000, 500_000); got != 0 {
		t.Fatalf("remaining after full = %d, want 0", got)
	}
	if got := RemainingRefundable(100, 200); got != 0 {
		t.Fatalf("negative remaining floored to %d, want 0", got)
	}
	mustCode(t, ValidateRefund(500_000, 0, 0), apperror.CodeValidation)
	mustCode(t, ValidateRefund(500_000, 0, -1), apperror.CodeValidation)
	mustCode(t, ValidateRefund(500_000, 100_000, 400_001), apperror.CodeConflict)
	// A provider retry that asks for the already-refunded remainder must fail.
	mustCode(t, ValidateRefund(500_000, 500_000, 1), apperror.CodeConflict)
	// Recorded refunds cannot exceed the paid amount.
	mustCode(t, ValidateRefund(500_000, 500_001, 1), apperror.CodeConflict)
}

func TestStatusAfterRefund(t *testing.T) {
	if got := StatusAfterRefund(100, 40); got != OrderPartiallyRefunded {
		t.Fatalf("status = %s", got)
	}
	if got := StatusAfterRefund(100, 100); got != OrderRefunded {
		t.Fatalf("status = %s", got)
	}
	if got := PaymentStatusAfterRefund(100, 40); got != PaymentPartiallyRefunded {
		t.Fatalf("payment status = %s", got)
	}
	if got := PaymentStatusAfterRefund(100, 100); got != PaymentRefunded {
		t.Fatalf("payment status = %s", got)
	}
}

func TestCheckoutIdempotencyKey(t *testing.T) {
	mustCode(t, ValidateIdempotencyKey(""), apperror.CodeValidation)
	mustCode(t, ValidateIdempotencyKey("   "), apperror.CodeValidation)
	long := make([]byte, 129)
	for i := range long {
		long[i] = 'a'
	}
	mustCode(t, ValidateIdempotencyKey(string(long)), apperror.CodeValidation)
	if err := ValidateIdempotencyKey("checkout-1"); err != nil {
		t.Fatalf("valid key: %v", err)
	}
}

func TestProductValidationAndRolePolicy(t *testing.T) {
	p := &Product{
		OfferingID: mustUUID(t), Slug: "  Intro-Course  ", Title: " Intro ",
		Description: " Body ", Status: ProductDraft,
	}
	if err := NormalizeProduct(p); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.Slug != "intro-course" || p.Title != "Intro" || p.Description != "Body" {
		t.Fatalf("normalized = %+v", p)
	}
	mustCode(t, NormalizeProduct(&Product{Slug: "ok", Title: "x", Status: ProductDraft}), apperror.CodeValidation)
	mustCode(t, NormalizeProduct(&Product{OfferingID: mustUUID(t), Slug: "Bad Slug", Title: "x", Status: ProductDraft}), apperror.CodeValidation)
	mustCode(t, NormalizeProduct(&Product{OfferingID: mustUUID(t), Slug: "ok", Title: "", Status: ProductDraft}), apperror.CodeValidation)
	mustCode(t, NormalizeProduct(&Product{OfferingID: mustUUID(t), Slug: "ok", Title: "x", Status: "live"}), apperror.CodeValidation)

	if !CanManageProducts("owner") || !CanManageProducts("admin") {
		t.Fatal("owner/admin should manage products")
	}
	if CanManageProducts("learner") || CanManageProducts("finance") {
		t.Fatal("learner/finance must not manage products")
	}
	if !CanRefund("owner") || CanRefund("finance") {
		t.Fatal("only owner/admin refund")
	}
	if !CanViewOrders("finance") || CanViewOrders("learner") {
		t.Fatal("finance reads orders, learner does not")
	}
}

func TestRefundReason(t *testing.T) {
	if _, err := ValidateReason(""); err == nil {
		t.Fatal("empty reason must fail")
	}
	if got, err := ValidateReason("  duplicate charge  "); err != nil || got != "duplicate charge" {
		t.Fatalf("reason = %q, %v", got, err)
	}
}

func mustUUID(t *testing.T) uuid.UUID {
	t.Helper()
	return uuid.MustParse("11111111-1111-1111-1111-111111111111")
}
