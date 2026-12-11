$ErrorActionPreference = 'Stop'

$Domain = if ($env:MDO_DOMAIN) { $env:MDO_DOMAIN } else { 'https://mdo.nechja.io' }
$BinDir = if ($env:MDO_BIN_DIR) { $env:MDO_BIN_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\mdo' }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
  'AMD64' { 'amd64' }
  'ARM64' { 'arm64' }
  default { throw "No mdo build for $($env:PROCESSOR_ARCHITECTURE)." }
}
$file = "mdo-windows-$arch.zip"

$tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  $sums = (Invoke-WebRequest -UseBasicParsing "$Domain/SHA256SUMS").Content
  $line = ($sums -split "`n") | Where-Object { $_ -match "\s$([regex]::Escape($file))\s*$" } | Select-Object -First 1
  if (-not $line) { throw "$file is not published yet." }
  $expected = ($line -split '\s+')[0].ToLower()

  $version = 'latest'
  try { $version = (Invoke-RestMethod "$Domain/latest.json").version } catch {}

  Write-Host "Downloading mdo $version ($file)..."
  $zip = Join-Path $tmp $file
  Invoke-WebRequest -UseBasicParsing "$Domain/$file" -OutFile $zip

  $actual = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
  if ($actual -ne $expected) { throw "SHA-256 mismatch! Expected $expected, got $actual." }

  Expand-Archive -Path $zip -DestinationPath $tmp -Force
  $exe = Join-Path $tmp 'mdo.exe'

  New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
  Move-Item -Force $exe (Join-Path $BinDir 'mdo.exe')
  New-Item -ItemType File -Force -Path (Join-Path $BinDir '.mdo-installed-by-script') | Out-Null
  Write-Host "Installed $(Join-Path $BinDir 'mdo.exe')"

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (-not (($userPath -split ';') -contains $BinDir)) {
    [Environment]::SetEnvironmentVariable('Path', "$userPath;$BinDir", 'User')
    Write-Host "Added $BinDir to your PATH. Open a new terminal to use mdo."
  }
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
