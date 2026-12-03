param([switch]$Browser)
# One isolated main-application TLS/WSS -> Beacon smoke. Shipped sources are
# unchanged: a temporary Go overlay supplies the same private TLS fixture hooks
# used by the internet package's own tests, only to this selected test build.
$ErrorActionPreference = 'Stop'
$beaconSmokeRepo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$beaconSmokeTempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$beaconSmokeTemp = Join-Path $beaconSmokeTempRoot ('beacon-wss-fallback-' + [guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($beaconSmokeTemp) | Out-Null
$beaconSmokeOldFlag = $env:BEACON_MAIN_WSS_SMOKE
$beaconSmokeOldBinary = $env:BEACON_MAIN_WSS_TEST_BINARY
try {
    $beaconSmokeOriginal = Join-Path $beaconSmokeRepo 'internal/links/internet/transport.go'
    $beaconSmokeSource = [IO.File]::ReadAllText($beaconSmokeOriginal).Replace("`r`n", "`n")
    $beaconSmokeAnchor = 'return &Transport{sources: sources, connections: connections, traffic: traffic, allowed: allowed}'
    if ([regex]::Matches($beaconSmokeSource, [regex]::Escape($beaconSmokeAnchor)).Count -ne 1) { throw 'Transport constructor changed; review fixture overlay before running.' }
    $beaconSmokeReplacement = @'
result := &Transport{sources: sources, connections: connections, traffic: traffic, allowed: allowed}
    if path := os.Getenv("BEACON_WSS_SMOKE_ROOTS"); path != "" {
        pem, err := os.ReadFile(path)
        if err != nil { panic(err) }
        roots := x509.NewCertPool()
        if !roots.AppendCertsFromPEM(pem) { panic("invalid isolated TLS fixture roots") }
        result.allowLocal, result.roots = true, roots
    }
    return result
'@
    $beaconSmokeSource = $beaconSmokeSource.Replace($beaconSmokeAnchor, $beaconSmokeReplacement).Replace('"net/url"', '"net/url"' + "`n`t" + '"os"')
    $beaconSmokeVariant = Join-Path $beaconSmokeTemp 'transport.go'
    [IO.File]::WriteAllText($beaconSmokeVariant, $beaconSmokeSource, [Text.UTF8Encoding]::new($false))
    $beaconSmokeOverlay = Join-Path $beaconSmokeTemp 'overlay.json'
    [IO.File]::WriteAllText($beaconSmokeOverlay, (@{Replace=@{$beaconSmokeOriginal=$beaconSmokeVariant}} | ConvertTo-Json), [Text.UTF8Encoding]::new($false))
    $env:BEACON_MAIN_WSS_SMOKE = '1'
    Push-Location $beaconSmokeRepo
    try {
        if ($Browser) {
            $env:BEACON_MAIN_WSS_TEST_BINARY = Join-Path $beaconSmokeTemp 'beacon.test.exe'
            & go test -overlay $beaconSmokeOverlay -c -o $env:BEACON_MAIN_WSS_TEST_BINARY ./cmd/beacon
            if ($LASTEXITCODE -ne 0) { throw 'Could not compile the isolated fixture.' }
            & node internal/ui/dashboard/wss-fallback.live.browser.cjs
        } else {
            & go test -overlay $beaconSmokeOverlay ./cmd/beacon -run '^TestMainWSSLossKeepsAutomaticBeaconDeliverySmoke$' -count=1 -v -timeout=60s
        }
        if ($LASTEXITCODE -ne 0) { throw "WSS fallback smoke failed ($LASTEXITCODE)." }
    } finally { Pop-Location }
} finally {
    $env:BEACON_MAIN_WSS_SMOKE = $beaconSmokeOldFlag
    $env:BEACON_MAIN_WSS_TEST_BINARY = $beaconSmokeOldBinary
    $beaconSmokeResolved = [IO.Path]::GetFullPath($beaconSmokeTemp)
    if (-not $beaconSmokeResolved.StartsWith($beaconSmokeTempRoot, [StringComparison]::OrdinalIgnoreCase) -or -not ([IO.Path]::GetFileName($beaconSmokeResolved)).StartsWith('beacon-wss-fallback-')) { throw 'Refusing cleanup outside the owned fixture directory.' }
    Remove-Item -LiteralPath $beaconSmokeResolved -Recurse -Force
}
