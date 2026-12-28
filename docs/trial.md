# Trial with two real clients

You do the logins. Everything else can be checked with the commands below. Nothing here deploys or changes a project. Use two accounts per tool that you can tell apart, and skip tools you do not use.

## 1. Before you start

1. Write down who the main terminal is. You need this list again at the end.

   ```sh
   gh api user --jq .login
   supabase orgs list
   vercel whoami
   wrangler whoami
   npm whoami
   git config --global user.email
   ```

2. Check that no variable moves a tool's settings to a shared folder such as `~/dotfiles`. Main and both clients would share one login there.

   ```sh
   env | grep -E '^(GH_CONFIG_DIR|DOCKER_CONFIG|NPM_CONFIG_USERCONFIG|NETRC|PIP_CONFIG_FILE|[A-Z_]*CONFIG[A-Z_]*)=' | cut -d= -f1,2
   ```

3. Look for startup files that defeat a container:

   ```sh
   grep -nE '(^|[ ;&])(exec|tmux|zellij|screen) |alias .*(TOKEN|KEY)=|op plugin' ~/.zshenv ~/.zprofile ~/.zshrc ~/.bash_profile ~/.bashrc
   ```

   `exec 2>file` is fine. If a startup file starts another shell or tmux, that program runs with your main logins, also inside a container. An alias that sets a token does the same. Turn those lines off for the trial.

4. Install homies and create two containers. Remove containers made by an older build first, because startup files are only written once.

   ```sh
   go build -o ~/.local/bin/homies .   # in this repository. Do not move the file later, containers remember its place
   homies new client-a --color blue
   homies new client-b --color orange
   ```

## 2. Log in

Do this for `client-a`, then for `client-b`. The browser may still be signed in as somebody else, so check the account name before you approve, or paste the link into a private window.

```sh
homies enter client-a
echo $HOME            # must end in /.homies/client-a/home. If not, stop here
gh auth login
supabase login
vercel login
wrangler login
npm login
homies ssh-key client-a   # add this key to the client's git account
exit
```

## 3. Check

Leave one terminal open in `client-a`, one in `client-b` and one main terminal. Run the same command in all three. Each must show its own account.

| Tool | Command |
|---|---|
| gh | `gh api user --jq .login` |
| supabase | `supabase orgs list` |
| vercel | `vercel whoami` |
| wrangler | `wrangler whoami` |
| npm | `npm whoami` |

Then, from the main terminal:

```sh
homies run client-a -- ssh -T git@github.com   # compare the host key with GitHub's page, accept it, and see the name of A
homies run client-b -- ssh -T git@github.com   # the same, with the name of B
homies run client-a -- git ls-remote git@github.com:<private repo of A>   # lists branches
homies run client-b -- git ls-remote git@github.com:<private repo of A>   # must say "Repository not found"
homies stop client-a
homies run client-a -- gh api user --jq .login                            # still A
```

- `Host key verification failed` proves nothing about the login. Accept the host key first and try again.
- If homies warns about a login in a project or parent folder, the tool may use that login instead of the container's.
- When folders open containers by themselves: `homies bind client-a <project>`, open a new terminal, `cd <project>` and run `npx supabase orgs list`. It must show A.
- Let the Mac sleep, wake it and repeat the table. Do the same after a restart. No password window may appear.
- Repeat step 1.1 in the main terminal. Nothing may have changed.

## 4. Undo

Keep this order. The logins are still valid at the service until you end them there.

1. In each container: `gh auth logout`, `supabase logout`, `vercel logout`, `wrangler logout`, `npm logout`.
2. Remove the SSH keys of the containers from the git accounts. Remove tokens that are still listed on the services' own pages.
3. `homies unbind <project>` for each linked folder, then `homies rm client-a` and `homies rm client-b`.
4. `security find-generic-password -s homies` must say that the item could not be found. If it still finds one, a container was not removed with `homies rm`.
5. When `homies ls` is empty, delete `~/.homies` and the `homies` program.

Shared folders, projects and the main logins stay as they were.
