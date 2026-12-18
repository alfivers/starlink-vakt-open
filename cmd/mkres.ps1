# Lager versjonsinformasjonen som havner inni Windows-fila (produktnavn, versjon, utgiver). Resultatet er to .syso-filer
# som «go build» tar med automatisk når de ligger i hovedmappen. Kjøres rett før bygget, med samme versjon som bygges.
#   pwsh cmd/mkres.ps1 -Versjon 0.3.4 -Nr 10
param([Parameter(Mandatory)][string]$Versjon, [Parameter(Mandatory)][int]$Nr, [string]$Ut = '.')
$ErrorActionPreference = 'Stop'
$Ut = (Resolve-Path $Ut).Path
if ($Versjon -notmatch '^(\d+)\.(\d+)\.(\d+)') { throw 'Versjon må begynne som 0.3.4' }
$maj = [int]$Matches[1]; $min = [int]$Matches[2]; $pat = [int]$Matches[3]

function Pad4([System.IO.MemoryStream]$m) { while ($m.Length % 4 -ne 0) { $m.WriteByte(0) } }
function Tekst([string]$s) { , [System.Text.Encoding]::Unicode.GetBytes($s + [char]0) }
# En node i versjonsinformasjonen: lengde, verdilengde, type, nøkkel, verdi og barn. Alt fylles ut til hele fire byte.
function Node([string]$nokkel, [byte[]]$verdi, [int]$verdiLen, [int]$type, [byte[][]]$barn) {
  $m = New-Object System.IO.MemoryStream
  $w = New-Object System.IO.BinaryWriter($m)
  $w.Write([uint16]0); $w.Write([uint16]$verdiLen); $w.Write([uint16]$type)
  $w.Write([byte[]](Tekst $nokkel)); $w.Flush(); Pad4 $m
  if ($verdi) { $w.Write($verdi); $w.Flush(); Pad4 $m }
  foreach ($b in $barn) { if ($b) { $w.Write($b); $w.Flush(); Pad4 $m } }
  $bytes = $m.ToArray()
  [BitConverter]::GetBytes([uint16]$bytes.Length).CopyTo($bytes, 0)
  , $bytes
}
function Streng([string]$navn, [string]$verdi) { $t = Tekst $verdi; Node $navn $t ($t.Length / 2) 1 @() }

$fm = New-Object System.IO.MemoryStream
$fw = New-Object System.IO.BinaryWriter($fm)
$ms = [uint32](($maj -shl 16) -bor $min); $ls = [uint32](($pat -shl 16) -bor $Nr)
foreach ($x in @([uint32]4277077181, [uint32]65536, $ms, $ls, $ms, $ls, [uint32]63, [uint32]0, [uint32]262148, [uint32]1, [uint32]0, [uint32]0, [uint32]0)) { $fw.Write([uint32]$x) }
$fw.Flush()
$fast = $fm.ToArray() # VS_FIXEDFILEINFO, 52 byte

$vv = "$maj.$min.$pat.$Nr"
$strenger = @(
  (Streng 'CompanyName' 'starlink.iversenonline.no'),
  (Streng 'FileDescription' 'Starlink-vakt måler internettlinja hele døgnet'),
  (Streng 'FileVersion' $vv),
  (Streng 'InternalName' 'starlink-vakt'),
  (Streng 'LegalCopyright' 'MIT-lisens'),
  (Streng 'OriginalFilename' 'starlink-vakt.exe'),
  (Streng 'ProductName' 'Starlink-vakt'),
  (Streng 'ProductVersion' $Versjon))
$tabell = Node '040904B0' $null 0 1 $strenger
$sfi = Node 'StringFileInfo' $null 0 1 (, $tabell)
$trans = Node 'Translation' ([byte[]](0x09, 0x04, 0xB0, 0x04)) 4 0 @()
$vfi = Node 'VarFileInfo' $null 0 1 (, $trans)
$vi = Node 'VS_VERSION_INFO' $fast 52 0 @($sfi, $vfi)

function Skriv([string]$fil, [uint16]$maskin, [uint16]$relType) {
  $r = New-Object System.IO.MemoryStream
  $w = New-Object System.IO.BinaryWriter($r)
  # Ressurstreet: type 16 (versjon) > navn 1 > språk 0x0409 > data
  $w.Write([uint32]0); $w.Write([uint32]0); $w.Write([uint32]0); $w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint32]16); $w.Write([uint32](2147483648 + 24))
  $w.Write([uint32]0); $w.Write([uint32]0); $w.Write([uint32]0); $w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint32]1); $w.Write([uint32](2147483648 + 48))
  $w.Write([uint32]0); $w.Write([uint32]0); $w.Write([uint32]0); $w.Write([uint16]0); $w.Write([uint16]1); $w.Write([uint32]1033); $w.Write([uint32]72)
  $w.Write([uint32]88); $w.Write([uint32]$vi.Length); $w.Write([uint32]0); $w.Write([uint32]0)
  $w.Write($vi); $w.Flush(); Pad4 $r
  $rsrc = $r.ToArray(); $S = $rsrc.Length
  $f = New-Object System.IO.MemoryStream
  $o = New-Object System.IO.BinaryWriter($f)
  $symPtr = 60 + $S + 10
  $o.Write([uint16]$maskin); $o.Write([uint16]1); $o.Write([uint32]0); $o.Write([uint32]$symPtr); $o.Write([uint32]1); $o.Write([uint16]0); $o.Write([uint16]0)
  $o.Write([byte[]][char[]]'.rsrc'); $o.Write([byte[]](0, 0, 0)); $o.Write([uint32]0); $o.Write([uint32]0); $o.Write([uint32]$S); $o.Write([uint32]60); $o.Write([uint32](60 + $S)); $o.Write([uint32]0); $o.Write([uint16]1); $o.Write([uint16]0); $o.Write([uint32]3221225536)
  $o.Write($rsrc)
  $o.Write([uint32]72); $o.Write([uint32]0); $o.Write([uint16]$relType) # flytting av dataadressen
  $o.Write([byte[]][char[]]'$R000000'); $o.Write([uint32]0); $o.Write([uint16]1); $o.Write([uint16]0); $o.Write([byte]3); $o.Write([byte]0)
  $o.Write([uint32]4)
  $o.Flush()
  [System.IO.File]::WriteAllBytes((Join-Path $Ut $fil), $f.ToArray())
}
Skriv 'versjon_windows_amd64.syso' 0x8664 3
Skriv 'versjon_windows_arm64.syso' 0xAA64 2
Get-ChildItem (Join-Path $Ut '*.syso') | ForEach-Object { Write-Host ("  " + $_.FullName + " " + $_.Length + " byte") }
Write-Host "Versjonsinformasjon laget: $Versjon ($vv)"
