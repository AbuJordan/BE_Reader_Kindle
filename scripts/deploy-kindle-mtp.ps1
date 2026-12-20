param(
  [string]$ZipPath = (Join-Path (Split-Path -Parent $PSScriptRoot) "release\be-reader-kindle-kual.zip")
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $ZipPath)) {
  throw "Package ZIP not found: $ZipPath. Run 'npm run package:kual' first."
}

$stage = Join-Path $env:TEMP "be-kindle-mtp-stage"
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

# Extract ZIP preserving exact LF bytes
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::ExtractToDirectory($ZipPath, $stage)

$shell = New-Object -ComObject Shell.Application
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

function Wait-MtpItem {
  param($FolderObj, [string]$ItemName, [int]$TimeoutSec = 30)
  for ($i = 0; $i -lt $TimeoutSec; $i++) {
    $found = $FolderObj.Items() | Where-Object { $_.Name -eq $ItemName } | Select-Object -First 1
    if ($found) { return $found }
    Start-Sleep -Milliseconds 500
  }
  return $null
}

# 1. Copy extensions/ folder to Internal Storage root
# Note: CopyHere flags: 4 (no progress dialog) + 16 (Yes to All) + 512 (no confirm mkdir) + 1024 (no UI on error) = 1556
$COPY_FLAGS = 16 + 512

$extSrc = Join-Path $stage "extensions"
$extExisting = $storage.GetFolder.Items() | Where-Object { $_.Name -eq "extensions" } | Select-Object -First 1
if (-not $extExisting) {
  Write-Output "[deploy-mtp] Copying extensions/ folder to Internal Storage..."
  $storage.GetFolder.CopyHere($extSrc, $COPY_FLAGS)
  $extExisting = Wait-MtpItem -FolderObj $storage.GetFolder -ItemName "extensions" -TimeoutSec 40
  if (-not $extExisting) { throw "Timed out waiting for extensions/ folder on Kindle." }
} else {
  Write-Output "[deploy-mtp] Updating extensions/be-reader/ on Internal Storage..."
  $beReaderSrc = Join-Path $extSrc "be-reader"
  $extExisting.GetFolder.CopyHere($beReaderSrc, $COPY_FLAGS)
}

# Wait briefly for MTP background copy of ~7.5 MB binary to settle
Start-Sleep -Seconds 3

# 2. Copy Scriptlets into Internal Storage\documents\
$docsDest = $storage.GetFolder.Items() | Where-Object { $_.Name -eq "documents" } | Select-Object -First 1
if (-not $docsDest) {
  throw "Could not find documents/ folder on Kindle Internal Storage."
}

$docsSrc = Join-Path $stage "documents"
if (Test-Path $docsSrc) {
  Get-ChildItem -File $docsSrc | ForEach-Object {
    Write-Output "[deploy-mtp] Copying scriptlet $($_.Name) -> documents/"
    $docsDest.GetFolder.CopyHere($_.FullName, $COPY_FLAGS)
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
$extFolder = $storage.GetFolder.Items() | Where-Object { $_.Name -eq "extensions" } | Select-Object -First 1
$beFolder = $extFolder.GetFolder.Items() | Where-Object { $_.Name -eq "be-reader" } | Select-Object -First 1
if (-not $beFolder) { throw "Verification failed: extensions/be-reader missing." }
$beItems = $beFolder.GetFolder.Items() | Select-Object -ExpandProperty Name
Write-Output "  extensions/be-reader/: $($beItems -join ', ')"

$binFolder = $beFolder.GetFolder.Items() | Where-Object { $_.Name -eq "bin" } | Select-Object -First 1
if ($binFolder) {
  $binItems = $binFolder.GetFolder.Items() | Select-Object -ExpandProperty Name
  Write-Output "  extensions/be-reader/bin/: $($binItems -join ', ')"
}

$docMatches = $docsDest.GetFolder.Items() | Where-Object { $_.Name -like "BE_Reader*" -or $_.Name -eq "BilingualEditions" } | Select-Object -ExpandProperty Name
Write-Output "  documents/ (added): $($docMatches -join ', ')"

Remove-Item -Recurse -Force $stage
Write-Output "[deploy-mtp] Deployment complete! Safely eject Kindle and tap 'BE Reader Probe' in your Library."
