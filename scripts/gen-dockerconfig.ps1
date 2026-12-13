param(
    [Parameter(Mandatory = $true)][string]$Username,
    [Parameter(Mandatory = $true)][string]$Token
)

$auth = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes("${Username}:${Token}"))
$configObj = @{
    auths = @{
        "ghcr.io" = @{
            auth = $auth
        }
    }
}
$configJson = $configObj | ConvertTo-Json -Compress -Depth 5
$configB64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($configJson))

Write-Host "Put this value into src/kubernetes/dockerconfigsecret.yaml and helm values imagePullSecrets.dockerconfigjson:"
Write-Host $configB64

$secretPath = Join-Path $PSScriptRoot "..\src\kubernetes\dockerconfigsecret.yaml"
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
Set-Content -Path $secretPath -Value $secret -Encoding utf8
Write-Host "Updated $secretPath"
