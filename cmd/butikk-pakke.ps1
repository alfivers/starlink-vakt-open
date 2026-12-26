# Lager pakken til Microsoft Store av programfilene som alt er bygget. Ingen kode endres: programmet merker selv at det
# kjører fra en pakke (butikk_windows.go). Pakken er usignert. Microsoft signerer den når den er godkjent.
#   pwsh cmd/butikk-pakke.ps1 -Nr 51 -Mappe ut -Ut butikk -Navn <Package/Identity/Name> -Utgiver <Package/Identity/Publisher> -Utgivernavn <PublisherDisplayName>
# De tre siste står i Partner Center under Product identity. Verdiene som er satt her, er bare til test.
# Krever Windows SDK (makeappx og makepri). Det ligger på GitHub sine Windows-maskiner.
param([Parameter(Mandatory)][ValidateRange(1, 65535)][int]$Nr, [string]$Mappe = 'ut', [string]$Ut = 'butikk',
  [string]$Navn = 'StarlinkVakt.Test', [string]$Utgiver = 'CN=StarlinkVaktTest', [string]$Utgivernavn = 'Starlink-vakt test',
  [string]$Tittel = 'Linjevakt', # navnet i butikken og på Start-menyen. Butikken godtar ikke «Starlink» i navnet (regel 10.1.1.1)
  [string[]]$Typer = @('amd64', 'arm64'))
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$versjon = "1.1.$Nr.0" # 1.0.51.0 ble avvist på grunn av navnet, derfor 1.1. Butikken krever at første tall ikke er 0 og at siste er 0. Det tredje tallet er versjonsnummeret vårt

$sdk = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\makeappx.exe" -ErrorAction SilentlyContinue | Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1
if (-not $sdk) { throw 'Fant ikke makeappx.exe. Installer Windows SDK, eller kjør dette på GitHub.' }
function Kjor([string]$fil, [string[]]$arg) { $o = & (Join-Path $sdk.DirectoryName $fil) @arg 2>&1; if ($LASTEXITCODE -ne 0) { $o | Out-Host; throw "$fil feilet ($LASTEXITCODE)" } }

# Logoen tegnes fra de samme målene som web/icon.svg, så den er skarp i alle størrelser.
# fyll: hvor stor del av flaten logoen tar. Uten bunn er flaten rundt gjennomsiktig.
function Logo([string]$fil, [int]$b, [int]$h, [double]$fyll = 1) {
  $bilde = New-Object System.Drawing.Bitmap $b, $h
  $g = [System.Drawing.Graphics]::FromImage($bilde)
  try {
    $g.SmoothingMode = 'AntiAlias'; $g.PixelOffsetMode = 'HighQuality'; $g.Clear([System.Drawing.Color]::Transparent)
    $s = [math]::Min($b, $h) * $fyll / 512
    $g.TranslateTransform(($b - 512 * $s) / 2, ($h - 512 * $s) / 2); $g.ScaleTransform($s, $s)
    $farge = { param($x) [System.Drawing.ColorTranslator]::FromHtml($x) }
    $bunn = New-Object System.Drawing.Drawing2D.GraphicsPath
    foreach ($a in @(0, 0, 180), @(288, 0, 270), @(288, 288, 0), @(0, 288, 90)) { $bunn.AddArc($a[0], $a[1], 224, 224, $a[2], 90) }
    $bunn.CloseFigure()
    $g.FillPath((New-Object System.Drawing.SolidBrush (& $farge '#0a0f1e')), $bunn)
    $g.DrawEllipse((New-Object System.Drawing.Pen (& $farge '#243157'), 14), 106, 106, 300, 300)
    $g.DrawEllipse((New-Object System.Drawing.Pen (& $farge '#243157'), 10), 166, 166, 180, 180)
    $bane = New-Object System.Drawing.Pen (& $farge '#4fc3f7'), 12
    $bane.DashCap = 'Round'; $bane.StartCap = 'Round'; $bane.EndCap = 'Round'; $bane.DashPattern = [single[]]@(0.34, 2.16)
    # kvadratisk kurve 110,330 / 256,90 / 402,190 skrevet som kubisk
    $g.DrawBezier($bane, [single]110, [single]330, [single]207.33, [single]170, [single]304.67, [single]123.33, [single]402, [single]190)
    $gronn = New-Object System.Drawing.SolidBrush (& $farge '#6be38f')
    $g.FillEllipse($gronn, 292, 114, 52, 52)
    $st = $g.Save(); $g.TranslateTransform(318, 140); $g.RotateTransform(-25); $g.FillRectangle($gronn, -28, -8, 56, 16); $g.Restore($st)
    $g.FillEllipse((New-Object System.Drawing.SolidBrush (& $farge '#ffb74d')), 240, 340, 32, 32)
    $bilde.Save($fil, [System.Drawing.Imaging.ImageFormat]::Png)
  } finally { $g.Dispose(); $bilde.Dispose() }
}

New-Item -ItemType Directory -Force $Ut | Out-Null; $Ut = (Resolve-Path $Ut).Path
$arbeid = Join-Path ([System.IO.Path]::GetTempPath()) ('vaktpakke-' + [guid]::NewGuid().ToString('N')); New-Item -ItemType Directory $arbeid | Out-Null
$x = { param($t) [System.Security.SecurityElement]::Escape($t) }
try {
  $pakker = Join-Path $arbeid 'pakker'; New-Item -ItemType Directory $pakker | Out-Null
  foreach ($type in $Typer) {
    $rot = Join-Path $arbeid $type; $bilder = Join-Path $rot 'Bilder'; New-Item -ItemType Directory -Force $bilder | Out-Null
    Copy-Item (Join-Path $Mappe "starlink-vakt-windows-$type.exe") (Join-Path $rot 'starlink-vakt.exe')
    foreach ($s in 100, 125, 150, 200, 400) {
      Logo "$bilder\Logo44.scale-$s.png" (44 * $s / 100) (44 * $s / 100)
      Logo "$bilder\Logo150.scale-$s.png" ([math]::Round(150 * $s / 100)) ([math]::Round(150 * $s / 100)) 0.66
      Logo "$bilder\Butikk.scale-$s.png" ([math]::Round(50 * $s / 100)) ([math]::Round(50 * $s / 100))
    }
    foreach ($s in 16, 24, 32, 48, 256) { foreach ($v in '', '_altform-unplated', '_altform-lightunplated') { Logo "$bilder\Logo44.targetsize-$s$v.png" $s $s } }
    $ark = @{ amd64 = 'x64'; arm64 = 'arm64' }[$type]
    @"
<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
  xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
  xmlns:desktop="http://schemas.microsoft.com/appx/manifest/desktop/windows10"
  xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
  IgnorableNamespaces="uap desktop rescap">
  <Identity Name="$(& $x $Navn)" Publisher="$(& $x $Utgiver)" Version="$versjon" ProcessorArchitecture="$ark" />
  <Properties>
    <DisplayName>$(& $x $Tittel)</DisplayName>
    <PublisherDisplayName>$(& $x $Utgivernavn)</PublisherDisplayName>
    <Logo>Bilder\Butikk.png</Logo>
  </Properties>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.17763.0" MaxVersionTested="10.0.26100.0" />
  </Dependencies>
  <Resources><Resource Language="nb-NO" /></Resources>
  <Applications>
    <Application Id="App" Executable="starlink-vakt.exe" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="$(& $x $Tittel)" Description="Måler internettlinja di hele døgnet" BackgroundColor="transparent"
        Square150x150Logo="Bilder\Logo150.png" Square44x44Logo="Bilder\Logo44.png" />
      <Extensions>
        <desktop:Extension Category="windows.startupTask" Executable="starlink-vakt.exe" EntryPoint="Windows.FullTrustApplication">
          <desktop:StartupTask TaskId="StarlinkVaktStart" Enabled="false" DisplayName="$(& $x $Tittel)" />
        </desktop:Extension>
      </Extensions>
    </Application>
  </Applications>
  <Capabilities><rescap:Capability Name="runFullTrust" /></Capabilities>
</Package>
"@ | Set-Content -Encoding utf8 (Join-Path $rot 'AppxManifest.xml')
    $pri = Join-Path $arbeid "pri-$type.xml"
    Kjor 'makepri.exe' @('createconfig', '/cf', $pri, '/dq', 'nb-NO', '/pv', '10.0.0', '/o')
    # Bildene skal ligge samlet i én pakke, ikke deles opp etter skjermtype.
    $k = [xml](Get-Content -Raw $pri); $p = $k.SelectSingleNode('//packaging'); if ($p) { $null = $p.ParentNode.RemoveChild($p); $k.Save($pri) }
    Kjor 'makepri.exe' @('new', '/pr', $rot, '/cf', $pri, '/mn', (Join-Path $rot 'AppxManifest.xml'), '/of', (Join-Path $rot 'resources.pri'), '/o')
    Kjor 'makeappx.exe' @('pack', '/d', $rot, '/p', (Join-Path $pakker "Starlink-vakt-$ark.msix"), '/o')
  }
  $samlet = Join-Path $Ut 'Starlink-vakt.msixbundle'
  Kjor 'makeappx.exe' @('bundle', '/d', $pakker, '/bv', $versjon, '/p', $samlet, '/o')
  Logo (Join-Path $Ut 'butikkbilde-300.png') 300 300
  Logo (Join-Path $Ut 'butikkbilde-1080.png') 1080 1080 0.75
  "Laget $samlet, versjon $versjon ($([math]::Round((Get-Item $samlet).Length / 1MB, 1)) MB), for $($Typer -join ' og ')."
} finally { Remove-Item -Recurse -Force $arbeid }
