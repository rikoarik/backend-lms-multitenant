package domain

import (
	"regexp"
	"strings"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

var (
	slugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	// Reserved slugs that would collide with platform/global routes.
	reservedSlugs = map[string]bool{
		"admin":    true,
		"api":      true,
		"app":      true,
		"platform": true,
		"support":  true,
		"verify":   true,
		"public":   true,
		"account":  true,
		"auth":     true,
		"login":    true,
		"logout":   true,
	}
)

// ValidateSlug enforces lowercase alphanumeric + hyphen, length, and reserved list.
// BR-T01: slug is the stable tenant identifier resolved server-side — never trust client-supplied tenant id.
func ValidateSlug(slug string) error {
	slug = strings.TrimSpace(strings.ToLower(slug))
	if slug == "" {
		return apperror.New(apperror.CodeValidation, "slug is required")
	}
	if len(slug) < 3 || len(slug) > 40 {
		return apperror.New(apperror.CodeValidation, "slug must be 3-40 characters")
	}
	if IsReservedSlug(slug) {
		return apperror.New(apperror.CodeValidation, "slug is reserved")
	}
	if !slugRe.MatchString(slug) {
		return apperror.New(apperror.CodeValidation, "slug must be lowercase alphanumeric and hyphens, no leading/trailing hyphen")
	}
	return nil
}

// NormalizeSlug returns canonical lowercased slug.
func NormalizeSlug(slug string) string {
	return strings.ToLower(strings.TrimSpace(slug))
}

// IsReservedSlug reports whether a normalized slug is reserved for platform routes.
func IsReservedSlug(slug string) bool {
	return reservedSlugs[NormalizeSlug(slug)]
}
