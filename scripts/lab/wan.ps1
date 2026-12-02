param(
    [Parameter(Mandatory=$true)][string]$SourceArchive,
    [Parameter(Mandatory=$true)][string]$GitArchive,
    [Parameter(Mandatory=$true)][string]$ModulesArchive,
    [Parameter(Mandatory=$true)][string]$ArtifactRoot,
    [Parameter(Mandatory=$true)][ValidatePattern('^beacon-wan[0-9a-z-]+$')][string]$RunId,
    [ValidateSet('direct','rendezvous','observation','observation-paced')][string]$Scenario = 'direct'
)
$ErrorActionPreference = 'Stop'
$taskImage = 'beacon-integration-check:20261125'
$taskOut = Join-Path $ArtifactRoot $RunId
if (Test-Path -LiteralPath $taskOut) { throw 'Use a fresh RunId; previous evidence is retained.' }
foreach ($taskArchive in @($SourceArchive, $GitArchive, $ModulesArchive)) {
    if (!(Test-Path -LiteralPath $taskArchive -PathType Leaf)) { throw "Missing fixture archive: $taskArchive" }
}
New-Item -ItemType Directory -Path $taskOut | Out-Null
$taskBuilder = "$RunId-build"
$taskRouter = "$RunId-router"
$taskA = "$RunId-a"
$taskB = "$RunId-b"
$taskC = "$RunId-c"
$taskNetA = "$RunId-net-a"
$taskNetB = "$RunId-net-b"
$taskNetC = "$RunId-net-c"
$taskBinary = "$RunId-bin"
$taskControl = "$RunId-control"
$taskContainers = @()
$taskNetworks = @()
$taskVolumes = @()
$taskObservation = $Scenario -in @('observation','observation-paced')
$taskSubnets = if ($taskObservation) { '23.86' } else { '10.86' }
function Invoke-LabDocker {
    param([Parameter(ValueFromRemainingArguments=$true)][string[]]$DockerArguments)
    & docker @DockerArguments
    if ($LASTEXITCODE -ne 0) { throw "Docker fixture command failed: $($DockerArguments[0])" }
}
$taskNames = @($taskBuilder, $taskRouter, $taskA, $taskB, $taskNetA, $taskNetB, $taskBinary, $taskControl)
if ($Scenario -ne 'direct') { $taskNames += @($taskC, $taskNetC) }
foreach ($taskName in $taskNames) {
    foreach ($taskKind in @('container','network','volume')) {
        & docker $taskKind inspect $taskName 2>$null | Out-Null
        if ($LASTEXITCODE -eq 0) { throw "Refusing to reuse an existing Docker object: $taskName" }
    }
}
Invoke-LabDocker @('image','inspect',$taskImage,'--format','{{.Id}}')
try {
    foreach ($taskVolume in @($taskBinary, $taskControl)) {
        Invoke-LabDocker @('volume','create',$taskVolume)
        $taskVolumes += $taskVolume
    }
    Invoke-LabDocker @('create','--name',$taskBuilder,'--init','--cpus','4','--memory','6g','--network','none','--tmpfs','/tmp:exec',
        '-v','beacon-go-build-cache:/root/.cache/go-build','-v',"${taskBinary}:/lab-bin",'-w','/workspace','--entrypoint','node',$taskImage,'/opt/build.cjs')
    $taskContainers += $taskBuilder
    Invoke-LabDocker @('cp',$SourceArchive,"${taskBuilder}:/opt/source.tar")
    Invoke-LabDocker @('cp',$GitArchive,"${taskBuilder}:/opt/source-git.tar")
    Invoke-LabDocker @('cp',$ModulesArchive,"${taskBuilder}:/opt/new-modules.tar")
    Invoke-LabDocker @('cp',(Join-Path $PSScriptRoot 'wan-build.cjs'),"${taskBuilder}:/opt/build.cjs")
    & docker start -a $taskBuilder 2>&1 | Tee-Object -FilePath (Join-Path $taskOut 'build.log')
    if ($LASTEXITCODE -ne 0) { throw 'Production fixture build failed.' }
    Invoke-LabDocker @('network','create','--subnet',"$taskSubnets.1.0/24",'--opt','com.docker.network.bridge.enable_ip_masquerade=false',$taskNetA)
    $taskNetworks += $taskNetA
    Invoke-LabDocker @('network','create','--subnet',"$taskSubnets.2.0/24",'--opt','com.docker.network.bridge.enable_ip_masquerade=false',$taskNetB)
    $taskNetworks += $taskNetB
    if ($Scenario -ne 'direct') {
        Invoke-LabDocker @('network','create','--subnet',"$taskSubnets.3.0/24",'--opt','com.docker.network.bridge.enable_ip_masquerade=false',$taskNetC)
        $taskNetworks += $taskNetC
    }
    Invoke-LabDocker @('create','--name',$taskRouter,'--init','--cpus','0.25','--memory','128m','--network',$taskNetA,'--ip',"$taskSubnets.1.254",
        '--sysctl','net.ipv4.ip_forward=1','--cap-add','NET_ADMIN','-v',"${taskBinary}:/lab-bin:ro",'--entrypoint','node',$taskImage,'/lab-bin/wan-endpoint.cjs','router')
    $taskContainers += $taskRouter
    Invoke-LabDocker @('network','connect','--ip',"$taskSubnets.2.254",$taskNetB,$taskRouter)
    $taskEntry = '/lab-bin/wan-endpoint.cjs'
    $taskCPU = '1.5'
    $taskMemory = '2560m'
    $taskPeers = @(@($taskA,$taskNetA,"$taskSubnets.1.2",'a',"$taskSubnets.2.0/24","$taskSubnets.1.254"), @($taskB,$taskNetB,"$taskSubnets.2.2",'b',"$taskSubnets.1.0/24","$taskSubnets.2.254"))
    if ($Scenario -ne 'direct') {
        Invoke-LabDocker @('network','connect','--ip',"$taskSubnets.3.254",$taskNetC,$taskRouter)
        $taskEntry = '/lab-bin/rendezvous-endpoint.cjs'
        $taskCPU = '1'
        $taskMemory = '1700m'
        $taskPeers += ,@($taskC,$taskNetC,"$taskSubnets.3.2",'c',"$taskSubnets.2.0/24","$taskSubnets.3.254")
    }
    foreach ($taskPeer in $taskPeers) {
        Invoke-LabDocker @('create','--name',$taskPeer[0],'--init','--cpus',$taskCPU,'--memory',$taskMemory,'--network',$taskPeer[1],'--ip',$taskPeer[2],
            '--cap-add','NET_ADMIN','--tmpfs','/tmp:exec','-v',"${taskBinary}:/lab-bin:ro",'-v',"${taskControl}:/lab-control",'--entrypoint','node',$taskImage,
            $taskEntry,$taskPeer[3],$taskPeer[4],$taskPeer[5],$Scenario)
        $taskContainers += $taskPeer[0]
    }
    $taskPeerNames = @($taskA,$taskB)
    if ($Scenario -ne 'direct') { $taskPeerNames += $taskC }
    Invoke-LabDocker (@('start',$taskRouter) + $taskPeerNames)
    foreach ($taskPeerName in $taskPeerNames) {
        $taskExit = & docker wait $taskPeerName
        if ($LASTEXITCODE -ne 0 -or $taskExit -ne '0') { throw "Production endpoint failed: $taskPeerName (exit $taskExit)" }
    }
    Invoke-LabDocker @('cp',"${taskA}:/lab-control/.",(Join-Path $taskOut 'control'))
    $taskResultA = Get-Content -LiteralPath (Join-Path $taskOut 'control/a-result.json') -Raw | ConvertFrom-Json
    $taskResultB = Get-Content -LiteralPath (Join-Path $taskOut 'control/b-result.json') -Raw | ConvertFrom-Json
    if (!$taskResultA.passed -or !$taskResultB.passed -or ($taskResultA.dial_source_counts.signed_record + $taskResultB.dial_source_counts.signed_record) -lt 1) { throw 'Missing endpoint or actual signed-dial evidence.' }
    $taskResults = @($taskResultA,$taskResultB)
    if ($Scenario -ne 'direct') {
        $taskResultC = Get-Content -LiteralPath (Join-Path $taskOut 'control/c-result.json') -Raw | ConvertFrom-Json
        if (!$taskResultC.passed -or $taskResultB.restored_limit -ne 32) { throw 'Missing lighthouse or revocation evidence.' }
        if ($Scenario -eq 'rendezvous' -and !$taskResultC.learned_another_client) { throw 'Missing rendezvous discovery evidence.' }
        if ($taskObservation -and (!$taskResultA.address_checked -or !$taskResultC.address_checked)) { throw 'Missing actual production address check.' }
        $taskResults += $taskResultC
    }
    $taskResults | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath (Join-Path $taskOut 'result.json') -Encoding utf8
    Write-Output "Production routed-subnet check passed: $taskOut"
} finally {
    $taskCleanupFailures = @()
    foreach ($taskContainer in $taskContainers) {
        $taskRaw = & docker inspect $taskContainer --format '{{json .}}'
        if ($LASTEXITCODE -ne 0) { continue }
        $taskInspection = $taskRaw | ConvertFrom-Json
        if ($taskInspection.State.Running) {
            & docker stop -t 8 $taskContainer | Out-Null
            if ($LASTEXITCODE -ne 0) { $taskCleanupFailures += "Could not stop owned container: $taskContainer" }
        }
        $taskFinalRaw = & docker inspect $taskContainer --format '{{json .}}'
        if ($LASTEXITCODE -ne 0) {
            $taskCleanupFailures += "Could not inspect owned container: $taskContainer"
            continue
        }
        $taskFinalRaw | Set-Content -LiteralPath (Join-Path $taskOut "$taskContainer.json") -Encoding utf8
        $taskFinal = $taskFinalRaw | ConvertFrom-Json
        if ($taskFinal.State.Running -or $taskFinal.State.OOMKilled -or $taskFinal.State.ExitCode -ne 0) {
            $taskCleanupFailures += "Unexpected terminal state for $taskContainer (exit $($taskFinal.State.ExitCode), OOM $($taskFinal.State.OOMKilled), running $($taskFinal.State.Running))"
        }
        & docker logs $taskContainer 2>&1 | Set-Content -LiteralPath (Join-Path $taskOut "$taskContainer.log") -Encoding utf8
        if ($taskContainer -in @($taskA,$taskB,$taskC)) {
            & docker cp "${taskContainer}:/lab-state/beacon.log" (Join-Path $taskOut "$taskContainer-beacon.log") 2>$null | Out-Null
        }
        if ($taskContainer -eq $taskA) { & docker cp "${taskA}:/lab-control/." (Join-Path $taskOut 'control') 2>$null | Out-Null }
        & docker rm $taskContainer | Out-Null
        if ($LASTEXITCODE -ne 0) { $taskCleanupFailures += "Owned fixture cleanup failed: $taskContainer" }
    }
    foreach ($taskNetwork in $taskNetworks) {
        $taskMembers = & docker network inspect $taskNetwork --format '{{json .Containers}}'
        if ($LASTEXITCODE -ne 0 -or $taskMembers.Trim() -ne '{}') {
            $taskCleanupFailures += "Fixture network is not empty: $taskNetwork"
            continue
        }
        & docker network rm $taskNetwork | Out-Null
        if ($LASTEXITCODE -ne 0) { $taskCleanupFailures += "Could not remove owned network: $taskNetwork" }
    }
    foreach ($taskVolume in $taskVolumes) {
        & docker volume rm $taskVolume | Out-Null
        if ($LASTEXITCODE -ne 0) { $taskCleanupFailures += "Could not remove owned volume: $taskVolume" }
    }
    if ($taskCleanupFailures.Count -gt 0) { throw ($taskCleanupFailures -join "`n") }
}
