# Lager Starlink-vakt.app i en zip-fil for macOS. Kjøres på Windows av bygg.ps1 og av testen på GitHub.
#   .\cmd\mac-pakke.ps1 -Binar bygg\utgivelse\starlink-vakt-darwin-arm64 -Ut bygg\utgivelse\Starlink-vakt-mac-arm64.zip -Versjon 0.3.3 -Nr 9
# Zip-fila merkes som laget på Unix, og programfila får kjørerettighet. Uten det ville den ikke kunne startes på Mac.
# Med -Intel slås de to programfilene sammen til én («universal») som virker både på Apple-brikker og Intel.
param([Parameter(Mandatory)][string]$Binar, [Parameter(Mandatory)][string]$Ut, [Parameter(Mandatory)][string]$Versjon, [Parameter(Mandatory)][string]$Nr, [string]$Intel = '')
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression
$plist = @"
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Starlink-vakt</string>
	<key>CFBundleDisplayName</key><string>Starlink-vakt</string>
	<key>CFBundleIdentifier</key><string>no.iversenonline.starlink-vakt</string>
	<key>CFBundleExecutable</key><string>starlink-vakt</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>$Versjon</string>
	<key>CFBundleVersion</key><string>$Nr</string>
	<key>LSUIElement</key><true/>
	<key>NSLocalNetworkUsageDescription</key><string>Starlink-vakt måler svartiden til ruteren din og leser status fra Starlink-antennen. Det leser bare.</string>
</dict>
</plist>
"@ -replace "`r`n", "`n"
$Binar = (Resolve-Path $Binar).Path
$program = [IO.File]::ReadAllBytes($Binar)
function Test-MachO([byte[]]$f, [uint32]$cpu) { $f.Length -gt 4096 -and [BitConverter]::ToUInt32($f, 0) -eq [uint32]4277009103 -and [BitConverter]::ToUInt32($f, 4) -eq $cpu }
if (-not (Test-MachO $program 0x0100000C)) { throw "$Binar er ikke en programfil for Apple-brikker (arm64)." }
if ($Intel) {
  $x86 = [IO.File]::ReadAllBytes((Resolve-Path $Intel).Path)
  if (-not (Test-MachO $x86 0x01000007)) { throw "$Intel er ikke en programfil for Intel (x86_64)." }
  # Samlefil: et lite hode med to oppføringer, så hver programfil uendret på en adresse som går opp i 16384.
  $trinn = 16384
  $o1 = $trinn; $o2 = [int]([math]::Ceiling(($o1 + $x86.Length) / $trinn) * $trinn)
  $samlet = [byte[]]::new($o2 + $program.Length)
  function Set-BE([int]$pos, [uint32]$v) { $samlet[$pos] = [byte]($v -shr 24); $samlet[$pos + 1] = [byte](($v -shr 16) -band 255); $samlet[$pos + 2] = [byte](($v -shr 8) -band 255); $samlet[$pos + 3] = [byte]($v -band 255) }
  Set-BE 0 ([uint32]3405691582); Set-BE 4 2
  Set-BE 8 0x01000007; Set-BE 12 3; Set-BE 16 $o1; Set-BE 20 $x86.Length; Set-BE 24 14       # Intel
  Set-BE 28 0x0100000C; Set-BE 32 0; Set-BE 36 $o2; Set-BE 40 $program.Length; Set-BE 44 14   # Apple-brikke
  [Array]::Copy($x86, 0, $samlet, $o1, $x86.Length); [Array]::Copy($program, 0, $samlet, $o2, $program.Length)
  $program = $samlet
}
$Ut = [IO.Path]::GetFullPath($Ut, (Get-Location).Path)
if (Test-Path $Ut) { Remove-Item $Ut -Force }
$deler = @(
  @{ navn = 'Starlink-vakt.app/'; modus = 0x41ED },                                   # mappe, 755
  @{ navn = 'Starlink-vakt.app/Contents/'; modus = 0x41ED },
  @{ navn = 'Starlink-vakt.app/Contents/Info.plist'; modus = 0x81A4; data = [Text.UTF8Encoding]::new($false).GetBytes($plist) },   # fil, 644
  @{ navn = 'Starlink-vakt.app/Contents/MacOS/'; modus = 0x41ED },
  @{ navn = 'Starlink-vakt.app/Contents/MacOS/starlink-vakt'; modus = 0x81ED; data = $program }              # fil, 755
)
$fs = [IO.File]::Open($Ut, 'Create')
try {
  $zip = [IO.Compression.ZipArchive]::new($fs, [IO.Compression.ZipArchiveMode]::Create, $true)
  foreach ($d in $deler) {
    $e = $zip.CreateEntry($d.navn, [IO.Compression.CompressionLevel]::Optimal)
    $e.ExternalAttributes = [int]($d.modus -shl 16)
    if ($d.data) { $s = $e.Open(); $s.Write($d.data, 0, $d.data.Length); $s.Dispose() }
  }
  $zip.Dispose()
} finally { $fs.Dispose() }
# Merk hver oppføring i innholdslista som «laget på Unix» (3), ellers leser ikke macOS rettighetene.
$b = [IO.File]::ReadAllBytes($Ut)
$slutt = $b.Length - 22
if ($b[$slutt] -ne 0x50 -or $b[$slutt + 1] -ne 0x4B -or $b[$slutt + 2] -ne 5 -or $b[$slutt + 3] -ne 6) { throw 'Fant ikke slutten av zip-fila der den skulle være.' }
$antall = [BitConverter]::ToUInt16($b, $slutt + 10); $p = [int][BitConverter]::ToUInt32($b, $slutt + 16)
for ($i = 0; $i -lt $antall; $i++) {
  if ($b[$p] -ne 0x50 -or $b[$p + 1] -ne 0x4B -or $b[$p + 2] -ne 1 -or $b[$p + 3] -ne 2) { throw "Innholdslista i zip-fila er ikke som ventet (oppføring $i)." }
  $b[$p + 5] = 3
  $p += 46 + [BitConverter]::ToUInt16($b, $p + 28) + [BitConverter]::ToUInt16($b, $p + 30) + [BitConverter]::ToUInt16($b, $p + 32)
}
if ($antall -ne $deler.Count) { throw "Ventet $($deler.Count) oppføringer, fant $antall." }
[IO.File]::WriteAllBytes($Ut, $b)
"Pakket $([IO.Path]::GetFileName($Ut)) ($([math]::Round($b.Length / 1MB, 1)) MB)"
