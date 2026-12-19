package create

import "testing"

func TestNormalizeRepoURL(t *testing.T) {
	const want = "https://api.github.com/repos/acme/my-project"

	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"plain", "https://github.com/acme/my-project", want, false},
		{"dot git", "https://github.com/acme/my-project.git", want, false},
		{"trailing slash", "https://github.com/acme/my-project/", want, false},
		{"http", "http://github.com/acme/my-project", want, false},
		{"www", "https://www.github.com/acme/my-project", want, false},
		{"upper case host", "https://GitHub.com/acme/my-project", want, false},
		{"keeps owner and repo case", "https://github.com/Acme/My-Project", "https://api.github.com/repos/Acme/My-Project", false},
		{"surrounding spaces", "  https://github.com/acme/my-project  ", want, false},
		{"already api form", want, want, false},
		{"other host", "https://gitlab.com/acme/my-project", "", true},
		{"ssh url", "git@github.com:acme/my-project.git", "", true},
		{"owner only", "https://github.com/acme", "", true},
		{"deep path", "https://github.com/acme/my-project/tree/main", "", true},
		{"api url without repos", "https://api.github.com/acme/my-project", "", true},
		{"empty repo name", "https://github.com/acme/.git", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeRepoURL(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("normalizeRepoURL(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("normalizeRepoURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
