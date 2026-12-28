# homies

Firefox containers, but for your terminal.

![Two terminals run the same gh command. The first prints you-at-acme, the second prints you-at-globex.](docs/demo.gif)

<sub>homies in this recording is real. `gh` is a fake script and both accounts are made up. The background colors come from tmux. See [docs/demo.sh](docs/demo.sh).</sub>

If you work for several clients, you probably have several accounts for the same command line tools. Most tools remember one login at a time. homies gives each client a container with its own logins, so you can use both accounts at once, in two terminals next to each other.

It works on macOS and Linux. **On Windows it does not start commands yet**, see [What is separated](#what-is-separated).

## Install

```sh
go install github.com/LeonardSEO/homies@latest
```

This needs Go 1.27.5 or newer, and `~/go/bin` in your `PATH`. Ready-made downloads, Homebrew and Scoop are planned.

## Start

```sh
homies new acme      # create a container
homies enter acme    # open a shell in it
gh auth login        # log in the way you always do
```

Type `exit` to leave. The login stays in the container for next time. Your normal terminal does not see it and keeps its own.

To run one command without opening a shell:

```sh
homies run acme -- gh api user --jq .login
```

Other commands:

| Command | What it does |
|---|---|
| `homies ls` | list your containers |
| `homies ssh-key acme` | show the container's own SSH key, and create it if needed |
| `homies share acme ~/.sometool` | let the container use one more path from your home folder. If that path holds a login, the login is shared too |
| `homies stop acme` | lock the container's secret store until the next start |
| `homies rm acme` | delete the container and its logins, after you type its name |

## Switch by directory

You can let a folder open its container. Add one line to the startup file of your shell. Use the full path that `command -v homies` prints, because these files can run before `homies` is in your `PATH`:

| Shell | File | Line |
|---|---|---|
| zsh | `~/.zshenv` | `eval "$(/full/path/to/homies hook zsh)"` |
| bash | top of `~/.bashrc` | `eval "$(/full/path/to/homies hook bash)"` |
| fish | last line of `~/.config/fish/config.fish` | `/full/path/to/homies hook fish \| source` |

For bash, `~/.bash_profile` must also load `~/.bashrc`. Add `export BASH_ENV="$HOME/.bashrc"` there if scripts and coding agents should switch too.

Open a new terminal and link a folder:

```sh
homies bind acme ~/work/acme
cd ~/work/acme
```

In that folder and below it, your shell uses the logins of `acme` and the prompt starts with `[acme]`. When you leave, it goes back to your own. `homies unbind ~/work/acme` removes the link.

If homies cannot open a container, for example because its settings are damaged, the prompt shows `[homies error]` and your main logins are out of reach in that shell. A program you start inside a container, such as an editor or tmux, stays in it. If you uninstall homies, remove the line as well.

## Open login pages in the matching Firefox container

Many tools open a browser to log in, and that browser may be signed in as someone else. homies can send those pages to the Firefox container with the same name. Install the extension [Open external links in a container](https://addons.mozilla.org/firefox/addon/open-url-in-container/), then:

```sh
homies browser acme firefox    # turn it on
homies browser acme default    # turn it off again
```

This is off by default, and the final step inside Firefox has not been tested yet. Firefox may ask for confirmation. Tools that start the browser in an unusual way still open your default browser, so check the account name before you approve a login.

## Works with CLIs we've never heard of

homies does not need to know a tool to keep its logins apart. It changes two things that tools already rely on:

1. **Its own `HOME`.** Most tools keep their settings and logins in files under your home folder. A container has a different home folder, so a tool finds nothing there and asks you to log in.
2. **Its own secret store.** Other tools use the macOS keychain or the Linux keyring. Each container has a separate one.

Every process started in the container gets the same treatment, including scripts and the tools they call.

Your work is still there. The normal, visible folders in your home folder are linked into the container, and so are the places where packages and language versions are installed. Your shell and git settings are loaded without the logins homies recognizes in them. Variables that look like secrets, such as `GH_TOKEN`, are left out. Other hidden files and folders, and most of `~/Library` on macOS, stay out unless you share them.

homies does have a little extra code for git and npm, to bring your settings along without the logins, and for programs that ignore `HOME`, such as SSH and Java. For SSH this means: `ssh`, `scp`, `sftp` and git over SSH use the container's own key and not your SSH agent.

## What is separated

| | macOS | Linux | Windows |
|---|---|---|---|
| Status | works | works | refuses to start commands |
| Logins in files under `HOME` | yes | yes | not yet |
| Logins in the system's secret store | yes, own keychain | yes, own keyring if `gnome-keyring` and `dbus` are installed. Without them, homies starts no keyring | not yet |
| SSH keys and agent | yes | yes | not yet |
| How it was checked | test suite and the tools below | test suite in Debian trixie on ARM. The tools below were not tried | only parts of the approach, see [docs/spike.md](docs/spike.md) |

These tools had a fake login in the main terminal and were logged out in a new container, on macOS 27.3:

| Tool | Version |
|---|---|
| `gh` | 2.108.0 |
| `supabase` | 3.8.0 |
| `vercel` | 48.10.4 |
| `wrangler` | 4.45.3 |
| `npm` | 10.9.9, with one exception below |

For `git-credential-osxkeychain`, a login saved in one container was absent in another. A complete login through the browser has not been tested yet. Details are in [docs/tested.md](docs/tested.md).

## Known limits

- **Sleep and restart on macOS are still being checked.** Logins should survive both, but that is not confirmed.
- **Visible folders are shared.** A login that a tool or project keeps in a folder such as `~/work` is the same in every container.
- **npm, Yarn and Cargo also search parent folders.** From a project in your home folder they can reach a login in your real home folder. For npm this happens only when your home folder itself is a Node project. homies warns you when it sees such a file.
- **Some programs ignore `HOME`.** Programs installed with Snap do, and so do signed macOS apps that use the data protection keychain. They are not separated.
- **macOS may ask for the password of the `homies` keychain.** [docs/tested.md](docs/tested.md#known-limits-on-macos) explains how to find it.
- **Playwright downloads its browsers again** for each container, because the shared folder can also hold a browser profile with logins.
- **Existing logins are not copied.** You log in once per container.

## What homies is not

homies is not a sandbox. It prevents mistakes, such as deploying with the wrong account. It does not protect you from malicious code: a program in a container runs as your user and can still read your other files, including those of other containers. See [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE). To help out, read [CONTRIBUTING.md](CONTRIBUTING.md).
