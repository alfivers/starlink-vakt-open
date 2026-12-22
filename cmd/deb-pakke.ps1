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
# Legges bare inn første gang. Senere holder programmet seg selv oppdatert, og fila kan ikke skrives over mens den kjører.
if [ ! -x "$mappe/starlink-vakt" ]; then
  cp /usr/lib/starlink-vakt/starlink-vakt "$mappe/starlink-vakt.ny"
  chmod 755 "$mappe/starlink-vakt.ny"
  mv -f "$mappe/starlink-vakt.ny" "$mappe/starlink-vakt"
fi
"$mappe/starlink-vakt" -kode
if "$mappe/starlink-vakt" -autostart; then
  systemctl --user restart starlink-vakt.service || echo "Fikk ikke startet tjenesten. Logg inn direkte som denne brukeren (ikke med su), eller start programmet selv: $mappe/starlink-vakt -ikke-aapne"
else
  echo "Maskinen har ikke systemd. Start programmet selv: $mappe/starlink-vakt -ikke-aapne"
fi
loginctl enable-linger "$(id -un)" 2>/dev/null || echo "For at programmet skal gå når du ikke er logget inn: sudo loginctl enable-linger $(id -un)"
'@
# Ikonet i programmenyen. Første klikk legger programmet i brukerens egen mappe og starter det. Senere klikk åpner bare oversikten.
$starter = @'
#!/bin/bash
# Åpner Starlink-vakt. Trenger ikke sudo.
if [ "$(id -u)" = "0" ]; then echo "Kjør uten sudo, som din egen bruker."; exit 1; fi
mappe="$HOME/starlink-vakt"
prog="$mappe/starlink-vakt"
# Med valg, for eksempel -kode eller -avinstaller, går de rett til programmet.
if [ $# -gt 0 ] && [ -x "$prog" ]; then exec "$prog" "$@"; fi
port="$(sed -n 's/.*"port": *\([0-9][0-9]*\).*/\1/p' "$mappe/data/innstillinger.json" 2>/dev/null | head -n 1)"
if [ -z "$port" ] || [ "$port" = "0" ]; then port=8790; fi
svarer() { (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; }

if [ ! -x "$prog" ]; then
  mkdir -p "$mappe" && cp /usr/lib/starlink-vakt/starlink-vakt "$prog" && chmod 755 "$prog" || exit 1
  "$prog" -autostart || true
fi
if ! svarer; then
  if ! systemctl --user start starlink-vakt.service 2>/dev/null; then
    setsid "$prog" -ikke-aapne >/dev/null 2>&1 </dev/null &
  fi
  for i in $(seq 1 60); do svarer && break; sleep 0.25; done
fi
if ! svarer; then
  notify-send "Starlink-vakt" "Programmet startet ikke. Se $mappe/data/vakt.log" 2>/dev/null
  echo "Programmet startet ikke. Se $mappe/data/vakt.log"; exit 1
fi
# Eget vindu uten adresselinje når en nettleser kan det. Firefox kan ikke, og da åpnes en vanlig fane.
for n in google-chrome google-chrome-stable chromium chromium-browser microsoft-edge microsoft-edge-stable brave-browser vivaldi vivaldi-stable brave \
  /var/lib/flatpak/exports/bin/com.google.Chrome /var/lib/flatpak/exports/bin/org.chromium.Chromium /var/lib/flatpak/exports/bin/com.microsoft.Edge /var/lib/flatpak/exports/bin/com.brave.Browser; do
  if command -v "$n" >/dev/null 2>&1; then
    setsid "$n" "--app=http://127.0.0.1:$port/" --window-size=1280,900 --no-first-run >/dev/null 2>&1 </dev/null &
    exit 0
  fi
done
xdg-open "http://127.0.0.1:$port/"
'@
$meny = @'
[Desktop Entry]
Type=Application
Name=Starlink-vakt
Comment=Følger med på Starlink-linja di
Exec=/usr/bin/starlink-vakt
Icon=starlink-vakt
Terminal=false
Categories=Network;Monitor;
Keywords=starlink;ping;internett;
'@ + "`n"
$ikon = Get-Content (Join-Path $PSScriptRoot '..\web\icon.svg') -Raw
$lisens = (Get-Content (Join-Path $PSScriptRoot '..\LICENSE') -Raw) + "`n---`nProgrammet er skrevet i Go:`n`n" + (Get-Content (Join-Path $PSScriptRoot '..\web\lisens-go.txt') -Raw)

$data = New-TarGz @(
  @{ navn = './usr/'; modus = $mappe }, @{ navn = './usr/bin/'; modus = $mappe }, @{ navn = './usr/lib/'; modus = $mappe }, @{ navn = './usr/lib/starlink-vakt/'; modus = $mappe },
  @{ navn = './usr/share/'; modus = $mappe }, @{ navn = './usr/share/applications/'; modus = $mappe }, @{ navn = './usr/share/icons/'; modus = $mappe }, @{ navn = './usr/share/icons/hicolor/'; modus = $mappe },
  @{ navn = './usr/share/icons/hicolor/scalable/'; modus = $mappe }, @{ navn = './usr/share/icons/hicolor/scalable/apps/'; modus = $mappe }, @{ navn = './usr/share/doc/'; modus = $mappe }, @{ navn = './usr/share/doc/starlink-vakt/'; modus = $mappe },
  @{ navn = './usr/lib/starlink-vakt/starlink-vakt'; modus = $mappe; data = $program },
  @{ navn = './usr/bin/starlink-vakt-oppsett'; modus = $mappe; data = (ConvertTo-Unix $oppsett) },
  @{ navn = './usr/bin/starlink-vakt'; modus = $mappe; data = (ConvertTo-Unix $starter) },
  @{ navn = './usr/share/applications/starlink-vakt.desktop'; modus = $les; data = (ConvertTo-Unix $meny) },
  @{ navn = './usr/share/icons/hicolor/scalable/apps/starlink-vakt.svg'; modus = $les; data = (ConvertTo-Unix $ikon) },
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
Depends: bash
Recommends: libnotify-bin, xdg-utils
Description: Måler Starlink-linja di hele døgnet
 Ping, brudd, fart og årsaken til bruddene, i en oversikt på din egen maskin.
 Etter installasjonen: åpne Starlink-vakt fra programmenyen. Uten skjerm:
 kjør starlink-vakt-oppsett (uten sudo).

"@
$postinst = "#!/bin/sh`necho 'Starlink-vakt er lagt inn. Åpne det fra programmenyen. Uten skjerm: kjør starlink-vakt-oppsett som din egen bruker.'`n"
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
