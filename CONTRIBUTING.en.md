# Contributing

[简体中文](CONTRIBUTING.md) | **English**

Thanks for taking part. Before you start, read [AGENTS.md](AGENTS.md) (Chinese): it holds the kernel's hard rules, which apply to people and AI assistants alike.

## License

Contributions to this repository are licensed under [AGPL-3.0](LICENSE), like the rest of the project; by opening a pull request you confirm you have the right to license your contribution this way.
Rules for using the project name and logo are in [TRADEMARKS.en.md](TRADEMARKS.en.md).

## Development setup

- Go 1.26+, Node 24+.
- `git config core.hooksPath .githooks` enables the pre-commit checks.

## Building and updating SQLite

Linux releases and container images link the [official SQLite C source](https://sqlite.org/download.html) statically. The build checks the pinned archive length, SHA3-256 digest and source version. It uses `github.com/mattn/go-sqlite3` as the Go binding with the `libsqlite3` tag and our own static library. Loading extensions is disabled. Development builds with `go build` or `CGO_ENABLED=0 go build` retain the pure Go driver. Run `hostower version` to see which engine a binary uses.

- Run `go run ./tools/sqlite -check` from the repository root to check upstream. CI also flags new versions and connection errors. This check leaves the pin unchanged.
- Review the upstream release notes, then run `go run ./tools/sqlite -update` to download and verify the release and update `tools/sqlite/version.txt`. Compare the version, year and SHA3-256 with the official site before committing. The tool rejects downgrades and changed checksums for the same version. Users receive engine updates with the signed panel binary or container image.
- On Linux, build the frontend and run `go run ./tools/buildagent dev`. Debian and Ubuntu builds need GCC, binutils and the cross toolchain for the other architecture (for example, `bash tools/release/cross.sh arm64`). Run `bash tools/release/build.sh --race` for race checks, a database round trip with a pending WAL across both drivers, and static builds for both architectures. Use `bash tools/release/build.sh "$(go env GOHOSTARCH)"` for the native build alone. For offline builds set `SQLITE_ARCHIVE` to a local copy of the official zip file. The same checks apply.

## Before you commit

```bash
gofmt -l .                 # should print nothing
go vet ./...
go test ./...
go run ./tools/hygiene
go run ./tools/i18n        # missing translations
cd web && npm run build
```

## Working with AI coding assistants

The project rules live only in [AGENTS.md](AGENTS.md). OpenAI Codex and DeepSeek Harness read it directly; Claude Code pulls it in through [CLAUDE.md](CLAUDE.md).
Don't write a separate copy of the rules for any one tool; put personal local additions in `AGENTS.local.md`, `CLAUDE.local.md` or `AGENTS.override.md`, which stay out of the repository.

## Versions and releases

- Versions follow Semantic Versioning, starting at `v0.1.0`.
- Before a release, add a section at the top of [CHANGELOG.md](CHANGELOG.md) and [CHANGELOG.en.md](CHANGELOG.en.md), and update `web/package.json`, the image tags under `deploy/`, and the current version mentioned in the documentation.
- Push a `vX.Y.Z` tag; the [release workflow](.github/workflows/release.yml) builds, signs and pushes the images. The notes on the release page are that version's section of `CHANGELOG.en.md`, in English only.
  Before the first release, run `go run ./tools/relsign gen` to create a release key pair: put the public key in the repository variable `HOSTOWER_UPDATE_KEY` and the private key in the secret `HOSTOWER_RELEASE_KEY`.

## Conventions

- **Change the test table before a classification rule** (`internal/kernel/risk/testdata/table.txt`), then the code.
- **The security kernel takes no extension points**: no switches or hooks for highest-level classification, L3, the approval state machine or audit writes.
- **Nothing from a real environment goes into the repository**: examples use reserved address ranges and `example.com` only.
- One change does one thing; the description explains *why*, not just *what*.
- Code comments, UI text and error messages are written in Simplified Chinese (the UI translates them); identifiers are in English.
- README and the FAQ exist in seven languages (`README.md` is English, `README.zh-CN.md` is Simplified Chinese), the other guides in Chinese and English (`*.en.md` is English); when you change one, update the others. Screenshots live in `docs/images/screenshots/`; retake them when the UI changes.
- Don't open public issues for security problems; see [SECURITY.en.md](SECURITY.en.md).
