package http

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	commerceDomain "github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/commerce/infrastructure/payment"
)

var refundTestOrdersPath = "/tenants/" + testSlug + "/commerce/orders"

func seedRefundableOrder(h *harness, provider string) (*commerceDomain.Order, *commerceDomain.Payment) {
	o := &commerceDomain.Order{
		ID: uuid.New(), TenantID: testTenantID, UserID: testUserID, Status: commerceDomain.OrderFulfilled,
		TotalMinor: 500, Currency: "IDR", CreatedAt: fixedNow, UpdatedAt: fixedNow,
	}
	p := &commerceDomain.Payment{
		ID: uuid.New(), TenantID: testTenantID, OrderID: o.ID, Status: commerceDomain.PaymentSucceeded,
		Provider: provider, IntentID: "test-intent", AmountMinor: o.TotalMinor, Currency: o.Currency,
	}
	h.store.orders[o.ID] = o
	h.store.payments[p.ID] = p
	return o, p
}

func TestCommerceOrderRefundQuoteVisibility(t *testing.T) {
	h := newHarness(true)
	o, p := seedRefundableOrder(h, payment.StubProvider)
	for _, tc := range []struct {
		role, listQuery string
		wantQuote       bool
	}{
		{"owner", "?scope=tenant", true},
		{"admin", "?scope=tenant", true},
		{"finance", "?scope=tenant", false},
		{"branch_admin", "?scope=tenant", false},
		{"learner", "", false},
	} {
		t.Run(tc.role, func(t *testing.T) {
			detail := h.do(t, http.MethodGet, refundTestOrdersPath+"/"+o.ID.String(), tc.role, "", nil)
			expectStatus(t, "order detail", detail.Status, http.StatusOK, detail)
			list := h.do(t, http.MethodGet, refundTestOrdersPath+tc.listQuery, tc.role, "", nil)
			expectStatus(t, "order list", list.Status, http.StatusOK, list)
			orders := list.Data["orders"].([]any)
			if len(orders) != 1 {
				t.Fatalf("expected one order, got %v", orders)
			}
			for _, response := range []map[string]any{
				detail.Data["order"].(map[string]any), orders[0].(map[string]any),
			} {
				if _, present := response["payment"].(map[string]any)["paymentId"]; present {
					t.Fatal("payment summary exposed internal payment ID")
				}
				quote, present := response["refundQuote"]
				if present != tc.wantQuote {
					t.Fatalf("refundQuote = %v, present = %t, want present = %t", quote, present, tc.wantQuote)
				}
				if tc.wantQuote {
					q := quote.(map[string]any)
					if q["paymentId"] != p.ID.String() || q["amountMinor"] != float64(o.TotalMinor) ||
						q["currency"] != "IDR" || q["simulated"] != true {
						t.Fatalf("quote = %v", q)
					}
				}
			}
			if !tc.wantQuote && (strings.Contains(string(detail.Body), p.ID.String()) ||
				strings.Contains(string(list.Body), p.ID.String())) {
				t.Fatal("order read exposed internal payment ID")
			}
		})
	}
	checkoutPath := "/tenants/" + testSlug + "/commerce/checkout/" + o.ID.String()
	checkout := h.do(t, http.MethodGet, checkoutPath, "owner", "", nil)
	expectStatus(t, "checkout status", checkout.Status, http.StatusOK, checkout)
	if _, present := checkout.Data["order"].(map[string]any)["refundQuote"]; present {
		t.Fatal("checkout status included a refund quote")
	}
}

func TestCommerceOrderRefundQuoteEligibility(t *testing.T) {
	for _, tc := range []struct {
		name, orderStatus, paymentStatus string
		orderCurrency, paymentCurrency   string
		refunded, wantAmount             int64
	}{
		{"paid", commerceDomain.OrderPaid, commerceDomain.PaymentSucceeded, "IDR", "IDR", 0, 500},
		{
			"partial", commerceDomain.OrderPartiallyRefunded, commerceDomain.PaymentPartiallyRefunded,
			"IDR", "IDR", 175, 325,
		},
		{"pending order", commerceDomain.OrderPending, commerceDomain.PaymentSucceeded, "IDR", "IDR", 0, 0},
		{"failed payment", commerceDomain.OrderFulfilled, commerceDomain.PaymentFailed, "IDR", "IDR", 0, 0},
		{"missing payment", commerceDomain.OrderPaid, "", "IDR", "IDR", 0, 0},
		{"unsupported currency", commerceDomain.OrderPaid, commerceDomain.PaymentSucceeded, "idr", "idr", 0, 0},
		{"currency mismatch", commerceDomain.OrderPaid, commerceDomain.PaymentSucceeded, "IDR", "USD", 0, 0},
		{"no balance", commerceDomain.OrderFulfilled, commerceDomain.PaymentSucceeded, "IDR", "IDR", 500, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(true)
			o, p := seedRefundableOrder(h, "other-provider")
			o.Status, o.Currency = tc.orderStatus, tc.orderCurrency
			p.Status, p.Currency = tc.paymentStatus, tc.paymentCurrency
			if p.Status == "" {
				delete(h.store.payments, p.ID)
			}
			if tc.refunded > 0 {
				h.store.refunds[uuid.New()] = &commerceDomain.Refund{
					TenantID: o.TenantID, OrderID: o.ID,
					Status: commerceDomain.RefundSucceeded, AmountMinor: tc.refunded,
				}
			}
			h.store.refunds[uuid.New()] = &commerceDomain.Refund{
				TenantID: o.TenantID, OrderID: o.ID, Status: commerceDomain.RefundFailed, AmountMinor: 100,
			}
			res := h.do(t, http.MethodGet, refundTestOrdersPath+"/"+o.ID.String(), "owner", "", nil)
			expectStatus(t, "order detail", res.Status, http.StatusOK, res)
			quote, present := res.Data["order"].(map[string]any)["refundQuote"]
			if present != (tc.wantAmount > 0) {
				t.Fatalf("refundQuote = %v, want amount %d", quote, tc.wantAmount)
			}
			if present {
				q := quote.(map[string]any)
				if q["amountMinor"] != float64(tc.wantAmount) || q["simulated"] != false {
					t.Fatalf("quote = %v, want amount %d and simulated=false", q, tc.wantAmount)
				}
			}
		})
	}
}

type recordingRefundAdapter struct {
	commerceApp.PaymentProvider
	providerName string
	result       commerceApp.RefundResult
	requested    []commerceApp.RefundInput
}

func (p *recordingRefundAdapter) RefundProvider() (string, bool) { return p.providerName, false }

func (p *recordingRefundAdapter) Refund(
	_ context.Context, in commerceApp.RefundInput,
) (commerceApp.RefundResult, error) {
	p.requested = append(p.requested, in)
	return p.result, nil
}

func TestCommerceRefundPreconditions(t *testing.T) {
	for _, tc := range []struct {
		name, adapterKey, providerRefundID string
		payload                            func(*commerceDomain.Payment) string
		noPayment                          bool
		wantStatus, wantCalls              int
	}{
		{"payment mismatch", "test-provider", "ref-1", func(*commerceDomain.Payment) string {
			return `,"expectedPaymentId":"` + uuid.NewString() + `","amountMinor":500`
		}, false, http.StatusConflict, 0},
		{"invalid payment ID", "test-provider", "ref-1", func(*commerceDomain.Payment) string {
			return `,"expectedPaymentId":"invalid"`
		}, false, http.StatusBadRequest, 0},
		{"stale amount", "test-provider", "ref-1", func(p *commerceDomain.Payment) string {
			return `,"expectedPaymentId":"` + p.ID.String() + `","amountMinor":499`
		}, false, http.StatusConflict, 0},
		{"missing payment", "test-provider", "ref-1", nil, true, http.StatusConflict, 0},
		{"mismatched adapter", payment.StubProvider, "ref-1", nil, false, http.StatusServiceUnavailable, 0},
		{"unavailable adapter", "", "", nil, false, http.StatusServiceUnavailable, 0},
		{"missing provider refund ID", "test-provider", "", nil, false, http.StatusServiceUnavailable, 1},
		{"blank provider refund ID", "test-provider", "  ", nil, false, http.StatusServiceUnavailable, 1},
		{"confirmed", "test-provider", "local-refund-like-id", func(p *commerceDomain.Payment) string {
			return `,"expectedPaymentId":"` + p.ID.String() + `","amountMinor":500`
		}, false, http.StatusCreated, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &recordingRefundAdapter{
				providerName: tc.adapterKey,
				result: commerceApp.RefundResult{
					ProviderRefundID: tc.providerRefundID, Status: commerceDomain.RefundSucceeded,
				},
			}
			h := newHarnessWithProvider(true, adapter)
			o, p := seedRefundableOrder(h, "test-provider")
			if tc.noPayment {
				delete(h.store.payments, p.ID)
			}
			body := `{"reason":"refund requested"`
			if tc.payload != nil {
				body += tc.payload(p)
			}
			res := h.do(t, http.MethodPost, refundTestOrdersPath+"/"+o.ID.String()+"/refunds", "admin", body+`}`, nil)
			expectStatus(t, "refund", res.Status, tc.wantStatus, res)
			if len(adapter.requested) != tc.wantCalls {
				t.Fatalf("provider calls = %d, want %d", len(adapter.requested), tc.wantCalls)
			}
			if tc.wantStatus != http.StatusCreated {
				if len(h.store.refunds) != 0 || len(h.store.settlements) != 0 || h.grantor.revokes != 0 ||
					o.Status != commerceDomain.OrderFulfilled || p.Status != commerceDomain.PaymentSucceeded {
					t.Fatal("failed refund mutated local commerce or access state")
				}
				return
			}
			if res.Data["simulated"] != false {
				t.Fatalf("confirmed refund must expose explicit simulated=false: %v", res.Data)
			}
			scope := res.Data["scope"].(map[string]any)
			if scope["slug"] != testSlug || strings.Contains(string(res.Body), testTenantID.String()) {
				t.Fatalf("unexpected tenant identifier in refund response: %s", res.Body)
			}
			refund := res.Data["refund"].(map[string]any)
			if refund["providerRefundId"] != tc.providerRefundID || refund["paymentId"] != p.ID.String() ||
				refund["amountMinor"] != float64(500) || adapter.requested[0].IntentID != p.IntentID {
				t.Fatalf("refund = %v, provider request = %+v", refund, adapter.requested[0])
			}
		})
	}
}
