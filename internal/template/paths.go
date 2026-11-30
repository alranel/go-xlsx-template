package template

import (
	"regexp"
	"strings"
)

var (
	reIdent       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reAttrAccess  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)$`)
	reFilterSplit = regexp.MustCompile(`\|`)
)

// IsSimpleIdent reports whether s is a bare Jinja identifier.
func IsSimpleIdent(s string) bool {
	return reIdent.MatchString(strings.TrimSpace(s))
}

// SplitFilterBase returns the expression before the first | filter, trimmed.
func SplitFilterBase(expr string) string {
	expr = strings.TrimSpace(expr)
	parts := reFilterSplit.Split(expr, 2)
	return strings.TrimSpace(parts[0])
}

// ParseAttrAccess returns (object, field, true) for "obj.field" with no further operators.
func ParseAttrAccess(expr string) (obj, field string, ok bool) {
	expr = SplitFilterBase(expr)
	m := reAttrAccess.FindStringSubmatch(expr)
	if len(m) != 3 {
		return "", "", false
	}
	return m[1], m[2], true
}

// ExprIsDynamic reports expressions we cannot safely resolve to a closed dep set
// (subscript, calls, operators beyond simple attr/ident, etc.).
func ExprIsDynamic(expr string) bool {
	expr = SplitFilterBase(expr)
	if expr == "" {
		return true
	}
	if IsSimpleIdent(expr) {
		return false
	}
	if _, _, ok := ParseAttrAccess(expr); ok {
		return false
	}
	// Anything else: brackets, dots beyond one level, comparisons, literals mixed, etc.
	return true
}
