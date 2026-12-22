# Prépare une radio branchée en USB à un PC Windows : installe PoC Pro, accorde ses droits et dépose
# sa configuration. Sur une radio déjà préparée, peut aussi ne mettre à jour que l'app. Équivalent de provision.sh. Lancé par preparer-radio.cmd.
param(
    [string]$Url = 'wss://pocpro.tenezis.pro/v1/radio',
    [string]$Apk = (Join-Path $PSScriptRoot 'PoC-Pro.apk'),
    [switch]$Update # met à jour l'app sans demander de jeton
)
$ErrorActionPreference = 'Stop'
$package = 'com.tenezis.pocpro'
$folder = "/sdcard/Android/data/$package/files"

function Find-Adb {
    $local = Join-Path $PSScriptRoot 'platform-tools\adb.exe'
    if (Test-Path $local) { return $local }
    $command = Get-Command adb -ErrorAction SilentlyContinue
    if ($command) { return $command.Source }
    throw "adb est introuvable. Installez-le avec « winget install --id=Google.PlatformTools -e », puis relancez."
}

# Lance adb et s'arrête à la première erreur.
function Invoke-Adb {
    $output = & $script:adb $args
    if ($LASTEXITCODE -ne 0) { throw "échec de « adb $args » : $output" }
    $output
}

# Donne le numéro de série de la seule radio branchée.
function Get-Radio {
    $lines = @(Invoke-Adb devices | Where-Object { $_ -match "^\S+\t" })
    if ($lines.Count -eq 0) {
        throw "aucune radio trouvée. Vérifiez le câble, le débogage USB, puis le pilote (voir LISEZMOI.txt)."
    }
    if ($lines.Count -gt 1) { throw 'plusieurs appareils sont branchés. Gardez une seule radio.' }
    $serial, $state = $lines[0] -split "\t"
    if ($state -ne 'device') { throw "la radio $serial n'est pas prête ($state). Acceptez le débogage USB sur son écran, puis relancez." }
    $serial
}

function Read-Token {
    if ($env:PTT_TOKEN) { return $env:PTT_TOKEN }
    $secure = Read-Host 'Collez le jeton donné par la console (il reste caché)' -AsSecureString
    (New-Object System.Net.NetworkCredential('', $secure)).Password.Trim()
}

# Une horloge fausse fait refuser le certificat du serveur.
function Test-Clock {
    $radio = [long]("$(Invoke-Adb shell date '+%s')".Trim())
    $gap = [Math]::Abs([DateTimeOffset]::UtcNow.ToUnixTimeSeconds() - $radio)
    if ($gap -gt 300) { throw "l'horloge de la radio est fausse de $([Math]::Round($gap / 60)) minutes. Réglez la date, l'heure et le fuseau, puis relancez." }
}

function Wait-Connection {
    for ($i = 0; $i -lt 15; $i++) {
        Start-Sleep -Seconds 2
        if (Invoke-Adb logcat -d -s PocPro | Select-String 'connecte, ' -Quiet) { return $true }
    }
    $false
}

$config = $null
try {
    if (-not (Test-Path $Apk)) { throw "fichier introuvable : $Apk" }
    $adb = Find-Adb
    $serial = Get-Radio
    Write-Host "Radio trouvée, numéro de série : $serial"
    Test-Clock
    if (Invoke-Adb shell pm list packages com.shanlitech.ptt) {
        throw "l'ancienne app PTT (Shanli) est encore installée et prendrait le micro. Désinstallez-la, puis relancez."
    }

    $known = [bool](Invoke-Adb shell pm list packages $package)
    if ($Update -and -not $known) { throw "PoC Pro n'est pas encore installé sur cette radio : préparez-la avec un jeton." }
    $token = $null
    if (-not $Update) {
        if ($known) {
            Write-Host 'PoC Pro est déjà installé. Appuyez sur Entrée pour le mettre à jour en gardant ses réglages,'
            Write-Host 'ou collez un nouveau jeton.'
        } else {
            Write-Host 'Dans la console, ajoutez la radio avec ce numéro de série et copiez son jeton.'
        }
        $token = Read-Token
        if (-not $token -and -not $known) { throw 'jeton vide.' }
    }
    if ($token) {
        $config = [IO.Path]::GetTempFileName()
        [IO.File]::WriteAllText($config, (@{ url = $Url; device = $serial; token = $token } | ConvertTo-Json)) # UTF-8 sans BOM
    }

    Write-Host "Installation de l'app..."
    Invoke-Adb install -r $Apk | Out-Null
    Invoke-Adb shell pm grant $package android.permission.RECORD_AUDIO | Out-Null
    Invoke-Adb shell pm grant $package android.permission.ACCESS_FINE_LOCATION | Out-Null
    Invoke-Adb shell settings put secure location_providers_allowed +gps | Out-Null # allume le GPS
    # Wi-Fi éteint, la radio peut quand même relever les Wi-Fi autour d'elle : localisation sans GPS.
    Invoke-Adb shell settings put global wifi_scan_always_enabled 1 | Out-Null
    # Sans cette exemption, Android coupe le réseau de l'app pendant les longues veilles.
    Invoke-Adb shell dumpsys deviceidle whitelist "+$package" | Out-Null
    # Le contrôle Play Protect du Play Store plante sur la PNC360S et bloque les mises à jour à distance.
    # Il ne vérifie que les apps installées hors du Play Store. Pour le remettre : valeur 1.
    Invoke-Adb shell settings put global package_verifier_enable 0 | Out-Null
    # Propriétaire de l'appareil : les mises à jour à distance s'installent sans confirmation.
    # Android le refuse si un compte existe sur la radio ; elle demandera alors de confirmer chaque installation.
    if (-not ((& $script:adb shell dumpsys device_policy) -match [regex]::Escape("ComponentInfo{$package/"))) {
        $owner = & $script:adb shell dpm set-device-owner "$package/.Owner" 2>&1
        if ($LASTEXITCODE -ne 0 -or "$owner" -match 'Error|Exception') {
            Write-Host 'Mises à jour à distance : la radio demandera une confirmation à chaque installation.' -ForegroundColor Yellow
            & $script:adb shell settings put secure install_non_market_apps 1 | Out-Null # Android 7
            & $script:adb shell appops set $package REQUEST_INSTALL_PACKAGES allow 2>&1 | Out-Null # Android 8 et plus
        }
    }
    if ($config) {
        Invoke-Adb shell mkdir -p $folder | Out-Null
        Invoke-Adb push $config "$folder/config.json" | Out-Null
    }
    Invoke-Adb logcat -c | Out-Null
    # « -S » relance l'app pour qu'elle lise la nouvelle configuration.
    Invoke-Adb shell am start -S -n "$package/.MainActivity" | Out-Null

    Write-Host 'Connexion au serveur...'
    if (-not (Wait-Connection)) {
        throw "l'app est installée mais ne se connecte pas. Lisez l'écran de la radio, vérifiez le jeton, le réseau et l'APN."
    }
    Write-Host "Radio $serial prête et connectée." -ForegroundColor Green
} catch {
    Write-Host "Arrêt : $($_.Exception.Message)" -ForegroundColor Red
    exit 1
} finally {
    if ($config) { Remove-Item $config -Force -ErrorAction SilentlyContinue }
}
