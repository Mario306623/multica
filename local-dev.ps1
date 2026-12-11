# Local dev helper (no make/bash/Docker needed).
# Loads root .env into process env (with ${VAR} interpolation), adds local
# toolchain paths, then runs the given command. Usage:
#   powershell -File local-dev.ps1 "cd server; go run ./cmd/migrate up"
#   powershell -File local-dev.ps1 "cd server; go run ./cmd/server"
#   powershell -File local-dev.ps1 "pnpm dev:web"
param([Parameter(Mandatory = $true)][string]$Cmd)

$root = $PSScriptRoot
$vars = [ordered]@{}
Get-Content (Join-Path $root '.env') | ForEach-Object {
    if ($_ -match '^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$') {
        $v = $Matches[2].Trim()
        if ($v -match '^"(.*)"$') { $v = $Matches[1] }
        $vars[$Matches[1]] = $v
    }
}
# ${VAR} interpolation (dotenv-style), two passes for chained references
foreach ($pass in 1..2) {
    foreach ($k in @($vars.Keys)) {
        $vars[$k] = [regex]::Replace($vars[$k], '\$\{([A-Za-z_][A-Za-z0-9_]*)\}', {
            param($m)
            $name = $m.Groups[1].Value
            if ($vars.Contains($name)) { $vars[$name] } else { '' }
        })
    }
}
# Makefile-equivalent local defaults
$port = if ($vars['PORT']) { $vars['PORT'] } else { '8080' }
$fePort = if ($vars['FRONTEND_PORT']) { $vars['FRONTEND_PORT'] } else { '3000' }
if (-not $vars['LOCAL_UPLOAD_BASE_URL']) { $vars['LOCAL_UPLOAD_BASE_URL'] = "http://localhost:$port" }
if (-not $vars['MULTICA_SERVER_URL']) { $vars['MULTICA_SERVER_URL'] = "ws://localhost:$port/ws" }
if (-not $vars['MULTICA_APP_URL']) { $vars['MULTICA_APP_URL'] = "http://localhost:$fePort" }
if (-not $vars['NEXT_PUBLIC_API_URL']) { $vars['NEXT_PUBLIC_API_URL'] = "http://localhost:$port" }
if (-not $vars['NEXT_PUBLIC_WS_URL']) { $vars['NEXT_PUBLIC_WS_URL'] = "ws://localhost:$port/ws" }

foreach ($k in $vars.Keys) { Set-Item -Path "Env:$k" -Value $vars[$k] }

# Local toolchain (nvm node 22, extracted Go, extracted PostgreSQL, Git sh for pnpm scripts)
$env:Path = "D:\tool\nvm\v22.13.1;D:\tool\go\bin;D:\tool\pgsql\bin;D:\SoftWare\Git\bin;" + $env:Path
$env:GOPROXY = 'https://goproxy.cn,direct'
$env:ELECTRON_MIRROR = 'https://npmmirror.com/mirrors/electron/'

Set-Location $root
Invoke-Expression $Cmd
exit $LASTEXITCODE