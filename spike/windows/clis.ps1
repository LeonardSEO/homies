# Real CLIs inside the separate logon session: do they fall back to files in the container?
$exe = $args[0]
$box = Join-Path $env:RUNNER_TEMP 'box2'
foreach ($d in 'AppData\Roaming','AppData\Local\Temp') { New-Item -ItemType Directory -Force "$box\$d" | Out-Null }
$token = $env:SPIKE_TOKEN
$env:USERPROFILE = $box; $env:HOME = $box; $env:APPDATA = "$box\AppData\Roaming"; $env:LOCALAPPDATA = "$box\AppData\Local"
$env:TEMP = "$box\AppData\Local\Temp"; $env:TMP = $env:TEMP; $env:CI = '1'
Remove-Item Env:GH_TOKEN, Env:GITHUB_TOKEN, Env:SPIKE_TOKEN -ErrorAction SilentlyContinue
'--- supabase'
$sb = (Get-Command supabase.cmd).Source
& $exe run $env:ComSpec /c $sb login --token sbp_0000000000000000000000000000000000000000 2>&1 | Select-Object -First 3
"token file in container: $(Test-Path "$box\.supabase\access-token")"
& $exe run $env:ComSpec /c $sb orgs list 2>&1 | Select-Object -First 1
'--- gh'
$gh = (Get-Command gh.exe).Source
$token | & $exe run $gh auth login --with-token 2>&1 | Select-Object -First 3
& $exe run $gh auth status 2>&1 | Select-String -Pattern 'Logged in|not logged|failed' 
"hosts file has a token: $([bool](Select-String -Quiet -Path "$box\AppData\Roaming\GitHub CLI\hosts.yml" -Pattern 'oauth_token'))"
'--- git credential manager'
$g = (Get-Command git.exe).Source
"protocol=https`nhost=example.test`nusername=u`npassword=fake`n`n" | & $exe run $g -c credential.helper= -c credential.helper=manager credential approve 2>&1 | Select-Object -First 4
$env:GCM_CREDENTIAL_STORE = 'dpapi'
"protocol=https`nhost=example.test`nusername=u`npassword=fake`n`n" | & $exe run $g -c credential.helper= -c credential.helper=manager credential approve 2>&1 | Select-Object -Last 1
"protocol=https`nhost=example.test`nusername=u`n`n" | & $exe run $g -c credential.helper= -c credential.helper=manager credential fill 2>&1 | Select-String -Pattern 'password=fake|fatal'
"gcm store in container: $(Test-Path "$box\.gcm\dpapi_store")"
'--- second container'
$b3 = Join-Path $env:RUNNER_TEMP 'box3'; New-Item -ItemType Directory -Force "$b3\AppData\Roaming" | Out-Null
$env:USERPROFILE = $b3; $env:HOME = $b3; $env:APPDATA = "$b3\AppData\Roaming"
& $exe run $gh auth status 2>&1 | Select-Object -First 1
"protocol=https`nhost=example.test`nusername=u`n`n" | & $exe run $g -c credential.helper= -c credential.helper=manager -c credential.interactive=false credential fill 2>&1 | Select-Object -Last 1
$env:USERPROFILE = $box; $env:HOME = $box; $env:APPDATA = "$box\AppData\Roaming"
'--- jvm with JAVA_TOOL_OPTIONS'
$env:JAVA_TOOL_OPTIONS = "-Duser.home=$box"
& "$env:JAVA_HOME\bin\java" -XshowSettings:properties -version 2>&1 | Select-String 'user.home'
'--- shared Credential Manager after all this'
cmdkey /list | Select-String -Pattern 'Supabase|gh:|example.test|homies'
exit 0
