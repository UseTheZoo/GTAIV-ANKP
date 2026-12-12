$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
Add-Type -AssemblyName System.IO.Compression.FileSystem
$z = [IO.Compression.ZipFile]::OpenRead((Join-Path $PSScriptRoot "Pretendard-1.3.9.zip"))
try {
  $dest = Join-Path $PSScriptRoot "font_assets"
  New-Item -ItemType Directory -Force -Path $dest | Out-Null
  foreach ($name in @("Regular","Medium","SemiBold","Bold")) {
    $n = "Pretendard-$name.ttf"
    $entry = $z.GetEntry("public/static/alternative/$n")
    if ($null -eq $entry) { throw "Missing $n" }
    [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $dest $n), $true)
  }
  [IO.Compression.ZipFileExtensions]::ExtractToFile($z.GetEntry("LICENSE.txt"), (Join-Path $dest "LICENSE.txt"), $true)
} finally { $z.Dispose() }
