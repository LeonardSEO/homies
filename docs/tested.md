# Tested tools

Tested on 2026-12-28 on macOS 27.3 with fake logins in a fake main terminal. Every tool found the login outside the container and was logged out inside a new one.

| Tool | Version | Main login kept in | In a container |
|---|---|---|---|
| gh | 2.108.0 | keychain | logged out |
| supabase | 3.8.0 | keychain | logged out |
| vercel | 48.10.4 | file | logged out |
| wrangler | 4.45.3 | file | logged out |
| npm | 10.9.9 | `~/.npmrc` | logged out, except when `~` itself is a Node project (see [platforms.md](platforms.md#programs-that-ignore-the-home-folder)) |
| git-credential-osxkeychain | macOS 27.3 | keychain | a login saved in one container is absent in another |

## Main terminal and two containers at once

Tested on 2026-12-28 on macOS 27.3 with `HOMIES_REHEARSAL=1 go test -run TestRehearsal ./...`. The main terminal, A and B each had their own fake login in the real CLIs, and a local server answered with the name of the account that asked. The internet was blocked.

| Tool | Version | How it logged in | What was checked |
|---|---|---|---|
| gh | 2.108.0 | `gh auth login --with-token`, keychain | `gh api user`, `gh auth token` |
| supabase | 3.8.0 | `supabase login --token`, keychain | `supabase orgs list` |
| vercel | 48.10.4 | its login file | `vercel whoami` |
| wrangler | 4.45.3 | its login file | `wrangler whoami` |
| npm | 10.9.9 | `npm config set` | `npm whoami` |
| git, HTTPS | 2.54.0 | `git-credential-osxkeychain` | `git credential fill` |
| git, SSH | OpenSSH 10.6 | key of the container, local sshd | `git ls-remote` works in A and is refused in B |
| uv | 0.11.14 | `uv auth login` | `uv auth token` |
| pip | 26.3 | `pip config set` | `pip config get` |

- All three saw only their own account when asked at the same moment, and again after `homies stop`.
- Twenty starts at once worked, also right after `homies stop`.
- No token was found in a file of another container, the main home or a shared folder.
- After `homies rm` of A, B and the main terminal were still logged in and the shared project was intact.

Not tested: aws, yarn, pnpm, docker, a complete login in the browser, and real accounts.

Linux: the test suite passes with gnome-keyring in Debian trixie on ARM (see `test/Dockerfile`) and in Ubuntu 26.04 on ARM and x86. GitHub runs it on x86 for every change. One of those runs failed because a keyring did not open. homies then refused to start, as it should. The cause is not known yet. The tools above were not tried there. Installing the release build, updating from an older one and removing it were checked with a stand-in tool on bare Debian trixie (ARM) and Alpine (ARM and x86-64), without a keyring.

Windows: `run` and `enter` refuse to start, because the separate logon session is not built yet.

`homies new` refuses a home path containing a double quote with exit code 78 and a clear error.

## Known limits on macOS

- When a tool asks for access to the `homies` keychain, macOS wants that keychain's password. Show it in your main terminal with `security find-generic-password -s homies -a ~/.homies/<name>/home -w`.
- Signed apps can use the data protection keychain, which does not follow `HOME`.

## Known limits on every system

homies does not stop these. They were reproduced on macOS unless noted.

- **Startup files that start another program.** `exec zsh` in `.zshrc` runs before the container is restored. With `homies hook` in the startup file, the new zsh, bash or fish goes back into the container (tested). Without the hook, or with `exec sh`, it has the main logins. After `homies enter`, `echo $HOME` must end in the name of the container followed by `/home`.
- **Aliases, functions and prompt hooks with a token** in the main startup files also work in a container. Only exported variables are removed, and only once at the start.
- **Variables with a login under an unusual name.** The filter goes by name and by form, and cannot be complete.
- **Logins inside a shared folder**, such as a project's `.npmrc`, `.env` or a token in `.git/config`, are shared too. homies warns about the most common files, not about `.env`.
- **`env -i`, a removed `HOME` and `/usr/bin/ssh` by its full path** lead back to the main home.
- **tmux and other servers that are already running** keep the environment they were started with (not tested).
- **Apple preferences** (`defaults`) belong to the user, not to `HOME`.
- **Item names in the System keychain** are visible in every container. It normally holds Wi-Fi and VPN items, not CLI logins.
- **Browsers downloaded by Playwright** are not shared, because its MCP server keeps a browser profile in the same folder.
