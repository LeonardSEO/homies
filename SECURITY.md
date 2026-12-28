# Security

homies prevents mistakes. It is not a sandbox.

## What homies promises

On macOS and Linux:

- A tool that follows `HOME` and the system's default secret store does not see the logins of your main terminal or of another container. Paths that you share, and the [known limits](README.md#known-limits), are the exceptions.
- If homies cannot prepare a container or open its secret store, it stops with exit code 78. It does not fall back to your main logins.
- `ssh`, `scp`, `sftp` and git over SSH use the container's own key, not your main keys or agent.
- Deleting a container never deletes the shared folders it links to.

A case where one of these is not true is a security bug. Please report it.

## What homies does not promise

- **No protection against malicious code.** Everything in a container runs as your user. It can read your real home folder and every other container.
- **No protection against programs that ignore `HOME`** or that you start by a route around homies, such as `/usr/bin/ssh` with its full path.
- **No extra encryption.** Tools that keep logins in plain files still do so. On macOS, the password of each container's keychain is in your main keychain. On Linux, the password of its keyring is in a file next to the container that only your user can read.
- **Nothing on Windows yet.** homies refuses to start commands there. `HOMIES_ALLOW_SHARED_LOGINS=1` skips that refusal, and then logins in Windows Credential Manager are shared.

## Report a problem

Please report it privately on GitHub: open the [Security tab](https://github.com/LeonardSEO/homies/security) and choose **Report a vulnerability**. Do not open a public issue, and do not include real tokens.

Fixes are made for the latest version only.
