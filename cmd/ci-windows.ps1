# Kjøres av GitHub Actions på Windows. Gjør det en ny bruker gjør: starter den nedlastede fila, lar programmet
# installere seg, går gjennom veiviseren, ser at det sendes, og rydder opp hos oss etterpå.
$ErrorActionPreference = 'Stop'
$feil = @()
function Sjekk($navn, $ok, $info = '') { if ($ok) { "OK    $navn $info" } else { "FEIL  $navn $info"; $script:feil += $navn } }

$dl = Join-Path $env:TEMP 'nedlastinger'; New-Item -ItemType Directory -Force $dl | Out-Null
$fil = Join-Path $dl 'starlink-vakt-windows-amd64.exe'; Copy-Item ut\starlink-vakt-windows-amd64.exe $fil
$inst = Join-Path $env:LOCALAPPDATA 'Programs\Starlink-vakt'

$st = (& $fil -selvtest | Out-String).Trim(); Sjekk 'selvtest' ($st -eq 'starlink-vakt selvtest ok nr=9999') "[$st]"

Start-Process $fil
$status = $null
foreach ($i in 1..60) { Start-Sleep 1; try { $status = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 2; break } catch {} }
Sjekk 'oversikten svarer' ($null -ne $status) "(etter $i s)"
Get-Process starlink-vakt* -ErrorAction SilentlyContinue | ForEach-Object { "      prosess: $($_.Path)" }
$p = @(Get-Process starlink-vakt* -ErrorAction SilentlyContinue)
Sjekk 'kjører fra programmappen' (@($p | Where-Object { $_.Path -like "$inst*" }).Count -eq 1 -and $p.Count -eq 1)
Sjekk 'programfila er installert' (Test-Path (Join-Path $inst 'starlink-vakt.exe'))
if (Test-Path $inst) { Get-ChildItem $inst -Recurse | ForEach-Object { "      $($_.FullName.Substring($inst.Length)) $($_.Length)" } }

if ($status) {
  Sjekk 'ikke godtatt ennå' (-not $status.godtatt)
  $side = Invoke-WebRequest 'http://127.0.0.1:8790/' -UseBasicParsing
  Sjekk 'forsiden' ($side.Content -match 'vv-neste' -and $side.Content -match 'app\.js')
  foreach ($f in 'app.js', 'style.css') { $r = Invoke-WebRequest "http://127.0.0.1:8790/$f" -UseBasicParsing; Sjekk "fil $f" ($r.StatusCode -eq 200 -and $r.Content.Length -gt 2000) "($($r.Content.Length) tegn)" }
  "      ruter_forslag: $($status.ruter_forslag) funnet: $($status.ruter_funnet)"

  $h = @{ 'X-Vakt' = $status.token }
  $valg = @{ ansvar = $true; deling = $true; nett = 'fiber'; postnr = '0150'; plan = ''; kit = ''; auto_oppdater = $true; autostart = $true; fart_hver = 24; ping_hver = 2; lokal = $true; ruter = ''; sted = $null }
  if ($status.ruter_forslag) { $valg.ruter = [string]$status.ruter_forslag } else { $valg.lokal = $false }
  $g = Invoke-RestMethod 'http://127.0.0.1:8790/api/godta' -Method Post -Headers $h -ContentType 'application/json' -Body ($valg | ConvertTo-Json)
  Sjekk 'veiviseren godtas' ($g.ok) "$($g.why)"

  Start-Sleep 5
  $run = (Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -ErrorAction SilentlyContinue).'Starlink-vakt'
  Sjekk 'starter med Windows' ([bool]$run) "[$run]"
  $avi = Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Starlink-vakt' -ErrorAction SilentlyContinue
  Sjekk 'står i Apper' ([bool]$avi) "[$($avi.DisplayName) $($avi.DisplayVersion)]"
  $lnk = Get-ChildItem (Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs') -Filter '*tarlink*' -Recurse -ErrorAction SilentlyContinue
  Sjekk 'snarvei i Start-menyen' ([bool]$lnk) "[$($lnk.Name)]"
  if ($lnk) { $s = (New-Object -ComObject WScript.Shell).CreateShortcut($lnk[0].FullName); Sjekk 'snarveien peker riktig' ($s.TargetPath -like "$inst*") "[$($s.TargetPath)]" }

  Add-Type -Namespace W -Name U -MemberDefinition '[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindowW(string k, string n);'
  Sjekk 'ikonvinduet finnes' ([W.U]::FindWindowW('StarlinkVaktKurv', [NullString]::Value) -ne [IntPtr]::Zero)

  # Minivinduet: minimer oversikten, og se at det lille vinduet kommer øverst, at «Åpne» henter fram det store, og at det lille da lukkes.
  Add-Type -Namespace W -Name M -MemberDefinition @'
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindowW(string k, string n);
[DllImport("user32.dll")] public static extern bool IsIconic(IntPtr h);
[DllImport("user32.dll")] public static extern bool PostMessageW(IntPtr h, uint m, IntPtr w, IntPtr l);
[DllImport("user32.dll")] public static extern int GetWindowLongW(IntPtr h, int n);
[StructLayout(LayoutKind.Sequential)] public struct R { public int V, T, H, B; }
[DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
'@
  function Vindu($navn) { [W.M]::FindWindowW('Chrome_WidgetWin_1', $navn) }
  function Vent($sek, $proeve) { foreach ($j in 1..($sek * 4)) { if (& $proeve) { return $true }; Start-Sleep -Milliseconds 250 }; return $false }
  $null = Vent 20 { (Vindu 'Starlink-vakt') -ne [IntPtr]::Zero }
  $stor = Vindu 'Starlink-vakt'
  if ($stor -eq [IntPtr]::Zero) { "::warning::Minivinduet er IKKE prøvd: Edge åpnet ikke noe vindu på testmaskinen." }
  else {
    Start-Sleep 2
    $null = [W.M]::PostMessageW($stor, 0x0112, [IntPtr]0xF020, [IntPtr]::Zero)
    Sjekk 'minivinduet kommer når oversikten minimeres' (Vent 20 { (Vindu 'Starlink-vakt mini') -ne [IntPtr]::Zero })
    Start-Sleep 2
    $lite = Vindu 'Starlink-vakt mini'; $r = New-Object W.M+R; $null = [W.M]::GetWindowRect($lite, [ref]$r)
    Sjekk 'minivinduet ligger øverst' (([W.M]::GetWindowLongW($lite, -20) -band 8) -eq 8)
    Sjekk 'minivinduet er lite' (($r.H - $r.V) -le 400 -and ($r.B - $r.T) -le 330 -and ($r.H - $r.V) -ge 200) "[$($r.H - $r.V) x $($r.B - $r.T) ved $($r.V),$($r.T)]"
    $md = Invoke-RestMethod 'http://127.0.0.1:8790/api/mini-data' -TimeoutSec 5
    Sjekk 'tallene til minivinduet' ($null -ne $md.punkter -and $null -ne $md.viktig) "[$(($md.PSObject.Properties.Name) -join ', ')]"
    $v = Invoke-RestMethod 'http://127.0.0.1:8790/api/vis' -Method Post -Headers $h -Body '{}'
    Sjekk 'et klikk åpner det store vinduet' ($v.ok -and (Vent 10 { -not [W.M]::IsIconic($stor) })) "[$($v.ok)]"
    Sjekk 'og det lille lukkes' (Vent 10 { (Vindu 'Starlink-vakt mini') -eq [IntPtr]::Zero })
    $v = Invoke-RestMethod 'http://127.0.0.1:8790/api/mini' -Method Post -Headers $h -Body '{}'
    Sjekk 'knappen «Minivindu»' ($v.ok -and (Vent 20 { (Vindu 'Starlink-vakt mini') -ne [IntPtr]::Zero -and [W.M]::IsIconic($stor) })) "[$($v.ok)]"
    Start-Sleep 3
    $null = [W.M]::PostMessageW((Vindu 'Starlink-vakt mini'), 0x0112, [IntPtr]0xF030, [IntPtr]::Zero)
    Sjekk 'firkanten i minivinduet åpner hele programmet' (Vent 10 { -not [W.M]::IsIconic($stor) })
    Sjekk 'og minivinduet lukkes' (Vent 10 { (Vindu 'Starlink-vakt mini') -eq [IntPtr]::Zero })
    Start-Sleep 3
    $null = [W.M]::PostMessageW($stor, 0x0112, [IntPtr]0xF020, [IntPtr]::Zero)
    Sjekk 'minivinduet kommer igjen etterpå' (Vent 20 { (Vindu 'Starlink-vakt mini') -ne [IntPtr]::Zero })
    Start-Sleep 3
    $lite = Vindu 'Starlink-vakt mini'; $null = [W.M]::GetWindowRect($lite, [ref]$r)
    Sjekk 'og er fortsatt lite' ([W.M]::IsIconic($stor) -and ($r.H - $r.V) -le 400) "[$($r.H - $r.V) x $($r.B - $r.T)]"
    $null = [W.M]::PostMessageW($lite, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero); Start-Sleep 3
    Sjekk 'lukket minivindu holder seg lukket' ((Vindu 'Starlink-vakt mini') -eq [IntPtr]::Zero)
    $null = Invoke-RestMethod 'http://127.0.0.1:8790/api/vis' -Method Post -Headers $h -Body '{}'; Start-Sleep 3
    $v = Invoke-RestMethod 'http://127.0.0.1:8790/api/skjul' -Method Post -Headers $h -Body '{}'
    Sjekk '«Legg ved klokka» gir minivinduet' ($v.ok -and (Vent 20 { (Vindu 'Starlink-vakt mini') -ne [IntPtr]::Zero -and (Vindu 'Starlink-vakt') -eq [IntPtr]::Zero }))
    Start-Sleep 3
    $v = Invoke-RestMethod 'http://127.0.0.1:8790/api/vis' -Method Post -Headers $h -Body '{}'
    Sjekk 'og «Oppskaler» åpner programmet derfra' ($v.ok -and (Vent 20 { (Vindu 'Starlink-vakt') -ne [IntPtr]::Zero -and -not [W.M]::IsIconic((Vindu 'Starlink-vakt')) }) -and (Vent 10 { (Vindu 'Starlink-vakt mini') -eq [IntPtr]::Zero }))
    Start-Sleep 6
    $null = Invoke-RestMethod 'http://127.0.0.1:8790/api/skjul' -Method Post -Headers $h -Body '{}'
    Sjekk '«Legg ved klokka» en gang til' (Vent 20 { (Vindu 'Starlink-vakt mini') -ne [IntPtr]::Zero -and (Vindu 'Starlink-vakt') -eq [IntPtr]::Zero })
    Start-Sleep 3
    $null = [W.M]::PostMessageW((Vindu 'Starlink-vakt mini'), 0x0112, [IntPtr]0xF030, [IntPtr]::Zero)
    Sjekk 'og firkanten åpner programmet derfra' ((Vent 20 { (Vindu 'Starlink-vakt') -ne [IntPtr]::Zero -and -not [W.M]::IsIconic((Vindu 'Starlink-vakt')) }) -and (Vent 10 { (Vindu 'Starlink-vakt mini') -eq [IntPtr]::Zero }))
  }

  "Venter på målinger, fartstest og sending ..."
  $s2 = $null
  foreach ($i in 1..11) { Start-Sleep 10; $s2 = Invoke-RestMethod "http://127.0.0.1:8790/api/status" -TimeoutSec 5 }
  $s2.token = '(skjult)'; $s2.id = '(skjult)'
  $s2 | ConvertTo-Json -Depth 6 | Out-String
  Sjekk 'godtatt' ($s2.godtatt)
  # Webhotellet viser av og til en sperreside til GitHubs adresser. Da kan ikke sending og sletting prøves herfra.
  $sperret = "$($s2.status.send_feil)" -like '*fikk en nettside i stedet for svar*'
  if ($sperret) { "::warning::Sending og sletting er IKKE prøvd: webhotellet viste en sperreside til testmaskinen." }
  else { Sjekk 'ingen sendefeil' (-not $s2.status.send_feil) "[$($s2.status.send_feil)]" }
  Sjekk 'vurdering finnes' ([bool]$s2.dom.tekst) "[$($s2.dom.tekst)]"
  Sjekk 'deling står på' ($s2.deler -eq $true)
  "      dns: $($s2.dom.dns_ms) ms, tls: $($s2.dom.tls_ms) ms, ipv6: $($s2.dom.ipv6), hakk: $($s2.dom.hakk), sene: $($s2.dom.sene)"
  $dg = Invoke-RestMethod 'http://127.0.0.1:8790/api/diagnose' -TimeoutSec 10
  Sjekk 'diagnosen lages' ($dg.ok -and $dg.tekst -match 'Starlink-vakt' -and $dg.tekst -notmatch [regex]::Escape($status.id)) "($($dg.tekst.Length) tegn)"
  $dg.tekst
  $post = { param($sti, $kropp) Invoke-RestMethod "http://127.0.0.1:8790$sti" -Method Post -Headers $h -ContentType 'application/json' -Body $kropp }
  $null = & $post '/api/pause' '{"pause":true}'; Start-Sleep 3
  $sp = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 5; $tidPause = $sp.naa.Tid
  Start-Sleep 6; $sp2 = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 5
  Sjekk 'pause stopper målingen' ($sp.pause -eq $true -and $sp2.naa.Tid -eq $tidPause) "[$tidPause -> $($sp2.naa.Tid)]"
  $null = & $post '/api/pause' '{"pause":false}'; Start-Sleep 6
  $sp3 = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 5
  Sjekk 'målingen fortsetter etter pause' ($sp3.pause -eq $false -and $sp3.naa.Tid -gt $tidPause) "[$($sp3.naa.Tid)]"
  $il = & $post '/api/innstillinger' '{"deler":false}'
  $sd = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 5
  Sjekk 'bare lokalt kan velges' ($il.ok -and $sd.deler -eq $false) "$($il.why)"
  $il = & $post '/api/innstillinger' '{"deler":true}'
  $sd = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 5
  Sjekk 'deling kan slås på igjen' ($il.ok -and $sd.deler -eq $true) "$($il.why)"
  $serie = Invoke-RestMethod 'http://127.0.0.1:8790/api/serie?t=1' -TimeoutSec 10
  "      serie-felt: $(($serie.PSObject.Properties.Name) -join ', ')"

  "--- vakt.log ---"
  Get-ChildItem $inst -Recurse -Filter 'vakt.log' | ForEach-Object { Get-Content $_.FullName -Tail 60 }

  $sl = Invoke-RestMethod 'http://127.0.0.1:8790/api/slett' -Method Post -Headers $h -ContentType 'application/json' -Body '{}'
  if ($sperret) { Sjekk 'sier fra når slettingen ikke ble bekreftet' (-not $sl.ok -and $sl.why) "$($sl.why)" }
  else {
    Sjekk 'slettet hos oss' ($sl.ok) "$($sl.why)"
    Start-Sleep 4
    Sjekk 'programmet avsluttet' (@(Get-Process starlink-vakt* -ErrorAction SilentlyContinue).Count -eq 0)
  }
}
Get-Process starlink-vakt* -ErrorAction SilentlyContinue | Stop-Process -Force
if ($feil.Count) { "`n$($feil.Count) FEIL: $($feil -join '; ')"; exit 1 } else { "`nAlt gikk." }
