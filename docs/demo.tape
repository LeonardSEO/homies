# The recording in the README: switching by directory. Record it with docs/demo.sh.
# homies is real. gh is a fake script and the accounts are made up.
Output demo.gif

Set Shell bash
Set Width 1280
Set Height 510
Set FontSize 34
Set Padding 20
Set Framerate 20
Set TypingSpeed 40ms

Hide
Type "cd ~ && exec bash"
Enter
Sleep 1s
Ctrl+L
Show

Type "cd ~/work/acme"
Enter
Sleep 600ms
Type "gh api user --jq .login"
Enter
Sleep 900ms
Type "cd ~/work/globex"
Enter
Sleep 600ms
Type "gh api user --jq .login"
Enter
Sleep 900ms
Type "cd ~/personal"
Enter
Sleep 600ms
Type "gh api user --jq .login"
Enter
Sleep 2s
