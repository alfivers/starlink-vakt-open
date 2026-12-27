# Kjøres av GitHub Actions på Windows. Signerer pakken med et sertifikat som bare finnes på testmaskinen, installerer den
# slik butikken gjør, og ser at programmet lar Windows ta seg av installasjon, oppdatering, oppstart og avinstallering.
$ErrorActionPreference = 'Stop'
$feil = @()
function Sjekk($navn, $ok, $info = '') { if ($ok) { "OK    $navn $info" } else { "FEIL  $navn $info"; $script:feil += $navn } }
$api = 'http://127.0.0.1:8790/api'
function Status { try { Invoke-RestMethod "$api/status" -TimeoutSec 5 } catch { $null } }
function VentStatus($sek) { foreach ($i in 1..$sek) { Start-Sleep 1; $s = Status; if ($s) { return $s } } }
function VentStopp { foreach ($i in 1..30) { if (-not (Get-Process starlink-vakt* -ErrorAction SilentlyContinue)) { return $true }; Start-Sleep 1 }; $false }

$fil = (Resolve-Path butikk\Starlink-vakt.msixbundle).Path
$nyFil = (Resolve-Path butikk-ny\Starlink-vakt.msixbundle).Path # den samme pakken med høyere nummer
$signer = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" | Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1
$sert = New-SelfSignedCertificate -Type Custom -Subject 'CN=StarlinkVaktTest' -KeyUsage DigitalSignature -CertStoreLocation Cert:\CurrentUser\My -TextExtension '2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}'
Export-Certificate -Cert $sert -FilePath "$env:TEMP\test.cer" | Out-Null
Import-Certificate -FilePath "$env:TEMP\test.cer" -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null
& $signer.FullName sign /fd SHA256 /sha1 $sert.Thumbprint $fil $nyFil | Out-Null
Sjekk 'pakken lar seg signere' ($LASTEXITCODE -eq 0)

Import-Module Appx -UseWindowsPowerShell -WarningAction SilentlyContinue
Add-AppxPackage -Path $fil
$pk = Get-AppxPackage StarlinkVakt.Test
Sjekk 'pakken er installert' ([bool]$pk) "[$($pk.PackageFullName)]"
$data = Join-Path $env:LOCALAPPDATA "Packages\$($pk.PackageFamilyName)\LocalState\data"
$web = Join-Path $env:LOCALAPPDATA 'Programs\Starlink-vakt'
$start = { Start-Process explorer.exe "shell:AppsFolder\$($pk.PackageFamilyName)!App" }

& $start
$s = VentStatus 60
Sjekk 'oversikten svarer' ([bool]$s)
if (-not $s) { Get-WinEvent -LogName Application -MaxEvents 15 -ErrorAction SilentlyContinue | Format-List TimeCreated, ProviderName, Message | Out-Host; throw 'Programmet startet ikke fra pakken' }
Sjekk 'merker at det er butikkutgaven' ($s.butikk -eq $true)
$p = @(Get-Process starlink-vakt*)
Sjekk 'kjører fra pakken, i én kopi' ($p.Count -eq 1 -and $p[0].Path -like "$($pk.InstallLocation)*") "[$($p.Path -join ', ')]"
Sjekk 'har ikke installert seg selv' (-not (Test-Path $web))
Sjekk 'data ligger i pakkens mappe' (Test-Path (Join-Path $data 'vakt.log'))
Sjekk 'signaturen omtales riktig' ($s.signatur -eq 'butikk') "[$($s.signatur)]"
Sjekk 'oppstart er av før brukeren velger' (-not $s.autostart)

$h = @{ 'X-Vakt' = $s.token }
$valg = @{ ansvar = $true; deling = $false; deler = $false; nett = 'fiber'; postnr = '0150'; plan = ''; kit = ''; auto_oppdater = $true; autostart = $true; fart_hver = 24; ping_hver = 2; lokal = $false; ruter = ''; sted = $null }
$g = Invoke-RestMethod "$api/godta" -Method Post -Headers $h -ContentType 'application/json' -Body ($valg | ConvertTo-Json)
Sjekk 'veiviseren godtas' ($g.ok) "$($g.why)"
Start-Sleep 7
Sjekk 'starter med Windows etter veiviseren' ((Status).autostart -eq $true)
$g = Invoke-RestMethod "$api/autostart" -Method Post -Headers $h -ContentType 'application/json' -Body '{"paa":false}'
Start-Sleep 1; Sjekk 'oppstart kan slås av' ($g.ok -and -not (Status).autostart) "$($g.why)"
$g = Invoke-RestMethod "$api/autostart" -Method Post -Headers $h -ContentType 'application/json' -Body '{"paa":true}'
Start-Sleep 1; Sjekk 'og på igjen' ($g.ok -and (Status).autostart) "$($g.why)"
$run = (Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -ErrorAction SilentlyContinue).'Starlink-vakt'
Sjekk 'ingen egen oppføring i registeret' (-not $run)

$null = Invoke-RestMethod "$api/oppdater" -Method Post -Headers $h -Body '{}'; Start-Sleep 35
$s = Status
Sjekk 'ser ikke etter oppdatering selv' ($s.status.oppd_tekst -like '*Microsoft Store*' -and -not $s.status.ny_nr) "[$($s.status.oppd_tekst)]"
Sjekk 'måler' ($s.godtatt -and $s.naa) "[$($s.naa | ConvertTo-Json -Compress -Depth 2 | ForEach-Object { $_.Substring(0, [math]::Min(150, $_.Length)) })]"
& $start; Start-Sleep 5
Sjekk 'ny åpning gir ikke to kopier' (@(Get-Process starlink-vakt*).Count -eq 1)
$logg = Get-Content (Join-Path $data 'vakt.log') -Raw
Sjekk 'ingen feil med oppstarten i loggen' ($logg -notmatch 'Autostart:|Oppstart fra pakken:')
$id = $s.id

# Butikken oppdaterer mens programmet kjører: Windows lukker det og bytter pakken. Programmet har bedt om å bli åpnet
# igjen, og det kontrolleres her. Om Windows gjør det, varierer: testmaskinen gjør det ikke (prøvd 26.12.2026).
Add-Type -Namespace V -Name K -MemberDefinition '[DllImport("kernel32.dll", CharSet=CharSet.Unicode)] public static extern int GetApplicationRestartSettings(IntPtr p, System.Text.StringBuilder s, ref uint n, out uint f);'
$gammel = Get-Process starlink-vakt*
$sb = [Text.StringBuilder]::new(1024); $n = [uint32]1024; $fl = [uint32]0
$r = [V.K]::GetApplicationRestartSettings($gammel.Handle, $sb, [ref]$n, [ref]$fl)
Sjekk 'har bedt Windows om å bli åpnet igjen etter oppdatering' ($r -eq 0 -and "$sb" -eq '-ikke-aapne' -and -not ($fl -band 4)) "[$sb, $fl]"
$rest = 70 - ((Get-Date) - $gammel.StartTime).TotalSeconds; if ($rest -gt 0) { Start-Sleep $rest }
Add-AppxPackage -Path $nyFil -ForceApplicationShutdown
$pk = Get-AppxPackage StarlinkVakt.Test
Sjekk 'ny versjon fra butikken legges inn' ($pk.Version -eq '1.1.9999.0') "[$($pk.Version)]"
$s = VentStatus 20
"      åpnet igjen av Windows: $([bool]$s)"
if (-not $s) { & $start; $s = VentStatus 60 }
Sjekk 'målinger og innstillinger er med over' ($s.godtatt -and $s.id -eq $id)
Sjekk 'starter fortsatt med Windows' ($s.autostart -eq $true)
$h = @{ 'X-Vakt' = $s.token }

$null = Invoke-RestMethod "$api/avslutt" -Method Post -Headers $h -Body '{}'
Sjekk 'avslutter' (VentStopp)
& $start; $s = VentStatus 60
Sjekk 'husker innstillingene etter omstart' ($s.godtatt -and $s.id -eq $id)
$null = Invoke-RestMethod "$api/avslutt" -Method Post -Headers @{ 'X-Vakt' = $s.token } -Body '{}'; $null = VentStopp

# Utgaven fra nettsiden er bare lastet ned, aldri satt opp: den skal ikke stoppe butikkutgaven.
New-Item -ItemType Directory -Force $web | Out-Null; Copy-Item ut\starlink-vakt-windows-amd64.exe (Join-Path $web 'starlink-vakt.exe')
& $start; $s = VentStatus 60
Sjekk 'måler selv om utgaven fra nettsiden bare er lastet ned' ($s.godtatt -and $s.id -eq $id)
$null = Invoke-RestMethod "$api/avslutt" -Method Post -Headers @{ 'X-Vakt' = $s.token } -Body '{}'; $null = VentStopp

# Den er satt opp: butikkutgaven gir seg, så to programmer aldri måler samtidig.
New-Item -ItemType Directory -Force (Join-Path $web 'data') | Out-Null
'{"godtatt":"2026-12-01T12:00:00Z"}' | Set-Content (Join-Path $web 'data\innstillinger.json')
& $start; Start-Sleep 8
Sjekk 'måler ikke ved siden av utgaven fra nettsiden' (-not (Status))
Get-Process starlink-vakt* -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep 1; Remove-Item -Recurse -Force $web

Remove-AppxPackage $pk.PackageFullName
Sjekk 'avinstallering fjerner programmet' (-not (Get-AppxPackage StarlinkVakt.Test))
Sjekk 'og målingene' (-not (Test-Path $data))
if ($feil) { $logg; throw "$($feil.Count) sjekker feilet: $($feil -join ', ')" }
'Alt i orden.'
