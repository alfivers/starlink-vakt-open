# Kjøres av GitHub Actions på macOS. Gjør det en ny Mac-bruker gjør: pakker ut den nedlastede zip-fila, åpner
# appen, lar programmet installere seg, går gjennom veiviseren, ser at det sendes, og rydder opp etterpå.
param([Parameter(Mandatory)][string]$Zip, [string]$Arch = '')
$ErrorActionPreference = 'Stop'
$feil = @()
function Sjekk($navn, $ok, $info = '') { if ($ok) { "OK    $navn $info" } else { "FEIL  $navn $info"; $script:feil += $navn } }
function Antall { @(& pgrep -x starlink-vakt 2>$null).Count }
# Ved feil: hvem lever, hvem startet dem, og hva venter de på?
function VisProsesser {
  & ps -axo pid,ppid,etime,stat,command | Select-String 'starlink-vakt|open -na|Google Chrome.app/Contents/MacOS/Google Chrome ' | ForEach-Object { $l = "$_"; "      $($l.Substring(0, [Math]::Min(170, $l.Length)))" }
}

"System: $(sw_vers -productVersion) $(uname -m)"
$dl = Join-Path $HOME 'Downloads/vakt-test'; New-Item -ItemType Directory -Force $dl | Out-Null
& ditto -x -k $Zip $dl          # samme utpakking som når brukeren dobbeltklikker zip-fila
$app = Join-Path $dl 'Starlink-vakt.app'; $fil = Join-Path $app 'Contents/MacOS/starlink-vakt'
Sjekk 'appen er pakket ut' (Test-Path $fil)
& ls -l (Join-Path $app 'Contents/MacOS')
& test -x $fil; Sjekk 'programfila kan kjøres' ($LASTEXITCODE -eq 0)
& plutil -lint (Join-Path $app 'Contents/Info.plist'); Sjekk 'Info.plist er gyldig' ($LASTEXITCODE -eq 0)
& file $fil
& lipo -info $fil
& codesign -v --verbose=2 $fil 2>&1 | Select-Object -First 4
& codesign -dv $fil 2>&1 | Select-Object -First 4
$st = (& $fil -selvtest | Out-String).Trim(); Sjekk 'selvtest' ($st -eq 'starlink-vakt selvtest ok nr=9999') "[$st]"

$inst = Join-Path $HOME 'Applications/Starlink-vakt.app'; $data = Join-Path $HOME 'Library/Application Support/Starlink-vakt/data'
& open $app                      # som et dobbeltklikk i Finder
$status = $null
foreach ($i in 1..60) { Start-Sleep 1; try { $status = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 2; break } catch {} }
Sjekk 'oversikten svarer' ($null -ne $status) "(etter $i s)"
$pr = (& pgrep -lf starlink-vakt | Out-String).Trim(); "      prosess: $pr"
Sjekk 'én kopi kjører' ((Antall) -eq 1)
Sjekk 'kjører fra Programmer i hjemmemappen' ($pr -like "*$inst/Contents/MacOS/starlink-vakt*")
Sjekk 'appen er installert' (Test-Path (Join-Path $inst 'Contents/MacOS/starlink-vakt'))
& plutil -lint (Join-Path $inst 'Contents/Info.plist'); Sjekk 'installert Info.plist er gyldig' ($LASTEXITCODE -eq 0)
Sjekk 'dataene ligger i Library' (Test-Path (Join-Path $data 'innstillinger.json'))
Start-Sleep 4
& pgrep -f 'osascript -l JavaScript' >$null; Sjekk 'ikonet i menylinja kjører' ($LASTEXITCODE -eq 0)

if ($status) {
  Sjekk 'ikke godtatt ennå' (-not $status.godtatt)
  Sjekk 'system' ($status.os -eq "darwin-$Arch") "[$($status.os)]"
  $side = Invoke-WebRequest 'http://127.0.0.1:8790/'
  Sjekk 'forsiden' ($side.Content -match 'vv-neste' -and $side.Content -match 'app\.js')
  "      ruter_forslag: $($status.ruter_forslag) funnet: $($status.ruter_funnet)"
  & /sbin/route -n get default | Select-String 'gateway'

  $h = @{ 'X-Vakt' = $status.token }
  $valg = @{ ansvar = $true; deling = $true; nett = 'fiber'; postnr = '0150'; plan = ''; kit = ''; auto_oppdater = $true; autostart = $true; fart_hver = 24; ping_hver = 2; lokal = $true; ruter = ''; sted = $null }
  if ($status.ruter_forslag) { $valg.ruter = [string]$status.ruter_forslag } else { $valg.lokal = $false }
  $g = Invoke-RestMethod 'http://127.0.0.1:8790/api/godta' -Method Post -Headers $h -ContentType 'application/json' -Body ($valg | ConvertTo-Json)
  Sjekk 'veiviseren godtas' ($g.ok) "$($g.why)"

  Start-Sleep 5
  $la = Join-Path $HOME 'Library/LaunchAgents/no.iversenonline.starlink-vakt.plist'
  Sjekk 'starter ved pålogging' (Test-Path $la)
  if (Test-Path $la) { & plutil -lint $la; Sjekk 'oppstartsfila er gyldig' ($LASTEXITCODE -eq 0); Sjekk 'oppstartsfila peker på installert app' ((Get-Content $la -Raw) -like "*$inst/Contents/MacOS/starlink-vakt*") }

  # Åpner brukeren appen én gang til, skal det fortsatt bare kjøre én kopi.
  & open $app; Start-Sleep 4
  $en = (Antall) -eq 1; Sjekk 'fortsatt én kopi etter ny åpning' $en
  if (-not $en) { VisProsesser }
  if (Test-Path '/Applications/Google Chrome.app') { & pgrep -f -- '--app=http://127.0.0.1:8790' >$null; Sjekk 'oversikten åpnes i eget vindu' ($LASTEXITCODE -eq 0) }

  "Venter på målinger, fartstest og sending ..."
  $s2 = $null
  foreach ($i in 1..11) {
    Start-Sleep 10
    try { $s2 = Invoke-RestMethod 'http://127.0.0.1:8790/api/status' -TimeoutSec 8 }
    catch {
      "      status svarte ikke i runde ${i}: $($_.Exception.Message)"
      & ps -o pid,pcpu,rss,etime,command -ax | Select-String 'starlink-vakt' | ForEach-Object { "      $_" }
      foreach ($sti in '/api/serie?t=1', '/api/diagnose', '/app.js') { try { $null = Invoke-WebRequest "http://127.0.0.1:8790$sti" -TimeoutSec 5; "      $sti svarer" } catch { "      $sti svarer ikke" } }
      if (Test-Path (Join-Path $data 'vakt.log')) { Get-Content (Join-Path $data 'vakt.log') -Tail 25 }
    }
  }
  Sjekk 'oversikten svarer etter start' ($null -ne $s2)
  if ($null -eq $s2) { $s2 = [pscustomobject]@{ token = ''; id = ''; godtatt = $false; send_feil = 'ingen status'; status = @{}; naa = @{} } }
  $s2.token = '(skjult)'; $s2.id = '(skjult)'
  $s2 | ConvertTo-Json -Depth 6 | Out-String
  Sjekk 'godtatt' ($s2.godtatt)
  Sjekk 'ingen sendefeil' (-not $s2.status.send_feil) "[$($s2.status.send_feil)]"
  Sjekk 'sendt til oss' ($s2.status.sist_sendt -gt 0)
  # Testserveren sier av og til nei (429) til GitHubs delte adresser. Da er testen riktig når programmet melder det og ikke lagrer noe tall.
  $avvist = (Test-Path (Join-Path $data 'vakt.log')) -and [bool](Select-String -Path (Join-Path $data 'vakt.log') -Pattern 'testserveren svarte med feil 429' -Quiet)
  if ($avvist) { Sjekk 'fartstest avvist av testserveren, ikke noe tall lagret' ($null -eq $s2.siste_fart) } else { Sjekk 'fartstest kjørt' ($null -ne $s2.siste_fart) }
  "      ping-metode: $($s2.status.ping_metode)  ping nå: $($s2.naa.A) / $($s2.naa.B) / $($s2.naa.V)"
  Sjekk 'måler ping' ($s2.naa.A -gt 0 -or $s2.naa.B -gt 0)

  "--- vakt.log ---"
  if (Test-Path (Join-Path $data 'vakt.log')) { Get-Content (Join-Path $data 'vakt.log') -Tail 60 }

  $sl = Invoke-RestMethod 'http://127.0.0.1:8790/api/slett' -Method Post -Headers $h -ContentType 'application/json' -Body '{}'
  Sjekk 'slettet hos oss' ($sl.ok) "$($sl.why)"
  Start-Sleep 4
  $borte = (Antall) -eq 0; Sjekk 'programmet avsluttet' $borte
  if (-not $borte) { VisProsesser }
  Sjekk 'oppstarten er fjernet' (-not (Test-Path $la))
}
& pkill -x starlink-vakt 2>$null
# Uten ja skal målingene bli liggende (0.9.8). Med ja fjernes de også. Kopien brukes til den andre runden, for da er appen borte.
$kopi = Join-Path $dl 'vakt-kopi'; Copy-Item (Join-Path $inst 'Contents/MacOS/starlink-vakt') $kopi; & chmod +x $kopi
New-Item -ItemType Directory -Force $data | Out-Null; Set-Content (Join-Path $data 'ci-merke.txt') 'x'
'n' | & (Join-Path $inst 'Contents/MacOS/starlink-vakt') -avinstaller
Sjekk 'avinstallert, målingene ligger igjen' (-not (Test-Path $inst) -and (Test-Path (Join-Path $data 'ci-merke.txt')))
'j' | & $kopi -avinstaller
Sjekk 'målingene er slettet' (-not (Test-Path (Split-Path $data)))
if ($feil.Count) { "`n$($feil.Count) FEIL: $($feil -join '; ')"; exit 1 } else { "`nAlt gikk." }
