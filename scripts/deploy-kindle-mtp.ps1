param(
  [string]$ZipPath = (Join-Path (Split-Path -Parent $PSScriptRoot) "release\be-reader-kindle-kual.zip"),
  [switch]$RemoveEnv
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $ZipPath)) {
  throw "Package ZIP not found: $ZipPath. Run 'npm run package:kual' first."
}

$stage = Join-Path $env:TEMP "be-kindle-mtp-stage"
$trash = Join-Path $env:TEMP "be-kindle-mtp-trash"
foreach ($d in @($stage, $trash)) {
  if (Test-Path $d) { Remove-Item -Recurse -Force $d }
  New-Item -ItemType Directory -Force -Path $d | Out-Null
}

# Extract ZIP preserving exact LF bytes
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::ExtractToDirectory($ZipPath, $stage)

$shell = New-Object -ComObject Shell.Application
$trashNS = $shell.NameSpace($trash)
$computer = $shell.NameSpace(17) # This PC
$kindle = $computer.Items() | Where-Object { $_.Name -like "*Kindle*" } | Select-Object -First 1
if (-not $kindle) {
  throw "No MTP Kindle device found under 'This PC'. Make sure your Kindle is plugged in and unlocked."
}

$storage = $kindle.GetFolder.Items() | Select-Object -First 1
if (-not $storage) {
  throw "Could not access Internal Storage on $($kindle.Name)."
}

Write-Output "[deploy-mtp] Target: $($kindle.Name) \ $($storage.Name)"

$COPY_FLAGS = 16 + 512

function Wait-MtpItem {
  param($FolderObj, [string]$ItemName, [int]$TimeoutSec = 30)
  for ($i = 0; $i -lt $TimeoutSec; $i++) {
    $found = $FolderObj.Items() | Where-Object { $_.Name -eq $ItemName } | Select-Object -First 1
    if ($found) { return $found }
    Start-Sleep -Milliseconds 500
  }
  return $null
}

function Remove-MtpItemSilent {
  param($FolderObj, [string]$MatchBaseName)
  $existing = $FolderObj.Items() | Where-Object {
    $_.Name -eq $MatchBaseName -or $_.Name -eq ([System.IO.Path]::GetFileNameWithoutExtension($MatchBaseName))
  }
  foreach ($item in $existing) {
    Write-Output "  [replace] Clearing old $($item.Name) via silent MoveHere..."
    $trashNS.MoveHere($item, 16)
    Start-Sleep -Milliseconds 400
  }
}

# 1. Copy/Update extensions/be-reader/ cleanly (preserving data/ folder!)
$extSrc = Join-Path $stage "extensions"
$beSrc = Join-Path $extSrc "be-reader"
$extFolder = $storage.GetFolder.Items() | Where-Object { $_.Name -eq "extensions" } | Select-Object -First 1

if (-not $extFolder) {
  Write-Output "[deploy-mtp] Copying extensions/ folder to Internal Storage..."
  $storage.GetFolder.CopyHere($extSrc, $COPY_FLAGS)
  $extFolder = Wait-MtpItem -FolderObj $storage.GetFolder -ItemName "extensions" -TimeoutSec 40
  if (-not $extFolder) { throw "Timed out waiting for extensions/ folder on Kindle." }
} else {
  $beFolder = $extFolder.GetFolder.Items() | Where-Object { $_.Name -eq "be-reader" } | Select-Object -First 1
  if (-not $beFolder) {
    Write-Output "[deploy-mtp] Copying extensions/be-reader/..."
    $extFolder.GetFolder.CopyHere($beSrc, $COPY_FLAGS)
    $beFolder = Wait-MtpItem -FolderObj $extFolder.GetFolder -ItemName "be-reader" -TimeoutSec 40
  } else {
    Write-Output "[deploy-mtp] Replacing code subfolders in extensions/be-reader/ (preserving data/)..."
    foreach ($subName in @("bin", "mesquite", "web", "config.xml", "menu.json")) {
      Remove-MtpItemSilent -FolderObj $beFolder.GetFolder -MatchBaseName $subName
      $srcPath = Join-Path $beSrc $subName
      if (Test-Path $srcPath) {
        $beFolder.GetFolder.CopyHere($srcPath, $COPY_FLAGS)
        Start-Sleep -Milliseconds 500
      }
    }
    if ($RemoveEnv) {
      $dataFolder = $beFolder.GetFolder.Items() | Where-Object { $_.Name -eq "data" } | Select-Object -First 1
      if ($dataFolder) {
        Remove-MtpItemSilent -FolderObj $dataFolder.GetFolder -MatchBaseName ".env"
      }
    }
  }
}

Start-Sleep -Seconds 3

# 2. Replace Scriptlets cleanly in Internal Storage\documents\
$docsDest = $storage.GetFolder.Items() | Where-Object { $_.Name -eq "documents" } | Select-Object -First 1
if (-not $docsDest) {
  throw "Could not find documents/ folder on Kindle Internal Storage."
}

$docsSrc = Join-Path $stage "documents"
if (Test-Path $docsSrc) {
  Get-ChildItem -File $docsSrc | ForEach-Object {
    Remove-MtpItemSilent -FolderObj $docsDest.GetFolder -MatchBaseName $_.Name
    Write-Output "[deploy-mtp] Copying scriptlet $($_.Name) -> documents/"
    $docsDest.GetFolder.CopyHere($_.FullName, $COPY_FLAGS)
    Start-Sleep -Milliseconds 400
  }
}

# 3. Ensure documents/BilingualEditions folder exists
$beBooksExisting = $docsDest.GetFolder.Items() | Where-Object { $_.Name -eq "BilingualEditions" } | Select-Object -First 1
if (-not $beBooksExisting) {
  $emptyDir = Join-Path $stage "BilingualEditions"
  New-Item -ItemType Directory -Force -Path $emptyDir | Out-Null
  Write-Output "[deploy-mtp] Creating documents/BilingualEditions/..."
  $docsDest.GetFolder.CopyHere($emptyDir, $COPY_FLAGS)
}

Start-Sleep -Seconds 2

# 4. Verify deployed files on Kindle MTP storage
Write-Output "[deploy-mtp] Verifying files on Kindle..."
$beVerify = ($storage.GetFolder.Items() | Where-Object { $_.Name -eq "extensions" }).GetFolder.Items() | Where-Object { $_.Name -eq "be-reader" }
if (-not $beVerify) { throw "Verification failed: extensions/be-reader missing." }
Write-Output "  extensions/be-reader/: $((($beVerify.GetFolder.Items() | Select-Object -ExpandProperty Name) -join ', '))"

$binFolder = $beVerify.GetFolder.Items() | Where-Object { $_.Name -eq "bin" } | Select-Object -First 1
if ($binFolder) {
  Write-Output "  extensions/be-reader/bin/: $((($binFolder.GetFolder.Items() | Select-Object -ExpandProperty Name) -join ', '))"
}

$docMatches = $docsDest.GetFolder.Items() | Where-Object { $_.Name -like "BE_Reader*" -or $_.Name -eq "BilingualEditions" } | Select-Object -ExpandProperty Name
Write-Output "  documents/ (added): $($docMatches -join ', ')"

Remove-Item -Recurse -Force $stage, $trash -ErrorAction SilentlyContinue
Write-Output "[deploy-mtp] Deployment complete! Safely eject Kindle and tap 'BE Reader Probe' in your Library."
