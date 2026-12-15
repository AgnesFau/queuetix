package event

import (
	"crypto/rand"
	"strings"
)

const maxSlugLen = 60

func slugify(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	slug := b.String()
	if len(slug) > maxSlugLen {
		slug = slug[:maxSlugLen]
	}
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "event"
	}
	return slug
}

func withSuffix(slug string) string {
	return slug + "-" + strings.ToLower(rand.Text()[:6])
}

func validSlug(s string) bool {
	return s != "" && len(s) <= maxSlugLen+7 && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
	})
}
