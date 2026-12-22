#Requires -Version 5.1
# Validate locally installed application and parser prerequisites without downloads.
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "Go 1.26.0 or newer is required. Install Go separately, then rerun this script."
}
$version = (& go version) -replace '^go version go', '' -replace ' .*$', ''
if ([version]$version -lt [version]'1.26.0') { throw "Go 1.26.0 or newer is required; found $version." }
Write-Host "Go $version is available. Application builds use cached modules only (GOPROXY=off)."
Push-Location $repoRoot
try {
    $env:GOPROXY = "off"
    & go install ./cmd/codemole
    if ($LASTEXITCODE -ne 0) { throw "Go CLI installation failed." }
    Write-Host "Installed codemole.exe to Go's GOBIN (or GOPATH/bin)."
} finally { Pop-Location }

if (Get-Command java -ErrorAction SilentlyContinue) {
    Write-Host "Java is available for Java parser execution."
} else {
    Write-Host "Java is optional; install a JDK 17+ only to analyze Java projects."
}
if (Get-Command mvn -ErrorAction SilentlyContinue) {
    Write-Host "Maven is available; build the Java parser separately with: make java-parser"
} else {
    Write-Host "Maven is optional; install it only to build parsers/java."
}
if (-not (Get-Command dot -ErrorAction SilentlyContinue)) {
    Write-Host "Graphviz is optional; built-in SVG rendering remains available."
}
