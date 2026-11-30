package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"tina.io/tinacloud-cli/internal/command"
	"tina.io/tinacloud-cli/internal/posthog"
)

func TestRunTracksHelp(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantCommand  string
		wantExplicit bool
	}{
		{name: "root help flag", args: []string{"--help"}, wantExplicit: true},
		{name: "bare invocation", args: nil},
		{name: "group help flag", args: []string{"project", "-h"}, wantCommand: "project", wantExplicit: true},
		{name: "group single-dash help flag", args: []string{"project", "-help"}, wantCommand: "project", wantExplicit: true},
		{name: "group without subcommand", args: []string{"project"}, wantCommand: "project"},
		{name: "leaf help flag", args: []string{"org", "list", "--help"}, wantCommand: "org list", wantExplicit: true},
		{name: "deep leaf help flag", args: []string{"project", "update", "site-url", "add", "--help"}, wantCommand: "project update site-url add", wantExplicit: true},
		{name: "required input missing", args: []string{"project", "create"}, wantCommand: "project create"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &captureClient{}
			s := &State{posthog: client, distinctID: "user-1", telemetryEnabled: true}

			if err := s.run("test", tc.args); err != nil {
				t.Fatalf("run(%v) = %v, want nil", tc.args, err)
			}

			if len(client.events) != 1 {
				t.Fatalf("run(%v) enqueued %d events, want 1", tc.args, len(client.events))
			}
			got := client.events[0]
			if got.Event != posthog.HelpViewedEvent {
				t.Errorf("run(%v) event = %q, want %q", tc.args, got.Event, posthog.HelpViewedEvent)
			}
			if got.Properties["command"] != tc.wantCommand || got.Properties["explicit"] != tc.wantExplicit {
				t.Errorf("run(%v) properties = %v, want command=%q explicit=%t", tc.args, got.Properties, tc.wantCommand, tc.wantExplicit)
			}
		})
	}
}

func TestRunTracksMisfiredCommands(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantCommand string
		wantReason  string
		wantInput   string
	}{
		{name: "mistyped top-level command", args: []string{"projcet", "list"}, wantReason: "unknown-command", wantInput: "projcet"},
		{name: "shorthand subcommand", args: []string{"project", "ls"}, wantCommand: "project", wantReason: "unknown-command", wantInput: "ls"},
		{name: "mistyped flag", args: []string{"org", "list", "--jsno"}, wantCommand: "org list", wantReason: "unknown-flag", wantInput: "jsno"},
		{name: "flag on a command without flags", args: []string{"auth", "login", "--no-browser"}, wantCommand: "auth login", wantReason: "unknown-flag", wantInput: "no-browser"},
		{name: "flag on a command group", args: []string{"org", "--json"}, wantCommand: "org", wantReason: "unknown-flag", wantInput: "json"},
		{name: "flag value", args: []string{"org", "--org-id=secret"}, wantCommand: "org", wantReason: "unknown-flag", wantInput: "org-id"},
		{name: "unexpected argument", args: []string{"org", "list", "secret"}, wantCommand: "org list", wantReason: "unexpected-argument"},
		{name: "id in a command position", args: []string{"project", "3f2a9c1e-7b4d-4e2a-9f10-123456789abc"}, wantCommand: "project", wantReason: "unknown-command"},
		{name: "long word in a command position", args: []string{"project", "abcdefghijklmnopqrstuvwxy"}, wantCommand: "project", wantReason: "unknown-command"},
		{name: "token in a flag position", args: []string{"project", "-ghp_Secret123"}, wantCommand: "project", wantReason: "unknown-flag"},
		{name: "uppercase flag", args: []string{"org", "list", "--JSON"}, wantCommand: "org list", wantReason: "unknown-flag"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &captureClient{}
			s := &State{posthog: client, distinctID: "user-1", telemetryEnabled: true}

			if err := s.run("test", tc.args); err == nil {
				t.Fatalf("run(%v) = nil, want error", tc.args)
			}

			if len(client.events) != 1 {
				t.Fatalf("run(%v) enqueued %d events, want 1", tc.args, len(client.events))
			}
			got := client.events[0]
			if got.Event != posthog.CommandMisfiredEvent {
				t.Errorf("run(%v) event = %q, want %q", tc.args, got.Event, posthog.CommandMisfiredEvent)
			}
			if got.Properties["command"] != tc.wantCommand || got.Properties["reason"] != tc.wantReason || got.Properties["input"] != tc.wantInput {
				t.Errorf("run(%v) properties = %v, want command=%q reason=%q input=%q", tc.args, got.Properties, tc.wantCommand, tc.wantReason, tc.wantInput)
			}
			if properties := fmt.Sprint(got.Properties); strings.Contains(properties, "secret") {
				t.Errorf("run(%v) properties = %v, want no argument or flag values", tc.args, properties)
			}
		})
	}
}

func TestRunTracksOtherErrorsAsFailedCommands(t *testing.T) {
	client := &captureClient{}
	s := &State{posthog: client, distinctID: "user-1", telemetryEnabled: true}
	args := []string{"org", "list", "--json=maybe"}

	if err := s.run("test", args); err == nil {
		t.Fatalf("run(%v) = nil, want error", args)
	}

	if len(client.events) != 1 {
		t.Fatalf("run(%v) enqueued %d events, want 1", args, len(client.events))
	}
	if got := client.events[0]; got.Event != posthog.CommandFailedEvent || got.Properties["command"] != "org list" {
		t.Errorf("run(%v) enqueued %q with command %q, want %q with command %q", args, got.Event, got.Properties["command"], posthog.CommandFailedEvent, "org list")
	}
}

func TestRunDoesNotTrackVersion(t *testing.T) {
	client := &captureClient{}
	s := &State{posthog: client, distinctID: "user-1", telemetryEnabled: true}

	if err := s.run("test", []string{"--version"}); err != nil {
		t.Fatalf("run(--version) = %v, want nil", err)
	}
	if len(client.events) != 0 {
		t.Errorf("run(--version) enqueued %d events, want 0", len(client.events))
	}
}

func TestCommandPath(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "bare invocation", args: nil, want: ""},
		{name: "top-level command", args: []string{"auth"}, want: "auth"},
		{name: "subcommand", args: []string{"project", "list"}, want: "project list"},
		{name: "deep subcommand truncated", args: []string{"project", "update", "site-url", "add"}, want: "project update"},
		{name: "flag values excluded", args: []string{"project", "create", "--name", "secret"}, want: "project create"},
		{name: "flag directly after command", args: []string{"project", "--json"}, want: "project"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandPath(tt.args); got != tt.want {
				t.Errorf("commandPath(%v) = %q, want %q", tt.args, got, tt.want)
			}
		})
	}
}

func TestCompletionCommand(t *testing.T) {
	root := &command.Command{Name: "tinacloud"}
	cc := completionCommand(root)

	if cc.Name != "completion" {
		t.Errorf("completion command name = %q, want %q", cc.Name, "completion")
	}
	if cc.Description == "" {
		t.Error("completion command missing description")
	}

	var names []string
	for _, sub := range cc.SubCommands {
		names = append(names, sub.Name)
	}
	if want := []string{"bash", "zsh", "fish", "powershell"}; !slices.Equal(names, want) {
		t.Errorf("completion subcommands = %v, want %v", names, want)
	}

	for _, sub := range cc.SubCommands {
		if sub.Description == "" {
			t.Errorf("completion subcommand %q missing description", sub.Name)
		}
		if sub.Run == nil {
			t.Errorf("completion subcommand %q missing Run", sub.Name)
		}
	}
}
