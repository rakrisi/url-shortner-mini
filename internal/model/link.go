package model

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTargetURLLength  = 2048
	MaxTitleLength      = 120
	MinAliasLength      = 3
	MaxAliasLength      = 32
	GeneratedCodeLength = 7
)

var aliasPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

var reservedCodes = map[string]struct{}{
	"admin":       {},
	"api":         {},
	"assets":      {},
	"dashboard":   {},
	"favicon.ico": {},
	"healthz":     {},
	"login":       {},
	"logout":      {},
	"robots.txt":  {},
	"static":      {},
}

type Link struct {
	ID            int64      `json:"id"`
	Code          string     `json:"code"`
	TargetURL     string     `json:"target_url"`
	Title         string     `json:"title"`
	ClickCount    int64      `json:"click_count"`
	LastClickedAt *time.Time `json:"last_clicked_at"`
	IsActive      bool       `json:"is_active"`
	CreatedAt     time.Time  `json:"created_at"`
}

func (l Link) ShortURL(baseURL string) string {
	return strings.TrimRight(baseURL, "/") + "/" + l.Code
}

type CreateInput struct {
	URL   string `json:"url"`
	Alias string `json:"alias"`
	Title string `json:"title"`
}

func (in *CreateInput) Normalize() {
	in.URL = strings.TrimSpace(in.URL)
	in.Alias = strings.ToLower(strings.TrimSpace(in.Alias))
	in.Title = strings.TrimSpace(in.Title)
}

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (in CreateInput) Validate() error {
	if message := validateTargetURL(in.URL); message != "" {
		return &ValidationError{Field: "url", Message: message}
	}
	if in.Alias != "" {
		if message := validateAlias(in.Alias); message != "" {
			return &ValidationError{Field: "alias", Message: message}
		}
	}
	if utf8.RuneCountInString(in.Title) > MaxTitleLength {
		return &ValidationError{
			Field:   "title",
			Message: fmt.Sprintf("must be at most %d characters", MaxTitleLength),
		}
	}
	return nil
}

func ValidCode(code string) bool {
	if len(code) < MinAliasLength || len(code) > MaxAliasLength {
		return false
	}
	for _, r := range code {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '_':
		default:
			return false
		}
	}
	return true
}

func validateTargetURL(raw string) string {
	if raw == "" {
		return "is required"
	}
	if len(raw) > MaxTargetURLLength {
		return fmt.Sprintf("must be at most %d characters", MaxTargetURLLength)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "must be a valid URL"
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "must start with http:// or https://"
	}
	if parsed.Host == "" {
		return "must include a host"
	}
	if parsed.User != nil {
		return "must not contain credentials"
	}
	return ""
}

func validateAlias(alias string) string {
	if len(alias) < MinAliasLength {
		return fmt.Sprintf("must be at least %d characters", MinAliasLength)
	}
	if len(alias) > MaxAliasLength {
		return fmt.Sprintf("must be at most %d characters", MaxAliasLength)
	}
	if !aliasPattern.MatchString(alias) {
		return "may only contain lowercase letters, numbers, hyphens, and underscores"
	}
	if _, reserved := reservedCodes[alias]; reserved {
		return "is reserved, choose another alias"
	}
	return ""
}
