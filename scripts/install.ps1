# Release template. Only the script attached to a release has a trust anchor.
& {
    $ErrorActionPreference = 'Stop'
    $tag = '@TAG@'
    $cert = '@CERT@'
    if ($tag -notmatch '^v\d+\.\d+\.\d+$') { throw 'Download install.ps1 from an official Maki release.' }
    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($cpu) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw 'Unsupported CPU.' }
    }
    $bin = Join-Path $env:LOCALAPPDATA 'Programs\Maki'
    $target = Join-Path $bin 'maki.exe'
    if (Test-Path -LiteralPath $target) { throw "Already installed. Use $target update." }
    $tmp = Join-Path $bin ('.install-' + [guid]::NewGuid())
    $null = New-Item -ItemType Directory -Path $tmp -Force
    $base = "https://github.com/necsus/maki/releases/download/$tag"
    $archive = "maki_$($tag.Substring(1))_windows_$arch.zip"
    Write-Host "Installing Maki $tag (windows/$arch)..."
    try {
        $pin = [Security.Cryptography.X509Certificates.X509Certificate2]::new([Convert]::FromBase64String($cert))
        $rsa = [Security.Cryptography.X509Certificates.RSACertificateExtensions]::GetRSAPublicKey($pin)
        $manifest = Join-Path $tmp 'checksums.txt'
        $signature = Join-Path $tmp 'checksums.txt.sig'
        Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile $manifest -TimeoutSec 30
        Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt.sig" -OutFile $signature -TimeoutSec 30
        if ($rsa.KeySize -lt 2048 -or !$rsa.VerifyData([IO.File]::ReadAllBytes($manifest),
            [IO.File]::ReadAllBytes($signature), [Security.Cryptography.HashAlgorithmName]::SHA256,
            [Security.Cryptography.RSASignaturePadding]::Pkcs1)) { throw 'Invalid manifest signature.' }
        $pattern = '^([a-f0-9]{64})  ' + [regex]::Escape($archive) + '$'
        $entries = @(Select-String -LiteralPath $manifest -Pattern $pattern -CaseSensitive)
        if ($entries.Count -ne 1) { throw 'Missing or ambiguous checksum.' }
        $expected = $entries[0].Matches[0].Groups[1].Value
        $zip = Join-Path $tmp $archive
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$archive" -OutFile $zip -TimeoutSec 180
        if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $expected) { throw 'Invalid archive checksum.' }
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $file = [IO.Compression.ZipFile]::OpenRead($zip)
        $exe = Join-Path $tmp 'maki.exe'
        try {
            if ($file.Entries.Count -ne 1 -or $file.Entries[0].FullName -cne 'maki.exe') { throw 'Unexpected ZIP contents.' }
            [IO.Compression.ZipFileExtensions]::ExtractToFile($file.Entries[0], $exe)
        } finally { $file.Dispose() }
        $info = & $exe --version
        if ($LASTEXITCODE -ne 0 -or $info -notlike "Maki $tag * windows/$arch") { throw 'Unexpected binary version or platform.' }
        [IO.File]::Move($exe, $target)
        $path = [Environment]::GetEnvironmentVariable('Path', 'User')
        $directories = ($path -split ';') -replace '[\\/]+$'
        if ($directories -notcontains $bin) {
            [Environment]::SetEnvironmentVariable('Path', ("$bin;$path").TrimEnd(';'), 'User')
        }
        # Maki config files
        $config = Join-Path $env:USERPROFILE '.maki'
        if (-not (Test-Path -LiteralPath $config)) {
            $null = New-Item -ItemType Directory -Path $config -Force
        }
        $agents = Join-Path $config 'AGENTS.md'
        if (-not (Test-Path -LiteralPath $agents)) {
            $null = New-Item -ItemType File -Path $agents
        }
        $settings = Join-Path $config 'settings.json'
        if (-not (Test-Path -LiteralPath $settings)) {
            [IO.File]::WriteAllText($settings, "{}$([Environment]::NewLine)", [Text.UTF8Encoding]::new($false))
        }
        # /Maki config files
        Write-Host "Installed $target. Open a new terminal and run maki."
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force
    }
}
