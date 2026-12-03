package leaderboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"tina.io/tinacloud-cli/internal/auth"
	"tina.io/tinacloud-cli/internal/config"
	requestapi "tina.io/tinacloud-cli/internal/requests"
	"tina.io/tinacloud-cli/internal/utils"
)

func TestCommandLeaderboard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := auth.SaveTokens(auth.TokenCache{
		AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	requests := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r
		fmt.Fprint(w, `{"entries":[{"rank":1,"name":"Active User","count":3},{"rank":2,"name":"Inactive User","count":0}]}`)
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	for _, tc := range []struct {
		name         string
		flags        []string
		wantInactive bool
	}{
		{name: "default"},
		{name: "all", flags: []string{"--all"}, wantInactive: true},
		{name: "json", flags: []string{"--json"}},
		{name: "json all", flags: []string{"--json", "--all"}, wantInactive: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, err := os.CreateTemp(t.TempDir(), "output")
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()
			stdout := os.Stdout
			os.Stdout = output
			defer func() { os.Stdout = stdout }()

			args := append([]string{"--org-id", "11111111-1111-4111-8111-111111111111", "--from", "2025-02-03", "--to", "2025-02-20"}, tc.flags...)
			if err := Command(cfg, requestapi.Organization).Dispatch(args, []string{"org", "leaderboard"}); err != nil {
				t.Fatalf("Dispatch() = %v", err)
			}
			r := <-requests
			if r.Method != http.MethodGet || r.URL.Path != "/leaderboard/org/11111111-1111-4111-8111-111111111111" || r.URL.Query().Get("from") != "2025-02-03" || r.URL.Query().Get("to") != "2025-02-20" {
				t.Errorf("request = %s %s, want leaderboard for 2025-02-03 through 2025-02-20", r.Method, r.URL.String())
			}
			if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
				t.Errorf("Authorization = %q, want Bearer access-token", got)
			}
			data, err := os.ReadFile(output.Name())
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "Active User") || strings.Contains(string(data), "Inactive User") != tc.wantInactive {
				t.Errorf("output = %s, want active user and inactive user included = %t", data, tc.wantInactive)
			}
		})
	}
}

func TestCommandRequiresBothDates(t *testing.T) {
	for _, flags := range [][]string{{"--from", "2025-01-01"}, {"--to", "2025-01-31"}} {
		err := Command(config.Config{}, requestapi.Organization).Dispatch(flags, nil)
		if err == nil || err.Error() != "--from and --to must be used together" {
			t.Errorf("Dispatch(%v) = %v, want paired date error", flags, err)
		}
	}
}

func TestCommandRejectsInvalidDatesBeforeRequest(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := auth.SaveTokens(auth.TokenCache{AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected HTTP request")
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	for _, tc := range []struct {
		name, from, to, want string
	}{
		{name: "invalid from", from: "2026-02-30", to: "2026-03-01", want: "invalid --from date"},
		{name: "invalid to", from: "2026-02-01", to: "2026-02-30", want: "invalid --to date"},
		{name: "reversed", from: "2026-03-01", to: "2026-02-28", want: "--from must not be after --to"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"--org-id", "11111111-1111-4111-8111-111111111111", "--from", tc.from, "--to", tc.to}
			err := Command(cfg, requestapi.Organization).Dispatch(args, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Dispatch(%v) = %v, want error containing %q", args, err, tc.want)
			}
		})
	}
}

func TestCommandDefaultDatesUseUTC(t *testing.T) {
	original := time.Local
	defer func() { time.Local = original }()
	offset := -12 * 60 * 60
	if time.Now().UTC().Hour() >= 10 {
		offset = 14 * 60 * 60
	}
	time.Local = time.FixedZone("test", offset)
	before := time.Now().UTC()
	cmd := Command(config.Config{}, requestapi.Organization)
	after := time.Now().UTC()
	for _, tc := range []struct {
		flag, before, after string
	}{
		{flag: "to", before: before.Format(time.DateOnly), after: after.Format(time.DateOnly)},
		{flag: "from", before: before.AddDate(0, 0, 1-before.Day()).Format(time.DateOnly), after: after.AddDate(0, 0, 1-after.Day()).Format(time.DateOnly)},
	} {
		got := cmd.Flags.Lookup(tc.flag).DefValue
		if got != tc.before && got != tc.after {
			t.Errorf("default --%s = %q, want %q or %q", tc.flag, got, tc.before, tc.after)
		}
	}
}

func TestCommandPeriod(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := auth.SaveTokens(auth.TokenCache{AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	requests := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r
		fmt.Fprint(w, `{"entries":[]}`)
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	now := time.Date(2025, time.January, 31, 12, 0, 0, 0, time.UTC)
	for _, period := range []string{"today", "yesterday", "last-7-days", "last-30-days", "this-week", "last-week", "this-month", "last-month", "3-months", "12-months", "this-year", "last-year"} {
		t.Run(period, func(t *testing.T) {
			if err := commandAt(cfg, requestapi.Organization, now).Dispatch([]string{"--org-id", "11111111-1111-4111-8111-111111111111", "--period", period, "--json"}, nil); err != nil {
				t.Fatal(err)
			}
			r := <-requests
			from, to, err := utils.PeriodRange(period, now)
			if err != nil {
				t.Fatal(err)
			}
			if r.URL.Query().Get("from") != from || r.URL.Query().Get("to") != to {
				t.Errorf("request = %s, want from=%s and to=%s", r.URL, from, to)
			}
		})
	}
	if err := Command(cfg, requestapi.Organization).Dispatch([]string{"--period", "invalid"}, nil); err == nil || !strings.Contains(err.Error(), "failed to parse time period: unsupported period: invalid (valid periods:") {
		t.Errorf("Dispatch(invalid period) = %v, want supported periods error", err)
	}
	for _, flags := range [][]string{{"--period", "this-month", "--from", "2025-01-01"}, {"--period", "this-month", "--to", "2025-01-01"}} {
		if err := Command(cfg, requestapi.Organization).Dispatch(flags, nil); err == nil {
			t.Errorf("Dispatch(%v) succeeded, want error", flags)
		}
	}
}

func TestProjectLeaderboard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := auth.SaveTokens(auth.TokenCache{AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir+"/tina", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/tina/tinacloud.json", []byte(`{"org_id":"22222222-2222-4222-8222-222222222222","project_id":"11111111-1111-4111-8111-111111111111"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/leaderboard/project/11111111-1111-4111-8111-111111111111" {
			t.Errorf("request path = %q, want configured project leaderboard", r.URL.Path)
		}
		fmt.Fprint(w, `{"entries":[]}`)
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL
	if err := Command(cfg, requestapi.Project).Dispatch([]string{"--json"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/tina/tinacloud.json", []byte(`{"org_id":"22222222-2222-4222-8222-222222222222"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Command(cfg, requestapi.Project).Dispatch(nil, nil); err == nil || err.Error() != "project ID is required" {
		t.Errorf("Dispatch() = %v, want project ID required", err)
	}
}

func TestProjectLeaderboardLanding(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := auth.SaveTokens(auth.TokenCache{AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, landing, wantBranch string
		json                      bool
	}{
		{name: "text", landing: `{"at":1735689600000,"branch":"feature","contributors":[{"userId":"1","name":"Alice","formerMember":true},{"userId":"2","name":null,"formerMember":true},{"userId":"3","name":null,"formerMember":false},{"userId":"4","name":"","formerMember":true},{"userId":"5","name":"","formerMember":false}]}`, wantBranch: "feature"},
		{name: "missing branch", landing: `{"at":1735689600000,"contributors":[{"userId":"1","name":"Alice","formerMember":true},{"userId":"2","name":null,"formerMember":true},{"userId":"3","name":null,"formerMember":false},{"userId":"4","name":"","formerMember":true},{"userId":"5","name":"","formerMember":false}]}`, wantBranch: "default branch"},
		{name: "json", landing: `{"at":1735689600000,"branch":"feature","contributors":[{"userId":"1","name":"Alice","formerMember":false},{"userId":"2","name":null,"formerMember":true},{"userId":"3","name":null,"formerMember":false}]}`, json: true},
		{name: "missing", landing: "null"},
		{name: "missing json", landing: "null", json: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"entries":[{"rank":1,"name":"Alice","formerMember":true,"count":1},{"rank":2,"name":"","formerMember":true,"count":1},{"rank":3,"name":"","formerMember":false,"count":1}],"landing":%s}`, tc.landing)
			}))
			defer server.Close()
			cfg := config.Config{}
			cfg.TinaCloud.ContentEndpoint = server.URL
			output, err := os.CreateTemp(t.TempDir(), "output")
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()
			stdout := os.Stdout
			os.Stdout = output
			defer func() { os.Stdout = stdout }()
			args := []string{"--project-id", "11111111-1111-4111-8111-111111111111"}
			if tc.json {
				args = append(args, "--json")
			}
			if err := Command(cfg, requestapi.Project).Dispatch(args, nil); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(output.Name())
			if err != nil {
				t.Fatal(err)
			}
			if tc.json {
				var got map[string]json.RawMessage
				if err := json.Unmarshal(data, &got); err != nil {
					t.Fatal(err)
				}
				var actual, want any
				if tc.landing != "null" {
					if err := json.Unmarshal(got["landing"], &actual); err != nil {
						t.Fatal(err)
					}
					if err := json.Unmarshal([]byte(tc.landing), &want); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(actual, want) {
						t.Errorf("landing = %s, want %s", got["landing"], tc.landing)
					}
				} else if _, ok := got["landing"]; ok {
					t.Errorf("output = %s, want landing omitted", data)
				}
			} else {
				want := "Last landed on " + tc.wantBranch + " at 2025-01-01T00:00:00Z by Alice, Former member, Unknown member, Former member, Unknown member"
				if (tc.landing != "null" && !strings.Contains(string(data), want)) || (tc.landing == "null" && strings.Contains(string(data), "Last landed")) {
					t.Errorf("output = %s, want landing line present = %t", data, tc.landing != "null")
				}
				for _, name := range []string{"Alice", "Former member", "Unknown member"} {
					if !strings.Contains(string(data), ".  "+name+"  ") {
						t.Errorf("output = %s, want table entry for %q", data, name)
					}
				}
			}
		})
	}
}

func TestComparison(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := auth.SaveTokens(auth.TokenCache{AccessToken: "token", RefreshToken: "refresh", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name                         string
		target                       requestapi.LeaderboardTarget
		flags                        []string
		queryFrom, queryTo, response string
		wantComparison, wantInactive bool
	}{
		{name: "preset organization", target: requestapi.Organization, flags: []string{"--compare"}, queryFrom: "2026-10-01", queryTo: "2026-10-05", response: `"compareFrom":"2026-10-01","compareTo":"2026-10-05",`, wantComparison: true},
		{name: "explicit project", target: requestapi.Project, flags: []string{"--compare-from", "2026-09-01", "--compare-to", "2026-09-30", "--all"}, queryFrom: "2026-09-01", queryTo: "2026-09-30", response: `"compareFrom":"2026-09-01","compareTo":"2026-09-30",`, wantComparison: true, wantInactive: true},
		{name: "three month preset", target: requestapi.Project, flags: []string{"--period", "3-months", "--compare"}, queryFrom: "2026-06-01", queryTo: "2026-08-31", response: `"compareFrom":"2026-06-01","compareTo":"2026-08-31",`, wantComparison: true},
		{name: "response controls columns", target: requestapi.Organization, flags: []string{"--compare"}, queryFrom: "2026-10-01", queryTo: "2026-10-05"},
		{name: "json", target: requestapi.Project, flags: []string{"--compare", "--json"}, queryFrom: "2026-10-01", queryTo: "2026-10-05", response: `"compareFrom":"2026-10-01","compareTo":"2026-10-05",`, wantComparison: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("compareFrom") != tc.queryFrom || r.URL.Query().Get("compareTo") != tc.queryTo {
					t.Errorf("query = %s, want %s to %s", r.URL.RawQuery, tc.queryFrom, tc.queryTo)
				}

				fmt.Fprintf(w, `{%s"entries":[{"rank":2,"name":"Bob","count":17,"previousCount":20},{"rank":1,"name":"Alice","count":42,"previousCount":30},{"rank":3,"name":"Inactive","count":0,"previousCount":5}]}`, tc.response)
			}))
			defer server.Close()

			cfg := config.Config{}
			cfg.TinaCloud.ContentEndpoint = server.URL

			output, err := os.CreateTemp(t.TempDir(), "output")
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()

			stdout := os.Stdout
			os.Stdout = output
			defer func() { os.Stdout = stdout }()

			idFlag := "--org-id"
			if tc.target == requestapi.Project {
				idFlag = "--project-id"
			}

			args := append([]string{idFlag, "11111111-1111-4111-8111-111111111111"}, tc.flags...)
			if err := commandAt(cfg, tc.target, time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)).Dispatch(args, nil); err != nil {
				t.Fatal(err)
			}

			data, err := os.ReadFile(output.Name())
			if err != nil {
				t.Fatal(err)
			}
			got := string(data)

			if strings.Contains(got, "Inactive") != tc.wantInactive {
				t.Errorf("output = %s, inactive present = %t", got, tc.wantInactive)
			}

			if strings.Index(got, "Alice") > strings.Index(got, "Bob") {
				t.Errorf("output = %s, want current rank order", got)
			}

			if strings.Contains(strings.Join(tc.flags, " "), "--json") {
				if !strings.Contains(got, `"compareFrom"`) || !strings.Contains(got, `"previousCount":30`) {
					t.Errorf("output = %s, missing comparison JSON", got)
				}
			} else if tc.wantComparison {
				if !strings.Contains(got, "compared with "+tc.queryFrom+" to "+tc.queryTo) || !strings.Contains(got, "+12") || !strings.Contains(got, "-3") {
					t.Errorf("output = %s, missing comparison", got)
				}
			} else if strings.Contains(got, "compared with") || strings.Contains(got, "+12") {
				t.Errorf("output = %s, unexpected comparison", got)
			}
		})
	}
}

func TestComparisonValidation(t *testing.T) {
	for _, target := range []requestapi.LeaderboardTarget{requestapi.Organization, requestapi.Project} {
		for _, flags := range [][]string{{"--compare-from", "2026-01-01"}, {"--compare-to", "2026-01-31"}, {"--compare-from", "2026-02-30", "--compare-to", "2026-03-01"}, {"--compare-from", "2026-03-01", "--compare-to", "2026-02-01"}} {
			if err := Command(config.Config{}, target).Dispatch(flags, nil); err == nil || (!strings.Contains(err.Error(), "compare-from and --compare-to") && !strings.Contains(err.Error(), "invalid comparison range")) {
				t.Errorf("Dispatch(%v) = %v, want comparison validation error", flags, err)
			}
		}
	}

	flags := []string{"--compare=false", "--compare-from", "2026-01-01", "--compare-to", "2026-01-31"}
	if err := Command(config.Config{}, requestapi.Organization).Dispatch(flags, nil); err == nil || !strings.Contains(err.Error(), "--compare=false cannot be combined") {
		t.Errorf("Dispatch(%v) = %v, want conflicting flags error", flags, err)
	}
}

func TestComparisonRange(t *testing.T) {
	for _, tc := range []struct {
		period, from, to, wantFrom, wantTo string
		custom                             bool
	}{
		{period: "this-month", from: "2026-11-01", to: "2026-11-05", wantFrom: "2026-10-01", wantTo: "2026-10-05"},
		{period: "this-month", from: "2026-03-01", to: "2026-03-31", wantFrom: "2026-02-01", wantTo: "2026-02-28"},
		{period: "this-month", from: "2024-03-01", to: "2024-03-31", wantFrom: "2024-02-01", wantTo: "2024-02-29"},
		{period: "last-month", from: "2024-02-01", to: "2024-02-29", wantFrom: "2024-01-01", wantTo: "2024-01-31"},
		{period: "today", from: "2026-11-05", to: "2026-11-05", wantFrom: "2026-11-04", wantTo: "2026-11-04"},
		{period: "yesterday", from: "2026-11-04", to: "2026-11-04", wantFrom: "2026-11-03", wantTo: "2026-11-03"},
		{period: "this-week", from: "2026-11-02", to: "2026-11-05", wantFrom: "2026-10-26", wantTo: "2026-10-29"},
		{period: "last-week", from: "2026-10-26", to: "2026-11-01", wantFrom: "2026-10-19", wantTo: "2026-10-25"},
		{period: "3-months", from: "2026-09-01", to: "2026-11-05", wantFrom: "2026-06-01", wantTo: "2026-08-31"},
		{period: "12-months", from: "2025-12-01", to: "2026-11-05", wantFrom: "2024-12-01", wantTo: "2025-11-30"},
		{period: "this-year", from: "2026-01-01", to: "2026-11-05", wantFrom: "2025-01-01", wantTo: "2025-11-05"},
		{period: "this-year", from: "2024-01-01", to: "2024-02-29", wantFrom: "2023-01-01", wantTo: "2023-02-28"},
		{period: "last-year", from: "2025-01-01", to: "2025-12-31", wantFrom: "2024-01-01", wantTo: "2024-12-31"},
		{period: "last-7-days", from: "2026-10-30", to: "2026-11-05", wantFrom: "2026-10-23", wantTo: "2026-10-29"},
		{period: "last-30-days", from: "2026-10-07", to: "2026-11-05", wantFrom: "2026-09-07", wantTo: "2026-10-06"},
		{custom: true, from: "2026-11-01", to: "2026-11-05", wantFrom: "2026-10-27", wantTo: "2026-10-31"},
	} {
		from, to := comparisonRange(tc.period, tc.from, tc.to, tc.custom)
		if from != tc.wantFrom || to != tc.wantTo {
			t.Errorf("comparisonRange(%s, %s, %s) = %s, %s; want %s, %s", tc.period, tc.from, tc.to, from, to, tc.wantFrom, tc.wantTo)
		}
	}
}
