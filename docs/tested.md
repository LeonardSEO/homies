# Tested tools

Tested on 2026-12-28 on macOS 27.3 with fake logins in a fake main terminal. Every tool found the login outside the container and was logged out inside a new one.

| Tool | Version | Main login kept in | In a container |
|---|---|---|---|
| gh | 2.108.0 | keychain | logged out |
| supabase | 3.8.0 | keychain | logged out |
| vercel | 48.10.4 | file | logged out |
| wrangler | 4.45.3 | file | logged out |
| npm | 10.9.9 | `~/.npmrc` | logged out, except when `~` itself is a Node project (see `spike.md`) |
| git-credential-osxkeychain | macOS 27.3 | keychain | a login saved in one container is absent in another |

Not tested: aws, and a complete login in the browser.

Linux: the test suite passes in Debian trixie (ARM) with gnome-keyring, see `test/Dockerfile`. The tools above were not tried there.

Windows: `run` and `enter` refuse to start, because the separate logon session is not built yet.

## Known limits on macOS

- When a tool asks for access to the `homies` keychain, macOS wants that keychain's password. Show it in your main terminal with `security find-generic-password -s homies -a ~/.homies/<name>/home -w`.
- Signed apps can use the data protection keychain, which does not follow `HOME`.
