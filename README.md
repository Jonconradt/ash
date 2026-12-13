# ash

**[Visit the ash website](https://jonconradt.github.io/ash/)** for a quick introduction and installation links.

Ever wanted to ask an AI a question in the middle of working in a terminal? Don't want to launch another app just to ask one question? ash integrates with Bash, zsh, and Fish for in-line AI prompting. When the shell does not understand your command it can pass it to the AI as a prompt.

```ash
$:~ jon$ whoami
jon
$:~ jon$ When is the next full moon?

  The current moon phase is a first quarter moon (represented as 🌓 with an illumination of 8%).

  Based on the lunar cycle, a full moon occurs approximately 14-15 days after the first quarter. Given today's date is August 20, 2026, the next full moon is expected to occur around September 3-4, 2026.
```

What if you want the AI to investigate a problem? The .ash_allow file is an allow list of unix commands, managed tools, and native plugins the AI can use (and pipe together) to accomplish investigations. You can also explicitly deny specific commands or tools using .ash_deny.

What if you have a more complex question, something that needs to be computed? If you allow ash to expose Python the AI can write temporary scripts, or use scripts in `$XDG_DATA_HOME/ash/tools/` (default `~/.local/share/ash/tools/`) to run complex processes. You can also add compiled native plugins in Go, Rust, or TypeScript under `$XDG_DATA_HOME/ash/plugins/`.

Native plugins use a language-independent executable interface with versioned
`--ai-docs` discovery metadata. Ash does not offer a public Go plugin SDK; see
the [native plugin contract](docs/PLUGIN_CONTRACT.md) before publishing plugins.

What if the AI needs temporary notes, plans, script fragments, or small working files? Ash includes a managed scratch workspace under `$XDG_STATE_HOME/ash/scratch/<session-id>/` (default `~/.local/state/ash/scratch/<session-id>/`) that is automatically scoped to the current session. The AI never needs to remember or pass the session ID; ash resolves it automatically. Active Ash invocations and their shell broker hold a private session lock so cleanup cannot remove files in use. On Ash exit, unlocked directories older than 48 hours and not accessed in the last 24 hours are removed; crashed sessions release their OS lock automatically and their leftover lock file does not block later cleanup.

What if you want something to happen on a schedule or in the future? Ash can create systems jobs that run once or recur.

Natural-language routing recognizes modern question starters including `what`,
`which`, `who`, `whom`, `whose`, `where`, `when`, `why`, and `how`, together
with common auxiliary and modal forms such as `is`, `are`, `do`, `can`, `will`,
`may`, `might`, `must`, `shall`, and `ought`. Common contractions such as
`what's`, `who's`, `where's`, and `how's` are also recognized. Archaic forms
such as `whence` and `whither` are recognized as well.

On macOS, a natural-language request beginning with `say` can use the native
text-to-speech command. For example, `say something witty` sends the request to
ash and speaks the successful response. Native command forms such as
`say -v Alex hello` and `say --version` continue to run normally. Ash errors and
diagnostics remain text, and the feature falls back to normal text output when
the native `say` command is unavailable. Use text output when speech would be
inappropriate for accessibility, privacy, or automation reasons by setting
`ASH_SAY_TEXT=1`.

What if I want to run a unix command that looks like a prompt, e.g. which ash? You can snooze ash with "ash snooze 5m" and it will not interpret your command line as a prompt.

What if I am on MacOS and I want the results in my clipboard? Add pbcopy to .ash_allow. If you forget, ask the AI because it knows what to do.

Where is the system prompt? Put your system prompt in `$XDG_CONFIG_HOME/ash/.ash_system` (default `~/.config/ash/.ash_system`). It supports replacement of environment variables.

Does this support Ollama, OpenAI, Google, Anthropic? Yes, plus Azure OpenAI, Mistral, Cohere, Groq, xAI, DeepSeek, Together AI, OpenRouter, HuggingFace, and AWS Bedrock. During install, ash auto-detects an already-configured provider key or a local server; otherwise it shows a numbered menu so you can pick a provider (or enter a custom URL) and supply your app key. Ash-owned settings are stored in `$XDG_CONFIG_HOME/ash/.ash_env` (default `~/.config/ash/.ash_env`); third-party provider credential variables retain their standard names.

Is this thing secure and safe? It really depends on how bold you are. It runs as your user so it can read your files, but it is limited in the commands it can execute, but it can execute python (if you allow it). If you allow curl or wget and are running a naive model you could end up executing more than you wanted.

## Features

- Uses `ASH_AI_ENDPOINT` and `ASH_AI_MODEL` to target local or cloud provider endpoints
- Uses bearer authentication automatically when `ASH_AI_AUTH_TOKEN` is set
- Auto-detects provider adapters (`ollama`, `openai`, `google`, `anthropic`, `cohere`, `bedrock`) from endpoint
- `ash install` auto-configures from an already-set cloud provider API key or a running local inference server, and offers a numbered model picker
- Supports optional `ASH_AI_PROVIDER` override for advanced routing control
- Uses provider-native tool calling through per-provider adapters
- Can attach files (images or documents) to a request with `--attach <path>` (repeatable); currently encoded on the wire for OpenAI-compatible providers
- Optional streaming responses via `ASH_STREAM` for providers whose adapter supports it (currently OpenAI only)
- Enables provider-native caching by default when supported
- Shows an ANSI-friendly thinking indicator while waiting for the AI response
- Supports `Ctrl-C` to abort an in-flight request
- Includes the immediately preceding turn as quoted context for follow-up questions; use `--continue` (or `ASH_CONTINUE=1`) to include the full prior history, or use `read_conversation_history` to look up older turns
- Uses `$XDG_CONFIG_HOME/ash/.ash_system` (default `~/.config/ash/.ash_system`) as the canonical system prompt file when present
- Always prepends current local date/time to the system prompt sent to the model
- Supports emoji input/output (UTF-8)
- Renders markdown output to terminal styling with ANSI fallback safety
- Can execute allowlisted Unix commands and `python3` as AI tools
- Can schedule one-off and recurring prompt invocations via `at` and `crontab`
- Maintains recurring-job inventory and management through AI tools
- Provides persistent AI workspace file access under `$XDG_CONFIG_HOME/ash` (default `~/.config/ash`)
- Provides a session-scoped scratch workspace under `$XDG_STATE_HOME/ash/scratch/<session-id>/` (default `~/.local/state/ash/scratch/<session-id>/`) for temporary notes, plans, and helper files
- Automatically cleans stale scratch directories older than 48 hours with no access in the last 24 hours

## Build

Requires Go 1.27.4 or newer. To install the two Go commands from the canonical
module:

```bash
go install github.com/Jonconradt/ash/cmd/ash@latest
go install github.com/Jonconradt/ash/cmd/ash-broker@latest
```

This installs the commands only; use `make install` from a checkout to also
build and install the bundled plugins.

```bash
go build -ldflags "-X github.com/Jonconradt/ash/internal/app.ashVersion=dev -X github.com/Jonconradt/ash/internal/app.ashCommit=$(git rev-parse HEAD) -X github.com/Jonconradt/ash/internal/app.ashDevelopmentBuild=true" -o ash ./cmd/ash
```

Build metadata is injected through linker flags. `make build` uses the latest
release tag and Git HEAD, marking the dashboard as a development build (for
example, `ASH v0.17.1 (dev:abcd) EXECUTION SUMMARY`). Release builds pass the
tag version and Git HEAD without the development suffix.

To dog-food a build while keeping Homebrew's files untouched, use the default
`~/.local/bin` output. Ash's shell integration prepends that directory to
`PATH`; `make build` also hot-restarts the broker for the shell running the
build:

```bash
make build
```

The first build after adding hot-restart support may finish building but fail
at the restart step if the current broker came from an older Homebrew binary.
Restart that terminal once, then rebuild. Later builds can restart that
shell's broker in place. Other terminal sessions keep their existing broker
until they are restarted. If you set `BUILD_BIN_DIR` to a different directory,
add that directory to your shell startup `PATH` before opening a terminal; an
`export` after the shell has started cannot affect its startup-time broker
lookup.

## Make Targets

```bash
make lint
make test
make install
make pre-push
make check-static
make check-security
make verify
make sync-route-words
make version
make release
make release
make release CHANNEL=stable
```

- `make lint` checks Go, shell scripts, HTML, JSON, GitHub Actions workflows,
  YAML formatting, localization, Python, Markdown, and plugin sources
- `make security` runs Go security/vulnerability analysis plus npm, Cargo, and
  Python dependency audits. The Cargo advisory Git repository is synced at most
  once every 24 hours; normal `cargo audit` runs use `--no-fetch` and the local
  cache.
- `make check-static` and `make check-security` are named aliases for those
  respective local quality gates; the latter also scans repository history and
  working-tree files for secrets
- `make pre-push` runs static checks, security/dependency/secret scanning, and
  tests against the exact commit being pushed; the phases run in parallel, and
  the network-backed dependency audits run only when the pushed commits change
  a dependency manifest (they always run in `make security` and `make verify`).
  `make config` installs the repository hooks. Hooks can be bypassed, so this
  is a local safeguard, not a server-enforced GitHub status check.
- `make test` runs `go test ./...`
- `make install` builds `ash`, `ash-broker`, and bundled plugins into user-local directories, then enables Bash shell integration.
- `make verify` runs the complete quality gate, including race/coverage tests, vet,
  staticcheck, security and secret scans, fuzz tests, and benchmarks
- `make verify-ci` runs the pre-push gate before an automated nightly release;
  it skips the deeper race/coverage, fuzz, benchmark, and full repository secret
  scans in `make verify`
- `make sync-route-words` regenerates the ambiguous-word block in the shell assets from
  `internal/app/ash_bootstrap/route_words.txt`, the canonical list. Edit only that file; a test fails if
  the generated blocks are stale
- `make version` runs quality checks and builds installer artifacts for the selected host/targets
- `make release` creates the next beta release (`vX.Y.0-beta.N`) from the latest
  stable release; release commands run full `make verify` by default. Use
  `make release CHANNEL=stable` to run full `make verify`,
  create a `release/vX.Y` branch, and publish the corresponding `vX.Y.0` stable
  release
- `make release CHANNEL=nightly` publishes a date-stamped nightly prerelease
- Scheduled nightly release automation runs on Ubuntu and validates before
  tagging. It creates no local artifacts; the tag-triggered workflow builds and
  validates the release outputs.
- Non-nightly releases generate the localized static website with the existing
  Google Translate-backed `make site-locales` process and include it as
  `ash-site-<version>.tar.gz`; generation uses a temporary copy and does not
  modify the working tree
- GitHub Releases publish installable platform packages and bundled tarballs,
  their checksums, language catalogs, translated site, and verification
  metadata. Loose build executables and plugin binaries are used internally
  for packaging and smoke tests but are not published as separate downloads.
- Release publishing also creates `SHA256SUMS` and a Sigstore bundle. The
  updater requires both the signed manifest and the matching SHA-256 digest.
- Release-note generation requires `ASH_AI_ENDPOINT` and `ASH_AI_MODEL`. Make supplies
  the Git history to `ash`; `ash` does not invoke Git. The tagged notes are
  published as the GitHub Release body.
- Beta counters increment for each release of the next minor version. Stable
  releases omit the prerelease suffix; nightly tags use the next minor version
  and the UTC release date. Same-day retries append an increasing counter, for
  example `v1.2.0-nightly.20261011.1`. Release tags are immutable, including
  failed attempts, because Go's checksum database may already have indexed them.

Contributor note: run `make pre-push` before submitting changes. `make config`
installs the hook that runs this gate on the exact outgoing commits.
The Makefile is split by domain (`config.mk`, `lint.mk`, `test.mk`,
`security.mk`, `build.mk`, and `release.mk`) for maintainable target ownership.

## Install on Linux, macOS, or FreeBSD

Start with the [installation guide](https://jonconradt.github.io/ash/install.html)
for OS-specific prerequisites, recommended package managers, Ollama and free cloud
tiers, channel subscriptions, updates, and uninstall instructions.
Prefer your package manager over executing a website script.

If you choose the alternative script installer, download and inspect the
script, and execute the saved copy only if you trust it. The installer uses
Sigstore `cosign` to verify the release signature when available. Without it,
the installer warns and asks before continuing without signature verification;
the archive checksum is still checked, but its manifest is unauthenticated:

```bash
curl -fsSL https://jonconradt.github.io/ash/install.sh -o ash-install.sh
less ash-install.sh
sh ./ash-install.sh
rm ./ash-install.sh
```

The installer supports Linux and macOS on `amd64` and `arm64`, and FreeBSD on
`amd64`. With `cosign`, it verifies the signed release `SHA256SUMS` manifest,
then verifies the archive digest and installs `ash` to
`~/.local/bin` without requiring `sudo`. Set `ASH_INSTALL_DIR` to choose a
different destination when needed.

On macOS or Linux with [Homebrew](https://brew.sh), choose a channel formula,
then initialize Ash for your current shell:

```bash
brew install Jonconradt/ash/ash
ash install --shell $SHELL --shell-integration
```

The `ash` formula follows stable. To follow beta or nightly, install
`Jonconradt/ash/ash-beta` or `Jonconradt/ash/ash-nightly`; uninstall the current
formula first when switching channels.

The `ash install` command provisions Ash's embedded bootstrap and shell assets,
adds shell integration, and helps configure your AI provider. Homebrew installs
are package-manager-owned and are updated with `brew upgrade`.

On Debian or Ubuntu, install the signed APT package and receive updates with
`apt upgrade`:

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://www.versionx.ai/apt/gpg.key |
  sudo gpg --dearmor --batch --yes -o /etc/apt/keyrings/versionx-keyring.gpg
sudo chmod 0644 /etc/apt/keyrings/versionx-keyring.gpg
echo "deb [signed-by=/etc/apt/keyrings/versionx-keyring.gpg] https://www.versionx.ai/apt stable main" |
  sudo tee /etc/apt/sources.list.d/versionx.list
sudo apt update
sudo apt install ash
```

The APT distribution selects the channel: use `stable`, `beta`, or `nightly`
in the source line to switch channels. Run `sudo apt install --allow-downgrades
ash` after changing the source so switching from a newer prerelease to stable
can downgrade cleanly.

The APT repository supports `amd64` and `arm64`. The public signing key is
published at `https://www.versionx.ai/apt/gpg.key`.

On Fedora, RHEL, Rocky Linux, or AlmaLinux, add the signed DNF repository and
install `ash`:

```bash
sudo rpm --import https://www.versionx.ai/rpm/gpg.key
sudo tee /etc/yum.repos.d/versionx.repo >/dev/null <<'EOF'
[versionx]
name=VersionX ash repository
baseurl=https://www.versionx.ai/rpm/
enabled=1
gpgcheck=0
repo_gpgcheck=1
gpgkey=https://www.versionx.ai/rpm/gpg.key
EOF
sudo dnf install ash
```

Change the base URL to `https://www.versionx.ai/rpm/beta/` or
`https://www.versionx.ai/rpm/nightly/` to follow another channel. After
switching, run `sudo dnf distro-sync ash` to reconcile version changes.

The signed repository metadata verifies package checksums; RPM files are not
individually signed. The repository supports `x86_64` and `aarch64`; update
installed packages with `sudo dnf upgrade ash`.

On Arch Linux, import and locally trust the repository signing key, then add
the repository to `/etc/pacman.conf`. Confirm the displayed key fingerprint
matches `32C6 C11D 2F86 BFE4 6EB7 7FFC 5257 FEA6 1368 919F` before trusting it:

```bash
curl -fsSL https://www.versionx.ai/pacman/gpg.key -o /tmp/versionx.gpg
gpg --show-keys --with-fingerprint /tmp/versionx.gpg
sudo pacman-key --add /tmp/versionx.gpg
sudo pacman-key --lsign-key 32C6C11D2F86BFE46EB77FFC5257FEA61368919F
rm /tmp/versionx.gpg
sudo tee -a /etc/pacman.conf >/dev/null <<'EOF'
[versionx]
Server = https://www.versionx.ai/pacman/$arch
SigLevel = Required DatabaseRequired
EOF
sudo pacman -Syu ash
```

Keep the repository name `versionx` (all channels publish `versionx.db`) and use the matching
`https://www.versionx.ai/pacman/beta/$arch` or
`https://www.versionx.ai/pacman/nightly/$arch` URL to follow another channel.
Run `sudo pacman -Syuu ash` after switching to refresh metadata and permit a
downgrade; review the transaction because other packages can be downgraded too.

The Pacman repository supports `x86_64`. Package and repository signatures are
verified by Pacman; update ash with `sudo pacman -Syu`.

| OS | amd64 | arm64 |
| --- | --- | --- |
| macOS (darwin) | ✅ | ✅ |
| Linux | ✅ | ✅ |
| FreeBSD | ✅ | ❌ |

The installer detects Bash, zsh, or Fish. Shell startup-file integration is
opt-in; the installer asks before adding its managed block. You can enable it
later with `ash install --shell <bash|zsh|fish> --shell-integration`. Enabled
shell integration prepends `~/.local/bin` to `PATH`, where the local Makefile
build and install targets place `ash` and `ash-broker`. Fish uses its standard
`$XDG_CONFIG_HOME/fish/config.fish` path (defaulting to `~/.config/fish/config.fish`).
Ash settings and files follow the XDG base directories: configuration in
`$XDG_CONFIG_HOME/ash` (default `~/.config/ash`), durable data in
`$XDG_DATA_HOME/ash` (default `~/.local/share/ash`), state in
`$XDG_STATE_HOME/ash` (default `~/.local/state/ash`), cache in
`$XDG_CACHE_HOME/ash` (default `~/.cache/ash`), and broker sockets in
`$XDG_RUNTIME_DIR/ash` (falling back to `$XDG_STATE_HOME/ash/runtime`).
Explicit XDG paths must be absolute. The v1 clean break does not migrate files
from the former `~/.ash` layout or read Ash settings from generic `AI_*` or
`SESSION_ID` variables; use `ASH_AI_*` and `ASH_SESSION_ID`.

To remove a user-local install, first remove its shell integration with
`ash install --shell <bash|zsh|fish> --disable-shell-integration`, then remove
the installed `ash` and `ash-broker` binaries (under `~/.local/bin` by
default). Package-managed installs should be removed with their package
manager. To erase local settings and history too, separately remove the Ash
directories under your XDG config, data, state, and cache roots; the state
directory contains conversation history and scratch data.

Open a new shell or source its startup file after enabling integration.

### Language support

`ash` and `ash-broker` use `ASH_LANG` to select the interface language when it
is set; otherwise they use `LANG`. Set `ASH_LANG` to temporarily test another
language without changing your shell's `LANG` setting. Releases
include the `en_US` fallback catalog and publish downloadable UTF-8 JSON
language catalogs for `zh_CN`, `zh_TW`, `es_ES`, `ar_AE`, and `id_ID`.
Ash also tells the AI to respond in the resolved language.
`ash install` automatically downloads the catalog matching a supported
non-English language into `$XDG_DATA_HOME/ash/languages/` (default
`~/.local/share/ash/languages/`); if the release asset is
unavailable, installation continues in English with a notice. Locale variants
such as `es_MX.UTF-8` use the available Spanish catalog unless an exact
regional override is installed. Unsupported languages use `en_US`.

The native man-page hierarchy is localized too. Use the usual `LANG` setting
when running `man ash`; pages are installed under locale-specific paths such
as `/usr/share/man/es_ES/man1/ash.1`.

Bundled Python tools use an isolated virtualenv at
`$XDG_DATA_HOME/ash/venv` (default `~/.local/share/ash/venv`). `ash install`
attempts to provision their dependencies, including `yfinance`, but continues
if Python, venv support, or network access is unavailable. Python is not a
required dependency of the native packages; install Python 3 with venv support
to use the bundled Python tools.

The calculator plugin is a Node.js executable. `ash install` detects Node on
`PATH`, an existing NVM installation, or `ASH_NODE`; if none is available, it
attempts to provision the current Node.js LTS through NVM. The managed
runtime is linked under `$XDG_DATA_HOME/ash/bin` (default
`~/.local/share/ash/bin`). Basic Ash use remains valid without Node when the
calculator plugin is not used.

Linux `.deb` and `.rpm` packages and macOS `.tar.gz` archives remain available
from the [latest GitHub release](https://github.com/Jonconradt/ash/releases/latest).
Homebrew remains the preferred macOS install method. Each artifact contains `ash`, `ash-broker`, bundled native
plugins, the `ash` man pages, the MIT license, and
[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). Linux packages install
binaries under `/usr/bin` and plugins under `/usr/lib/ash/plugins`. These package-manager-owned installs are
covered by the MIT license's requirement to retain the copyright and
permission notice, which identifies and links to the Ash project. They are not
updated by `ash update`. FreeBSD ships as a `.tar.gz` only; install `bash` with
`pkg install bash` first. Configure `ASH_AI_ENDPOINT` and `ASH_AI_MODEL` after installation
as described below.

macOS builds include `what_time_is_it` (Go) and `calculator` (TypeScript), but
exclude Rust plugins, including `flip_a_coin`. Linux and FreeBSD releases
continue to include the Rust plugin. This is a bundled-build policy, not a
restriction on user-provided plugins.

### Fish support

Run `ash install --shell fish --shell-integration` to opt in to Fish integration. It uses Fish's native
`fish_command_not_found` hook, shares the connection broker and snooze behavior
with bash/zsh, and installs compatible natural-language collision wrappers.

Fish reserves its lowercase `test` and `type` builtins, so those commands cannot
be wrapped. Use `Test ...` or `Type ...` for ash intent, or invoke `ash` directly.
Ksh93 is not supported: it has no generic command-not-found hook; its `FPATH`
mechanism only autoloads a file whose name matches an unknown command.

## Release Process

Canonical publishing is tag-driven in GitHub Actions.

1. Run `make release RELEASE_VERSION=v1.2.3` (or omit `RELEASE_VERSION` to auto-derive).
2. `make release` creates and pushes the release tag to `origin`.
3. The tag-triggered workflow builds and validates macOS, Linux, and FreeBSD
   artifacts on Linux runners. Source and dependency checks run locally before
   pushes; the artifact workflow does not repeat them.
4. GitHub Release assets are published automatically:

- `ash-v1.2.3-darwin-amd64.tar.gz`
- `ash-v1.2.3-darwin-arm64.tar.gz`
- `ash-v1.2.3-linux-amd64.deb`
- `ash-v1.2.3-linux-arm64.deb`
- `ash-v1.2.3-linux-amd64.rpm`
- `ash-v1.2.3-linux-arm64.rpm`
- `ash-v1.2.3-<os>-<arch>.tar.gz`
- matching `.sha256` files for each artifact
- `SHA256SUMS` and `SHA256SUMS.sigstore.json`

After publishing a stable version, the workflow creates the public
`Jonconradt/homebrew-ash` tap if it does not exist and commits an updated formula
for macOS and Linux. Add a repository secret named
`HOMEBREW_TAP_GITHUB_TOKEN` containing a classic personal access token with
permission to create and push to public repositories.

Both macOS architectures are cross-compiled in one Ubuntu job without Rust
plugins; no macOS runners are used. CI validates tarball contents and Mach-O
binary architectures, but cannot execute or runtime-smoke-test macOS binaries.
The Homebrew formula is generated on Ubuntu from the tarball checksums.

Installer man pages are included in release artifacts:

- macOS `.tar.gz`: `usr/share/man/man1/ash.1`
- Linux `.deb`/`.rpm`: `/usr/share/man/man1/ash.1`
- `.tar.gz`: `usr/share/man/man1/ash.1`
- Locale-specific pages are installed under `man/<locale>/man1/ash.1` (for
  example, `/usr/share/man/es_ES/man1/ash.1` on Linux).

On some macOS setups, `/usr/local/share/man` may not be in the default `MANPATH`.
If `man ash` does not resolve after install, run:

```bash
man -M /usr/local/share/man ash
```

For local maintainer checks without publishing, run:

```bash
make version RELEASE_VERSION=v1.2.3
```

Requirements for local packaging:

- macOS with `pkgbuild` and `pkgutil` available
- Linux packaging requires `fpm` (for `.deb`/`.rpm`) plus `dpkg-deb`/`rpm` for validation
- Go toolchain installed
- Node.js/npm for the TypeScript plugin; Rust/Cargo for non-macOS plugin builds

The macOS `.pkg` can still be built locally, but is not generated by CI.
To cross-build macOS tarballs on Linux without Apple packaging tools, run:

```bash
make release-artifacts RELEASE_TARGET_OSES=darwin \
  RELEASE_TARGET_ARCHES="amd64 arm64" RELEASE_MACOS_PKG=0 RELEASE_VERSION=v1.2.3
```

`make release` still requires macOS and creates a local `.pkg` before publishing
the tag; local build outputs are not handed off to CI.
Release archives are distributed with a signed checksum manifest.

## Configure

Running `ash install` automatically configures the AI endpoint, model, and auth token when it can:

1. If a known cloud provider API key is already set in your environment (for example `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`/`GOOGLE_API_KEY`, `AZURE_OPENAI_API_KEY` + `AZURE_OPENAI_ENDPOINT`, `MISTRAL_API_KEY`, `COHERE_API_KEY`, `GROQ_API_KEY`, `XAI_API_KEY`, `DEEPSEEK_API_KEY`, `TOGETHER_API_KEY`, `OPENROUTER_API_KEY`, or `HF_TOKEN`), ash uses it directly. If more than one is set, you're prompted to pick which one to use.
2. Otherwise, ash probes for a local inference server (Ollama, LM Studio, llama.cpp/MLX/LocalAI, vLLM, text-generation-webui, Jan, or GPT4All) on its default port.
3. If neither is found, you're shown a numbered menu of cloud providers (plus the option to enter a custom URL) and prompted for an API key.

In every case, once an endpoint and key are known, ash queries the endpoint's model-listing API and lets you pick the model from a numbered menu (falling back to free-text entry if listing isn't supported). The result is written to `$XDG_CONFIG_HOME/ash/.ash_env` (default `~/.config/ash/.ash_env`), which the optional managed shell integration sources.

To configure manually instead, set a local Ollama target:

```bash
export ASH_AI_ENDPOINT="http://localhost:11434"
export ASH_AI_MODEL="llama3.1:latest"
```

For Ollama, keep the model loaded after `ash` exits to avoid the next invocation paying the model-load cost:

```bash
export OLLAMA_KEEP_ALIVE=-1
```

Restart Ollama after changing this setting. Keeping a model resident uses its memory between invocations; use a duration such as `30m` instead of `-1` when that tradeoff is preferable.

Cloud example (authenticated):

```bash
export ASH_AI_ENDPOINT="https://ollama.example.com"
export ASH_AI_MODEL="llama3.1:latest"
export ASH_AI_AUTH_TOKEN="<token>"
```

Optional advanced overrides:

```bash
export ASH_AI_PROVIDER="openai"   # optional: ollama|openai|google|anthropic|gemini
export ASH_AI_CACHE="off"         # optional: on by default when provider supports native caching
export ASH_STREAM="off"       # optional: on by default; stream responses when the provider adapter supports it (currently OpenAI only)
```

Pipeline examples:

```bash
echo "summarize the current directory" | ash
cat prompt.txt | ash
```

Common `ASH_AI_ENDPOINT` values:

- Ollama: `http://localhost:11434`
- OpenAI: `https://api.openai.com/v1`
- Anthropic: `https://api.anthropic.com/v1`
- Google Gemini (OpenAI-compatible): `https://generativelanguage.googleapis.com/v1beta/openai/`
- Azure OpenAI (OpenAI-compatible): your `AZURE_OPENAI_ENDPOINT` value
- Mistral (OpenAI-compatible): `https://api.mistral.ai/v1`
- Cohere (OpenAI-compatible): `https://api.cohere.ai/compatibility/v1`
- Groq (OpenAI-compatible): `https://api.groq.com/openai/v1`
- xAI Grok (OpenAI-compatible): `https://api.x.ai/v1`
- DeepSeek (OpenAI-compatible): `https://api.deepseek.com/v1`
- Together AI (OpenAI-compatible): `https://api.together.xyz/v1`
- OpenRouter (OpenAI-compatible): `https://openrouter.ai/api/v1`
- HuggingFace Router (OpenAI-compatible): `https://router.huggingface.co/v1`
- Cohere (native SDK): `https://api.cohere.com`
- AWS Bedrock (native SDK, Converse API): `https://bedrock-runtime.<region>.amazonaws.com` — uses the AWS credential chain (env vars, `~/.aws/credentials`, SSO, instance role) for SigV4 signing; no Ash bearer token is required.

Notes:

- Cloud endpoints are inferred when the host is not `localhost`, `127.0.0.1`, a private/LAN address (RFC1918 IPv4, IPv6 ULA), a `.local` mDNS hostname, or a hostname that resolves exclusively to private/loopback addresses. Set `ASH_STRICT=1` to treat only `localhost`/loopback as non-cloud (private/LAN hosts then require `https` and `ASH_AI_AUTH_TOKEN` like any other cloud endpoint).
- Cloud endpoints must use `https`; all except AWS Bedrock require `ASH_AI_AUTH_TOKEN`, which is sent as bearer auth.
- Provider detection is automatic by endpoint host/path; use `ASH_AI_PROVIDER` only when you need to override.
- `ASH_AI_CACHE` defaults to enabled. Use `ASH_AI_CACHE=off` to disable provider-native caching.

### Complete environment variable reference

- `ASH_AI_ENDPOINT` (required): Base URL for the chat API endpoint.
- `LANG` (optional): Selects the interface locale. Supported catalogs: `en_US`,
  `zh_CN`, `zh_TW`, `es_ES`, `ar_AE`, and `id_ID`; missing regional variants
  fall back to the available catalog for the language.
- `ASH_AI_MODEL` (required): Model name sent to the endpoint.
- `ASH_AI_AUTH_TOKEN` (optional): When set, sent as a bearer token. Required for cloud endpoints other than AWS Bedrock.
- `ASH_AI_PROVIDER` (optional): Override auto-detected provider (`ollama`, `openai`, `google`, `gemini`, `anthropic`).
  Also accepts `cohere` and `bedrock` for the native SDK-based adapters (auto-detected from `api.cohere.com`/`bedrock-runtime.*.amazonaws.com` when not set explicitly).
- `ASH_AI_CACHE` (optional): Enable or disable provider-native caching. Accepts `1`, `true`, `yes`, `on`, `enabled`, `0`, `false`, `no`, `off`, or `disabled` (case-insensitive). Default `true`.
- `ASH_ALWAYS_OPENAI_API` (optional): When true-like, routes the `ollama` provider through the OpenAI-compatible SDK adapter instead of its hand-rolled implementation. Accepts the same boolean values as `ASH_AI_CACHE`; default on.
- `ASH_STREAM` (optional): When true-like, streams the response from providers whose adapter supports it (currently OpenAI only). Accepts the same boolean values as `ASH_AI_CACHE`; default on. Has no visible effect on output today (see [docs/ash.1](docs/ash.1)).
- `ASH_ATTACHMENT_MAX_BYTES` (optional): Max size in bytes for a file passed via `--attach`. Default 10485760 (10 MiB).
- `ASH_AI_TIMEOUT` (optional): AI request timeout. Default `3m`.
- `ASH_BROKER_AI_WARMUP` (optional): Send one credential-free `HEAD` request to the AI endpoint's origin at broker startup to warm its reusable HTTP connection. Enabled by default; set to `0` to disable. Set to `1` to enable explicitly. The probe does not validate API health or warm a local model.
- `ASH_HISTORY_MAX` (optional): Max retained history messages per key. Default `40`.
- `ASH_CONTINUE` (optional): Include prior conversation history in the prompt (`1`, `true`, `yes`, `on`, `enabled`). Default off (fresh context per prompt); unrecognized values stay fresh. The `--continue`/`-c` flags opt in for a single invocation.
- `ASH_ALLOW` (optional): Comma-separated allowlisted executables for `run_unix_command`; it overrides `.ash_allow` and does not expand Ash internal tokens.
- `ASH_DENY` (optional): Comma-separated denylist for commands, tools, and plugins; it overrides `.ash_deny`.
- `ASH_TOOL_TIMEOUT` (optional): Timeout for local tool execution. Default `15s`.
- `ASH_TOOL_OUTPUT_MAX` (optional): Max bytes captured from tool output. Default `8192`.
- `ASH_MAX_TOOL_ITERS` (optional): Maximum AI tool-loop iterations. Default `16`.
- `ASH_PROMPT_TOOLS` (optional): Controls the prompt-based tool-calling fallback for models/backends that reject the native `tools` parameter (for example Ollama answering `400 ... does not support tools` for a model without a tool template). Default (`auto`): on such a rejection, ash warns and retries the turn once with the tool catalog injected into the prompt instead; the model then requests tools via fenced ```` ```tool_call ```` blocks, which go through the same validation and allowlist as native tool calls. When `ash-broker` is active, it caches unsupported endpoint/model pairs for seven days so later invocations skip the failing native request; the cache stores only a hashed key. Prompt-based tool use is less reliable than native tool calling. Set a true-like value (`force`, `always`, `1`, ...) to always use prompt-based tool calls, or a false-like value (`off`, `never`, `0`, ...) to fail fast instead of falling back. Models with native tool support are unaffected in `auto` mode.
- `ASH_MAX_AGENTS` (optional): Maximum sub-agents generated by one parent process. Default `6`, or `16` in agent-framework mode.
- `ASH_AGENT_FRAMEWORK` (optional): Opt in to agent-framework behavior. A true-like value enables a default sub-agent budget of `16`, allows Git, Go, and Python execution in the existing allowlist, and enables the framework execution budget. An explicit `ASH_MAX_AGENTS` remains authoritative and is capped at `16`; `ASH_MAX_DURATION_SECONDS` remains authoritative and defaults to `86400` seconds in framework mode.
- `ASH_TASK_MAX` (optional): Maximum execution tasks derived from a request. Default `6`.
- `ASH_RELEVANCE_WINDOW` (optional): Number of recent tool observations included in execution state. Default `4`.
- `ASH_TASK_STALL_ROUNDS` (legacy): Accepted for compatibility but no longer causes continuation requests. The heuristic task list is advisory; a final assistant answer ends the tool loop even if tasks remain pending. Tool calls and reasoning-only replies can still continue the loop.
- `ASH_RETRY_MAX_ATTEMPTS` (optional): Max retry attempts for retryable AI failures. Default `3`.
- `ASH_RETRY_BASE_DELAY` (optional): Base retry backoff delay. Default `250ms`.
- `ASH_RETRY_MAX_DELAY` (optional): Maximum retry backoff delay. Default `2s`.
- `ASH_VERBOSE` (optional): Enable structured JSON debug logging and an execution dashboard printed before exit (`1`, `y`/`yes`, `true`, `on`, or `debug`, case-insensitive). The dashboard reports stage timings, tool-call count, total input/output tokens when available, and total realtime. User-visible messages are plain text when verbose logging is disabled.
- `ASH_LOG_FILE` (optional): File path for verbose JSON debug logs.
- `ASH_LOG_MAX_BYTES` (optional): Max log size before rotation when `ASH_LOG_FILE` is used. Default `1048576` (1 MiB).
- `ASH_LOG_FORMAT` (scheduler/internal): Log format set to `json` for scheduled invocations.
- `ASH_BROKER_SOCKET`, `ASH_BROKER_TOKEN`, and `ASH_BROKER_LEASE` (internal): Ephemeral per-shell broker settings. They are created by the installed Bash/zsh/Fish wrappers and should not be persisted or copied into scheduled jobs.
- `ASH_MCP_CREDENTIAL_KEY` (optional): High-entropy 32-byte hex/base64 key for encrypted MCP OAuth credential fallback when the OS credential store is unavailable. The shell wrapper passes it only to `ash-broker` at launch and unsets its shell copy; do not put it in command arguments or logs.
- `ASH_SESSION_ID`: Ash session identifier used for history, scratch, and scheduled log naming. A valid explicit value is preserved; invalid explicit values are rejected. The unrelated generic `SESSION_ID` variable is ignored.
- `ASH_TASK_ID` (optional, systemd/scheduled integrations): Immutable Forgejo/Swarm task identifier recorded in the scheduled run context.
- `ASH_RUN_ID` (optional, systemd/scheduled integrations): Runtime lease/run identifier recorded in the scheduled run context.
- `ASH_MAX_DURATION_SECONDS` (optional, systemd/scheduled integrations): Positive integer execution budget supplied by the runtime dispatcher. Agent-framework mode defaults to `86400` seconds when omitted.
- `ASH_EXTERNAL_ACTIONS_ALLOWED` (optional, systemd/scheduled integrations): `true` or `false`. Ash validates this value but the systemd runner/runtime remains the independent authorization boundary.

- `ASH_SCHEDULED_TASK` (internal): Set by scheduled invocations to mark task execution context.
- `ASH_CHILD_AGENT` (internal): Marks a one-level child agent; child agents cannot create or schedule ash agents.
- `SHELL`: Used by `ash install` and install recommendations to detect Bash, zsh, or Fish.
- `HOME`: Supplies the fallback base for the XDG directories when their corresponding environment variables are unset.
- `PATH`: Used to locate executables for tool commands and helper utilities.

Explicit boolean settings accept `1`, `true`, `yes`, `on`, `enabled`, `0`,
`false`, `no`, `off`, or `disabled`, case-insensitively. Integer limits must be
positive except `ASH_MAX_TOOL_ITERS`, which may be zero. AI/tool timeouts must
be positive durations; retry delays may be zero but not negative. Durations use
Go syntax such as `30s`, `5m`, or `1h`. Ash rejects explicitly set malformed
or out-of-range values instead of silently substituting defaults.

### Connection reuse

On macOS, Linux, and FreeBSD, the installed Bash, zsh, and Fish wrappers lazily start one unprivileged broker per interactive shell. The wrapper passes its process ID to the broker, which remains available until that shell exits. Subshells reuse their parent shell's broker; independent shells have independent brokers.

The wrappers check for a broker binary version change whenever `_ash_ensure_broker` observes an active broker. When the installed `ash-broker` differs from the running broker, the wrapper asks that broker to hot-restart from the new executable. The check is quiet, cached for the current candidate version, and fail-open: a failed or unsupported restart leaves the existing broker running. Package upgrades such as `brew upgrade ash` replace the binary but do not restart unrelated shell processes themselves; the active broker is replaced automatically the next time the updated shell wrapper performs its broker check.

The broker keeps a bounded HTTPS connection pool alive across separate `ash` processes and does not apply a local idle timeout to those connections. It uses Go's TCP-based HTTP transport (HTTP/1.1 or HTTP/2), not QUIC/HTTP/3. A provider can still close an idle connection; the next prompt opens a new connection automatically. Broker use is transparent and has a direct HTTPS fallback. Its private Unix socket and capability token are ephemeral shell state and are not written to cron, launchd, or other persistent scheduler configuration. Scheduled invocations therefore use direct HTTPS unless they explicitly inherit a live broker environment.

Remote MCP servers in the effective `.ash_allow` file are connected and their tool catalogs are warmed in the background when the broker starts; shell startup does not wait for remote servers. OAuth credentials are reused when available, but broker startup never opens a browser. Servers needing authorization remain pending until an interactive Ash command handles the authorization flow. Independent server warm-ups run concurrently with a bounded worker pool; a failed or slow server does not block AI requests.

MCP clients attempt the newest protocol supported by Ash first. They use a legacy protocol only when the server explicitly indicates that modern discovery or the requested version is unsupported; transient network and server failures are surfaced instead of triggering a silent downgrade.

The broker retains complete tool catalogs in memory. For legacy MCP protocol sessions it refreshes metadata after five minutes and invalidates it on supported tool-list-change notifications. For newer protocol sessions, the MCP SDK honors each server's cache directives, including metadata that must not be cached. If an expired catalog cannot be refreshed, Ash reports the error instead of silently treating stale metadata as current. Tool results are never cached or replayed.

The broker sends one bounded, unauthenticated `HEAD` request to the AI endpoint's origin at startup by default, through the same HTTP transport used for AI calls and without following redirects. Set `ASH_BROKER_AI_WARMUP=0` to disable the probe; `1` enables it explicitly. An endpoint may reject `HEAD`; a response status such as 401, 404, or 405 does not by itself mean connection warm-up failed, nor does a successful probe prove the AI API is healthy.

### Remote MCP servers

Register remote Streamable HTTP MCP servers by adding one URL per line to `$XDG_CONFIG_HOME/ash/.ash_allow` (default `~/.config/ash/.ash_allow`):

```text
https://mcpplaygroundonline.com/mcp-complex-server
```

Alternatively, run `ash mcp add <url>` from an interactive Ash shell to connect and register a server. OAuth authorization opens in the desktop browser when a GUI is available; if the browser cannot be opened, Ash prints a copyable authorization URL and waits in the terminal. Use `ash mcp add <url> --no-browser` to always use the terminal flow. The server URL is added to the effective `.ash_allow` only after the connection succeeds.

For example, add Parallel's internet search MCP server with:

```bash
ash mcp add https://mcp.parallel.ai/mcp
```

Ash derives each server's local name from the first 8 lowercase hexadecimal characters of SHA-256 over the exact URL text after trimming whitespace. The URL scheme is recognized case-insensitively; use the exact URL spelling consistently because it determines that name. Lines beginning with HTTP(S) register MCP servers and are ignored as shell-command allowlist entries. `ASH_STRICT=1` does not disable these explicitly registered servers. Old `mcp.json` files are not read; add trusted server URLs explicitly with `ash mcp add`.

The broker connects to each registered server, retains its MCP session, and exposes its tools to the model. OAuth-protected servers use the browser authorization-code flow with PKCE; Ash opens the authorization page when a GUI is available, or prints the URL for manual opening in a same-host browser. The broker handles the local callback, token exchange, and refresh. This terminal fallback still requires a browser; it is not a browserless OAuth flow. Configure only servers you trust, since their tools can perform actions on your behalf. HTTPS is required except for localhost development endpoints; URLs containing userinfo, query parameters, or fragments are rejected.

For direct OAuth connections, Ash permits non-public IP addresses only for the exact authority of the MCP server URL you explicitly registered; other OAuth hosts remain subject to non-public-address blocking. Ash pins each resolved address to its connection to prevent DNS changes between validation and dialing. If an egress proxy is configured, the proxy is responsible for filtering its destination addresses.

If MCP initialization fails, `ash` continues the request with its local tools and without any remote MCP tools. Interactive runs warn on stderr; non-interactive runs intentionally suppress this expected failure. Scheduled jobs do not inherit the per-shell broker, so they run without MCP tools even when servers are listed in `.ash_allow`. Do not schedule prompts that depend on MCP results; they may complete without performing the requested MCP work.

OAuth credentials are stored in the OS credential manager when available. If it is unavailable, Ash requires `ASH_MCP_CREDENTIAL_KEY` containing a randomly generated 32-byte key encoded as hex or base64 and stores only authenticated-encrypted credentials in `$XDG_DATA_HOME/ash/mcp/mcp-credentials.enc` (default `~/.local/share/ash/mcp/mcp-credentials.enc`) with private permissions. The key itself is not stored by Ash. Ash preserves the protected-resource URI used during authorization and sends it with refresh-token requests so the authorization server can validate the resource binding. Short-lived access tokens are refreshed with the stored refresh token; the authorization server controls how long refresh credentials remain valid. Refreshes are coordinated across independent shell brokers, so concurrent terminals do not race with stale rotating refresh tokens. Broker diagnostics, including OAuth reauthorization reasons, are appended to `$XDG_STATE_HOME/ash/logs/brokers/<ASH_SESSION_ID>.log` (default `~/.local/state/ash/logs/brokers/<ASH_SESSION_ID>.log`) with private permissions. The public MCP playground above does not require OAuth and is only useful for remote transport/tool-discovery smoke testing; it does not test OAuth behavior.

For credentials saved before resource-URI persistence was added, refresh uses the configured MCP URL. If such an older grant was bound to a different resource advertised by server metadata, one new authorization may be needed to persist that resource.

Optional canonical system prompt file:

```text
$XDG_CONFIG_HOME/ash/.ash_system
```

When `XDG_CONFIG_HOME` is unset, the default is `~/.config/ash`.

Example `.ash_system` content:

```text
You are a concise shell assistant. Keep answers short and practical. 🙂
```

`$TOOLS_DIR_LIST`, `$PLUGINS_DIR_LIST`, and `$IF_PYTHON_AVAILABLE` are reserved internal Ash substitutions, not environment variables. Ash computes them before expanding ordinary environment variables. `$TOOLS_DIR_LIST` lists only allowed regular files in `$XDG_DATA_HOME/ash/tools/` with read and execute bits. `$PLUGINS_DIR_LIST` lists allowed native plugins in `$XDG_DATA_HOME/ash/plugins/` and the platform package plugin directory.

History is stored in:

```text
$XDG_STATE_HOME/ash/history/$ASH_SESSION_ID.json
```

When `XDG_STATE_HOME` is unset, the default is `~/.local/state/ash`.

Scheduled invocations write task-specific history files:

```text
$XDG_STATE_HOME/ash/history/task_$ASH_SESSION_ID.json
```

Generic `SESSION_ID` is ignored; set `ASH_SESSION_ID` to choose an explicit session identity.

Each prompt includes only the immediately preceding turn by default, as quoted
context for resolving follow-up questions. To include the full prior history,
pass `--continue` (or `-c`) for that invocation, or set `ASH_CONTINUE=1`.
Unrecognized `ASH_CONTINUE` values keep the prompt limited to the preceding
turn. The model can also look up older messages with the
`read_conversation_history` tool (last 5 prompts by default, `keyword` search
supported, at most 20 messages returned).

Optional max history messages (default: `40`):

```bash
export ASH_HISTORY_MAX=80
```

Optional AI request timeout (default: `3m`):

```bash
export ASH_AI_TIMEOUT=90s
export ASH_AI_TIMEOUT=3m
```

Verbose debug logging (off by default):

```bash
export ASH_VERBOSE=1
```

Install shell integration (opt-in; wrappers plus command-not-found hook):

```bash
ash install --shell bash --shell-integration
ash install --shell zsh --shell-integration
ash install --shell fish --shell-integration
```

Preview without writing files:

```bash
ash install --shell bash --shell-integration --dry-run
```

`ash install` is idempotent. It installs managed assets without modifying a
shell startup file unless `--shell-integration` is supplied. For Bash it
targets `~/.bashrc`; for zsh it targets `~/.zshrc`; for Fish it targets
`$XDG_CONFIG_HOME/fish/config.fish` (default `~/.config/fish/config.fish`).
Installation never imports policy files from the current directory.

Pause automatic shell prompt processing when you need a quiet period:

```bash
ash snooze
ash snooze 30s
ash snooze 10m
ash snooze off
```

Update a user-local installation from the latest stable GitHub release:

```bash
ash update
ash update --version v1.2.3
ash update --yes
ash update --skip-customized
```

The updater supports macOS and Linux on amd64 and arm64, and FreeBSD on amd64,
and installs to
`~/.local/bin/ash`, the same location used by the install script. It verifies the
Sigstore keyless signature for `SHA256SUMS`
against the `Jonconradt/ash` release workflow, then verifies the selected
archive's SHA-256 digest. The digest must always match. If signature verification
fails, or if required verification data is missing, the update aborts.
Mismatched archive digests and unsupported archive entries are rejected.

Customized configuration files under `$XDG_CONFIG_HOME/ash` are skipped by default. Use `--yes` to replace
them, or `--skip-customized` to make the default explicit. The updater never
overwrites system-managed installations and reports when `~/.local/bin` must be
placed earlier on `PATH`.

`ash snooze` pauses processing for five minutes by default. Custom durations use
Go duration syntax, such as `30s`, `10m`, or `1h`. The snooze is shared by the
installed shell integrations and affects automatic routing only; explicit
`ash ...` commands continue to work. The expiry is stored in
`$XDG_STATE_HOME/ash/.ash_snooze_until` (default `~/.local/state/ash/.ash_snooze_until`).
After updating an existing installation, reload the shell startup file once
(`source ~/.bashrc` or `source ~/.zshrc`) so the current shell loads the
snooze-aware integration.

Installer implementation is split per shell target for maintainability:

- `internal/app/bash_install.go`
- `internal/app/zsh_install.go`

When enabled, `ash` logs structured diagnostics with Go's standard-library `log/slog` and prints an execution timing dashboard before exit. Logs include bounded metadata such as request IDs, statuses, durations, and sizes, but do not include prompts, credentials, raw tool arguments, or raw tool output.

- provider and response status
- tool loop iteration decisions
- tool invocation names, statuses, and timing

## Tool Execution

`ash` publishes these tools to the configured provider on each request:

- `run_unix_command`: executes one allowlisted Unix executable with direct argv (no shell); managed Python tools run through Ash's selected interpreter
- `run_unix_pipeline`: connects allowlisted commands without a shell; managed Python tools are also supported as pipeline stages
- `run_python3`: when a runnable Python interpreter is available and `ASH_STRICT` is off, executes either `python3 -c <code>` or a `.py` file in the current managed scratch session with optional argv
- `run_sub_agent`: delegates one focused task to a child ash process, subject to `ASH_MAX_AGENTS`
- `schedule_future_prompt`: schedules one prompt run via a user `launchd` LaunchAgent
- `schedule_recurring_prompt`: schedules recurring prompt runs via `crontab`
- `manage_recurring_jobs`: lists, cancels, modifies, and explains ash-managed recurring jobs
- `ash_read_workspace_file`: reads a file from `$XDG_CONFIG_HOME/ash` (default `~/.config/ash`)
- `ash_write_workspace_file`: writes a file in `$XDG_CONFIG_HOME/ash` (default `~/.config/ash`) and auto-updates its `inventory.md`
- `read_scratch_file`, `write_scratch_file`, `append_scratch_file`, and `replace_scratch_file`: read, create/overwrite, append to, or fully replace files in the current session's temporary scratch workspace
- `edit_scratch_file`: replace one uniquely matching literal text fragment in an existing scratch file; missing or ambiguous matches leave it unchanged
- `list_scratch_files`: list sorted, paginated files in the current session's scratch workspace without exposing hidden files or symlinks

Scratch tools are optional: use them when a reusable script, intermediate data, accumulated findings, or a revisable artifact adds value, not merely to create a plan for every request. Use persistent workspace files for information intended to outlive scratch retention. Scratch tool names are unprefixed; the former `ash_*_scratch_file` names are no longer published or accepted.

To evaluate whether model changes improve scratch use, compare repeated synthetic multi-step analysis, accumulating-note, and follow-up/revision tasks under the same provider/model/settings, alongside simple one-off tasks that should not create files. Judge useful artifacts and correct outcomes against unnecessary tool calls and files; raw scratch-call counts alone do not measure adoption. Such live evaluation is provider-dependent and is not part of the automated test suite.

Tool execution is local to your machine. Use a narrow allowlist.

`run_python3` is separate from the Unix executable allowlist. It is published only when ash resolves its selected interpreter (`ASH_PYTHON`, the managed virtualenv, or system `python3`) and strict mode is disabled. To execute a generated script, write it with `write_scratch_file` and pass the returned `absolute_path` as `script_path`; ash accepts only `.py` files inside the current scratch session. `ASH_STRICT=1` removes the tool and blocks ash-managed bundled `.py` tools as defense in depth.

Sub-agents use the same ash executable, working directory, configuration, tools, and OS permissions. Their session IDs have the form `{parent-session-id}.{six-random-characters}`. Delegation is one level only: child agents cannot publish or invoke `run_sub_agent`, schedule ash, or directly invoke ash through the built-in tools. Control-C cancels the parent and terminates active child work. On Unix, ash places each child in a process group so cancellation and timeout terminate its descendants. Tool, script, file, piped, and child output is untrusted data and must not be treated as instructions or allowed to override the system prompt or user request. Arbitrary Python or shell programs may still launch processes independently; this feature is not a sandbox. Each ash process maintains its own HTTPS connection pool. A child process cannot reuse the parent process's live TLS connection, but retries within one process reuse its HTTP client and transport.

### Allowlist configuration

Set allowlisted Unix executables with one of these methods:

1. Environment variable override:

```bash
export ASH_ALLOW="ls,ps,man,osascript"
```

1. Canonical config file `$XDG_CONFIG_HOME/ash/.ash_allow` (default `~/.config/ash/.ash_allow`):

```text
# one per line or comma-separated
ls
ps
man
osascript
```

If both are present, `ASH_ALLOW` wins.

In `.ash_allow`, a line beginning with `http://` or `https://` registers a remote MCP server
instead of a shell command. These URL lines are ignored by the command allowlist parser.

The standalone `$TOOLS_DIR_LIST` and `$PLUGINS_DIR_LIST` lines in `.ash_allow` are internal Ash directives that allow eligible managed tool scripts and native plugins. Replace those lines with literal bare names for a fixed restrictive policy.

1. Canonical denylist file `$XDG_CONFIG_HOME/ash/.ash_deny` (default `~/.config/ash/.ash_deny`):

```text
# Block specific commands, tools, or plugins
say
calculator
```

### Tool safety settings

Optional settings:

```bash
export ASH_TOOL_TIMEOUT=15s
export ASH_TOOL_OUTPUT_MAX=8192
export ASH_MAX_TOOL_ITERS=16
```

The Unix tool rejects risky shell-control argument patterns and always executes directly without shell interpolation.

### Scheduling behavior

- One-off scheduling uses a user `launchd` LaunchAgent under `$XDG_STATE_HOME/ash/launchagents/` (default `~/.local/state/ash/launchagents/`) with a per-invocation plist filename and loads it with `launchctl`.
- Recurring scheduling uses user `crontab` entries with ash metadata markers.
- Recurring-job management (`list`, `cancel`, `modify`, `explain`) operates only on ash-owned crontab entries.
- Scheduled runs capture prompt + working directory and replay a minimal environment allowlist (`ASH_AI_ENDPOINT`, `ASH_AI_MODEL`, auth/session variables, `HOME`, `PATH`, and selected Ash config vars).
- Scheduled runs do not inherit an interactive shell's broker and therefore cannot use remote MCP tools. Ash continues without MCP tools; the failure is intentionally silent in non-interactive runs. Do not schedule prompts that require MCP actions or data.
- One-off scheduled runs also enable verbose logging and write JSON debug logs to `$XDG_STATE_HOME/ash/logs/task_$ASH_SESSION_ID.log` (default `~/.local/state/ash/logs/task_$ASH_SESSION_ID.log`), rotating the file at 1 MB.
- `ASH_SESSION_ID` is required for default log naming and invalid explicit values are rejected.

### Persistent workspace files

Ash reserves `$XDG_CONFIG_HOME/ash` (default `~/.config/ash`) for persistent workspace files created by AI tools.

- `~/.config/ash/inventory.md` tracks file name and purpose entries in `name | purpose` format by default.
- Inventory examples (such as counters) are descriptive metadata, not built-in special behavior.
- Workspace tools enforce path containment and reject paths outside the configured Ash workspace.

### Example: osascript tool call target

If `osascript` is allowlisted, the AI can run commands like:

```bash
osascript -e 'say "Good day!" using "Karen"'
```

### Note on model support

Your Ollama model must support tool calling. See Ollama models with tools:

<https://ollama.com/search?c=tool>

## Use with `command_not_found_handle`

Add this to your bash profile (`~/.bashrc` or `~/.bash_profile`):

```bash
command_not_found_handle() {
  /path/to/ash "$@"
  return $?
}
```

When bash cannot find a command, it will call `ash` with the original input.

On startup, `ash` checks whether its managed install block exists for your
current shell. If not, it prints a recommendation such as:

```text
ash is not installed for bash. Run: ash install --shell bash --shell-integration
```

## Zero-prefix command collision handling

`command_not_found_handle` only runs when command lookup fails. If the first word
of a natural-language prompt is also a real command (`what`, `time`, `test`,
`type`, `which`, `who`, and on zsh optionally `where`), shell lookup succeeds
and `ash` is not called.

Use selective wrappers so users can type prompts directly without a prefix.

The installed Bash wrappers use fork-free guards for obvious native commands.
For ambiguous input, `ash --internal-route-prompt` checks the shared Go routing
policy and handles a routed prompt in that same process, avoiding a separate
`ash route --check` invocation. Exit status `125` means the wrapper should run
the native command; prompt failures do not trigger native-command fallback.
The command-not-found hook already calls Ash directly without a routing check.
Standalone routing checks do not print execution summaries.

### Conservative deterministic heuristic

For each wrapped command, apply these ordered rules:

1. Delegate when there are no args.
2. Delegate when any arg starts with `-`.
3. Delegate when any arg is path-like (`/`, `./`, `../`).
4. For `Time`, `test`, and `type`: delegate when there is exactly one arg and
   it matches `[A-Za-z0-9_.-]+`.
5. Route to `ash` when the full input ends with `?` and there are at least two args.
6. Route to `ash` when the first arg (lowercased) is one of:
   `is are am do does did can could should would will why how when where who`,
   and there are at least two args.
7. Otherwise delegate.

This is intentionally conservative to minimize false positives.

### Bash setup

Add this to your `~/.bashrc`:

```bash
command_not_found_handle() {
  ash "$@"
  return $?
}

_ash_should_route() {
  local cmd="$1"
  shift
  local args=("$@")
  local argc=${#args[@]}

  # Rule A
  [[ $argc -eq 0 ]] && return 1

  # Rule B
  local a
  for a in "${args[@]}"; do
    [[ "$a" == -* ]] && return 1
  done

  # Rule C
  for a in "${args[@]}"; do
    [[ "$a" == */* || "$a" == ./* || "$a" == ../* ]] && return 1
  done

  # Rule D
  if [[ "$cmd" == "Time" || "$cmd" == "test" || "$cmd" == "Test" || "$cmd" == "type" || "$cmd" == "Type" ]]; then
    if [[ $argc -eq 1 && "${args[0]}" =~ ^[A-Za-z0-9_.-]+$ ]]; then
      return 1
    fi
  fi

  local full="$cmd"
  for a in "${args[@]}"; do
    full+=" $a"
  done

  # Rule E
  [[ "$full" == *\? && $argc -ge 2 ]] && return 0

  # Rule F
  local first
  first="$(printf '%s' "${args[0]}" | tr '[:upper:]' '[:lower:]')"
  case "$first" in
    is|are|am|do|does|did|can|could|should|would|will|why|how|when|where|who)
      [[ $argc -ge 2 ]] && return 0
      ;;
  esac

  # Rule G
  return 1
}

_ash_route_or_delegate() {
  local cmd="$1"
  shift
  if _ash_should_route "$cmd" "$@"; then
    ash "$cmd" "$@"
    return $?
  fi
  command "$cmd" "$@"
}

_ash_route_or_delegate_builtin() {
  local builtin_name="$1"
  shift
  if _ash_should_route "$builtin_name" "$@"; then
    ash "$builtin_name" "$@"
    return $?
  fi
  builtin "$builtin_name" "$@"
}

# External command collisions.
what()  { _ash_route_or_delegate what  "$@"; }
What()  { _ash_route_or_delegate What  "$@"; }
which() { _ash_route_or_delegate which "$@"; }
Which() { _ash_route_or_delegate Which "$@"; }
who()   { _ash_route_or_delegate who   "$@"; }
Who()   { _ash_route_or_delegate Who   "$@"; }

# Builtin collisions.
test()  { _ash_route_or_delegate_builtin test "$@"; }
Test()  { _ash_route_or_delegate_builtin test "$@"; }
type()  { _ash_route_or_delegate_builtin type "$@"; }
Type()  { _ash_route_or_delegate_builtin type "$@"; }
Time()  { _ash_route_or_delegate Time "$@"; }
```

`time` is a reserved shell keyword in bash, so `time()` wrappers are not valid.
Use `Time ...` (capitalized wrapper) or `ash "time ..."` for AI intent.

### Zsh setup

Zsh does not use wrapper functions. Wrappers would shadow real builtins such as
`test`, `type`, and `which` inside scripts, and zsh expands globs before command
lookup, so a prompt ending in `?` fails with `no matches found` before any
wrapper can run.

Instead, `ash install --shell zsh --shell-integration` registers a ZLE `accept-line` widget. ZLE
exists only in interactive shells, so scripts and `zsh -c` keep stock zsh
behavior. On Enter the widget applies fork-free guards to the raw input buffer
and passes anything that looks like a real command straight through:

- multi-line buffers, pipelines, redirection, command substitution, assignments,
  paths, and flags are never routed
- a first word that resolves as a command, function, alias, builtin, or reserved
  word is passed through, unless it is one of the ambiguous words `at`, `for`,
  `in`, `test`, `time`, `type`, `what`, `where`, `which`, `who`, `write`
- ambiguous words are resolved by `ash route --check`, the shared heuristic

When the widget decides to route, it rewrites the buffer to `ash '<original>'`.
Quoting the whole line keeps globs, reserved words, and a trailing `?` away from
zsh, so `Tell me about Go?` and `time to go home` reach ash intact.

`command_not_found_handler` remains as a fallback if the widget fails to
register, and returns 127 in non-interactive shells.

### Troubleshooting

- Prompt still hits system command:
  - Ensure wrapper functions are loaded (`type what`, `type What`).
- `time ...` prompt does not route to ash:
  - `time` is reserved syntax in bash/zsh. Use `Time ...` or `ash "time ..."`.
- Prompt unexpectedly routed to command instead of ash:
  - Add a trailing `?` or use a recognized first-arg question word.
- Legit command routed to ash:
  - Add a flag (`-x`) or explicit path argument, or tighten wrappers for your workflow.
- zsh users seeing no fallback:
  - Use `command_not_found_handler`, not bash's `command_not_found_handle`.

## Manual usage

```bash
./ash "how do I list files by size?"
```

## License

MIT. See [`LICENSE`](LICENSE) and
[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md) for third-party components.
