param(
    [string]$Arch = "native",
    [switch]$NoStaticCudart,
    [switch]$FastMath
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$src = Join-Path $root "cuda\raster.cu"
$buildDir = Join-Path $root "build"
$out = Join-Path $buildDir "akkeecuda.dll"

if (-not (Test-Path $src)) {
    Write-Host "Source not found: $src" -ForegroundColor Red
    exit 1
}

function Find-Nvcc {
    $candidates = @()
    if ($env:CUDA_PATH) { $candidates += (Join-Path $env:CUDA_PATH "bin\nvcc.exe") }
    $base = "C:\Program Files\NVIDIA GPU Computing Toolkit\CUDA"
    if (Test-Path $base) {
        $candidates += Get-ChildItem $base -Directory |
            Sort-Object Name -Descending |
            ForEach-Object { Join-Path $_.FullName "bin\nvcc.exe" }
    }
    foreach ($c in $candidates) {
        if ($c -and (Test-Path $c)) { return $c }
    }
    $cmd = Get-Command nvcc.exe -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    return $null
}

$nvcc = Find-Nvcc
if (-not $nvcc) {
    Write-Host "nvcc not found. Install CUDA Toolkit: winget install Nvidia.CUDA" -ForegroundColor Red
    exit 1
}
Write-Host "nvcc: $nvcc"

if (-not $env:VCToolsInstallDir) {
    $vswhere = Join-Path ${env:ProgramFiles(x86)} "Microsoft Visual Studio\Installer\vswhere.exe"
    $vsPath = $null
    if (Test-Path $vswhere) {
        $vsPath = & $vswhere -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath 2>$null |
            Select-Object -First 1
    }
    if ($vsPath) {
        $vcvars = Join-Path $vsPath "VC\Auxiliary\Build\vcvars64.bat"
        if (Test-Path $vcvars) {
            Write-Host "MSVC: $vcvars"
            $tmp = Join-Path $env:TEMP ("akkee_vcvars_" + [guid]::NewGuid().ToString("N") + ".bat")
            Set-Content -Path $tmp -Encoding ASCII -Value @(
                "@echo off",
                "call `"$vcvars`" >nul 2>&1",
                "set"
            )
            $envDump = & cmd.exe /c "`"$tmp`""
            Remove-Item $tmp -ErrorAction SilentlyContinue
            foreach ($line in $envDump) {
                $i = $line.IndexOf('=')
                if ($i -gt 0) {
                    [Environment]::SetEnvironmentVariable($line.Substring(0, $i), $line.Substring($i + 1), 'Process')
                }
            }
        }
    }
}
if (-not $env:VCToolsInstallDir) {
    Write-Host "MSVC x64 tools not found - nvcc will try to locate the host compiler itself." -ForegroundColor Yellow
}

New-Item -ItemType Directory -Force $buildDir | Out-Null

$nvccArgs = @(
    "-O3",
    "-std=c++17",
    "-shared",
    "-arch=$Arch",
    "-I", (Join-Path $root "cuda"),
    "-o", $out,
    $src
)
if (-not $FastMath) { $nvccArgs += "--fmad=false" }
if (-not $NoStaticCudart) { $nvccArgs += "-cudart=static" }
if ($FastMath) { $nvccArgs += "--use_fast_math" }

Write-Host ("nvcc " + ($nvccArgs -join " "))
& $nvcc @nvccArgs
if ($LASTEXITCODE -ne 0) {
    Write-Host "nvcc failed with exit code $LASTEXITCODE" -ForegroundColor Red
    exit $LASTEXITCODE
}

if (Test-Path $out) {
    $size = (Get-Item $out).Length
    Write-Host ("OK: $out (" + [math]::Round($size / 1KB) + " KB)") -ForegroundColor Green
} else {
    Write-Host "Build finished but output was not created: $out" -ForegroundColor Red
    exit 1
}
