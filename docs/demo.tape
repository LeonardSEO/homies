# The demo in the README. Record it with docs/demo.sh.
# homies is real. The gh in this recording is a fake script and both accounts are made up.
# The two background colors are set by tmux, not by homies.
Output demo.gif

Set Shell bash
Set Width 1200
Set Height 250
Set FontSize 20
Set Padding 10
Set Framerate 20
Set TypingSpeed 45ms

Hide
Type "tmux attach"
Enter
Sleep 1s
Show

Sleep 500ms
Type "homies enter acme"
Enter
Sleep 700ms
Ctrl+B
Right
Type "homies enter globex"
Enter
Sleep 900ms
Ctrl+B
Left
Type "gh api user --jq .login"
Enter
Sleep 900ms
Ctrl+B
Right
Type "gh api user --jq .login"
Enter
Sleep 3s
