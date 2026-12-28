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

- **`cd` and `cd ~` leave the container** and bring you to your real home folder. `cd -` goes back in.
- **Hidden folders are the container's own.** While you are in it, `cd ~/.config` opens the one of the container.
- **A shell opened with `homies enter` does not switch.** It stays in its container until you type `exit`, also in a folder that is linked to another one. In zsh, bash and fish its prompt keeps showing the name, and homies warns you in such a folder.
- **Programs stay where they started.** An editor or tmux that you open inside a container keeps its logins when you change folder in another shell.
- **If homies cannot open a container**, for example because its settings are damaged, the prompt shows `[homies error]` and your main logins are out of reach in that shell.
- `homies unbind ~/work/acme` removes the link.
- If you uninstall homies, remove the line as well.

## Let a variable through

homies drops variables that look like secrets, because they often belong to your main account. If a container needs one, add its name to `keep` in `~/.homies/config.json`:

```json
{
  "containers": {
    "acme": {
      "color": "blue",
      "keep": ["ANTHROPIC_API_KEY"]
    }
  }
}
```

Leave the other lines of the container as they are. To give a container a value of its own, add an `export` line to the startup file in its home folder instead, for example `~/.homies/acme/home/.zshrc`. That works in shells opened with `homies enter`, not after switching by directory.

## Where everything is

| Path | What it holds |
|---|---|
| `~/.homies/config.json` | the containers, their colors and linked folders |
| `~/.homies/<name>/home` | the home folder of a container, with links to your shared folders |
| `~/.homies/<name>/home/.homies` | files that homies makes again at every start. Changes there are lost |

homies stops with exit code 78 when it refuses to start something. Any other code comes from the command itself.

## Open login pages in the matching Firefox container

Many tools open a browser to log in, and that browser may be signed in as someone else. homies can send those pages to the Firefox container with the same name. Install the extension [Open external links in a container](https://addons.mozilla.org/firefox/addon/open-url-in-container/), then:

```sh
homies browser acme firefox    # turn it on
homies browser acme default    # turn it off again
```

This is off by default, and the final step inside Firefox has not been tested yet. Firefox may ask for confirmation. Tools that start the browser in an unusual way still open your default browser, so check the account name before you approve a login.
