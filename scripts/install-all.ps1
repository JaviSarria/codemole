#Requires -Version 5.1
# Install the Go CLI and Windows desktop client from locally cached dependencies.
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
$env:GOPROXY = "off"
Push-Location $repoRoot
try {
    & go install ./cmd/codemole
    if ($LASTEXITCODE -ne 0) { throw "Go CLI installation failed." }
    & go install ./cmd/codemole-desktop
    if ($LASTEXITCODE -ne 0) { throw "Windows desktop installation failed." }
    $bin = (& go env GOBIN)
    if (-not $bin) { $bin = Join-Path (& go env GOPATH) "bin" }
    Copy-Item (Join-Path $repoRoot "codemole-desktop.exe.manifest") (Join-Path $bin "codemole-desktop.exe.manifest") -Force
    Write-Host "Installed codemole.exe and codemole-desktop.exe to $bin with the required manifest sidecar."
} finally { Pop-Location }
