<#
.SYNOPSIS
Signs a copy of the Windows installer with Authenticode when a code-signing
certificate is given (story 4.1, E04-REQ-37).

.DESCRIPTION
Reads the certificate from two environment variables:

  SYNCSAVE_SIGN_PFX_BASE64    the PFX file, in base64
  SYNCSAVE_SIGN_PFX_PASSWORD  its password

Without them, prints that the installer stays unsigned and exits 0 without
writing anything: the prototype ships unsigned (OQ-24). With them, decodes
the PFX into a temporary file, signs a COPY of the installer written to
-Output (SHA-256, no timestamp server: no call to a third party), checks
that the copy now carries a signer certificate, and deletes the temporary
PFX in every case. The password is never printed. The installer given as
-Installer is never changed.

.EXAMPLE
pwsh -NoProfile -File packaging/windows/sign-installer.ps1 -Installer app-setup.exe -Output signed/app-setup.exe
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string] $Installer,

    [Parameter(Mandatory = $true)]
    [string] $Output
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$pfxBase64 = $env:SYNCSAVE_SIGN_PFX_BASE64
$pfxPassword = $env:SYNCSAVE_SIGN_PFX_PASSWORD
$hasPfx = -not [string]::IsNullOrEmpty($pfxBase64)
$hasPassword = -not [string]::IsNullOrEmpty($pfxPassword)

if (-not $hasPfx -and -not $hasPassword) {
    Write-Host 'sign-installer: no certificate given (SYNCSAVE_SIGN_PFX_BASE64, SYNCSAVE_SIGN_PFX_PASSWORD): the installer stays unsigned.'
    exit 0
}
if (-not $hasPfx -or -not $hasPassword) {
    # Half a configuration is a mistake to show, not a reason to ship
    # unsigned in silence.
    Write-Host 'sign-installer: SYNCSAVE_SIGN_PFX_BASE64 and SYNCSAVE_SIGN_PFX_PASSWORD must be given together; nothing was signed.'
    exit 1
}

$installerPath = (Resolve-Path -LiteralPath $Installer).ProviderPath
$outputPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if ([string]::Equals($installerPath, $outputPath, [System.StringComparison]::OrdinalIgnoreCase)) {
    Write-Host 'sign-installer: -Output must differ from -Installer: the installer itself is never changed.'
    exit 1
}
$outputDir = Split-Path -Parent $outputPath
if ($outputDir -and -not (Test-Path -LiteralPath $outputDir -PathType Container)) {
    New-Item -ItemType Directory -Path $outputDir -Force | Out-Null
}

$tempPfx = Join-Path ([System.IO.Path]::GetTempPath()) ('syncsave-sign-' + [guid]::NewGuid().ToString('N') + '.pfx')
$certificate = $null
$signed = $false
try {
    [System.IO.File]::WriteAllBytes($tempPfx, [System.Convert]::FromBase64String($pfxBase64))
    $flags = [System.Security.Cryptography.X509Certificates.X509KeyStorageFlags]::DefaultKeySet
    $certificate = [System.Security.Cryptography.X509Certificates.X509Certificate2]::new($tempPfx, $pfxPassword, $flags)
    if (-not $certificate.HasPrivateKey) {
        throw 'the PFX holds no private key'
    }

    Copy-Item -LiteralPath $installerPath -Destination $outputPath -Force
    $result = Set-AuthenticodeSignature -LiteralPath $outputPath -Certificate $certificate -HashAlgorithm SHA256
    # A self-signed or otherwise untrusted certificate still signs: the
    # status then says the chain is not trusted (UnknownError, NotTrusted).
    $check = Get-AuthenticodeSignature -LiteralPath $outputPath
    if ($null -eq $check.SignerCertificate) {
        throw "the copy carries no signature (status $($result.Status))"
    }
    if ($check.SignerCertificate.Thumbprint -ne $certificate.Thumbprint) {
        throw 'the copy is signed by another certificate'
    }
    $signed = $true
    Write-Host "sign-installer: signed copy written to $outputPath (signer $($check.SignerCertificate.Subject), thumbprint $($check.SignerCertificate.Thumbprint), status $($check.Status))."
}
finally {
    if ($null -ne $certificate) {
        $certificate.Dispose()
    }
    Remove-Item -LiteralPath $tempPfx -Force -ErrorAction SilentlyContinue
    if (-not $signed) {
        Remove-Item -LiteralPath $outputPath -Force -ErrorAction SilentlyContinue
    }
    $pfxPassword = $null
    $pfxBase64 = $null
}
exit 0
