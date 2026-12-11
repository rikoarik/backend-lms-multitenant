package domain

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// TerminologyKeys is the reviewed set of tenant-editable product labels.
// Arbitrary keys are rejected so a tenant cannot inject unknown UI vocabulary
// that other modules do not understand.
var TerminologyKeys = []string{
	"course", "class", "teacher", "student", "module", "certificate", "assessment", "live_class",
}

var terminologyKeySet = func() map[string]bool {
	out := make(map[string]bool, len(TerminologyKeys))
	for _, key := range TerminologyKeys {
		out[key] = true
	}
	return out
}()

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var localeSet = map[string]bool{"id": true, "en": true}

// Branding is the validated tenant visual/terminology configuration. Tenant
// branding is configuration, never arbitrary CSS or scripts.
type Branding struct {
	TenantID    uuid.UUID
	Accent      string
	OnAccent    string
	Terminology map[string]string
	Locale      string
	TimeZone    string
	ProductName string
	UpdatedBy   uuid.UUID
	UpdatedAt   time.Time
}

// ValidateBranding normalizes and validates an input. It returns the branding
// with a computed accessible on-accent color. An empty accent means "inherit
// the platform default" and is valid.
func ValidateBranding(in Branding) (Branding, error) {
	out := in
	out.Accent = strings.ToLower(strings.TrimSpace(in.Accent))
	out.ProductName = strings.TrimSpace(in.ProductName)
	if len(out.ProductName) > 80 {
		return Branding{}, apperror.New(apperror.CodeValidation, "product name is too long")
	}
	if out.Locale == "" {
		out.Locale = "id"
	}
	if !localeSet[out.Locale] {
		return Branding{}, apperror.New(apperror.CodeValidation, "locale must be id or en")
	}
	if out.TimeZone == "" {
		out.TimeZone = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(out.TimeZone); err != nil {
		return Branding{}, apperror.New(apperror.CodeValidation, "invalid IANA time zone")
	}
	if out.Accent != "" {
		if !hexColorRe.MatchString(out.Accent) {
			return Branding{}, apperror.New(apperror.CodeValidation, "accent must be a #RRGGBB color")
		}
		onAccent, ratio := BestOnAccent(out.Accent)
		if ratio < 4.5 {
			return Branding{}, apperror.New(apperror.CodeValidation,
				fmt.Sprintf("accent contrast %.2f is below the 4.5 AA minimum for label text", ratio))
		}
		out.OnAccent = onAccent
	} else {
		out.OnAccent = ""
	}
	terms := make(map[string]string, len(in.Terminology))
	for key, value := range in.Terminology {
		if !terminologyKeySet[key] {
			return Branding{}, apperror.New(apperror.CodeValidation, "unknown terminology key: "+key)
		}
		value = strings.TrimSpace(value)
		if len(value) > 60 {
			return Branding{}, apperror.New(apperror.CodeValidation, "terminology value is too long: "+key)
		}
		if value != "" {
			terms[key] = value
		}
	}
	out.Terminology = terms
	return out, nil
}

// Label colors used by the web theme. The accent must carry readable text; the
// server mirrors the client validator so an inaccessible tenant accent is never
// silently stored.
const (
	onAccentLight = "#ffffff"
	onAccentDark  = "#171b20"
)

// BestOnAccent returns the theme's light or dark label color, whichever reaches
// the higher WCAG contrast against the accent, plus that ratio. The dark label
// is the theme foreground rather than pure black, so a mid grey is still
// rejected exactly as the client validator rejects it.
func BestOnAccent(accent string) (string, float64) {
	white := ContrastRatio(accent, onAccentLight)
	dark := ContrastRatio(accent, onAccentDark)
	if white >= dark {
		return onAccentLight, white
	}
	return onAccentDark, dark
}

// ContrastRatio exposes WCAG contrast for tests and UI notes.
func ContrastRatio(a, b string) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	hi, lo := math.Max(la, lb), math.Min(la, lb)
	return (hi + 0.05) / (lo + 0.05)
}

func relativeLuminance(hex string) float64 {
	hex = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hex)), "#")
	if len(hex) != 6 {
		return 0
	}
	channel := func(i int) float64 {
		var v float64
		for _, c := range hex[i : i+2] {
			v *= 16
			switch {
			case c >= '0' && c <= '9':
				v += float64(c - '0')
			case c >= 'a' && c <= 'f':
				v += float64(c-'a') + 10
			}
		}
		v /= 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(0) + 0.7152*channel(2) + 0.0722*channel(4)
}

// TerminologyRows returns the allowlisted keys with effective values and a
// neutral example, sorted by canonical key order.
func (b Branding) TerminologyRows(defaults map[string]string) []map[string]string {
	rows := make([]map[string]string, 0, len(TerminologyKeys))
	for _, key := range TerminologyKeys {
		value := b.Terminology[key]
		if value == "" {
			value = defaults[key]
		}
		rows = append(rows, map[string]string{
			"key":     key,
			"label":   key,
			"value":   value,
			"example": value,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i]["key"] < rows[j]["key"] })
	return rows
}
