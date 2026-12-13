param(
    [Parameter(Mandatory = $true)][string]$Username,
    [Parameter(Mandatory = $true)][string]$Token
)

# Create classic PAT: https://github.com/settings/tokens
# Required scopes: read:packages (and write:packages if you push images manually)
# Do NOT use a token with "repo"/"workflow" in a public repository.

$auth = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes("${Username}:${Token}"))
$configJson = '{"auths":{"ghcr.io":{"auth":"' + $auth + '"}}}'
$configB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($configJson))

$secret = @"
apiVersion: v1
kind: Secret
metadata:
  name: dockerconfigjson
  namespace: cinemaabyss
data:
  .dockerconfigjson: $configB64
type: kubernetes.io/dockerconfigjson
"@
Set-Content -Path (Join-Path $PSScriptRoot "..\src\kubernetes\dockerconfigsecret.yaml") -Value $secret -Encoding utf8

$valuesPath = Join-Path $PSScriptRoot "..\src\kubernetes\helm\values.yaml"
$lines = Get-Content $valuesPath
for ($i = 0; $i -lt $lines.Count; $i++) {
  if ($lines[$i] -match '^\s+dockerconfigjson:') {
    $lines[$i] = "  dockerconfigjson: $configB64"
  }
}
$lines | Set-Content $valuesPath -Encoding utf8

Write-Host "Updated dockerconfigsecret.yaml and helm/values.yaml"
Write-Host "Next: commit, push, then make GHCR packages Public in the package settings."
