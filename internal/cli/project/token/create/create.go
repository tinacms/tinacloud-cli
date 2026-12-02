package create

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"

	"tina.io/tinacloud-cli/internal/auth"
	"tina.io/tinacloud-cli/internal/command"
	"tina.io/tinacloud-cli/internal/config"
	"tina.io/tinacloud-cli/internal/domain"
	"tina.io/tinacloud-cli/internal/httpclient"
	"tina.io/tinacloud-cli/internal/requests"
)

func Command(cfg config.Config) *command.Command {
	flagSet := flag.NewFlagSet("create", flag.ContinueOnError)
	var projectIDFlag = flagSet.String("project-id", "", "TinaCloud project ID")
	var nameFlag = flagSet.String("name", "", "Token name")
	var branchFlag domain.BranchesFlag
	flagSet.Var(&branchFlag, "branch", `Branch the token can read, repeatable (default "*")`)
	var typeFlag = flagSet.String("type", typeReadOnly, "Token type: read-only or search")
	var tinaDirFlag = flagSet.String("tina-dir", domain.DefaultTinaDir, "Path to tina folder")

	return &command.Command{
		Name:          "create",
		Description:   "Create a content token and print its value",
		Example:       `tinacloud project token create --project-id 1e1d3398-8255-4812-9f67-388993734a01 --name "Vercel"`,
		RequiresInput: true,
		Flags:         flagSet,
		Run: func(args []string) error {
			value, err := runCreate(cfg, *projectIDFlag, *nameFlag, *typeFlag, branchFlag, *tinaDirFlag)
			if err != nil {
				return err
			}

			// Only the value goes to stdout so it can be piped.
			fmt.Println(value)

			return nil
		},
	}
}

const (
	typeReadOnly = "read-only"
	typeSearch   = "search"
)

func accessForType(tokenType string) ([]string, error) {
	switch tokenType {
	case typeReadOnly:
		return []string{"db:read"}, nil
	case typeSearch:
		return []string{"search:write"}, nil
	}
	return nil, fmt.Errorf("invalid --type %q: must be %q or %q", tokenType, typeReadOnly, typeSearch)
}

func sameSet(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// findToken returns an existing token with the same name and access set.
func findToken(tokens []domain.Token, name string, access []string) (domain.Token, bool) {
	for _, t := range tokens {
		if t.Name == name && sameSet(t.Access, access) {
			return t, true
		}
	}
	return domain.Token{}, false
}

func runCreate(cfg config.Config, projectID, name, tokenType string, branches []string, tinaDir string) (string, error) {
	if name == "" {
		return "", errors.New("--name is required")
	}
	access, err := accessForType(tokenType)
	if err != nil {
		return "", err
	}
	if len(branches) == 0 {
		branches = []string{"*"}
	}

	if projectID == "" {
		if cwd, err := os.Getwd(); err == nil {
			if tinacloudConfig, err := domain.TinaCloudConfigFromDisk(cwd, tinaDir); err == nil {
				projectID = tinacloudConfig.ProjectID
			}
		}

		if projectID == "" {
			return "", errors.New("project ID is required")
		}
	}

	tokens, err := auth.TokensFromCache(cfg)
	if err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) || errors.Is(err, httpclient.ErrUnauthorized) {
			return "", err
		}
		return "", fmt.Errorf("failed to initialize auth client: %w", err)
	}

	project, err := requests.GetProject(cfg.TinaCloud.IdentityEndpoint, tokens.AccessToken, projectID)
	if err != nil {
		return "", err
	}

	if existing, ok := findToken(project.Tokens, name, access); ok {
		// Reusing a token with other branches would silently widen or narrow its access.
		if !sameSet(existing.Branches, branches) {
			return "", fmt.Errorf("token %q (%s) already exists for branches %s, not %s: use another --name", name, tokenType, existing.Branches, branches)
		}
		if existing.Data == "" {
			return "", errors.New("TinaCloud returned no token value")
		}
		fmt.Fprintf(os.Stderr, "Using existing token %q (%s, branches: %s)\n", name, tokenType, branches)
		return existing.Data, nil
	}

	created, err := requests.CreateToken(cfg.TinaCloud.IdentityEndpoint, tokens.AccessToken, projectID, domain.PostV2TokenBody{
		Name:     name,
		Branches: branches,
		Access:   access,
	})
	if err != nil {
		return "", err
	}
	if created.Data == "" {
		return "", errors.New("TinaCloud returned no token value")
	}

	fmt.Fprintf(os.Stderr, "Created token %q (%s, branches: %s)\n", name, tokenType, branches)
	return created.Data, nil
}
