package create

import (
	"errors"
	"testing"
)

func TestLookupGitHubToken(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(name string) string { return vars[name] }
	}
	gh := func(token string, err error) func() (string, error) {
		return func() (string, error) { return token, err }
	}

	tests := []struct {
		name    string
		getenv  func(string) string
		gh      func() (string, error)
		want    string
		wantErr bool
	}{
		{"GITHUB_TOKEN wins", env(map[string]string{"GITHUB_TOKEN": "a", "GH_TOKEN": "b"}), gh("c", nil), "a", false},
		{"GH_TOKEN next", env(map[string]string{"GH_TOKEN": "b"}), gh("c", nil), "b", false},
		{"falls back to gh", env(nil), gh("c\n", nil), "c", false},
		{"gh fails", env(nil), gh("", errors.New("not logged in")), "", true},
		{"gh prints nothing", env(nil), gh("  \n", nil), "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := lookupGitHubToken(tt.getenv, tt.gh)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
