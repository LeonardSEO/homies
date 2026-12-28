# Using homies

Start with the [quick start](../README.md#quick-start). This page has the details.

## Switch by directory

First add the line for your shell from the [README](../README.md#switch-by-directory). It needs the full path of homies, because startup files can run before `homies` is in your `PATH`.

For bash, `~/.bash_profile` must also load `~/.bashrc`. Add `export BASH_ENV="$HOME/.bashrc"` there if scripts and coding agents should switch too.

Open a new terminal and link a folder:

```sh
homies bind acme ~/work/acme
cd ~/work/acme
```

In that folder and below it, your shell uses the logins of `acme` and the prompt starts with `[acme]`. When you go to a folder outside it, such as `~/personal`, you get your own logins back.

- **`cd` and `cd ~` stay in the container.** There, `~` is the container's own home folder. Hidden folders such as `~/.config` are part of it. Go to a normal folder, such as `~/personal`, to leave.
- **A shell opened with `homies enter` does not switch.** It stays in its container until you type `exit`, also in a folder that is linked to another one, and its prompt has no mark. `echo $HOMIES_CONTAINER` shows where you are.
- **Programs stay where they started.** An editor or tmux that you open inside a container keeps its logins when you change folder in another shell.
- **If homies cannot open a container**, for example because its settings are damaged, the prompt shows `[homies error]` and your main logins are out of reach in that shell.
- `homies unbind ~/work/acme` removes the link.
- If you uninstall homies, remove the line as well.

## Open login pages in the matching Firefox container

Many tools open a browser to log in, and that browser may be signed in as someone else. homies can send those pages to the Firefox container with the same name. Install the extension [Open external links in a container](https://addons.mozilla.org/firefox/addon/open-url-in-container/), then:

```sh
homies browser acme firefox    # turn it on
homies browser acme default    # turn it off again
```

This is off by default, and the final step inside Firefox has not been tested yet. Firefox may ask for confirmation. Tools that start the browser in an unusual way still open your default browser, so check the account name before you approve a login.
