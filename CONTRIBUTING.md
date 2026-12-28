# Contributing

homies is one Go program that uses only the standard library.

## Build

```sh
go build -o homies .
```

To try your build without touching your own logins, use the tests. Running it directly creates containers in `~/.homies`.

## Test

On macOS:

```sh
go vet . && go test -count=1 .
```

`CI=1` adds two tests. One starts a local SSH server, the other reads your real home folder (it changes nothing there), so it is meant for throwaway machines.

On Linux, or for Linux from any computer with Docker:

```sh
docker build -t homies-test test
docker run --rm --init -v "$PWD:/src:ro" homies-test
```

If you cannot run Windows, at least check that it compiles: `GOOS=windows go vet .`

## Rules

- **No code per CLI.** homies must work with tools it has never heard of. The exceptions that exist are programs that ignore `HOME`, such as SSH and Java, and reading git and npm settings without their logins. Please do not add a new one without discussing it first.
- **Tests never touch the real keychain, and never change the real home folder.** Start every test with `sandbox()` from `main_test.go`. It creates a temporary home folder with its own keychain. Use only made-up logins.
- **When unsure, stop.** If something cannot be separated, homies exits with code 78. It never falls back to the main logins.
- Start a bug fix with a test that fails without it.
- If you tried a new tool, add it to `docs/tested.md` with its version and your system.

## Send a change

Open an issue first for anything larger than a small fix. Then fork the repository, make a branch, run `gofmt -l .` and the tests above, and open a pull request. Say on which systems you ran the tests.

Report security problems as described in [SECURITY.md](SECURITY.md), not in an issue.
