# TinaCloud CLI

A CLI tool to interact with TinaCloud related services.

## Installation

### Homebrew (macOS & Linux — Recommended)

Install the prebuilt binary, manual pages, and shell completions (`bash`, `zsh`,
and `fish`) via Homebrew:

```sh
brew install tinacms/tap/tinacloud
```

To upgrade to the latest release:

```sh
brew upgrade tinacloud
```

### Install script (macOS & Linux)

Run the install script to install `tinacloud` into `~/.local/bin` and its manual
pages into `~/.local/share/man/man1`:

```sh
curl -fsSL https://github.com/tinacms/tinacloud-cli/raw/main/scripts/install.sh | bash
```

The installer runs without `sudo`, verifies the downloaded archive's SHA256
checksum against `checksums.txt` before extracting, and prints a reminder if
`~/.local/bin` is not in your `PATH`.

To customize the install directory, man page directory, or release version, set
the `INSTALL_PATH`, `MAN_PATH`, and `VERSION` environment variables:

```sh
curl -fsSL https://github.com/tinacms/tinacloud-cli/raw/main/scripts/install.sh | INSTALL_PATH=$HOME/bin VERSION=v0.2.0 bash
```

### Manual Download (Any Platform)
Download and extract the archive file for your platform from the latest release
on the [GitHub releases
page](https://github.com/tinacms/tinacloud-cli/releases/).

- darwin (Apple Silicon): tinacloud-darwin-aarch64.tar.gz
- darwin (Intel): tinacloud-darwin-x86_64.tar.gz
- Linux (x86_64): tinacloud-linux-x86_64.tar.gz
- Linux (ARM): tinacloud-linux-aarch64.tar.gz
- Windows (x86_64): tinacloud-windows-x86_64.zip
- Windows (ARM): tinacloud-windows-aarch64.zip

The archive contains the TinaCloud CLI binary and its manual pages in `man/`.
To add the binary to your PATH, you must do this yourself.

### Build from source
```
$ git clone https://github.com/tinacms/tinacloud-cli
$ cd tinacloud-cli
$ make build man
$ mv build/tinacloud /usr/local/bin/
$ mv build/man/* /usr/local/share/man/man1/
```

### Uninstall

#### Homebrew

```sh
brew uninstall tinacloud
brew untap tinacms/tap
```

Running `brew untap tinacms/tap` removes the tap after uninstall so Homebrew's
tap-trust check does not warn about an unused untrusted tap.

#### Install script (default `~/.local/bin`)

```sh
rm -f ~/.local/bin/tinacloud ~/.local/share/man/man1/tinacloud*.1
```

If you set `INSTALL_PATH` or `MAN_PATH` when installing, remove
`$INSTALL_PATH/tinacloud` and `$MAN_PATH/tinacloud*.1` instead.

#### Legacy install (`/usr/local/bin`)

```sh
rm -f /usr/local/bin/tinacloud /usr/local/share/man/man1/tinacloud*.1
```

This also covers removing binaries and manual pages built from source into `/usr/local`.

#### Clear cached authentication tokens

Before uninstalling, sign out to revoke your refresh token and clear cached
tokens:

```sh
tinacloud auth logout
```

If you have already uninstalled `tinacloud`, remove the OS-specific
configuration directory manually:

- **macOS**: `~/Library/Application Support/tinacloud`
- **Linux**: `~/.config/tinacloud` (or `$XDG_CONFIG_HOME/tinacloud` if set)
- **Windows**: `%AppData%\tinacloud`

## Getting started
Before using `tinacloud`, you need to authenticate with TinaCloud:
```
$ tinacloud auth login
```

Most commands require you to pass in your TinaCloud organization ID and/or
project ID. To make this process less repetitive, if inside a TinaCMS project,
running `tinacloud configure` will write these two IDs to
`<project-root>/<tina-dir>/tinacloud.json`. Once written, commands that require
any of these two values will attempt to read from said file first.

For additional usage guidance, each command has an accompanying help menu:
```
$ tinacloud --help
Usage: tinacloud <command> [flags]

Available Commands:
  auth        Authenticate with TinaCloud
  org         Interact with organizations
  project     Interact with projects
  configure   Configure a local Tina project
  completion  Generate shell completion scripts
```

## Telemetry

Telemetry is disabled by default. To enable usage and error reporting, set
`TINACLOUD_TELEMETRY=true` in the environment before running the CLI.

When enabled, the CLI sends:

- A configuration-completed event with the configuration method.
- A failed-command event with the command path, error message, and command
  arguments.

Events are associated with the signed-in TinaCloud user when available;
otherwise, they use a random ID for that CLI invocation.

### Enable Autocomplete

If you installed `tinacloud` with Homebrew, `bash`, `zsh`, and `fish`
completions are installed automatically and no extra setup is needed.

For non-Homebrew installs, enable autocomplete by installing one of the provided
completion scripts into your shell profile:

```
$ tinacloud completion --help

Available Commands:
  bash        Generate the bash completion script
  zsh         Generate the zsh completion script
  fish        Generate the fish completion script
  powershell  Generate the PowerShell completion script
```

Select the shell according to the terminal you use, then run `tinacloud
completion <shell> --help`. Follow the printed instructions, then restart your
terminal for the changes to take effect.

## Documentation
- [Contribution guide - **please read before opening a PR**](./docs/contributing.md)
- [Hacking on tinacloud-cli](./docs/hacking.md)

## Support
For support, please reach out via the [TinaCMS community
Discord](http://tina.io/discord) or [email
support@tina.io](mailto:support@tina.io)
