package create

import "testing"

func TestLookupGitHubToken(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(name string) string { return vars[name] }
	}

	tests := []struct {
		name    string
		getenv  func(string) string
		want    string
		wantErr bool
	}{
		{"GH_TOKEN wins", env(map[string]string{"GH_TOKEN": "a", "GITHUB_TOKEN": "b"}), "a", false},
		{"GITHUB_TOKEN next", env(map[string]string{"GITHUB_TOKEN": "b\n"}), "b", false},
		{"none set", env(nil), "", true},
		{"only whitespace", env(map[string]string{"GH_TOKEN": "  \n"}), "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := lookupGitHubToken(tt.getenv)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
