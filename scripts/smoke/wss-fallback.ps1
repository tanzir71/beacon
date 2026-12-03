param([switch]$Browser, [switch]$OffLink)
# One selected main-application TLS/WSS -> Beacon smoke. Shipped sources are
# unchanged: a temporary Go overlay supplies the same private TLS fixture hooks
# used by the internet package's own tests, only to this selected test build.
$ErrorActionPreference = 'Stop'
if ($Browser -and $OffLink) { throw 'The off-link smoke is native-only; run the existing browser scenario separately.' }
$beaconSmokeRepo = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$beaconSmokeTempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$beaconSmokeTemp = Join-Path $beaconSmokeTempRoot ('beacon-wss-fallback-' + [guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($beaconSmokeTemp) | Out-Null
$beaconSmokeOldFlag = $env:BEACON_MAIN_WSS_SMOKE
$beaconSmokeOldBinary = $env:BEACON_MAIN_WSS_TEST_BINARY
$beaconSmokeOldOffLink = $env:BEACON_MAIN_OFFLINK_SMOKE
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
    $beaconSmokeReplacements = @{$beaconSmokeOriginal=$beaconSmokeVariant}
    $beaconSmokeTest = '^TestMainWSSLossKeepsAutomaticBeaconDeliverySmoke$'
    $beaconSmokeTimeout = '60s'
    if ($OffLink) {
        $beaconSmokeNativeOriginal = Join-Path $beaconSmokeRepo 'internal/links/service.go'
        $beaconSmokeNativeSource = [IO.File]::ReadAllText($beaconSmokeNativeOriginal).Replace("`r`n", "`n")
        $beaconSmokeNativeAnchor = 'return &Service{opts: opts}'
        if ([regex]::Matches($beaconSmokeNativeSource, [regex]::Escape($beaconSmokeNativeAnchor)).Count -ne 1) { throw 'Native constructor changed; review fixture overlay before running.' }
        $beaconSmokeNativeReplacement = @'
result := &Service{opts: opts}
    if path := os.Getenv("BEACON_NATIVE_SMOKE_LISTENS"); path != "" {
        data, err := os.ReadFile(path)
        if err != nil { panic(err) }
        var listeners map[string]string
        if err := json.Unmarshal(data, &listeners); err != nil { panic(err) }
        raw, ok := listeners[opts.Identity.NostrPublicKey().Hex()]
        if !ok { panic("missing isolated native listener") }
        address, err := ma.NewMultiaddr(raw)
        if err != nil { panic(err) }
        result.listenForTest = []ma.Multiaddr{address}
        result.disableMDNSForTest = true
        result.datagramsForTest = &datagramSettings{modern: "127.0.0.1:0", legacy: "127.0.0.1:0"}
    }
    return result
'@
        $beaconSmokeNativeSource = $beaconSmokeNativeSource.Replace($beaconSmokeNativeAnchor, $beaconSmokeNativeReplacement).Replace('"encoding/hex"', '"encoding/hex"' + "`n`t" + '"encoding/json"').Replace('"io"', '"io"' + "`n`t" + '"os"')
        $beaconSmokeNativeVariant = Join-Path $beaconSmokeTemp 'service.go'
        [IO.File]::WriteAllText($beaconSmokeNativeVariant, $beaconSmokeNativeSource, [Text.UTF8Encoding]::new($false))
        $beaconSmokeReplacements[$beaconSmokeNativeOriginal] = $beaconSmokeNativeVariant
        $env:BEACON_MAIN_OFFLINK_SMOKE = '1'
        $beaconSmokeTest = '^TestMainInternetOnlyThenOffLinkBeaconRecoverySmoke$'
        $beaconSmokeTimeout = '240s'
    }
    [IO.File]::WriteAllText($beaconSmokeOverlay, (@{Replace=$beaconSmokeReplacements} | ConvertTo-Json), [Text.UTF8Encoding]::new($false))
    $env:BEACON_MAIN_WSS_SMOKE = '1'
    Push-Location $beaconSmokeRepo
    try {
        if ($Browser) {
            $env:BEACON_MAIN_WSS_TEST_BINARY = Join-Path $beaconSmokeTemp 'beacon.test.exe'
            & go test -overlay $beaconSmokeOverlay -c -o $env:BEACON_MAIN_WSS_TEST_BINARY ./cmd/beacon
            if ($LASTEXITCODE -ne 0) { throw 'Could not compile the isolated fixture.' }
            & node internal/ui/dashboard/wss-fallback.live.browser.cjs
        } else {
            & go test -overlay $beaconSmokeOverlay ./cmd/beacon -run $beaconSmokeTest -count=1 -v "-timeout=$beaconSmokeTimeout"
        }
        if ($LASTEXITCODE -ne 0) { throw "WSS fallback smoke failed ($LASTEXITCODE)." }
    } finally { Pop-Location }
} finally {
    $env:BEACON_MAIN_WSS_SMOKE = $beaconSmokeOldFlag
    $env:BEACON_MAIN_WSS_TEST_BINARY = $beaconSmokeOldBinary
    $env:BEACON_MAIN_OFFLINK_SMOKE = $beaconSmokeOldOffLink
    $beaconSmokeResolved = [IO.Path]::GetFullPath($beaconSmokeTemp)
    if (-not $beaconSmokeResolved.StartsWith($beaconSmokeTempRoot, [StringComparison]::OrdinalIgnoreCase) -or -not ([IO.Path]::GetFileName($beaconSmokeResolved)).StartsWith('beacon-wss-fallback-')) { throw 'Refusing cleanup outside the owned fixture directory.' }
    Remove-Item -LiteralPath $beaconSmokeResolved -Recurse -Force
}
