package leaderboard

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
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

type leaderboardJSONOutput struct {
	LoggedIn    bool                      `json:"loggedIn"`
	Entries     []domain.LeaderboardEntry `json:"entries"`
	Landing     *domain.Landing           `json:"landing,omitempty"`
	CompareFrom string                    `json:"compareFrom,omitempty"`
	CompareTo   string                    `json:"compareTo,omitempty"`
}

func Command(cfg config.Config, target requests.LeaderboardTarget) *command.Command {
	return commandAt(cfg, target, time.Now().UTC())
}

func commandAt(cfg config.Config, target requests.LeaderboardTarget, now time.Time) *command.Command {
	idFlagName, targetName := "org-id", "organization"
	if target == requests.Project {
		idFlagName, targetName = "project-id", "project"
	}
	flagSet := flag.NewFlagSet("leaderboard", flag.ContinueOnError)
	var jsonFlag = flagSet.Bool("json", false, "Print the result as JSON")
	var idFlag = flagSet.String(idFlagName, "", "TinaCloud "+targetName+" ID")
	var tinaDirFlag = flagSet.String("tina-dir", domain.DefaultTinaDir, "Path to tina folder")
	var allFlag = flagSet.Bool("all", false, "Include users with zero activity")
	var periodFlag = flagSet.String("period", "", utils.PeriodHelp)

	var compareFlag = flagSet.Bool("compare", false, "Compare with the previous period")
	var compareFromFlag = flagSet.String("compare-from", "", "Comparison start date (YYYY-MM-DD)")
	var compareToFlag = flagSet.String("compare-to", "", "Comparison end date (YYYY-MM-DD)")

	var toFlag = flagSet.String("to", now.Format(time.DateOnly), "End date (YYYY-MM-DD; default today in UTC)")
	var fromFlag = flagSet.String("from", now.AddDate(0, 0, 1-now.Day()).Format(time.DateOnly), "Start date (YYYY-MM-DD; default first day of this month in UTC)")

	return &command.Command{
		Name:        "leaderboard",
		Description: "Rank " + targetName + " users by activity count",
		Flags:       flagSet,
		Run: func(args []string) error {
			var fromSet, toSet, compareSet, compareFromSet, compareToSet bool
			flagSet.Visit(func(f *flag.Flag) {
				fromSet = fromSet || f.Name == "from"
				toSet = toSet || f.Name == "to"
				compareSet = compareSet || f.Name == "compare"
				compareFromSet = compareFromSet || f.Name == "compare-from"
				compareToSet = compareToSet || f.Name == "compare-to"
			})

			if *periodFlag != "" {
				if fromSet || toSet {
					return errors.New("--period cannot be combined with --from or --to")
				}
				from, to, err := utils.PeriodRange(*periodFlag, now)
				if err != nil {
					return fmt.Errorf("failed to parse time period: %w", err)
				}
				*fromFlag, *toFlag = from, to
			}
			if fromSet != toSet {
				return errors.New("--from and --to must be used together")
			}
			if err := utils.ValidateDateRange(*fromFlag, *toFlag); err != nil {
				return err
			}

			if compareFromSet != compareToSet {
				return errors.New("--compare-from and --compare-to must be used together")
			}
			if compareFromSet && compareSet && !*compareFlag {
				return errors.New("--compare=false cannot be combined with comparison dates")
			}

			if compareFromSet {
				if err := utils.ValidateDateRange(*compareFromFlag, *compareToFlag); err != nil {
					return fmt.Errorf("invalid comparison range: %w", err)
				}
			} else if *compareFlag {
				*compareFromFlag, *compareToFlag = comparisonRange(*periodFlag, *fromFlag, *toFlag, fromSet)
			}

			dates := requests.LeaderboardQuery{From: *fromFlag, To: *toFlag, CompareFrom: *compareFromFlag, CompareTo: *compareToFlag}
			out, err := runLeaderboard(cfg, auth.TokensFromCache, *idFlag, *tinaDirFlag, target, dates)
			if *jsonFlag {
				if !*allFlag {
					out.Entries = slices.DeleteFunc(out.Entries, func(a domain.LeaderboardEntry) bool {
						return a.Count <= 0
					})
				}
				return utils.WriteJSONResult(out, err)
			}
			if err != nil {
				return err
			}

			writer := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

			fmt.Fprintf(writer, "Leaderboard %s to %s", *fromFlag, *toFlag)

			if out.CompareFrom != "" {
				fmt.Fprintf(writer, " (compared with %s to %s)", out.CompareFrom, out.CompareTo)
			}
			fmt.Fprintln(writer)

			if out.Landing != nil {
				var names []string
				for _, contributor := range out.Landing.Contributors {
					var name string
					if contributor.Name != nil {
						name = *contributor.Name
					}
					names = append(names, memberName(name, contributor.FormerMember))
				}
				branch := out.Landing.Branch
				if branch == "" {
					branch = "default branch"
				}
				fmt.Fprintf(writer, "Last landed on %s at %s by %s\n", branch, time.UnixMilli(out.Landing.At).UTC().Format(time.RFC3339), strings.Join(names, ", "))
			}
			for _, entry := range out.Entries {
				if !*allFlag && entry.Count == 0 {
					continue
				}

				fmt.Fprintf(writer, "\t- %d.\t%s\t%d", entry.Rank, memberName(entry.Name, entry.FormerMember), entry.Count)

				if out.CompareFrom != "" {
					previous := 0
					if entry.PreviousCount != nil {
						previous = *entry.PreviousCount
					}

					fmt.Fprintf(writer, "\t%d\t%+d", previous, entry.Count-previous)
				}

				fmt.Fprintln(writer)
			}

			err = writer.Flush()
			if err != nil {
				return fmt.Errorf("failed to flush writer: %w", err)
			}

			return nil
		},
	}
}

func memberName(name string, formerMember bool) string {
	if name != "" {
		return name
	}
	if formerMember {
		return "Former member"
	}
	return "Unknown member"
}

func comparisonRange(period, from, to string, custom bool) (string, string) {
	// The caller validates both dates before calculating the comparison.
	start, _ := time.Parse(time.DateOnly, from)
	end, _ := time.Parse(time.DateOnly, to)
	previousEnd := start.AddDate(0, 0, -1)
	var previousStart time.Time

	if !custom {
		switch period {
		case "", "this-month":
			previousStart = start.AddDate(0, -1, 0)
			if day := previousStart.AddDate(0, 0, end.Day()-1); day.Before(previousEnd) {
				previousEnd = day
			}
		case "last-month":
			previousStart = start.AddDate(0, -1, 0)
		case "3-months":
			previousStart = start.AddDate(0, -3, 0)
		case "12-months", "last-year":
			previousStart = start.AddDate(-1, 0, 0)
		case "this-year":
			previousStart = start.AddDate(-1, 0, 0)
			previousEnd = time.Date(previousStart.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
			if previousEnd.Month() != end.Month() {
				previousEnd = previousEnd.AddDate(0, 0, -1)
			}
		case "this-week":
			previousStart = start.AddDate(0, 0, -7)
			previousEnd = end.AddDate(0, 0, -7)
		case "last-week":
			previousStart = start.AddDate(0, 0, -7)
		}
	}

	if previousStart.IsZero() {
		previousStart = start.AddDate(0, 0, -int((end.Unix()-start.Unix())/86400)-1)
	}

	return previousStart.Format(time.DateOnly), previousEnd.Format(time.DateOnly)
}

func runLeaderboard(cfg config.Config, loadTokens auth.TokenLoader, id, tinaDir string, target requests.LeaderboardTarget, dates requests.LeaderboardQuery) (leaderboardJSONOutput, error) {
	if id == "" {
		if cwd, err := os.Getwd(); err == nil {
			if tinacloudConfig, err := domain.TinaCloudConfigFromDisk(cwd, tinaDir); err == nil {
				if target == requests.Project {
					id = tinacloudConfig.ProjectID
				} else {
					id = tinacloudConfig.OrgID
				}
			}
		}

		if id == "" {
			if target == requests.Project {
				return leaderboardJSONOutput{}, errors.New("project ID is required")
			}
			return leaderboardJSONOutput{}, errors.New("organization ID is required")
		}
	}

	tokens, err := loadTokens(cfg)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, httpclient.ErrUnauthorized) {
			return leaderboardJSONOutput{}, err
		}
		return leaderboardJSONOutput{}, fmt.Errorf("failed to initialize auth client: %w", err)
	}

	leaderboard, err := requests.GetLeaderboard(cfg.TinaCloud.ContentEndpoint, tokens.AccessToken, id, target, dates)
	if err != nil {
		return leaderboardJSONOutput{}, err
	}

	slices.SortFunc(leaderboard.Entries, func(a, b domain.LeaderboardEntry) int {
		return cmp.Compare(a.Rank, b.Rank)
	})

	return leaderboardJSONOutput{
		LoggedIn:    true,
		Entries:     leaderboard.Entries,
		Landing:     leaderboard.Landing,
		CompareFrom: leaderboard.CompareFrom,
		CompareTo:   leaderboard.CompareTo,
	}, nil
}
