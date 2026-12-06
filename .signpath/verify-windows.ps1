[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Source,
    [Parameter(Mandatory)][string]$Destination,
    [Parameter(Mandatory)][string]$ExpectedSubject,
    [Parameter(Mandatory)][string]$ExpectedVersion,
    [switch]$TestSigning,
    [AllowEmptyString()][string]$TestCertificateBase64
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Get-PeMachine([string]$Path) {
    $stream = [IO.File]::OpenRead($Path)
    $reader = [IO.BinaryReader]::new($stream)
    try {
        if ($stream.Length -lt 64 -or $reader.ReadUInt16() -ne 0x5A4D) {
            throw "$Path does not have a DOS executable header."
        }
        $stream.Position = 0x3C
        $offset = $reader.ReadUInt32()
        if ($offset -lt 64 -or ([long]$offset + 6) -gt $stream.Length) {
            throw "$Path has an invalid PE header offset."
        }
        $stream.Position = $offset
        if ($reader.ReadUInt32() -ne 0x4550) {
            throw "$Path does not have a PE signature."
        }
        return $reader.ReadUInt16()
    } finally {
        $reader.Dispose()
    }
}

function Assert-AuthenticodeSignature([string]$Path, [string]$Subject) {
    $signature = Get-AuthenticodeSignature -LiteralPath $Path
    if ($signature.Status -ne 'Valid' -or $null -eq $signature.SignerCertificate) {
        throw "$Path failed Authenticode validation: $($signature.Status)."
    }
    if (-not [string]::Equals($signature.SignerCertificate.Subject, $Subject, [StringComparison]::OrdinalIgnoreCase)) {
        throw "$Path has an unexpected Authenticode signer: $($signature.SignerCertificate.Subject)."
    }
    if ($null -eq $signature.TimeStamperCertificate) {
        throw "$Path is missing a trusted Authenticode timestamp."
    }
}

$expected = [ordered]@{
    'windows-amd64.exe' = 0x8664
    'windows-arm64.exe' = 0xAA64
}

if ([string]::IsNullOrWhiteSpace($ExpectedSubject) -or $ExpectedVersion -cnotmatch '\A[0-9]+\.[0-9]+\.[0-9]+\z') {
    throw 'Set the exact expected signing certificate subject and numeric product version.'
}

$root = (Resolve-Path -LiteralPath $Source).Path
$entries = @(Get-ChildItem -LiteralPath $root -Force)
if ($entries.Count -ne $expected.Count -or @($entries | Where-Object {
    $_.PSIsContainer -or ($_.Attributes -band [IO.FileAttributes]::ReparsePoint) -or $_.Name -cnotin $expected.Keys
}).Count -ne 0) {
    throw 'SignPath must return exactly the two expected Windows executable files.'
}

$trustStore = $null
$certificate = $null
$removeCertificate = $false
try {
    if ($TestCertificateBase64) {
        if (-not $TestSigning -or $env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted') {
            throw 'A custom test trust anchor is permitted only on a GitHub-hosted test signing run.'
        }
        $certificate = [Security.Cryptography.X509Certificates.X509Certificate2]::new([Convert]::FromBase64String($TestCertificateBase64))
        $trustStore = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'CurrentUser')
        $trustStore.Open([Security.Cryptography.X509Certificates.OpenFlags]::ReadWrite)
        $existing = $trustStore.Certificates.Find('FindByThumbprint', $certificate.Thumbprint, $false)
        if ($existing.Count -eq 0) {
            $trustStore.Add($certificate)
            $removeCertificate = $true
        }
    }

    foreach ($name in $expected.Keys) {
        $path = Join-Path $root $name
        if ((Get-PeMachine -Path $path) -ne $expected[$name]) {
            throw "$name has an unexpected processor architecture."
        }
        Assert-AuthenticodeSignature -Path $path -Subject $ExpectedSubject
        $metadata = [Diagnostics.FileVersionInfo]::GetVersionInfo($path)
        if ($metadata.ProductName -cne 'Sablin PC Detector' -or $metadata.ProductVersion -cne $ExpectedVersion) {
            throw "$name has unexpected product metadata."
        }
    }
} finally {
    if ($null -ne $trustStore) {
        if ($removeCertificate) { $trustStore.Remove($certificate) }
        $trustStore.Dispose()
    }
    if ($null -ne $certificate) { $certificate.Dispose() }
}

$null = New-Item -ItemType Directory -Path $Destination
$lines = foreach ($name in $expected.Keys) {
    $publishedName = if ($TestSigning) { $name.Replace('.exe', '-test-signed.exe') } else { $name }
    $target = Join-Path $Destination $publishedName
    Copy-Item -LiteralPath (Join-Path $root $name) -Destination $target
    $digest = (Get-FileHash -LiteralPath $target -Algorithm SHA256).Hash.ToLowerInvariant()
    "$digest *$publishedName"
}
$manifestName = if ($TestSigning) { 'SHA256SUMS-test.txt' } else { 'SHA256SUMS.txt' }
$manifestPath = Join-Path (Resolve-Path -LiteralPath $Destination).Path $manifestName
[IO.File]::WriteAllText($manifestPath, ($lines -join "`n") + "`n", [Text.Encoding]::ASCII)
