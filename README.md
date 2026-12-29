# homies

**Stay logged in to all your clients' accounts at once.** Like Firefox containers, but for your terminal.

Most command line tools remember one login at a time. homies gives each client a container with its own logins. The tools and projects you already have come along.

<img src="docs/demo/accounts.png" width="100%" alt="Three terminals run the same gh command. The normal terminal prints you, the one for acme prints you-at-acme, the one for globex prints you-at-globex.">

<sub>homies in these images is real. `gh` is a fake script and the accounts are made up. The background colors come from tmux. See [record.sh](docs/demo/record.sh).</sub>

> [!NOTE]
> **Early beta for macOS and Linux.** Real tools were tested with made-up accounts. Not confirmed yet: a complete login through the browser, and logins on macOS after sleep or a restart. On Windows homies does not start commands yet.

## Quick start

You need [Go](https://go.dev/dl/) 1.27.5 or newer, and `~/go/bin` in your `PATH`.

```sh
go install github.com/LeonardSEO/homies@latest
homies new acme
homies run acme -- gh auth status
```

This example uses GitHub's `gh`. You can try another tool, but read the [known limits](#known-limits) first. Even if you are logged in to GitHub right now, you should see:

```text
Created acme (blue). Your installed tools are there, your logins are not.
You are not logged into any GitHub hosts. To log in, run: gh auth login
```

Now open the container and log in the way you always do:

```sh
homies enter acme
gh auth login
```

Check the account name in the browser before you approve. Type `exit` to leave. The login stays in `acme` for next time, and your normal terminal keeps its own.

## Switch by directory

You can also let a folder open its container:

![Going into work/acme switches gh to you-at-acme. Going into work/globex switches it to you-at-globex. Outside both folders it is you again.](docs/demo/switch.gif)

```sh
homies bind acme ~/work/acme
```

This needs one line in the startup file of your shell. Use the full path that `command -v homies` prints:

| Shell | File | Line |
|---|---|---|
| zsh | `~/.zshenv` | `eval "$(/full/path/to/homies hook zsh)"` |
| bash | top of `~/.bashrc` | `eval "$(/full/path/to/homies hook bash)"` |
| fish | last line of `~/.config/fish/config.fish` | `/full/path/to/homies hook fish \| source` |

Then open a new terminal. The prompt now starts with `[acme]` in that folder. When you leave it, also with a plain `cd`, you are back in your own accounts.

A shell that you opened yourself with `homies enter` does not switch. It stays in that container until you type `exit`. In zsh, bash and fish its prompt keeps showing `[acme]`, and homies warns you when you go to a folder of another client.

[More about switching](docs/usage.md#switch-by-directory), also for scripts and coding agents.

## Commands

| Command | What it does |
|---|---|
| `homies new acme` | create a container |
| `homies enter acme` | open a shell in it |
| `homies run acme -- <command>` | run one command in it |
| `homies ls` | list your containers |
| `homies bind acme ~/work/acme` | let a folder open it. `homies unbind ~/work/acme` undoes this |
| `homies ssh-key acme` | show its own SSH key, and create it if needed |
| `homies share acme ~/.sometool` | let it use one more path from your home folder. A login in that path is shared too |
| `homies browser acme firefox` | [open login pages in the Firefox container](docs/usage.md#open-login-pages-in-the-matching-firefox-container) with the same name |
| `homies stop acme` | lock its secret store until the next start |
| `homies rm acme` | delete it and its logins, after you type its name |

## How it works

homies has no list of supported tools. It changes two things that tools already rely on:

1. **Its own `HOME`.** Most tools keep their logins in files under your home folder. A container has a different one, so a tool finds nothing there and asks you to log in.
2. **Its own secret store.** Other tools use the macOS keychain or the Linux keyring. Each container has a separate one.

Everything you start in the container gets the same treatment, including scripts and the tools they call.

| In every container | Separate for each container |
|---|---|
| normal, visible folders in your home folder, such as `~/work` | logins that tools save in your home folder or the secret store |
| installed tools, packages and language versions | SSH keys. Your SSH agent is not used |
| your shell and git settings | other hidden files and folders, and most of `~/Library` on macOS, unless you share them |

homies leaves the logins it recognizes out of your settings, and drops variables that look like secrets, such as `GH_TOKEN`. You can [let one through](docs/usage.md#let-a-variable-through). There is a little extra code for git and npm settings, and for programs that ignore `HOME`, such as SSH and Java. [docs/platforms.md](docs/platforms.md) has the details for each system.

## What was tested

On macOS 27.3, the normal terminal and two containers each had their own made-up login in `gh`, `supabase`, `vercel`, `wrangler`, `npm`, `uv`, `pip` and git over HTTPS. Asked at the same moment, each saw only its own account. For git over SSH, a server that knew the key of one container refused the other.

On Linux, the test suite passes in Debian trixie on ARM and in Ubuntu 26.04 on ARM and x86. The tools above were not tried there. Install `gnome-keyring` and `dbus` to give each container its own keyring. Without them, homies starts none.

Versions and details are in [docs/tested.md](docs/tested.md).

## Why not…

- **Log out and in again, or a switch command?** One account is active at a time, in every terminal. homies keeps them all open.
- **direnv?** It sets variables per folder. That works well for tools that read a token from a variable, but you set it up for each tool, and logins in the keychain stay shared.
- **Docker?** It separates more, but your tools have to be installed in the image and your files mounted.
- **A separate system user?** It also separates more, but your files and installed tools do not come along.

## Known limits

homies is not a sandbox. It prevents mistakes, such as deploying with the wrong account. It does not protect you from malicious code: a program in a container runs as your user and can still read your other files, including those of other containers. See [SECURITY.md](SECURITY.md).

- **Visible folders are shared.** A login that a tool or project keeps in a folder such as `~/work` is the same in every container.
- **npm, Yarn and Cargo also search parent folders.** From a project in your home folder they can reach a login in your real home folder. For npm this happens only when your home folder itself is a Node project. homies warns you when it sees such a file.
- **Some programs ignore `HOME`.** Programs installed with Snap do, and so do signed macOS apps that use the data protection keychain. They are not separated.
- **macOS may ask for the password of the `homies` keychain.** [docs/tested.md](docs/tested.md#known-limits-on-macos) explains how to find it.
- **Playwright downloads its browsers again** for each container, because the shared folder can also hold a browser profile with logins.
- **Existing logins are not copied.** You log in once per container.

[docs/tested.md](docs/tested.md#known-limits-on-every-system) lists the rarer cases.

## Uninstall

1. Remove the `homies hook` line from your shell's startup file, and open a new terminal.
2. Run `homies ls`, and `homies rm <name>` for each container. This deletes the logins on your computer. To end them at the service too, log out in the container first.
3. When `homies ls` is empty, delete `~/.homies` and the program itself, which `command -v homies` finds.

## Contributing

Did you try a tool that is not listed? [Tell me how it went](https://github.com/LeonardSEO/homies/issues/new/choose), also if it just worked. To change the code, read [CONTRIBUTING.md](CONTRIBUTING.md). If a login shows up where it should not, [report it privately](SECURITY.md#report-a-problem).

## License

[MIT](LICENSE). homies is not affiliated with Mozilla or Firefox.
