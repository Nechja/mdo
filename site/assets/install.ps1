$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12 } catch {}

$Domain = if ($env:MDO_DOMAIN) { $env:MDO_DOMAIN } else { 'https://mdo.nechja.io' }
$BinDir = if ($env:MDO_BIN_DIR) { $env:MDO_BIN_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\mdo' }

$cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
$arch = switch ($cpu) {
  'AMD64' { 'amd64' }
  'ARM64' { 'arm64' }
  default { throw "No mdo build for $cpu." }
}
$file = "mdo-windows-$arch.zip"

function Get-Text($url) {
  $c = (Invoke-WebRequest -UseBasicParsing $url).Content
  if ($c -is [byte[]]) { $c = [Text.Encoding]::UTF8.GetString($c) }
  return [string]$c
}

$tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  $sums = Get-Text "$Domain/SHA256SUMS"
  $line = ($sums -split "`r?`n") | Where-Object { $_ -match "\s\*?$([regex]::Escape($file))\s*$" } | Select-Object -First 1
  if (-not $line) { throw "$file is not published yet." }
  $expected = ($line.Trim() -split '\s+')[0].ToLower()

  $version = 'latest'
  try { $version = ((Get-Text "$Domain/latest.json") | ConvertFrom-Json).version } catch {}

  Write-Host "Downloading mdo $version ($file)..."
  $zip = Join-Path $tmp $file
  Invoke-WebRequest -UseBasicParsing "$Domain/$file" -OutFile $zip

  $actual = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
  if ($actual -ne $expected) { throw "SHA-256 mismatch. Expected $expected, got $actual." }

  Expand-Archive -Path $zip -DestinationPath $tmp -Force
  $exe = Join-Path $tmp 'mdo.exe'
  if (-not (Test-Path $exe)) { throw "mdo.exe missing after unzip. Antivirus may have removed it." }

  New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
  $target = Join-Path $BinDir 'mdo.exe'
  try { Move-Item -Force $exe $target } catch { throw "Cannot replace $target. Close mdo and run again." }
  New-Item -ItemType File -Force -Path (Join-Path $BinDir '.mdo-installed-by-script') | Out-Null
  Write-Host "Installed $target"

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (-not $userPath) { $userPath = '' }
  if (-not (($userPath -split ';') -contains $BinDir)) {
    $newPath = if ($userPath) { "$($userPath.TrimEnd(';'));$BinDir" } else { $BinDir }
    [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
    Write-Host "Added $BinDir to PATH. Open a new terminal, then run: mdo"
  }
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
