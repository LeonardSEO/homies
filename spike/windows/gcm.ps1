# Git Credential Manager is .NET and finds the profile through Windows, not USERPROFILE.
$exe = $args[0]; $real = $env:USERPROFILE; $g = (Get-Command git.exe).Source
$h = '-c','credential.helper=','-c','credential.helper=manager','-c','credential.interactive=false'
Remove-Item Env:GH_TOKEN, Env:GITHUB_TOKEN -ErrorAction SilentlyContinue
$env:GCM_CREDENTIAL_STORE = 'dpapi'; $env:GCM_PROVIDER = 'generic'; $env:GIT_TERMINAL_PROMPT = '0'
function Box($n, $explicit) {
  $b = Join-Path $env:RUNNER_TEMP $n; New-Item -ItemType Directory -Force "$b\AppData\Roaming" | Out-Null
  $env:USERPROFILE = $b; $env:HOME = $b; $env:APPDATA = "$b\AppData\Roaming"
  if ($explicit) { $env:GCM_DPAPI_STORE_PATH = "$b\.gcm\dpapi_store" }
}
function Save($p) { "protocol=https`nhost=example.test`nusername=u`npassword=$p`n`n" | & $exe run $g @h credential approve 2>&1 | Out-Null }
function Show($n) {
  $o = "protocol=https`nhost=example.test`nusername=u`n`n" | & $exe run $g @h credential fill 2>&1 | Out-String
  "${n}: sees A=$($o -match 'password=AAA') sees B=$($o -match 'password=BBB')"
}
'--- default dpapi path'; Box g1 $false; Save AAA; Show g1; Box g2 $false; Show g2
"store in real profile: $(Test-Path "$real\.gcm\dpapi_store")"
Remove-Item -Recurse -Force "$real\.gcm" -ErrorAction SilentlyContinue
'--- explicit path per container'; Box e1 $true; Save AAA; Box e2 $true; Save BBB; Show e2; Box e1 $true; Show e1
"store in real profile: $(Test-Path "$real\.gcm\dpapi_store")"
exit 0
