package activity

import (
	"errors"
	"flag"
	"fmt"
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
    OrgID     string
    Count     int
}

func Command(cfg config.Config) *command.Command {
	flagSet := flag.NewFlagSet("configure", flag.ContinueOnError)
	var periodFlag = flagSet.String("period", "last-month", "Contribution Period")
	var jsonFlag = flagSet.Bool("json", false, "Print the result as JSON")

	return &command.Command{
		Name:        "activity",
		Description: "Display your TinaCloud contributions",
		Flags: flagSet,
		Run: func(args []string) error {
			out, err := runActivity(cfg, *periodFlag)
			if *jsonFlag {
					return utils.WriteJSONResult(out, err)
			}
			if err != nil {
					return err
			}

			a := out.Activity
			fmt.Printf("Activity %s to %s: %d changes\n", a.From, a.To, a.Total)
			fmt.Println("Projects:")
			for _, p := range projectTotals(a.Days) {
			 		fmt.Printf("    - %s (org %s): %d\n", p.ProjectID, p.OrgID, p.Count)
			}
			fmt.Println("Days:")
			for _, d := range a.Days {
					if d.Count == 0 {
							continue
					}
					fmt.Printf("    - %s: %d\n", d.Day, d.Count)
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

func runActivity(cfg config.Config, period string) (activityJSONOutput, error) {
	tokens, err := auth.TokensFromCache(cfg)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, httpclient.ErrUnauthorized) {
			return activityJSONOutput{}, err
		}
		return activityJSONOutput{}, fmt.Errorf("failed to initialize auth client: %w", err)
	}

	from, to, err := ParsePeriod(period, time.Now())
	if err != nil {
		return activityJSONOutput{}, fmt.Errorf("failed to parse time period: %w", err)
	}

	activity, err := requests.GetActivity(cfg.TinaCloud.ContentEndpoint, tokens.AccessToken, to, from)
	if err != nil {
		return activityJSONOutput{}, err
	}

	return activityJSONOutput{
		Activity: activity,
	}, nil
}

func ParsePeriod(period string, now time.Time) (string, string, error) {
	today := time.Date(
		now.Year(),
		now.Month(),
		now.Day(),
		0, 0, 0, 0,
		now.Location(),
	)

	var from, to time.Time

	switch period {
	case "today":
		from = today
		to = today

	case "yesterday":
		from = today.AddDate(0, 0, -1)
		to = from

	case "last-7-days":
		from = today.AddDate(0, 0, -6)
		to = today

	case "last-30-days":
		from = today.AddDate(0, 0, -29)
		to = today

	case "this-week":
		from = today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		to = today

	case "last-week":
		thisMonday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		from = thisMonday.AddDate(0, 0, -7)
		to = thisMonday.AddDate(0, 0, -1)

	case "this-month":
		from = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
		to = today

	case "last-month":
		firstOfThisMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
		from = firstOfThisMonth.AddDate(0, -1, 0)
		to = firstOfThisMonth.AddDate(0, 0, -1)

	case "this-year":
		from = time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, today.Location())
		to = today

	case "last-year":
		from = time.Date(today.Year()-1, time.January, 1, 0, 0, 0, 0, today.Location())
		to = time.Date(today.Year()-1, time.December, 31, 0, 0, 0, 0, today.Location())

	default:
		return "", "", fmt.Errorf("unsupported period: %s", period)
	}

	return from.Format("2006-01-02"), to.Format("2006-01-02"), nil
}
