package activity

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"text/tabwriter"
	"time"

	"tina.io/tinacloud-cli/internal/auth"
	"tina.io/tinacloud-cli/internal/command"
	"tina.io/tinacloud-cli/internal/config"
	"tina.io/tinacloud-cli/internal/domain"
	"tina.io/tinacloud-cli/internal/httpclient"
	"tina.io/tinacloud-cli/internal/requests"
	"tina.io/tinacloud-cli/internal/utils"
)

type activityJSONOutput struct {
	Activity domain.GetActivityResponse `json:"activity"`
}

type ProjectTotal struct {
	ProjectID string
	Name      string
	OrgID     string
	Count     int
}

func Command(cfg config.Config) *command.Command {
	flagSet := flag.NewFlagSet("configure", flag.ContinueOnError)
	var periodFlag = flagSet.String("period", "last-month", "UTC calendar period: today, yesterday, last-7-days, last-30-days, this-week, last-week, this-month, last-month, this-year, or last-year")
	var fromFlag = flagSet.String("from", "", "Start date (YYYY-MM-DD, UTC); must be used with --to")
	var toFlag = flagSet.String("to", "", "End date (YYYY-MM-DD, UTC); must be used with --from")
	var jsonFlag = flagSet.Bool("json", false, "Print the result as JSON")

	return &command.Command{
		Name:        "activity",
		Description: "Display your TinaCloud contributions",
		Flags:       flagSet,
		Run: func(args []string) error {
			var periodSet, fromSet, toSet bool
			flagSet.Visit(func(f *flag.Flag) {
				periodSet = periodSet || f.Name == "period"
				fromSet = fromSet || f.Name == "from"
				toSet = toSet || f.Name == "to"
			})
			from, to, err := resolveDateRange(*periodFlag, *fromFlag, *toFlag, periodSet, fromSet, toSet, time.Now())
			if err != nil {
				if *jsonFlag {
					return utils.WriteJSONResult(nil, err)
				}
				return err
			}

			out, accessToken, err := runActivity(cfg, from, to)
			if *jsonFlag {
				return utils.WriteJSONResult(out, err)
			}
			if err != nil {
				return err
			}

			writer := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

			a := out.Activity
			fmt.Fprintf(writer, "Activity %s to %s: %d changes\n", a.From, a.To, a.Total)
			fmt.Fprintln(writer, "Projects:")
			totals := projectTotals(a.Days)
			addProjectNames(totals, cfg.TinaCloud.IdentityEndpoint, accessToken)
			for _, p := range totals {
				fmt.Fprintf(writer, "\t- %s (org %s): %d\n", p.Name, p.OrgID, p.Count)
			}
			fmt.Fprintln(writer, "Days:")
			for _, d := range a.Days {
				if d.Count == 0 {
					continue
				}
				fmt.Fprintf(writer, "\t- %s: %d\n", d.Day, d.Count)
			}

			if err := writer.Flush(); err != nil {
				return fmt.Errorf("failed to flush writer: %w", err)
			}
			return nil
		},
	}
}

func projectTotals(days []domain.DailyCount) []ProjectTotal {
	totals := make(map[string]*ProjectTotal)

	for _, day := range days {
		for _, project := range day.Projects {
			key := project.ProjectID + ":" + project.OrgID

			if _, exists := totals[key]; !exists {
				totals[key] = &ProjectTotal{
					ProjectID: project.ProjectID,
					OrgID:     project.OrgID,
				}
			}

			totals[key].Count += project.Count
		}
	}

	result := make([]ProjectTotal, 0, len(totals))

	for _, total := range totals {
		result = append(result, *total)
	}

	return result
}

func addProjectNames(totals []ProjectTotal, endpoint, accessToken string) {
	names := make(map[string]map[string]string)
	for i := range totals {
		orgID := totals[i].OrgID
		if _, fetched := names[orgID]; !fetched {
			names[orgID] = make(map[string]string)
			if projects, err := requests.GetProjects(endpoint, accessToken, orgID); err == nil {
				for _, p := range projects {
					names[orgID][p.ID] = p.Name
				}
			}
		}
		totals[i].Name = cmp.Or(names[orgID][totals[i].ProjectID], totals[i].ProjectID)
	}
}

func resolveDateRange(period, from, to string, periodSet, fromSet, toSet bool, now time.Time) (string, string, error) {
	if periodSet && (fromSet || toSet) {
		return "", "", errors.New("--period cannot be combined with --from or --to")
	}
	if fromSet != toSet {
		return "", "", errors.New("--from and --to must be used together")
	}
	if !fromSet {
		from, to, err := ParsePeriod(period, now)
		if err != nil {
			return "", "", fmt.Errorf("failed to parse time period: %w", err)
		}
		return from, to, nil
	}

	if err := utils.ValidateDateRange(from, to); err != nil {
		return "", "", err
	}
	return from, to, nil
}

func runActivity(cfg config.Config, from, to string) (activityJSONOutput, string, error) {
	tokens, err := auth.TokensFromCache(cfg)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, httpclient.ErrUnauthorized) {
			return activityJSONOutput{}, "", err
		}
		return activityJSONOutput{}, "", fmt.Errorf("failed to initialize auth client: %w", err)
	}

	activity, err := requests.GetActivity(cfg.TinaCloud.ContentEndpoint, tokens.AccessToken, to, from)
	if err != nil {
		return activityJSONOutput{}, "", err
	}

	return activityJSONOutput{
		Activity: activity,
	}, tokens.AccessToken, nil
}

var activityPeriods = []string{"today", "yesterday", "last-7-days", "last-30-days", "this-week", "last-week", "this-month", "last-month", "this-year", "last-year"}

func ParsePeriod(period string, now time.Time) (string, string, error) {
	if !slices.Contains(activityPeriods, period) {
		return "", "", fmt.Errorf("unsupported period: %s", period)
	}
	return utils.PeriodRange(period, now)
}
