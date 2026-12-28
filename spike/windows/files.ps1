# Which CLIs keep their files inside a redirected profile?
$box = Join-Path $env:RUNNER_TEMP 'box'
$real = $env:USERPROFILE
$prefix = npm config get prefix
$env:Path = "$prefix;$env:Path"
$stamp = Get-Date
foreach ($d in 'AppData\Roaming','AppData\Local') { New-Item -ItemType Directory -Force "$box\$d" | Out-Null }
$env:USERPROFILE = $box; $env:HOME = $box; $env:HOMEDRIVE = $box.Substring(0,2); $env:HOMEPATH = $box.Substring(2)
$env:APPDATA = "$box\AppData\Roaming"; $env:LOCALAPPDATA = "$box\AppData\Local"; $env:CI = '1'
Remove-Item Env:GH_TOKEN, Env:GITHUB_TOKEN, Env:NPM_CONFIG_PREFIX, Env:NPM_CONFIG_USERCONFIG -ErrorAction SilentlyContinue
gh config set editor homies
npm config set '//registry.npmjs.org/:_authToken' fake
aws configure set aws_access_key_id fake
wrangler telemetry disable | Out-Null
vercel whoami --non-interactive 2>&1 | Out-Null
supabase login --token sbp_0000000000000000000000000000000000000000 2>&1 | Select-Object -First 2
python -c "import os;print('python home', os.path.expanduser('~'))"
node -e "console.log('node home', require('os').homedir())"
& "$env:JAVA_HOME\bin\java" -XshowSettings:properties -version 2>&1 | Select-String 'user.home'
"dotnet known folder: " + [Environment]::GetFolderPath('UserProfile')
'--- in container'
Get-ChildItem $box -Recurse -File -Force | Where-Object FullName -NotMatch '\\(node_modules|_cacache|_logs|npm-cache)\\' | Select-Object -First 40 | ForEach-Object { $_.FullName.Replace($box, 'BOX') }
'--- leaked to real profile (written since start)'
Get-ChildItem $real -Recurse -File -Force -ErrorAction SilentlyContinue | Where-Object { $_.LastWriteTime -gt $stamp -and $_.FullName -match 'gh|GitHub CLI|npmrc|aws|wrangler|vercel|supabase' -and -not $_.FullName.StartsWith($box) } | Select-Object -First 20 | ForEach-Object FullName
'--- credential manager'
cmdkey /list | Select-String -Pattern 'Supabase|gh:'
exit 0
