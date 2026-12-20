# Lager en .deb-pakke for Debian, Ubuntu og Raspberry Pi OS. Pakken legger programmet i /usr/lib og kommandoen
# starlink-vakt-oppsett i /usr/bin. Oppsettet kopierer programmet til brukerens egen mappe (uten root), slik at
# signerte oppdateringer virker på samme måte som ellers.
param(
  [Parameter(Mandatory)][string]$Binar,
  [Parameter(Mandatory)][ValidateSet('amd64', 'arm64', 'armhf')][string]$Arkitektur,
  [Parameter(Mandatory)][string]$Versjon,
  [Parameter(Mandatory)][string]$Ut
)
$ErrorActionPreference = 'Stop'
$utf8 = [Text.UTF8Encoding]::new($false)
function ConvertTo-Unix([string]$t) { $utf8.GetBytes($t.Replace("`r`n", "`n")) }

function New-TarGz([object[]]$filer) {
  $ms = [IO.MemoryStream]::new()
  $gz = [IO.Compression.GZipStream]::new($ms, [IO.Compression.CompressionLevel]::Optimal, $true)
  $tar = [System.Formats.Tar.TarWriter]::new($gz, [System.Formats.Tar.TarEntryFormat]::Gnu, $true)
  foreach ($f in $filer) {
    $type = $f.data ? [System.Formats.Tar.TarEntryType]::RegularFile : [System.Formats.Tar.TarEntryType]::Directory
    $e = [System.Formats.Tar.GnuTarEntry]::new($type, $f.navn)
    $e.Mode = [IO.UnixFileMode]$f.modus
    if ($f.data) { $e.DataStream = [IO.MemoryStream]::new([byte[]]$f.data) }
    $tar.WriteEntry($e)
  }
  $tar.Dispose(); $gz.Dispose()
  , $ms.ToArray()
}

$mappe = 0x1ED # 755
$les = 0x1A4   # 644
$program = [IO.File]::ReadAllBytes((Resolve-Path $Binar))
$oppsett = @'
#!/bin/sh
# Setter opp Starlink-vakt for brukeren din. Kjør uten sudo.
set -eu
if [ "$(id -u)" = "0" ]; then echo "Kjør uten sudo, som din egen bruker."; exit 1; fi
mappe="$HOME/starlink-vakt"
mkdir -p "$mappe"
cp /usr/lib/starlink-vakt/starlink-vakt "$mappe/starlink-vakt"
chmod 755 "$mappe/starlink-vakt"
"$mappe/starlink-vakt" -autostart
"$mappe/starlink-vakt" -kode
systemctl --user restart starlink-vakt.service
loginctl enable-linger "$(id -un)" 2>/dev/null || echo "For at programmet skal gå når du ikke er logget inn: sudo loginctl enable-linger $(id -un)"
'@
$lisens = (Get-Content (Join-Path $PSScriptRoot '..\LICENSE') -Raw) + "`n---`nProgrammet er skrevet i Go:`n`n" + (Get-Content (Join-Path $PSScriptRoot '..\web\lisens-go.txt') -Raw)

$data = New-TarGz @(
  @{ navn = './usr/'; modus = $mappe }, @{ navn = './usr/bin/'; modus = $mappe }, @{ navn = './usr/lib/'; modus = $mappe }, @{ navn = './usr/lib/starlink-vakt/'; modus = $mappe },
  @{ navn = './usr/share/'; modus = $mappe }, @{ navn = './usr/share/doc/'; modus = $mappe }, @{ navn = './usr/share/doc/starlink-vakt/'; modus = $mappe },
  @{ navn = './usr/lib/starlink-vakt/starlink-vakt'; modus = $mappe; data = $program },
  @{ navn = './usr/bin/starlink-vakt-oppsett'; modus = $mappe; data = (ConvertTo-Unix $oppsett) },
  @{ navn = './usr/share/doc/starlink-vakt/copyright'; modus = $les; data = (ConvertTo-Unix $lisens) }
)
$control = @"
Package: starlink-vakt
Version: $Versjon
Section: net
Priority: optional
Architecture: $Arkitektur
Maintainer: Alf Håvard Iversen <post@iversenonline.no>
Homepage: https://starlink.iversenonline.no/vakt.html
Recommends: libnotify-bin
Description: Måler Starlink-linja di hele døgnet
 Ping, brudd, fart og årsaken til bruddene, i en oversikt på din egen maskin.
 Etter installasjonen: kjør starlink-vakt-oppsett (uten sudo).

"@
$postinst = "#!/bin/sh`necho 'Starlink-vakt er lagt inn. Sett det opp som din egen bruker: starlink-vakt-oppsett'`n"
$kontroll = New-TarGz @(
  @{ navn = './control'; modus = $les; data = (ConvertTo-Unix $control) },
  @{ navn = './postinst'; modus = $mappe; data = (ConvertTo-Unix $postinst) }
)

# En .deb er et ar-arkiv med tre deler i fast rekkefølge.
$ar = [IO.MemoryStream]::new()
$skriv = { param([byte[]]$b) $ar.Write($b, 0, $b.Length) }
& $skriv ($utf8.GetBytes("!<arch>`n"))
foreach ($del in @(@('debian-binary', $utf8.GetBytes("2.0`n")), @('control.tar.gz', $kontroll), @('data.tar.gz', $data))) {
  $b = [byte[]]$del[1]
  & $skriv ($utf8.GetBytes(('{0,-16}{1,-12}{2,-6}{3,-6}{4,-8}{5,-10}' -f $del[0], 0, 0, 0, '100644', $b.Length) + "``" + "`n"))
  & $skriv $b
  if ($b.Length % 2) { & $skriv ([byte[]](10)) }
}
[IO.File]::WriteAllBytes($Ut, $ar.ToArray())
