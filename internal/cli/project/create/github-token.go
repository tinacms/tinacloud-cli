package create

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

var errNoGitHubToken = errors.New("a GitHub token is required to verify repo access: set GITHUB_TOKEN or sign in with `gh auth login`")

// NOTE: [30 Nov 2026] EK - The dashboard sends a TinaCloud GitHub App user
// token, but the prod app has device flow off and its OAuth callback lands on
// the dashboard, so the CLI sends the user's own GitHub token instead. The
// identity service only uses it to check push access.
// See https://github.com/tinacms/tinacloud/blob/main/identity/pkg/repobinding/verify.go.
func lookupGitHubToken(getenv func(string) string, ghAuthToken func() (string, error)) (string, error) {
	for _, name := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if token := strings.TrimSpace(getenv(name)); token != "" {
			return token, nil
		}
	}

	token, err := ghAuthToken()
	if err != nil || strings.TrimSpace(token) == "" {
		return "", errNoGitHubToken
	}
	return strings.TrimSpace(token), nil
}

func ghAuthToken() (string, error) {
	out, err := exec.Command("gh", "auth", "token", "--hostname", "github.com").Output()
	return string(out), err
}

func githubToken() (string, error) {
	return lookupGitHubToken(os.Getenv, ghAuthToken)
}
