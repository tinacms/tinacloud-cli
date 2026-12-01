package activity

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"tina.io/tinacloud-cli/internal/auth"
	"tina.io/tinacloud-cli/internal/config"
	"tina.io/tinacloud-cli/internal/domain"
	"tina.io/tinacloud-cli/internal/utils"
)

const activityResponse = `{
	"from": "2026-10-01",
	"to": "2026-10-31",
	"total": 12,
	"days": [
		{"day": "2026-10-03", "count": 5, "projects": [{"projectId": "p1", "orgId": "o1", "count": 3}, {"projectId": "p2", "orgId": "o1", "count": 2}]},
		{"day": "2026-10-09", "count": 0, "projects": []},
		{"day": "2026-10-14", "count": 7, "projects": [{"projectId": "p1", "orgId": "o1", "count": 6}, {"projectId": "p2", "orgId": "o1", "count": 1}]}
	]
}`

func setupTokens(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := auth.SaveTokens(auth.TokenCache{
		AccessToken: "access-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	output, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	stdout := os.Stdout
	os.Stdout = output
	runErr := fn()
	os.Stdout = stdout
	data, err := os.ReadFile(output.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data), runErr
}

func TestCommandActivity(t *testing.T) {
	setupTokens(t)

	requests := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r
		fmt.Fprint(w, activityResponse)
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	wantFrom, wantTo, err := resolveDateRange("last-7-days", "", "", true, false, false, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		flags []string
		check func(t *testing.T, output string)
	}{
		{
			name: "text",
			check: func(t *testing.T, output string) {
				for _, want := range []string{
					"Activity 2026-10-01 to 2026-10-31: 12 changes\n\nProjects:\n",
					"  - p1 (org o1): 9\n",
					"  - p2 (org o1): 3\n",
					"\nDays:\n  - 2026-10-03: 5\n  - 2026-10-14: 7\n",
				} {
					if !strings.Contains(output, want) {
						t.Errorf("output = %q, want it to contain %q", output, want)
					}
				}
				if strings.Contains(output, "2026-10-09") {
					t.Errorf("output = %q, want days with no activity omitted", output)
				}
			},
		},
		{
			name:  "json",
			flags: []string{"--json"},
			check: func(t *testing.T, output string) {
				var got struct {
					Activity domain.GetActivityResponse `json:"activity"`
				}
				if err := json.Unmarshal([]byte(output), &got); err != nil {
					t.Fatalf("output is not JSON: %v\n%s", err, output)
				}
				if got.Activity.Total != 12 || len(got.Activity.Days) != 3 {
					t.Errorf("activity = %+v, want total 12 across 3 days", got.Activity)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"--period", "last-7-days"}, tc.flags...)
			output, err := captureStdout(t, func() error {
				return Command(cfg).Dispatch(args, []string{"activity"})
			})
			if err != nil {
				t.Fatalf("Dispatch() = %v", err)
			}

			r := <-requests
			if r.Method != http.MethodGet || r.URL.Path != "/contributions/me/" {
				t.Errorf("request = %s %s, want GET /contributions/me/", r.Method, r.URL.Path)
			}
			if got := r.URL.Query().Get("from"); got != wantFrom {
				t.Errorf("from = %q, want %q", got, wantFrom)
			}
			if got := r.URL.Query().Get("to"); got != wantTo {
				t.Errorf("to = %q, want %q", got, wantTo)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
				t.Errorf("Authorization = %q, want Bearer access-token", got)
			}

			tc.check(t, output)
		})
	}
}

func TestCommandRejectsInvalidPeriodBeforeRequest(t *testing.T) {
	setupTokens(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected HTTP request")
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	err := Command(cfg).Dispatch([]string{"--period", "next-week"}, nil)
	if err == nil || !strings.Contains(err.Error(), "unsupported period: next-week") {
		t.Errorf("Dispatch() = %v, want unsupported period error", err)
	}
}

func TestCommandRequiresLogin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected HTTP request")
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	err := Command(cfg).Dispatch(nil, nil)
	if !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("Dispatch() = %v, want %v", err, auth.ErrUnauthenticated)
	}
}

func TestCommandReportsServerError(t *testing.T) {
	setupTokens(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"Forbidden"}`)
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	err := Command(cfg).Dispatch(nil, nil)
	if err == nil || !strings.Contains(err.Error(), "'403'") {
		t.Errorf("Dispatch() = %v, want 403 error", err)
	}
}

func TestProjectTotals(t *testing.T) {
	days := []domain.DailyCount{
		{Day: "2026-10-03", Count: 5, Projects: []domain.ProjectCount{
			{ProjectID: "p1", OrgID: "o1", Count: 3},
			{ProjectID: "p2", OrgID: "o1", Count: 2},
		}},
		{Day: "2026-10-09", Count: 0},
		{Day: "2026-10-14", Count: 8, Projects: []domain.ProjectCount{
			{ProjectID: "p1", OrgID: "o1", Count: 6},
			{ProjectID: "p1", OrgID: "o2", Count: 2},
		}},
	}

	got := projectTotals(days)
	// projectTotals builds from a map, so its order is not defined.
	slices.SortFunc(got, func(a, b ProjectTotal) int {
		return cmp.Or(cmp.Compare(a.ProjectID, b.ProjectID), cmp.Compare(a.OrgID, b.OrgID))
	})
	want := []ProjectTotal{
		{ProjectID: "p1", OrgID: "o1", Count: 9},
		{ProjectID: "p1", OrgID: "o2", Count: 2},
		{ProjectID: "p2", OrgID: "o1", Count: 2},
	}
	if !slices.Equal(got, want) {
		t.Errorf("projectTotals() = %+v, want %+v", got, want)
	}

	if got := projectTotals(nil); len(got) != 0 {
		t.Errorf("projectTotals(nil) = %+v, want empty", got)
	}
}

func TestCommandProjectNames(t *testing.T) {
	setupTokens(t)
	const org1 = "11111111-1111-4111-8111-111111111111"
	const org2 = "22222222-2222-4222-8222-222222222222"
	activity := `{"days":[{"projects":[{"projectId":"p1","orgId":"` + org1 + `","count":1},{"projectId":"p2","orgId":"` + org2 + `","count":2},{"projectId":"p3","orgId":"` + org2 + `","count":3}]}]}`
	for _, tc := range []struct {
		name, activity, projects string
		status                   int
		want                     []string
		lookups                  int
	}{
		{name: "multiple organisations", activity: activity, projects: `[{"id":"p1","name":"Site one"},{"id":"p2","name":"Site two"}]`, status: http.StatusOK, want: []string{"Site one (org " + org1 + "): 1", "Site two (org " + org2 + "): 2", "p3 (org " + org2 + "): 3"}, lookups: 2},
		{name: "lookup failure", activity: activity, status: http.StatusForbidden, want: []string{"p1 (org " + org1 + "): 1", "p2 (org " + org2 + "): 2"}, lookups: 2},
		{name: "empty activity", activity: `{"days":[]}`, status: http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths := make(chan string, 10)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				paths <- r.URL.Path
				if r.Header.Get("Authorization") != "Bearer access-token" {
					t.Error("missing access token")
				}
				switch r.URL.Path {
				case "/contributions/me/":
					fmt.Fprint(w, tc.activity)
				case "/v2/organizations/" + org1 + "/apps", "/v2/organizations/" + org2 + "/apps":
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.projects)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
				}
			}))
			defer server.Close()
			cfg := config.Config{}
			cfg.TinaCloud.ContentEndpoint = server.URL
			cfg.TinaCloud.IdentityEndpoint = server.URL
			output, err := captureStdout(t, func() error { return Command(cfg).Dispatch(nil, nil) })
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(output, want) {
					t.Errorf("output = %q, want %q", output, want)
				}
			}
			close(paths)
			lookups := make(map[string]int)
			for path := range paths {
				if path != "/contributions/me/" {
					lookups[path]++
				}
			}
			if len(lookups) != tc.lookups {
				t.Errorf("project lookups = %v, want %d distinct organisations", lookups, tc.lookups)
			}
			for path, count := range lookups {
				if count != 1 {
					t.Errorf("project lookup %s called %d times, want once", path, count)
				}
			}
		})
	}
}

func TestResolveDateRangePeriods(t *testing.T) {
	// Wednesday in a leap year.
	now := time.Date(2024, time.March, 13, 15, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		period, from, to string
	}{
		{period: "today", from: "2024-03-13", to: "2024-03-13"},
		{period: "yesterday", from: "2024-03-12", to: "2024-03-12"},
		{period: "last-7-days", from: "2024-03-07", to: "2024-03-13"},
		{period: "last-30-days", from: "2024-02-13", to: "2024-03-13"},
		{period: "this-week", from: "2024-03-11", to: "2024-03-13"},
		{period: "last-week", from: "2024-03-04", to: "2024-03-10"},
		{period: "this-month", from: "2024-03-01", to: "2024-03-13"},
		{period: "last-month", from: "2024-02-01", to: "2024-02-29"},
		{period: "3-months", from: "2024-01-01", to: "2024-03-13"},
		{period: "12-months", from: "2023-04-01", to: "2024-03-13"},
		{period: "this-year", from: "2024-01-01", to: "2024-03-13"},
		{period: "last-year", from: "2023-01-01", to: "2023-12-31"},
	} {
		t.Run(tc.period, func(t *testing.T) {
			from, to, err := resolveDateRange(tc.period, "", "", true, false, false, now)
			if err != nil || from != tc.from || to != tc.to {
				t.Errorf("resolveDateRange(%q) = %q, %q, %v; want %q, %q, nil", tc.period, from, to, err, tc.from, tc.to)
			}
		})
	}

	for _, tc := range []struct {
		name, period, from, to string
		now                    time.Time
	}{
		{name: "this-week on Sunday", period: "this-week", now: time.Date(2024, time.March, 17, 9, 0, 0, 0, time.UTC), from: "2024-03-11", to: "2024-03-17"},
		{name: "this-week on Monday", period: "this-week", now: time.Date(2024, time.March, 11, 9, 0, 0, 0, time.UTC), from: "2024-03-11", to: "2024-03-11"},
		{name: "last-week on Sunday", period: "last-week", now: time.Date(2024, time.March, 17, 9, 0, 0, 0, time.UTC), from: "2024-03-04", to: "2024-03-10"},
		{name: "last-month in January", period: "last-month", now: time.Date(2025, time.January, 15, 9, 0, 0, 0, time.UTC), from: "2024-12-01", to: "2024-12-31"},
		{name: "yesterday on January 1", period: "yesterday", now: time.Date(2025, time.January, 1, 9, 0, 0, 0, time.UTC), from: "2024-12-31", to: "2024-12-31"},
		{name: "today uses the UTC date ahead of UTC", period: "today", now: time.Date(2024, time.March, 14, 0, 30, 0, 0, time.FixedZone("UTC+10", 10*60*60)), from: "2024-03-13", to: "2024-03-13"},
		{name: "today uses the UTC date behind UTC", period: "today", now: time.Date(2024, time.March, 13, 22, 0, 0, 0, time.FixedZone("UTC-5", -5*60*60)), from: "2024-03-14", to: "2024-03-14"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			from, to, err := resolveDateRange(tc.period, "", "", true, false, false, tc.now)
			if err != nil || from != tc.from || to != tc.to {
				t.Errorf("resolveDateRange(%q, %v) = %q, %q, %v; want %q, %q, nil", tc.period, tc.now, from, to, err, tc.from, tc.to)
			}
		})
	}

	if _, _, err := resolveDateRange("invalid", "", "", true, false, false, now); err == nil {
		t.Error("resolveDateRange(invalid) succeeded, want error")
	}
}

func TestCommandSendsFromAndTo(t *testing.T) {
	setupTokens(t)
	requests := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r
		fmt.Fprint(w, activityResponse)
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	_, err := captureStdout(t, func() error {
		return Command(cfg).Dispatch([]string{"--from", "2026-10-01", "--to", "2026-10-31"}, nil)
	})
	if err != nil {
		t.Fatalf("Dispatch() = %v", err)
	}

	r := <-requests
	if got := r.URL.Query().Get("from"); got != "2026-10-01" {
		t.Errorf("from = %q, want 2026-10-01", got)
	}
	if got := r.URL.Query().Get("to"); got != "2026-10-31" {
		t.Errorf("to = %q, want 2026-10-31", got)
	}
}

func TestCommandRejectsInvalidDateRangeBeforeRequest(t *testing.T) {
	setupTokens(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected HTTP request")
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"period with from", []string{"--period", "today", "--from", "2026-10-01", "--to", "2026-10-31"}, "--period cannot be combined with --from or --to"},
		{"from without to", []string{"--from", "2026-10-01"}, "--from and --to must be used together"},
		{"to without from", []string{"--to", "2026-10-31"}, "--from and --to must be used together"},
		{"invalid from", []string{"--from", "01/10/2026", "--to", "2026-10-31"}, `invalid --from date "01/10/2026"`},
		{"invalid to", []string{"--from", "2026-10-01", "--to", "Oct 31"}, `invalid --to date "Oct 31"`},
		{"from after to", []string{"--from", "2026-10-31", "--to", "2026-10-01"}, "--from must not be after --to"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Command(cfg).Dispatch(tc.args, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Dispatch(%v) = %v, want error containing %q", tc.args, err, tc.want)
			}
		})
	}
}

func TestCommandReturnsDateRangeErrorsAsJSON(t *testing.T) {
	setupTokens(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected HTTP request")
	}))
	defer server.Close()
	cfg := config.Config{}
	cfg.TinaCloud.ContentEndpoint = server.URL

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"invalid period", []string{"--json", "--period", "next-week"}, "failed to parse time period: unsupported period: next-week"},
		{"from without to", []string{"--json", "--from", "2026-10-01"}, "--from and --to must be used together"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stderr, err := os.CreateTemp(t.TempDir(), "stderr")
			if err != nil {
				t.Fatal(err)
			}
			defer stderr.Close()
			original := os.Stderr
			os.Stderr = stderr
			err = Command(cfg).Dispatch(tc.args, nil)
			os.Stderr = original

			var outputErr *utils.OutputError
			if !errors.As(err, &outputErr) {
				t.Errorf("Dispatch(%v) = %v, want *utils.OutputError", tc.args, err)
			}

			data, readErr := os.ReadFile(stderr.Name())
			if readErr != nil {
				t.Fatal(readErr)
			}
			var got struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("stderr is not JSON: %v\n%s", err, data)
			}
			if got.Error != tc.want {
				t.Errorf("error = %q, want %q", got.Error, tc.want)
			}
		})
	}
}
