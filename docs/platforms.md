# How homies separates logins on each system

Two things have to be separate for every container: the home folder, and the secret store of the system. The first works the same everywhere. The second does not.

## macOS

- Each container has its own keychain, `Library/Keychains/homies.keychain-db` in its home folder. With `HOME` set to the container, `security list-keychains -d user -s` and `default-keychain -d user -s` change only the container.
- Its password is random and lives in your main keychain, under the service `homies`.
- The name is on purpose. On macOS 26 and 27, a container keychain called `login.keychain-db` rejects its own password (error 51). The cause is unknown.
- Apple's own libraries ignore `HOME`, so homies also sets `CFFIXED_USER_HOME`.

Not confirmed yet: whether logins survive sleep and a restart.

## Linux

- Each container has a private D-Bus session with its own `gnome-keyring`. `XDG_RUNTIME_DIR` and `DBUS_SESSION_BUS_ADDRESS` point to it.
- Its password is random and lives in `~/.homies/<name>/vault-password`, which only your user can read.
- Without `gnome-keyring` homies starts no keyring. Most tools then keep their login in a file, inside the container.

## Windows

homies refuses to start commands, because all programs of a user share one Credential Manager. What experiments on a Windows runner showed:

- `CreateProcessWithLogonW` with `LOGON_NETCREDENTIALS_ONLY` starts a program in a session without any Credential Manager. Reads and writes fail with error 1312. No password or administrator rights are needed.
- `gh` and `supabase` then store their login as plain text inside the container. A second container was logged out of `gh`.
- The new process gets its own console. `AttachConsole` with the process ID of the launcher moves it back. Exit codes, output and environment came through.
- DPAPI works in such a session and can decrypt data from an earlier one.

Still to find out: Ctrl-C, interactive prompts, a real terminal window, and tools that have no file to fall back to. The code of these experiments is in the history: `git show b60696b:spike/windows/session.go`.

## Programs that ignore the home folder

| Program | What it would do | What homies does |
|---|---|---|
| OpenSSH | use your main keys and agent | puts its own `ssh`, `scp`, `sftp` and `ssh-keygen` first in `PATH`, which pass the settings of the container. `ssh-keygen` without `-f` is refused |
| Java | keep `user.home` on your main home | sets `JAVA_TOOL_OPTIONS=-Duser.home=...`. Java prints a line about it |
| npm, Yarn, Cargo | search the parent folders of a project, which end in your main home | warns when such a file holds a login. npm only gets there when `~` has a `package.json` or `node_modules` |
| Programs from Snap | ask the system for the home folder | nothing, they are not separated |
| .NET on Windows | ask Windows for the profile folder | nothing yet |
| Git Credential Manager on Windows | share its store between containers | sets `GCM_CREDENTIAL_STORE=dpapi` and `GCM_DPAPI_STORE_PATH` inside the container |
