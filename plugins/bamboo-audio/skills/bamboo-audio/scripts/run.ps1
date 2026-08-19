$ErrorActionPreference = "Stop"

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$architecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()

switch ($architecture) {
    "x64" { $binary = Join-Path $scriptDir "bin\bamboo-audio-windows-amd64.exe" }
    "arm64" { $binary = Join-Path $scriptDir "bin\bamboo-audio-windows-arm64.exe" }
    default {
        [Console]::Error.WriteLine("Unsupported Windows architecture: $architecture")
        exit 2
    }
}

if (-not (Test-Path -LiteralPath $binary -PathType Leaf)) {
    [Console]::Error.WriteLine("Bundled Bamboo Audio binary is missing: $binary")
    exit 2
}

& $binary @args
exit $LASTEXITCODE
