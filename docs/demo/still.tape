# The still image in the README. Record it with record.sh.
# homies is real. gh is a fake script and the accounts are made up. tmux sets the background colors.
Output still.gif

Set Shell bash
Set Width 1280
Set Height 870
Set FontSize 38
Set Padding 10
Set TypingSpeed 10ms

Hide
Type "tmux attach"
Enter
Sleep 1s
Type "gh api user --jq .login"
Enter
Sleep 500ms
Ctrl+B
Down
Type "homies enter acme"
Enter
Sleep 1s
Type "gh api user --jq .login"
Enter
Sleep 500ms
Ctrl+B
Down
Type "homies enter globex"
Enter
Sleep 1s
Type "gh api user --jq .login"
Enter
Sleep 1s
Show
Screenshot accounts.png
Sleep 500ms
