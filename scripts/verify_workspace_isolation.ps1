[CmdletBinding()]
param(
    [Parameter(Mandatory = $false)]
    [string]$WorkspaceRoot
)

$ErrorActionPreference = "Stop"

if ([string]::IsNullOrWhiteSpace($WorkspaceRoot)) {
    $scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
    $asterLabRoot = Split-Path -Parent $scriptDir
    $WorkspaceRoot = Split-Path -Parent $asterLabRoot
}

$resolvedRoot = (Resolve-Path $WorkspaceRoot).Path.TrimEnd('\', '/')
Write-Host "=== Workspace Isolation Audit ==="
Write-Host "WorkspaceRoot: $resolvedRoot"
Write-Host ""

$repos = @("AsterCore", "AsterLab", "AsterNous", "AsterUI")
$summaryRows = @()

foreach ($repo in $repos) {
    $repoPath = Join-Path $resolvedRoot $repo
    if (-not (Test-Path (Join-Path $repoPath ".git"))) {
        Write-Error "Missing git checkout/worktree at $repoPath"
        exit 1
    }
    $branchRaw = git -C $repoPath branch --show-current 2>$null
    $branch = if ($branchRaw) { ($branchRaw -join "").Trim() } else { "" }
    if ([string]::IsNullOrWhiteSpace($branch)) {
        $branch = "(detached)"
    }
    $sha = ([string](git -C $repoPath rev-parse HEAD)).Trim()
    $dirty = git -C $repoPath status --short
    $dirtyCount = if ($dirty) { ($dirty | Measure-Object -Line).Lines } else { 0 }
    Write-Host ("{0,-12} branch={1,-26} sha={2} dirty={3}" -f $repo, $branch, $sha, $dirtyCount)
    $summaryRows += [PSCustomObject]@{
        Repo   = $repo
        Branch = $branch
        SHA    = $sha
        Path   = $repoPath
    }
}

Write-Host ""
$mygoRunDir = Join-Path $resolvedRoot "AsterLab\prototypes\mygo-run"
if (-not (Test-Path (Join-Path $mygoRunDir "go.mod"))) {
    Write-Error "Missing go.mod at $mygoRunDir"
    exit 1
}

Write-Host "Inspecting Go module replace resolution in: $mygoRunDir"
Push-Location $mygoRunDir
try {
    $jsonOut = go list -m -json all
    if ($LASTEXITCODE -ne 0) {
        Write-Error "go list -m -json all failed with exit code $LASTEXITCODE"
        exit $LASTEXITCODE
    }
} finally {
    Pop-Location
}

$rawText = ($jsonOut -join "`n")
$decoder = "[" + ($rawText -replace '\}\s*\{', '},{') + "]"
$modules = $decoder | ConvertFrom-Json

$requiredLocalModules = @(
    "github.com/LLLin000/AsterCore",
    "github.com/LLLin000/AsterCore/vizui",
    "github.com/LLLin000/AsterNous",
    "github.com/LLLin000/AsterNous/ui",
    "github.com/LLLin000/AsterUI"
)

$normRoot = $resolvedRoot.ToLowerInvariant().Replace('/', '\') + "\"
$foundPaths = @{}
$leaks = @()

foreach ($m in $modules) {
    if ($requiredLocalModules -contains $m.Path) {
        $resolvedDir = ""
        if ($m.Replace -and $m.Replace.Dir) {
            $resolvedDir = (Resolve-Path $m.Replace.Dir).Path
        } elseif ($m.Dir) {
            $resolvedDir = (Resolve-Path $m.Dir).Path
        }
        $foundPaths[$m.Path] = $resolvedDir
        $normDir = $resolvedDir.ToLowerInvariant().Replace('/', '\')
        if (-not $normDir.StartsWith($normRoot)) {
            $leaks += "$($m.Path) -> $resolvedDir (outside $resolvedRoot)"
        }
        Write-Host ("  replace {0,-38} => {1}" -f $m.Path, $resolvedDir)
    }
}

foreach ($req in $requiredLocalModules) {
    if (-not $foundPaths.ContainsKey($req) -or [string]::IsNullOrWhiteSpace($foundPaths[$req])) {
        Write-Error "Required local replace missing or unresolved for $req"
        exit 1
    }
}

if ($leaks.Count -gt 0) {
    Write-Error ("Cross-workspace replace leak detected:`n - " + ($leaks -join "`n - "))
    exit 1
}

Write-Host ""
Write-Host "ISOLATION OK: all 4 repo checkouts and all 5 Go replace directories stay strictly inside $resolvedRoot"
exit 0
