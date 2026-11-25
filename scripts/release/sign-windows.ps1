[CmdletBinding(DefaultParameterSetName = 'Files')]
param(
    [Parameter(Mandatory = $true)]
    [string]$Pfx,
    [string]$Password = $env:SIGNING_PASSWORD,
    [Parameter(Mandatory = $true, ParameterSetName = 'Files')]
    [string[]]$Files,
    [Parameter(Mandatory = $true, ParameterSetName = 'Manifest')]
    [string]$FilesManifest,
    [switch]$SkipTrustVerification
)

$ErrorActionPreference = 'Stop'
if ($PSCmdlet.ParameterSetName -eq 'Manifest') {
    $manifestPath = (Resolve-Path -LiteralPath $FilesManifest).Path
    $manifestInfo = Get-Item -LiteralPath $manifestPath
    if ($manifestInfo -isnot [System.IO.FileInfo] -or $manifestInfo.Length -gt 65536 -or ($manifestInfo.Attributes -band [System.IO.FileAttributes]::ReparsePoint)) {
        throw 'signing manifest must be a regular file of at most 64 KiB'
    }
    $document = ConvertFrom-Json -InputObject ([System.IO.File]::ReadAllText($manifestPath)) -NoEnumerate
    if ($document -isnot [array]) { throw 'signing manifest must be a JSON array' }
    foreach ($entry in $document) {
        if ($entry -isnot [string] -or ![System.IO.Path]::IsPathFullyQualified($entry) -or [System.IO.Path]::GetExtension($entry) -ne '.exe') {
            throw 'signing manifest requires absolute .exe paths'
        }
    }
    $Files = @($document)
}
if ($Files.Count -lt 1 -or $Files.Count -gt 32) { throw 'signing requires 1 to 32 files' }
if ([string]::IsNullOrWhiteSpace($Password)) { throw 'signing password is required via Password or SIGNING_PASSWORD' }
$seen = [System.Collections.Generic.HashSet[string]]::new([System.StringComparer]::OrdinalIgnoreCase)
$resolvedFiles = @($Files | ForEach-Object {
    $item = Get-Item -LiteralPath $_
    if ($item -isnot [System.IO.FileInfo] -or $item.Extension -ne '.exe' -or ($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -or !$seen.Add($item.FullName)) {
        throw 'signing requires distinct regular .exe files without reparse points'
    }
    $item.FullName
})
$pfxPath = (Resolve-Path -LiteralPath $Pfx).Path
$signtool = Get-ChildItem -LiteralPath 'C:\Program Files (x86)\Windows Kits' -Recurse -Filter signtool.exe -ErrorAction SilentlyContinue |
    Where-Object { $_.FullName -match '\\x64\\signtool\.exe$' } |
    Sort-Object FullName -Descending |
    Select-Object -First 1
if ($null -eq $signtool) {
    throw 'signtool.exe was not found in the Windows SDK'
}

$securePassword = ConvertTo-SecureString -String $Password -AsPlainText -Force
$certificate = [System.Security.Cryptography.X509Certificates.X509Certificate2]::new(
    $pfxPath,
    $Password,
    [System.Security.Cryptography.X509Certificates.X509KeyStorageFlags]::EphemeralKeySet
)
$thumbprint = $certificate.Thumbprint
$personalPath = "Cert:\CurrentUser\My\$thumbprint"
$rootPath = "Cert:\LocalMachine\Root\$thumbprint"
$removePersonal = !(Test-Path -LiteralPath $personalPath)
$removeRoot = !$SkipTrustVerification -and !(Test-Path -LiteralPath $rootPath)
$publicCertificate = Join-Path ([System.IO.Path]::GetTempPath()) ("beacon-signing-$thumbprint.cer")

try {
    if ($removePersonal) {
        Import-PfxCertificate -FilePath $pfxPath -CertStoreLocation Cert:\CurrentUser\My -Password $securePassword -Exportable | Out-Null
    }
    if ($removeRoot) {
        [System.IO.File]::WriteAllBytes(
            $publicCertificate,
            $certificate.Export([System.Security.Cryptography.X509Certificates.X509ContentType]::Cert)
        )
        & certutil.exe -f -addstore Root $publicCertificate | Out-Null
        if ($LASTEXITCODE -ne 0) {
            throw "certutil could not temporarily trust signing certificate $thumbprint"
        }
    }

    foreach ($file in $resolvedFiles) {
        & $signtool.FullName sign /fd SHA256 /sha1 $thumbprint /s My $file
        if ($LASTEXITCODE -ne 0) {
            throw "signtool sign failed for $file with exit code $LASTEXITCODE"
        }
        $embedded = Get-AuthenticodeSignature -LiteralPath $file
        if ($null -eq $embedded.SignerCertificate -or $embedded.SignerCertificate.Thumbprint -ne $thumbprint) {
            throw "signed file does not contain the expected Authenticode certificate: $file"
        }
        if (!$SkipTrustVerification) {
            & $signtool.FullName verify /pa /v $file
            if ($LASTEXITCODE -ne 0) {
                throw "signtool verify /pa failed for $file with exit code $LASTEXITCODE"
            }
        }
        $hash = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
        $checksumPath = "$file.sha256"
        [System.IO.File]::WriteAllText($checksumPath, "$hash  $([System.IO.Path]::GetFileName($file))`n", [System.Text.Encoding]::ASCII)
        Write-Output "Signed and verified $([System.IO.Path]::GetFileName($file)); SHA-256 $hash"
    }
}
finally {
    if ($removeRoot -and (Test-Path -LiteralPath $rootPath)) {
        & certutil.exe -delstore Root $thumbprint | Out-Null
    }
    if ($removePersonal -and (Test-Path -LiteralPath $personalPath)) {
        Remove-Item -LiteralPath $personalPath -Force
    }
    if (Test-Path -LiteralPath $publicCertificate) {
        Remove-Item -LiteralPath $publicCertificate -Force
    }
    $certificate.Dispose()
}
