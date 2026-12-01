# Distribute via a dedicated Homebrew tap with prebuilt binaries

We distribute `tinacloud` for Homebrew through a dedicated public tap (`tinacms/homebrew-tap`) with a prebuilt-binary formula (`Formula/tinacloud.rb`) rather than `homebrew-core`, a Cask, or a build-from-source formula.

## Considered Options

- **`homebrew-core`**: Not eligible yet because `tinacms/tinacloud-cli` is below Homebrew's notability threshold (≥75 stars or ≥30 forks/watchers).
- **Build-from-source formula (`go build` + `ronn`)**: Slower user installs, requires Go and Ruby/`ronn` build dependencies, and loses Apple notarization on macOS binaries.
- **macOS Cask (`Casks/tinacloud.rb`)**: Excludes Linuxbrew users even though the release pipeline already produces Linux tarballs.
- **CLI-specific tap (`tinacms/homebrew-tinacloud`)**: Less flexible if TinaCMS distributes additional CLIs later, and produces a noisier install command than `brew install tinacms/tap/tinacloud`.

## Consequences

- Users install with `brew install tinacms/tap/tinacloud` and remove with `brew uninstall tinacloud`, getting Apple-notarized macOS binaries, man pages, and auto-installed `bash`/`zsh`/`fish` completions.
- Our release workflow (`release.yml`) must publish a `checksums.txt` asset and push updated formula versions and SHA256s to `tinacms/homebrew-tap` using the `release-bot-allow-prs-and-push` GitHub App.
