// Package money enforces integer minor-unit arithmetic for all financial values.
// Never use floating point for money. IDR has zero decimal places: 1 IDR = 1 minor unit.
package money

import (
	"fmt"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// Money is an amount in currency minor units with explicit currency.
type Money struct {
	AmountMinor int64
	Currency    string
}

// New validates and builds Money. Amount must be >= 0 for quoted/ledger inputs;
// adjustments/refunds are separate signed records, not negative money here.
func New(amountMinor int64, currency string) (Money, error) {
	if currency == "" {
		return Money{}, apperror.New(apperror.CodeValidation, "currency is required")
	}
	if currency != "IDR" {
		return Money{}, apperror.New(apperror.CodeValidation, fmt.Sprintf("unsupported currency %q: only IDR is enabled", currency))
	}
	if amountMinor < 0 {
		return Money{}, apperror.New(apperror.CodeValidation, "amount must be >= 0 minor units")
	}
	return Money{AmountMinor: amountMinor, Currency: currency}, nil
}

// Add returns a+b; both must share currency. Overflow fails closed.
func (m Money) Add(o Money) (Money, error) {
	if m.Currency != o.Currency {
		return Money{}, apperror.New(apperror.CodeValidation, "currency mismatch")
	}
	sum := m.AmountMinor + o.AmountMinor
	if (o.AmountMinor > 0 && sum < m.AmountMinor) || (o.AmountMinor < 0 && sum > m.AmountMinor) {
		return Money{}, apperror.New(apperror.CodeValidation, "amount overflow")
	}
	return Money{AmountMinor: sum, Currency: m.Currency}, nil
}

// String renders "IDR 199000" (no float formatting).
func (m Money) String() string { return fmt.Sprintf("%s %d", m.Currency, m.AmountMinor) }
