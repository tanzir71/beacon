param(
    [Parameter(Mandatory = $true)][string]$BeaconInstaller,
    [Parameter(Mandatory = $true)][string]$DropserveInstaller
)

# One native per-user integration smoke, using actual separately built installers.
# Refuse any pre-existing product owner before creating disposable installations.
$ErrorActionPreference = 'Stop'
$sandbox = [IO.Path]::GetFullPath((Join-Path ([IO.Path]::GetTempPath()) ('beacon coexist smoke ' + [guid]::NewGuid().ToString('N'))))
$products = @(
    [pscustomobject]@{ Name='Dropserve'; ID='{BC7032D9-0DC2-4CA8-B936-B0BF5E271450}_is1'; Installer=(Resolve-Path -LiteralPath $DropserveInstaller).Path; Started=$false; Prepared=$false; Server=$null },
    [pscustomobject]@{ Name='Beacon'; ID='{49BAE7EA-599A-4F46-A24B-7905900A85E9}_is1'; Installer=(Resolve-Path -LiteralPath $BeaconInstaller).Path; Started=$false; Prepared=$false; Server=$null }
)
foreach ($product in $products) {
    $installerFile = Get-Item -LiteralPath $product.Installer
    if ($installerFile.PSIsContainer -or $installerFile.VersionInfo.ProductName.Trim() -ne $product.Name) {
        throw "installer metadata does not identify $($product.Name)"
    }
    $product | Add-Member Install (Join-Path $sandbox $product.Name)
    $product | Add-Member Local ([IO.Path]::GetFullPath((Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) $product.Name)))
    $product | Add-Member Roaming ([IO.Path]::GetFullPath((Join-Path ([Environment]::GetFolderPath('ApplicationData')) $product.Name)))
    $product | Add-Member UserApps ([IO.Path]::GetFullPath((Join-Path ([Environment]::GetFolderPath('UserProfile')) ($product.Name + '\Apps\coexist'))))
    $product | Add-Member Registration (Join-Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall' $product.ID)
    $product | Add-Member CLI (Join-Path $product.Install ($product.Name.ToLowerInvariant() + '-cli.exe'))
    foreach ($path in @($product.Local, $product.Roaming)) {
        if ([IO.Path]::GetFileName($path) -ne $product.Name -or [IO.Path]::GetDirectoryName($path) -eq [IO.Path]::GetPathRoot($path)) {
            throw "unexpected product data target: $path"
        }
    }
    foreach ($folder in @('LocalApplicationData', 'ApplicationData', 'UserProfile', 'Programs', 'CommonPrograms')) {
        $root = [Environment]::GetFolderPath($folder)
        if ($root -and (Test-Path -LiteralPath (Join-Path $root $product.Name))) {
            throw "coexistence smoke requires a clean runner; refusing existing $($product.Name) files"
        }
    }
    if (Get-Process -Name $product.Name,($product.Name + '-cli') -ErrorAction SilentlyContinue) {
        throw "coexistence smoke requires a clean runner; refusing existing $($product.Name) processes"
    }
    foreach ($root in @('HKCU:\', 'HKLM:\')) {
        if (Test-Path -LiteralPath (Join-Path $root ('Software\Microsoft\Windows\CurrentVersion\Uninstall\' + $product.ID))) {
            throw "coexistence smoke requires a clean runner; refusing existing $($product.Name) registration"
        }
    }
    & schtasks.exe /Query /TN $product.Name *> $null
    if ($LASTEXITCODE -eq 0) {
        throw "coexistence smoke requires a clean runner; refusing existing $($product.Name) task"
    }
}

function Assert-Healthy($product) {
    if ($product.Server.HasExited) { throw "$($product.Name) server exited" }
    $output = (& $product.CLI healthz 2>&1 | Out-String).Trim()
    if ($LASTEXITCODE -ne 0 -or $output -ne 'ok') { throw "$($product.Name) lost its own default-state health endpoint: $output" }
}
function Read-Startup($product) {
    $output = & schtasks.exe /Query /TN $product.Name /XML 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) { throw "$($product.Name) startup task missing" }
    return $output
}
function Read-Registration($product) {
    $properties = Get-ItemProperty -LiteralPath $product.Registration
    if ($properties.InstallLocation.TrimEnd('\') -ne $product.Install) { throw "$($product.Name) registration points outside its install" }
    return ($properties | Select-Object DisplayName, InstallLocation, UninstallString | ConvertTo-Json -Compress)
}
function Install-Product($product) {
    $product.Started = $true
    $setup = Start-Process -FilePath $product.Installer -ArgumentList @('/CURRENTUSER', '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', "/DIR=`"$($product.Install)`"") -Wait -PassThru -WindowStyle Hidden
    try { if ($setup.ExitCode -ne 0) { throw "$($product.Name) installer exited $($setup.ExitCode)" } } finally { $setup.Dispose() }
    New-Item -ItemType Directory -Path $product.Local,$product.Roaming,$product.UserApps -Force | Out-Null
    $product.Prepared = $true
    $config = Join-Path $product.Roaming 'config.toml'
    Set-Content -LiteralPath $config -Value "[server]`nbind = `"127.0.0.1`"`nhttp_port = 0`n[discovery]`nmdns = false`ntailscale = false" -Encoding utf8NoBOM
    Set-Content -LiteralPath (Join-Path $product.Local 'preserve-data.txt') -Value ($product.Name + ' existing data') -Encoding utf8NoBOM
    Set-Content -LiteralPath (Join-Path $product.UserApps 'index.html') -Value ("<h1>$($product.Name) existing site</h1>") -Encoding utf8NoBOM
    $apps = Split-Path -Parent $product.UserApps
    # No --state override: both products must find their own normal state owner.
    $product.Server = Start-Process -FilePath $product.CLI -ArgumentList @('serve', '--root', "`"$apps`"", '--config', "`"$config`"") -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $sandbox ($product.Name + '.stdout.log')) -RedirectStandardError (Join-Path $sandbox ($product.Name + '.stderr.log'))
    $deadline = [DateTime]::UtcNow.AddSeconds(20)
    $healthy = $false
    while ([DateTime]::UtcNow -lt $deadline) {
        if ($product.Server.HasExited) { break }
        $output = (& $product.CLI healthz 2>&1 | Out-String).Trim()
        if ($LASTEXITCODE -eq 0 -and $output -eq 'ok') { $healthy = $true; break }
        Start-Sleep -Milliseconds 100
    }
    if (!$healthy) {
        $diagnosticPath = Join-Path $sandbox ($product.Name + '.stderr.log')
        $diagnostic = if (Test-Path -LiteralPath $diagnosticPath) { Get-Content -LiteralPath $diagnosticPath -Raw } else { '' }
        throw "$($product.Name) installed server did not become healthy; health=$output; exited=$($product.Server.HasExited); stderr=$diagnostic"
    }
    $null = & $product.CLI autostart enable 2>&1
    if ($LASTEXITCODE -ne 0) { throw "$($product.Name) startup creation failed" }
    $null = Read-Startup $product
    $null = Read-Registration $product
}
function Uninstall-Product($product) {
    $uninstaller = Join-Path $product.Install 'unins000.exe'
    if (!(Test-Path -LiteralPath $uninstaller -PathType Leaf)) { throw "$($product.Name) uninstaller missing" }
    $uninstall = Start-Process -FilePath $uninstaller -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART') -Wait -PassThru -WindowStyle Hidden
    try { if ($uninstall.ExitCode -ne 0) { throw "$($product.Name) uninstaller exited $($uninstall.ExitCode)" } } finally { $uninstall.Dispose() }
    if ($product.Server -and !$product.Server.WaitForExit(10000)) { throw "$($product.Name) uninstaller retained its server" }
    $deadline = [DateTime]::UtcNow.AddSeconds(10)
    while ((Test-Path -LiteralPath $product.Install) -and [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 100 }
    foreach ($path in @($product.Install, $product.Local, $product.Roaming, $product.Registration)) {
        if (Test-Path -LiteralPath $path) { throw "$($product.Name) uninstall retained $path" }
    }
    & schtasks.exe /Query /TN $product.Name *> $null
    if ($LASTEXITCODE -eq 0) { throw "$($product.Name) uninstall retained its task" }
}

$coexistElapsed = [Diagnostics.Stopwatch]::StartNew()
try {
    New-Item -ItemType Directory -Path $sandbox | Out-Null
    $legacy, $beacon = $products
    Install-Product $legacy
    $legacyPID = $legacy.Server.Id
    $legacyTask = Read-Startup $legacy
    $legacyRegistration = Read-Registration $legacy
    $legacyFirewall = & netsh.exe advfirewall firewall show rule name=Dropserve verbose 2>&1 | Out-String
    $files = @(Get-ChildItem -LiteralPath $legacy.Install -File -Recurse)
    $files += @(Get-ChildItem -LiteralPath (Join-Path ([Environment]::GetFolderPath('Programs')) 'Dropserve') -File -Recurse)
    $files += @(Get-Item -LiteralPath (Join-Path $legacy.Local 'preserve-data.txt'), (Join-Path $legacy.Roaming 'config.toml'), (Join-Path $legacy.UserApps 'index.html'))
    $hashes = @{}
    foreach ($file in $files) { $hashes[$file.FullName] = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash }
    Install-Product $beacon
    Assert-Healthy $legacy
    Assert-Healthy $beacon
    if ($legacy.Server.Id -eq $beacon.Server.Id) { throw 'products shared a server process' }
    $legacyPort = (Get-Content -LiteralPath (Join-Path $legacy.Local 'state.json') -Raw | ConvertFrom-Json).http_port
    $beaconPort = (Get-Content -LiteralPath (Join-Path $beacon.Local 'state.json') -Raw | ConvertFrom-Json).http_port
    if ($legacyPort -lt 1 -or $beaconPort -lt 1 -or $legacyPort -eq $beaconPort) { throw 'products did not retain distinct default state/HTTP owners' }
    Uninstall-Product $beacon
    Assert-Healthy $legacy
    if ($legacy.Server.Id -ne $legacyPID -or (Read-Startup $legacy) -ne $legacyTask -or (Read-Registration $legacy) -ne $legacyRegistration) {
        throw 'Beacon uninstall changed the running legacy owner, task or registration'
    }
    foreach ($path in $hashes.Keys) {
        if (!(Test-Path -LiteralPath $path -PathType Leaf) -or (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $hashes[$path]) {
            throw "Beacon install/uninstall changed legacy file $path"
        }
    }
    $firewallAfter = & netsh.exe advfirewall firewall show rule name=Dropserve verbose 2>&1 | Out-String
    if ($firewallAfter -ne $legacyFirewall) { throw 'Beacon changed legacy firewall state' }
}
finally {
    # These profiles were absent at preflight and belong only to this smoke.
    foreach ($product in @($products[1], $products[0])) {
        if ($product.Server -and !$product.Server.HasExited) {
            Stop-Process -InputObject $product.Server -Force -ErrorAction SilentlyContinue
            $null = $product.Server.WaitForExit(5000)
        }
        if ($product.Started -and (Test-Path -LiteralPath (Join-Path $product.Install 'unins000.exe'))) {
            Uninstall-Product $product
        }
        if ($product.Prepared) {
            $marker = Join-Path $product.UserApps 'index.html'
            if (Test-Path -LiteralPath $marker -PathType Leaf) { Remove-Item -LiteralPath $marker -Force }
            $directory = $product.UserApps
            for ($level = 0; $level -lt 3; $level++) {
                if ((Test-Path -LiteralPath $directory -PathType Container) -and !(Get-ChildItem -LiteralPath $directory -Force | Select-Object -First 1)) {
                    Remove-Item -LiteralPath $directory -Force
                }
                $directory = Split-Path -Parent $directory
            }
        }
        if ($product.Server) { $product.Server.Dispose() }
    }
    $temporaryRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
    $resolved = [IO.Path]::GetFullPath($sandbox)
    if (!$resolved.StartsWith($temporaryRoot, [StringComparison]::OrdinalIgnoreCase) -or $resolved -eq $temporaryRoot -or ![IO.Path]::GetFileName($resolved).StartsWith('beacon coexist smoke ', [StringComparison]::Ordinal)) {
        throw 'refusing coexistence cleanup outside its owned temporary directory'
    }
    if (Test-Path -LiteralPath $resolved) { Remove-Item -LiteralPath $resolved -Recurse -Force }
}
$coexistElapsed.Stop()
Write-Output ("PASS native per-user coexistence ({0:N3}s): Beacon install/uninstall preserved the actual running Dropserve process, health, binaries, config, data, site, shortcuts, registration, startup task and firewall state; both disposable installations joined cleanup." -f $coexistElapsed.Elapsed.TotalSeconds)
exit 0
