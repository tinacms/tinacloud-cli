package command

import (
	"bytes"
	"errors"
	"flag"
	"slices"
	"strings"
	"testing"
)

func TestDispatch(t *testing.T) {
	var called []string

	run := func(name string) func([]string) error {
		return func(args []string) error {
			called = append(called, name+"/"+strings.Join(args, ","))
			return nil
		}
	}

	flags := flag.NewFlagSet("tinacloud", flag.ContinueOnError)
	flags.String("name", "", "project name")

	root := &Command{
		Name:  "tinacloud",
		Flags: flags,
		SubCommands: []*Command{
			{Name: "org", SubCommands: []*Command{
				{Name: "list", Run: run("list")},
			}},
			{Name: "bare", Run: run("bare")},
			{Name: "empty"},
		},
	}

	tests := []struct {
		name    string
		args    []string
		wantErr bool
		wantLog []string
	}{
		{name: "runs leaf subcommand", args: []string{"org", "list"}, wantLog: []string{"list/"}},
		{name: "flags parsed before subcommand dispatch", args: []string{"--name", "foo", "org", "list"}, wantLog: []string{"list/"}},
		{name: "help flag is handled gracefully", args: []string{"--help"}},
		{name: "help arg is handled gracefully", args: []string{"bare", "--help"}},
		{name: "command with no run prints usage", args: []string{"empty"}},
		{name: "unknown subcommand", args: []string{"bogus"}, wantErr: true},
		{name: "invalid flag", args: []string{"--bogus"}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			called = nil
			err := root.Dispatch(tc.args, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Dispatch(%v) = %v, wantErr %v", tc.args, err, tc.wantErr)
			}
			if !slices.Equal(called, tc.wantLog) {
				t.Errorf("Dispatch(%v) called %v, want %v", tc.args, called, tc.wantLog)
			}
		})
	}
}

func TestDispatchDoesNotRunOnTrailingHelpOrArguments(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr bool
	}{
		{name: "trailing help", args: []string{"--project-id", "project-1", "unexpected", "--help"}},
		{name: "unexpected arguments", args: []string{"--project-id", "project-1", "unexpected", "--bogus"}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			flags := flag.NewFlagSet("configure", flag.ContinueOnError)
			flags.String("project-id", "", "project ID")
			called := false
			cmd := &Command{
				Name:  "configure",
				Flags: flags,
				Run: func([]string) error {
					called = true
					return nil
				},
			}

			err := cmd.Dispatch(tc.args, []string{"configure"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("Dispatch(%v) = %v, wantErr %v", tc.args, err, tc.wantErr)
			}
			if called {
				t.Errorf("Dispatch(%v) ran the command, want no execution", tc.args)
			}
		})
	}
}

func TestDispatchRequiresInput(t *testing.T) {
	newCommand := func() (*Command, *bool) {
		flags := flag.NewFlagSet("create", flag.ContinueOnError)
		flags.String("name", "", "project name")
		called := false
		return &Command{
			Name:          "create",
			Flags:         flags,
			RequiresInput: true,
			Run: func([]string) error {
				called = true
				return nil
			},
		}, &called
	}

	t.Run("shows help without input", func(t *testing.T) {
		cmd, called := newCommand()
		if err := cmd.Dispatch(nil, []string{"project", "create"}); err != nil {
			t.Fatalf("Dispatch() = %v", err)
		}
		if *called {
			t.Error("Dispatch() ran a command without input")
		}
	})

	t.Run("runs with input", func(t *testing.T) {
		cmd, called := newCommand()
		if err := cmd.Dispatch([]string{"--name", "example"}, []string{"project", "create"}); err != nil {
			t.Fatalf("Dispatch() = %v", err)
		}
		if !*called {
			t.Error("Dispatch() did not run a command with input")
		}
	})
}

func TestDispatchReportsHelp(t *testing.T) {
	type helpCall struct {
		path     string
		explicit bool
	}

	newRoot := func(onHelp func([]string, bool)) *Command {
		rootFlags := flag.NewFlagSet("tinacloud", flag.ContinueOnError)
		rootFlags.Bool("version", false, "print the version")
		createFlags := flag.NewFlagSet("create", flag.ContinueOnError)
		createFlags.String("name", "", "project name")
		run := func([]string) error { return nil }

		return &Command{
			Name:   "tinacloud",
			Flags:  rootFlags,
			OnHelp: onHelp,
			SubCommands: []*Command{
				{Name: "project", SubCommands: []*Command{
					{Name: "list", Run: run},
					{Name: "create", Flags: createFlags, RequiresInput: true, Run: run},
				}},
			},
		}
	}

	tests := []struct {
		name    string
		args    []string
		wantErr bool
		want    []helpCall
	}{
		{name: "root help flag", args: []string{"--help"}, want: []helpCall{{path: "", explicit: true}}},
		{name: "root short help flag", args: []string{"-h"}, want: []helpCall{{path: "", explicit: true}}},
		{name: "root without arguments", args: nil, want: []helpCall{{path: "", explicit: false}}},
		{name: "group help flag", args: []string{"project", "--help"}, want: []helpCall{{path: "project", explicit: true}}},
		{name: "group without subcommand", args: []string{"project"}, want: []helpCall{{path: "project", explicit: false}}},
		{name: "group single-dash help flag", args: []string{"project", "-help"}, want: []helpCall{{path: "project", explicit: true}}},
		{name: "leaf help flag", args: []string{"project", "list", "-h"}, want: []helpCall{{path: "project list", explicit: true}}},
		{name: "leaf single-dash help flag without a flag set", args: []string{"project", "list", "-help"}, want: []helpCall{{path: "project list", explicit: true}}},
		{name: "leaf single-dash help flag with a flag set", args: []string{"project", "create", "-help"}, want: []helpCall{{path: "project create", explicit: true}}},
		{name: "leaf help flag after other flags", args: []string{"project", "create", "--name", "example", "--help"}, want: []helpCall{{path: "project create", explicit: true}}},
		{name: "required input missing", args: []string{"project", "create"}, want: []helpCall{{path: "project create", explicit: false}}},
		{name: "command runs", args: []string{"project", "list"}},
		{name: "command runs with input", args: []string{"project", "create", "--name", "example"}},
		{name: "unknown command", args: []string{"project", "bogus"}, wantErr: true},
		{name: "unknown flag", args: []string{"project", "create", "--bogus"}, wantErr: true},
		{name: "help flag after the flag terminator", args: []string{"project", "create", "--", "--help"}, wantErr: true},
		{name: "help flag after the flag terminator without a flag set", args: []string{"project", "list", "--", "--help"}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []helpCall
			root := newRoot(func(path []string, explicit bool) {
				got = append(got, helpCall{path: strings.Join(path, " "), explicit: explicit})
			})

			err := root.Dispatch(tc.args, nil)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Dispatch(%v) = %v, wantErr %v", tc.args, err, tc.wantErr)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("Dispatch(%v) reported help %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}

	t.Run("without a help callback", func(t *testing.T) {
		if err := newRoot(nil).Dispatch([]string{"project", "--help"}, nil); err != nil {
			t.Errorf("Dispatch() = %v, want nil", err)
		}
	})
}

func TestDispatchMisfire(t *testing.T) {
	newRoot := func() *Command {
		rootFlags := flag.NewFlagSet("tinacloud", flag.ContinueOnError)
		rootFlags.Bool("version", false, "print the version")
		listFlags := flag.NewFlagSet("list", flag.ContinueOnError)
		listFlags.Bool("json", false, "print JSON")
		listFlags.Int("limit", 0, "maximum results")
		run := func([]string) error { return nil }

		return &Command{
			Name:  "tinacloud",
			Flags: rootFlags,
			SubCommands: []*Command{
				{Name: "project", SubCommands: []*Command{
					{Name: "list", Flags: listFlags, Run: run},
				}},
				{Name: "auth", SubCommands: []*Command{
					{Name: "login", Run: run},
				}},
			},
		}
	}

	tests := []struct {
		name        string
		args        []string
		wantKind    MisfireKind
		wantPath    []string
		wantInput   string
		wantMessage string
	}{
		{name: "unknown top-level command", args: []string{"projcet", "list"}, wantKind: UnknownCommand, wantInput: "projcet", wantMessage: `unrecognized command "projcet"`},
		{name: "unknown subcommand", args: []string{"project", "ls"}, wantKind: UnknownCommand, wantPath: []string{"project"}, wantInput: "ls", wantMessage: `unrecognized command "ls"`},
		{name: "unknown root flag", args: []string{"--verison"}, wantKind: UnknownFlag, wantInput: "verison", wantMessage: "flag provided but not defined: -verison"},
		{name: "unknown flag on a group", args: []string{"project", "--json"}, wantKind: UnknownFlag, wantPath: []string{"project"}, wantInput: "json", wantMessage: "flag provided but not defined: -json"},
		{name: "unknown flag with a value on a group", args: []string{"project", "--org-id=secret"}, wantKind: UnknownFlag, wantPath: []string{"project"}, wantInput: "org-id", wantMessage: "flag provided but not defined: -org-id"},
		{name: "unknown flag on a leaf", args: []string{"project", "list", "--jsno"}, wantKind: UnknownFlag, wantPath: []string{"project", "list"}, wantInput: "jsno", wantMessage: "flag provided but not defined: -jsno"},
		{name: "unknown flag with a value on a leaf", args: []string{"project", "list", "--org=secret"}, wantKind: UnknownFlag, wantPath: []string{"project", "list"}, wantInput: "org", wantMessage: "flag provided but not defined: -org"},
		{name: "unknown flag on a leaf without flags", args: []string{"auth", "login", "--no-browser"}, wantKind: UnknownFlag, wantPath: []string{"auth", "login"}, wantInput: "no-browser", wantMessage: "flag provided but not defined: -no-browser"},
		{name: "bare dashes on a group", args: []string{"project", "--"}, wantKind: UnknownCommand, wantPath: []string{"project"}, wantInput: "--", wantMessage: `unrecognized command "--"`},
		{name: "bare dash on a leaf", args: []string{"auth", "login", "-"}, wantKind: UnexpectedArgument, wantPath: []string{"auth", "login"}, wantInput: "-", wantMessage: `unexpected argument "-"`},
		{name: "dashed argument after the flag terminator", args: []string{"project", "list", "--", "--json"}, wantKind: UnexpectedArgument, wantPath: []string{"project", "list"}, wantInput: "--json", wantMessage: `unexpected argument "--json"`},
		{name: "unexpected argument", args: []string{"project", "list", "extra"}, wantKind: UnexpectedArgument, wantPath: []string{"project", "list"}, wantInput: "extra", wantMessage: `unexpected argument "extra"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := newRoot().Dispatch(tc.args, nil)

			var got *MisfireError
			if !errors.As(err, &got) {
				t.Fatalf("Dispatch(%v) = %v, want *MisfireError", tc.args, err)
			}
			if got.Kind != tc.wantKind || !slices.Equal(got.Path, tc.wantPath) || got.Input != tc.wantInput {
				t.Errorf("Dispatch(%v) = {Kind: %q, Path: %v, Input: %q}, want {Kind: %q, Path: %v, Input: %q}", tc.args, got.Kind, got.Path, got.Input, tc.wantKind, tc.wantPath, tc.wantInput)
			}
			if got.Error() != tc.wantMessage {
				t.Errorf("Dispatch(%v) error = %q, want %q", tc.args, got.Error(), tc.wantMessage)
			}
		})
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "invalid flag value", args: []string{"project", "list", "--limit", "many"}},
		{name: "flag missing its value", args: []string{"project", "list", "--limit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := newRoot().Dispatch(tc.args, nil)
			if err == nil {
				t.Fatalf("Dispatch(%v) = nil, want error", tc.args)
			}
			var misfire *MisfireError
			if errors.As(err, &misfire) {
				t.Errorf("Dispatch(%v) = %v, want an error that is not a *MisfireError", tc.args, err)
			}
		})
	}
}

func TestPrintUsage(t *testing.T) {
	t.Run("command with subcommands", func(t *testing.T) {
		var buf bytes.Buffer
		cmd := &Command{
			Name:        "project",
			Description: "Manage projects",
			SubCommands: []*Command{
				{Name: "create", Description: "Create a project"},
				{Name: "list", Description: "List projects"},
			},
		}

		cmd.PrintUsage(&buf, []string{"project"})

		want := "Manage projects\n\nUsage:\n  tinacloud project [command]\n\nAvailable Commands:\n  create  Create a project\n  list    List projects\n"
		if got := buf.String(); got != want {
			t.Errorf("PrintUsage() = %q, want %q", got, want)
		}
	})

	t.Run("command with long description and flags", func(t *testing.T) {
		var buf bytes.Buffer
		flags := flag.NewFlagSet("configure", flag.ContinueOnError)
		flags.String("tina-dir", "tina", "Path to tina folder")
		cmd := &Command{
			Name:            "configure",
			Description:     "Configure a local Tina project",
			LongDescription: "Long help text.",
			Example:         "tinacloud configure --org-id org-123 --project-id project-123",
			Flags:           flags,
		}

		cmd.PrintUsage(&buf, []string{"configure"})

		got := buf.String()
		for _, want := range []string{
			"Configure a local Tina project\n\nUsage:\n  tinacloud configure\n\nLong help text.\n",
			"Example:\n  tinacloud configure --org-id org-123 --project-id project-123\n",
			"Flags:\n",
			"-tina-dir",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("PrintUsage() output missing %q:\n%s", want, got)
			}
		}
	})
}

// genTestTree is the command tree shared by the completion generator tests.
// The project description contains an apostrophe to exercise per-shell
// escaping in the generated scripts.
func genTestTree() *Command {
	flags := flag.NewFlagSet("tinacloud", flag.ContinueOnError)
	flags.String("tina-dir", "tina", "Path to tina folder")

	return &Command{
		Name:        "tinacloud",
		Description: "Tina Cloud CLI",
		Flags:       flags,
		SubCommands: []*Command{
			{
				Name:        "org",
				Description: "Interact with organizations",
				SubCommands: []*Command{
					{Name: "list", Description: "List organizations", Run: func([]string) error { return nil }},
				},
			},
			{
				Name:        "project",
				Description: "Manage user's projects",
				SubCommands: []*Command{
					{Name: "create", Description: "Create a project", Run: func([]string) error { return nil }},
				},
			},
		},
	}
}

func TestGenBash(t *testing.T) {
	var buf bytes.Buffer
	GenBash(genTestTree(), &buf)

	want := `_tinacloud_completions() {
    local cur cmd_path
    cur="${COMP_WORDS[COMP_CWORD]}"
    cmd_path="${COMP_WORDS[*]:1:COMP_CWORD-1}"
    case "$cmd_path" in
        "")
            COMPREPLY=( $(compgen -W "org project" -- "$cur") )
            ;;
        "org")
            COMPREPLY=( $(compgen -W "list" -- "$cur") )
            ;;
        "project")
            COMPREPLY=( $(compgen -W "create" -- "$cur") )
            ;;
    esac
}
complete -F _tinacloud_completions tinacloud
`
	if got := buf.String(); got != want {
		t.Errorf("GenBash() = %q, want %q", got, want)
	}
}

func TestGenFish(t *testing.T) {
	var buf bytes.Buffer
	GenFish(genTestTree(), &buf)

	want := `function __tinacloud_using_command
    set -l cmd (commandline -opc)
    set -e cmd[1]
    test "$cmd" = "$argv"
end

complete -c tinacloud -n '__tinacloud_using_command' -a 'org' -d 'Interact with organizations'
complete -c tinacloud -n '__tinacloud_using_command' -a 'project' -d 'Manage user\'s projects'
complete -c tinacloud -n '__tinacloud_using_command' -l tina-dir -d 'Path to tina folder'
complete -c tinacloud -n '__tinacloud_using_command org' -a 'list' -d 'List organizations'
complete -c tinacloud -n '__tinacloud_using_command project' -a 'create' -d 'Create a project'
`
	if got := buf.String(); got != want {
		t.Errorf("GenFish() = %q, want %q", got, want)
	}
}

func TestGenZsh(t *testing.T) {
	var buf bytes.Buffer
	GenZsh(genTestTree(), &buf)

	want := `#compdef tinacloud

_tinacloud() {
    local -a subcmds
    subcmds=(
        'org:Interact with organizations'
        'project:Manage user'\''s projects'
    )

    if (( CURRENT == 2 )); then
        _describe 'command' subcmds
        return
    fi

    local cmd="${words[2]}"
    shift words
    (( CURRENT-- ))

    case "$cmd" in
        org) _tinacloud_org ;;
        project) _tinacloud_project ;;
    esac
}

_tinacloud_org() {
    local -a subcmds
    subcmds=(
        'list:List organizations'
    )

    if (( CURRENT == 2 )); then
        _describe 'command' subcmds
        return
    fi

    local cmd="${words[2]}"
    shift words
    (( CURRENT-- ))

    case "$cmd" in
    esac
}

_tinacloud_project() {
    local -a subcmds
    subcmds=(
        'create:Create a project'
    )

    if (( CURRENT == 2 )); then
        _describe 'command' subcmds
        return
    fi

    local cmd="${words[2]}"
    shift words
    (( CURRENT-- ))

    case "$cmd" in
    esac
}

_tinacloud
`
	if got := buf.String(); got != want {
		t.Errorf("GenZsh() = %q, want %q", got, want)
	}
}

func TestGenPowerShell(t *testing.T) {
	var buf bytes.Buffer
	GenPowerShell(genTestTree(), &buf)

	want := `Register-ArgumentCompleter -Native -CommandName tinacloud -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)

    $tokens = $commandAst.CommandElements | ForEach-Object { $_.ToString() }
    $elements = @($tokens | Select-Object -Skip 1)
    if ($wordToComplete) { $elements = @($elements | Select-Object -SkipLast 1) }
    $path = $elements -join ' '

    switch ($path) {
        '' {
            @(
                [System.Management.Automation.CompletionResult]::new('org', 'org', 'ParameterValue', 'Interact with organizations')
                [System.Management.Automation.CompletionResult]::new('project', 'project', 'ParameterValue', 'Manage user''s projects')
            ) | Where-Object { $_.CompletionText -like "$wordToComplete*" }
        }
        'org' {
            @(
                [System.Management.Automation.CompletionResult]::new('list', 'list', 'ParameterValue', 'List organizations')
            ) | Where-Object { $_.CompletionText -like "$wordToComplete*" }
        }
        'project' {
            @(
                [System.Management.Automation.CompletionResult]::new('create', 'create', 'ParameterValue', 'Create a project')
            ) | Where-Object { $_.CompletionText -like "$wordToComplete*" }
        }
    }
}
`
	if got := buf.String(); got != want {
		t.Errorf("GenPowerShell() = %q, want %q", got, want)
	}
}
