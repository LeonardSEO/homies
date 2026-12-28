# Spike: can one home folder isolate every CLI?

Date: 2026-12-28. All secrets were fake, except the short-lived GitHub Actions token used for the `gh` test on Windows.

## Verdict

| System | Result | Tested on |
|---|---|---|
| macOS | Works. Restart and sleep are still to be confirmed. | 15.8.3 and 26.7.3 (CI), 27.3 (local) |
| Windows | Works, by a different route than planned. | windows-latest, administrator and standard user |
| Linux | Works. Checked by hand in Debian trixie, not in CI yet. | gnome-keyring in a private D-Bus session |

## macOS

- With `HOME` set to the container, `security list-keychains -d user -s` and `default-keychain -d user -s` only change the container. The real settings stayed the same on all three versions.
- Two containers wrote and read the same item at once. Each saw its own value, and the real home saw nothing.
- A locked keychain refuses reads (-25293). It opens again with its password.
- `gh auth token` returned a different token in each container.
- Name the file `homies.keychain-db`. On 26 and 27, a container keychain called `login.keychain-db` rejects its own password (error 51). The cause is unknown.

## Windows

- `CreateProcessWithLogonW` with `LOGON_NETCREDENTIALS_ONLY` creates a session without any Credential Manager set. Reads and writes fail with error 1312.
- That closes the shared store for every program. Without the session, `supabase login` wrote to the shared Credential Manager.
- `gh` and `supabase` then store their login as plain text inside the container. A second container was logged out of `gh`.
- No password or administrator rights are needed.
- The new process starts in its own console. Calling `AttachConsole` with the launcher's process ID moves it back. Exit codes, output and environment came through. Ctrl-C and interactive prompts still need a test.
- DPAPI works in the session and can decrypt data from an earlier one.
- `gh`, `npm`, `aws`, `wrangler`, `vercel` and `supabase` kept their files in the redirected profile.

## Programs that ignore the redirected home

| Program | Effect | Fix, tested unless noted |
|---|---|---|
| OpenSSH | uses the real keys and agent | `ssh -F`, `IdentityAgent none`. `ssh-keygen` without `-f` would write to the real home, so homies refuses it |
| JVM | `user.home` stays real | `JAVA_TOOL_OPTIONS=-Duser.home=...` (Windows). Prints a line on stderr |
| .NET on Windows | asks Windows for the profile folder | no general fix |
| Git Credential Manager on Windows | its DPAPI store leaked between containers | `GCM_CREDENTIAL_STORE=dpapi` and `GCM_DPAPI_STORE_PATH` inside the container |
| npm, Yarn, Cargo | search the parent folders of a project, which end in the real home | no fix without changing the main terminal. homies warns when such a file holds a login. npm only reaches it when `~` has a `package.json` or `node_modules` |
| Programs from Snap | snapd asks the system for the home folder | no fix |

## Still open

1. macOS after sleep and after a restart: `spike/macos/reboot.sh check`.
2. Windows Ctrl-C, interactive prompts and a real terminal window.
3. CLIs without a file fallback. They should fail loudly in a Windows container.
