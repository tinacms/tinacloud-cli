package create

import (
	"errors"
	"os"
	"strings"
)

var errNoGitHubToken = errors.New("a personal GitHub token is required to verify repo access: set GH_TOKEN or GITHUB_TOKEN")

// NOTE: [30 Nov 2026] EK - The dashboard sends a TinaCloud GitHub App user
// token, but the prod app has device flow off and its OAuth callback lands on
// the dashboard, so the CLI sends the user's own GitHub token instead. The
// identity service only uses it to check push access.
// See https://github.com/tinacms/tinacloud/blob/main/identity/pkg/repobinding/verify.go.
func lookupGitHubToken(getenv func(string) string) (string, error) {
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if token := strings.TrimSpace(getenv(name)); token != "" {
			return token, nil
		}
	}
	return "", errNoGitHubToken
}

func githubToken() (string, error) {
	return lookupGitHubToken(os.Getenv)
}
