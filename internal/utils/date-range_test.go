package utils

import (
	"strings"
	"testing"
)

func TestValidateDateRange(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, want string
	}{
		{name: "valid", from: "2026-02-01", to: "2026-02-28"},
		{name: "same day", from: "2026-02-01", to: "2026-02-01"},
		{name: "invalid from", from: "2026-02-30", to: "2026-03-01", want: `invalid --from date "2026-02-30": expected YYYY-MM-DD`},
		{name: "invalid to", from: "2026-02-01", to: "2026/02/28", want: `invalid --to date "2026/02/28": expected YYYY-MM-DD`},
		{name: "reversed", from: "2026-03-01", to: "2026-02-28", want: "--from must not be after --to"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateDateRange(tc.from, tc.to)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("ValidateDateRange(%q, %q) = %v, want nil", tc.from, tc.to, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateDateRange(%q, %q) = %v, want %q", tc.from, tc.to, err, tc.want)
			}
		})
	}
}
