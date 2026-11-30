package create

import (
	"errors"
	"os"
	"strings"
)

var errNoGitHubToken = errors.New("a personal GitHub token is required to verify repo access: set GH_TOKEN or GITHUB_TOKEN")

// https://cli.github.com/manual/gh_help_environment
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
