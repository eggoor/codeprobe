package inference

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ValidateBaseURL checks that value is an absolute HTTP or HTTPS URL without
// user information, query, fragment, or opaque component.
func ValidateBaseURL(value string) error {
	baseURL := strings.TrimRight(strings.TrimSpace(value), "/")
	if baseURL == "" {
		return errors.New("base URL is required")
	}
	parsedURL, err := url.Parse(baseURL)
	if err != nil {
		return fmt.Errorf("invalid base URL: %w", err)
	}
	if (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") ||
		parsedURL.Host == "" || parsedURL.User != nil {
		return fmt.Errorf("base URL must be an absolute HTTP or HTTPS URL without user information")
	}
	if parsedURL.Opaque != "" || parsedURL.RawQuery != "" || parsedURL.ForceQuery ||
		parsedURL.Fragment != "" || parsedURL.RawFragment != "" {
		return fmt.Errorf("base URL must not contain a query, fragment, or opaque component")
	}
	return nil
}
