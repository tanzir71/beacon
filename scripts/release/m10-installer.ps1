param(
    [Parameter(Mandatory = $true)]
    [string]$Installer,
    [switch]$CurrentUser
)

$ErrorActionPreference = 'Stop'
$installerPath = (Resolve-Path -LiteralPath $Installer).Path
$sandbox = Join-Path ([System.IO.Path]::GetTempPath()) ("beacon installer smoke " + [Guid]::NewGuid().ToString('N'))
$installDirectory = Join-Path $sandbox 'installed'
$appsDirectory = Join-Path $sandbox 'Apps'
$statePath = Join-Path $sandbox 'state\state.json'
$foreignDirectory = Join-Path $sandbox 'Dropserve'
$foreignMarker = Join-Path $foreignDirectory 'existing-installation-proof.txt'
$server = $null
$ownedLocalDataDirectory = [IO.Path]::GetFullPath((Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'Beacon'))
$ownedRoamingDataDirectory = [IO.Path]::GetFullPath((Join-Path ([Environment]::GetFolderPath('ApplicationData')) 'Beacon'))
$defaultAppsContainer = [IO.Path]::GetFullPath((Join-Path ([Environment]::GetFolderPath('UserProfile')) 'Beacon'))
$defaultAppsDirectory = Join-Path $defaultAppsContainer 'Apps'
$preservedAppMarker = Join-Path $defaultAppsDirectory 'uninstall-preservation-proof.txt'
$ownedDataPrepared = $false
$defaultAppsPrepared = $false

foreach ($path in @($ownedLocalDataDirectory, $ownedRoamingDataDirectory, $defaultAppsContainer)) {
    if ([IO.Path]::GetFileName($path) -ne 'Beacon' -or [IO.Path]::GetDirectoryName($path) -eq [IO.Path]::GetPathRoot($path)) {
        throw "refusing an unexpected Beacon data target: $path"
    }
}
if (Get-Process -Name beacon,beacon-cli -ErrorAction SilentlyContinue) {
    throw 'installer smoke requires a clean runner; refusing to stop an existing Beacon process'
}
foreach ($folder in @('Programs', 'CommonPrograms')) {
    $programs = [Environment]::GetFolderPath($folder)
    if ($programs -and (Test-Path -LiteralPath (Join-Path $programs 'Beacon'))) {
        throw 'installer smoke requires a clean runner; refusing to replace existing Beacon shortcuts'
    }
}
foreach ($root in @('HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall')) {
    if (Test-Path -LiteralPath (Join-Path $root '{49BAE7EA-599A-4F46-A24B-7905900A85E9}_is1')) {
        throw 'installer smoke requires a clean runner; refusing to replace an existing Beacon installation'
    }
}
& schtasks.exe /Query /TN Beacon *> $null
if ($LASTEXITCODE -eq 0) {
    throw 'installer smoke requires a clean runner; refusing to replace an existing Beacon Scheduled Task'
}
$firewallBefore = & netsh.exe advfirewall firewall show rule name=Beacon verbose 2>&1 | Out-String

foreach ($path in @($ownedLocalDataDirectory, $ownedRoamingDataDirectory, $defaultAppsContainer)) {
    if (Test-Path -LiteralPath $path) {
        throw "installer smoke requires a clean runner; refusing to touch pre-existing path $path"
    }
}

New-Item -ItemType Directory -Force -Path $appsDirectory | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $appsDirectory 'hello') | Out-Null
New-Item -ItemType Directory -Force -Path $foreignDirectory | Out-Null
Set-Content -LiteralPath $foreignMarker -Value 'foreign Dropserve installation fixture' -Encoding utf8NoBOM
$foreignHash = (Get-FileHash -LiteralPath $foreignMarker -Algorithm SHA256).Hash
Set-Content -LiteralPath (Join-Path $appsDirectory 'hello\index.html') -Value '<h1>installed Beacon</h1>' -Encoding utf8NoBOM

try {
    $installArguments = @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', "/DIR=`"$installDirectory`"")
    if ($CurrentUser) {
        $installArguments += '/CURRENTUSER'
    }
    $install = Start-Process -FilePath $installerPath -ArgumentList $installArguments -Wait -PassThru -WindowStyle Hidden
    if ($install.ExitCode -ne 0) {
        throw "silent installer exited $($install.ExitCode)"
    }

    $desktopBinary = Join-Path $installDirectory 'beacon.exe'
    $cliBinary = Join-Path $installDirectory 'beacon-cli.exe'
    if (!(Test-Path -LiteralPath $desktopBinary -PathType Leaf) -or !(Test-Path -LiteralPath $cliBinary -PathType Leaf)) {
        throw 'installer did not place both Beacon binaries'
    }

    if (!$CurrentUser) {
        $firewall = & netsh.exe advfirewall firewall show rule name=Beacon verbose 2>&1 | Out-String
        if ($LASTEXITCODE -ne 0 -or $firewall -notmatch [regex]::Escape($desktopBinary)) {
            throw "installer did not create the exact Beacon firewall rule: $firewall"
        }
    }

    $stdoutPath = Join-Path $sandbox 'server.stdout.log'
    $stderrPath = Join-Path $sandbox 'server.stderr.log'
    $server = Start-Process -FilePath $cliBinary -ArgumentList @('serve', '--root', "`"$appsDirectory`"", '--state', "`"$statePath`"", '--bind', '127.0.0.1') -PassThru -WindowStyle Hidden -RedirectStandardOutput $stdoutPath -RedirectStandardError $stderrPath
    $healthy = $false
    $healthOutput = ''
    $deadline = [DateTime]::UtcNow.AddSeconds(20)
    while ([DateTime]::UtcNow -lt $deadline) {
        $healthOutput = (& $cliBinary healthz --state $statePath 2>&1 | Out-String).Trim()
        if ($LASTEXITCODE -eq 0 -and $healthOutput -eq 'ok') {
            $healthy = $true
            break
        }
        if ($server.HasExited) {
            break
        }
        Start-Sleep -Milliseconds 200
    }
    if (!$healthy) {
        $stderrText = if (Test-Path -LiteralPath $stderrPath) { Get-Content -LiteralPath $stderrPath -Raw } else { '' }
        throw "installed beacon healthz failed: $healthOutput; stderr=$stderrText"
    }

    $autostart = Start-Process -FilePath $cliBinary -ArgumentList @('autostart', 'enable') -Wait -PassThru -WindowStyle Hidden
    if ($autostart.ExitCode -ne 0) {
        throw "installed Beacon could not create its autostart task: $($autostart.ExitCode)"
    }

    New-Item -ItemType Directory -Force -Path $ownedLocalDataDirectory,$ownedRoamingDataDirectory | Out-Null
    Set-Content -LiteralPath (Join-Path $ownedLocalDataDirectory 'uninstall-proof.txt') -Value 'Beacon-owned local data' -Encoding utf8NoBOM
    Set-Content -LiteralPath (Join-Path $ownedRoamingDataDirectory 'uninstall-proof.txt') -Value 'Beacon-owned configuration data' -Encoding utf8NoBOM
    $ownedDataPrepared = $true

    New-Item -ItemType Directory -Force -Path $defaultAppsDirectory | Out-Null
    Set-Content -LiteralPath $preservedAppMarker -Value 'user-owned app data' -Encoding utf8NoBOM
    $defaultAppsPrepared = $true

    $uninstaller = Join-Path $installDirectory 'unins000.exe'
    if (!(Test-Path -LiteralPath $uninstaller -PathType Leaf)) {
        throw 'installer did not create its uninstaller'
    }
    $uninstall = Start-Process -FilePath $uninstaller -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART') -Wait -PassThru -WindowStyle Hidden
    if ($uninstall.ExitCode -ne 0) {
        throw "silent uninstaller exited $($uninstall.ExitCode)"
    }
    if (!$server.WaitForExit(10000)) {
        throw 'uninstaller did not stop the running Beacon process'
    }
    $server = $null

    $deleteDeadline = [DateTime]::UtcNow.AddSeconds(10)
    while ((Test-Path -LiteralPath $installDirectory) -and [DateTime]::UtcNow -lt $deleteDeadline) {
        Start-Sleep -Milliseconds 100
    }
    if (Test-Path -LiteralPath $installDirectory) {
        $leftovers = Get-ChildItem -LiteralPath $installDirectory -Force -Recurse | ForEach-Object { $_.FullName.Substring($installDirectory.Length).TrimStart('\') }
        throw "uninstaller left the install directory: $installDirectory; contents=$($leftovers -join ', ')"
    }
    & schtasks.exe /Query /TN Beacon *> $null
    if ($LASTEXITCODE -eq 0) {
        throw 'uninstaller left the Beacon Scheduled Task'
    }
    $firewallAfter = & netsh.exe advfirewall firewall show rule name=Beacon verbose 2>&1 | Out-String
    if ($CurrentUser -and $firewallAfter -ne $firewallBefore) {
        throw 'per-user install/uninstall changed a firewall rule it did not own'
    }
    if (!$CurrentUser -and $firewallAfter -match 'Rule Name:\s+Beacon') {
        throw "uninstaller left the Beacon firewall rule: $firewallAfter"
    }
    foreach ($path in @($ownedLocalDataDirectory, $ownedRoamingDataDirectory)) {
        if (Test-Path -LiteralPath $path) {
            throw "uninstaller left Beacon-owned data: $path"
        }
    }
    if (!(Test-Path -LiteralPath $preservedAppMarker -PathType Leaf)) {
        throw "uninstaller removed the user's Apps folder or its contents: $preservedAppMarker"
    }
    if (!(Test-Path -LiteralPath $foreignMarker -PathType Leaf) -or (Get-FileHash -LiteralPath $foreignMarker -Algorithm SHA256).Hash -ne $foreignHash) {
        throw 'uninstaller altered the foreign Dropserve installation fixture'
    }

    Write-Output 'M10 installer smoke passed: silent install, healthz, complete owned-data cleanup, user Apps and foreign Dropserve fixture preservation, and silent uninstall.'
}
finally {
    if ($null -ne $server -and !$server.HasExited) {
        Stop-Process -Id $server.Id -Force -ErrorAction SilentlyContinue
        $server.WaitForExit(5000) | Out-Null
    }
    if (Test-Path -LiteralPath $installDirectory) {
        $uninstaller = Join-Path $installDirectory 'unins000.exe'
        if (Test-Path -LiteralPath $uninstaller -PathType Leaf) {
            Start-Process -FilePath $uninstaller -ArgumentList @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART') -Wait -WindowStyle Hidden | Out-Null
        }
    }
    if ($ownedDataPrepared) {
        foreach ($path in @($ownedLocalDataDirectory, $ownedRoamingDataDirectory)) {
            if (Test-Path -LiteralPath $path) {
                Remove-Item -LiteralPath $path -Recurse -Force -ErrorAction SilentlyContinue
            }
        }
    }
    if ($defaultAppsPrepared -and (Test-Path -LiteralPath $preservedAppMarker -PathType Leaf)) {
        Remove-Item -LiteralPath $preservedAppMarker -Force -ErrorAction SilentlyContinue
        foreach ($path in @($defaultAppsDirectory, $defaultAppsContainer)) {
            if ((Test-Path -LiteralPath $path -PathType Container) -and !(Get-ChildItem -LiteralPath $path -Force | Select-Object -First 1)) {
                Remove-Item -LiteralPath $path -Force -ErrorAction SilentlyContinue
            }
        }
    }
    $temporaryRoot = [System.IO.Path]::GetFullPath([System.IO.Path]::GetTempPath())
    $resolvedSandbox = [System.IO.Path]::GetFullPath($sandbox)
    if ($resolvedSandbox.StartsWith($temporaryRoot, [StringComparison]::OrdinalIgnoreCase) -and $resolvedSandbox -ne $temporaryRoot -and [IO.Path]::GetFileName($resolvedSandbox).StartsWith('beacon installer smoke ', [StringComparison]::Ordinal)) {
        Remove-Item -LiteralPath $resolvedSandbox -Recurse -Force -ErrorAction SilentlyContinue
    }
}

# Expected negative native probes above can leave $LASTEXITCODE non-zero even
# after every assertion passes. Return success explicitly; terminating errors
# thrown in the try block still propagate after finally and never reach here.
exit 0
