package create

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// NOTE: [19 Dec 2026] EK - Send the api.github.com form, never the github.com URL.
// The content API matches push webhooks to projects by this exact form, so any other
// shape indexes once at creation and never again. See tinacloud js/content-api/src/apps.ts getAppsForRepo.
func normalizeRepoURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("repo url is invalid: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", errors.New("repo url is invalid: host must be https://github.com")
	}

	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch strings.ToLower(u.Host) {
	case "github.com", "www.github.com":
	case "api.github.com":
		if len(segments) == 3 && segments[0] == "repos" && segments[1] != "" && segments[2] != "" {
			return raw, nil
		}
		return "", errors.New("repo url is invalid: expected https://api.github.com/repos/<owner>/<repo>")
	default:
		return "", errors.New("repo url is invalid: host must be https://github.com")
	}

	if len(segments) != 2 || segments[0] == "" || segments[1] == "" {
		return "", errors.New("repo url is invalid: expected https://github.com/<owner>/<repo>")
	}
	repo := strings.TrimSuffix(segments[1], ".git")
	if repo == "" {
		return "", errors.New("repo url is invalid: expected https://github.com/<owner>/<repo>")
	}

	return fmt.Sprintf("https://api.github.com/repos/%s/%s", segments[0], repo), nil
}
