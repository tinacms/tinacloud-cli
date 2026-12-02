package create

import (
	"slices"
	"testing"

	"tina.io/tinacloud-cli/internal/domain"
)

func TestAccessForType(t *testing.T) {
	for tokenType, want := range map[string][]string{"read-only": {"db:read"}, "search": {"search:write"}} {
		got, err := accessForType(tokenType)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("accessForType(%q) = %v, %v, want %v", tokenType, got, err, want)
		}
	}
	if _, err := accessForType("admin"); err == nil {
		t.Error("accessForType(admin) = nil error, want error")
	}
}

func TestFindToken(t *testing.T) {
	tokens := []domain.Token{
		{Data: "a", Name: "Vercel", Access: []string{"search:write"}},
		{Data: "b", Name: "Vercel", Access: []string{"db:read"}},
		{Data: "c", Name: "Other", Access: []string{"db:read"}},
	}

	if got, ok := findToken(tokens, "Vercel", []string{"db:read"}); !ok || got.Data != "b" {
		t.Errorf("findToken(Vercel, db:read) = %+v, %v, want token b", got, ok)
	}
	if _, ok := findToken(tokens, "Missing", []string{"db:read"}); ok {
		t.Error("findToken(Missing) matched, want no match")
	}
	if _, ok := findToken(tokens, "Other", []string{"search:write"}); ok {
		t.Error("findToken with different access matched, want no match")
	}
}

func TestSameSet(t *testing.T) {
	if !sameSet([]string{"main", "dev"}, []string{"dev", "main"}) {
		t.Error("sameSet ignores order, want true")
	}
	if sameSet([]string{"*"}, []string{"main"}) {
		t.Error("sameSet(*, main) = true, want false")
	}
}
