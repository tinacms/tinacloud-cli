package token

import (
	"tina.io/tinacloud-cli/internal/cli/project/token/create"
	"tina.io/tinacloud-cli/internal/command"
	"tina.io/tinacloud-cli/internal/config"
)

func Command(cfg config.Config) *command.Command {
	return &command.Command{
		Name:        "token",
		Description: "Manage project content tokens",
		SubCommands: []*command.Command{
			create.Command(cfg),
		},
	}
}
