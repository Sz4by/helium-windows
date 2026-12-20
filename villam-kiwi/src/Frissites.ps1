# VANTA PC frissito - legujabb stabil bongeszomotor-kiadas GitHubrol,
# profil megorzesevel, VANTA nevvel (exe atnevezes + nyelvi pak csere)
$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$BrowserDir = Join-Path $Root 'Browser'

function Patch-Pak($path) {
    # Chromium pak v5: user-visible "Helium" strings -> "VANTA".
    # helium:// URLs and upstream authors/copyright attribution stay.
    $newName = 'VANTA'
    $data = [IO.File]::ReadAllBytes($path)
    $rc = [BitConverter]::ToUInt16($data, 8)
    $ac = [BitConverter]::ToUInt16($data, 10)
    $ids = New-Object 'System.Collections.Generic.List[int]'
    $offs = New-Object 'System.Collections.Generic.List[int]'
    for ($i = 0; $i -le $rc; $i++) {
        $ids.Add([BitConverter]::ToUInt16($data, 12 + 6 * $i))
        $offs.Add([BitConverter]::ToUInt32($data, 14 + 6 * $i))
    }
    $aliasStart = 12 + 6 * ($rc + 1)
    $resources = New-Object 'System.Collections.Generic.List[byte[]]'
    $utf8 = [Text.Encoding]::UTF8
    for ($i = 0; $i -lt $rc; $i++) {
        $len = $offs[$i + 1] - $offs[$i]
        $raw = New-Object byte[] $len
        [Array]::Copy($data, $offs[$i], $raw, 0, $len)
        $text = $utf8.GetString($raw)
        if ($text.Contains('Helium') -and -not $text.Contains('Helium Authors') -and
            -not $text.Contains('Helium szerz')) {
            $text = $text.Replace('Heliumot', 'VANT' + [char]0xC1 + 't')
            $text = $text.Replace('Helium', $newName)
            $raw = $utf8.GetBytes($text)
        }
        $resources.Add($raw)
    }
    $headerSize = 12 + 6 * ($rc + 1) + 4 * $ac
    $ms = New-Object IO.MemoryStream
    $bw = New-Object IO.BinaryWriter($ms)
    $bw.Write([uint32]5)
    $bw.Write($data[4]); $bw.Write([byte]0); $bw.Write([byte]0); $bw.Write([byte]0)
    $bw.Write([uint16]$rc); $bw.Write([uint16]$ac)
    $offset = $headerSize
    for ($i = 0; $i -lt $rc; $i++) {
        $bw.Write([uint16]$ids[$i]); $bw.Write([uint32]$offset)
        $offset += $resources[$i].Length
    }
    $bw.Write([uint16]0); $bw.Write([uint32]$offset)
    $bw.Write($data, $aliasStart, 4 * $ac)
    foreach ($raw in $resources) { $bw.Write($raw) }
    $bw.Flush()
    [IO.File]::WriteAllBytes($path, $ms.ToArray())
    $bw.Dispose(); $ms.Dispose()
}

function Patch-VillamBytes([byte[]]$bytes, [bool]$binary) {
    # villam:// scheme patch, same-length replacements only (chrome/helium/
    # villam are all 6 chars), mirror of src/villam_scheme.py. NOTE: this
    # invalidates chrome.dll's Authenticode signature (user-accepted).
    $enc = [Text.Encoding]::GetEncoding(28591)
    $s = $enc.GetString($bytes)
    $z = [string][char]0
    if ($binary) {
        $before = $s
        $s = [regex]::Replace($s, "(isolated-app$z+)chrome($z+)chrome-search$z",
            { param($m) $m.Groups[1].Value + 'villam' + $m.Groups[2].Value + 'villam-search' + [char]0 })
        $s = [regex]::Replace($s, "(view-source$z)chrome($z+version$z)",
            { param($m) $m.Groups[1].Value + 'villam' + $m.Groups[2].Value })
        $s = [regex]::Replace($s, "$z" + "chrome($z+)devtools$z",
            { param($m) [char]0 + 'villam' + $m.Groups[1].Value + 'devtools' + [char]0 })
        $s = [regex]::Replace($s, "($z" + "app$z)chrome($z+)",
            { param($m) $m.Groups[1].Value + 'villam' + $m.Groups[2].Value })
        if ($s -eq $before) { throw 'villam patch: scheme table not found, aborting update patch' }
        $s = $s.Replace($z + 'chrome-untrusted' + $z, $z + 'villam-untrusted' + $z)
        $s = $s.Replace($z + 'helium' + $z, $z + 'chrome' + $z)
    }
    # Web store links: Helium's fake .qjz9zk host is blocked; point
    # back at the real store, same length (path slashes pad it).
    $s = $s.Replace('https://chromewebstore.9oo91e.qjz9zk/', 'http://chromewebstore.google.com/%2e/')
    $s = $s.Replace('https://aa@chromewebstore.google.com/', 'http://chromewebstore.google.com/%2e/')
    $s = $s.Replace('chrome.9oo91e.qjz9zk/webstore', 'chrome.google.com////webstore')
    $s = $s.Replace('chrome-untrusted://', 'villam-untrusted://')
    $s = $s.Replace('chrome-search://', 'villam-search://')
    $s = $s.Replace('chrome://', 'villam://')
    $s = $s.Replace('helium://', 'villam://')
    foreach ($pair in @(@('chrome-untrusted://','villam-untrusted://'),
                        @('chrome-search://','villam-search://'),
                        @('chrome://','villam://'), @('helium://','villam://'))) {
        $a = ($pair[0].ToCharArray() | ForEach-Object { "$_" + [char]0 }) -join ''
        $b = ($pair[1].ToCharArray() | ForEach-Object { "$_" + [char]0 }) -join ''
        $s = $s.Replace($a, $b)
    }
    $out = $enc.GetBytes($s)
    if ($out.Length -ne $bytes.Length) { throw 'villam patch: length changed, aborting' }
    return $out
}

function Patch-VillamPak($path) {
    # Pak v5: patch plain resources and gzip-compressed WebUI JS/CSS.
    $data = [IO.File]::ReadAllBytes($path)
    $rc = [BitConverter]::ToUInt16($data, 8)
    $ac = [BitConverter]::ToUInt16($data, 10)
    $ids = New-Object 'System.Collections.Generic.List[int]'
    $offs = New-Object 'System.Collections.Generic.List[int]'
    for ($i = 0; $i -le $rc; $i++) {
        $ids.Add([BitConverter]::ToUInt16($data, 12 + 6 * $i))
        $offs.Add([BitConverter]::ToUInt32($data, 14 + 6 * $i))
    }
    $aliasStart = 12 + 6 * ($rc + 1)
    $resources = New-Object 'System.Collections.Generic.List[byte[]]'
    for ($i = 0; $i -lt $rc; $i++) {
        $len = $offs[$i + 1] - $offs[$i]
        $raw = New-Object byte[] $len
        [Array]::Copy($data, $offs[$i], $raw, 0, $len)
        if ($len -gt 3 -and $raw[0] -eq 0x1f -and $raw[1] -eq 0x8b) {
            try {
                $inMs = New-Object IO.MemoryStream(, $raw)
                $gz = New-Object IO.Compression.GZipStream($inMs, [IO.Compression.CompressionMode]::Decompress)
                $outMs = New-Object IO.MemoryStream
                $gz.CopyTo($outMs); $gz.Dispose(); $inMs.Dispose()
                $dec = $outMs.ToArray(); $outMs.Dispose()
                $patched = Patch-VillamBytes $dec $false
                if ([Convert]::ToBase64String($patched) -ne [Convert]::ToBase64String($dec)) {
                    $cMs = New-Object IO.MemoryStream
                    $cgz = New-Object IO.Compression.GZipStream($cMs, [IO.Compression.CompressionMode]::Compress)
                    $cgz.Write($patched, 0, $patched.Length); $cgz.Dispose()
                    $raw = $cMs.ToArray(); $cMs.Dispose()
                }
            } catch { }
        } else {
            $raw = Patch-VillamBytes $raw $false
        }
        $resources.Add($raw)
    }
    $headerSize = 12 + 6 * ($rc + 1) + 4 * $ac
    $ms = New-Object IO.MemoryStream
    $bw = New-Object IO.BinaryWriter($ms)
    $bw.Write([uint32]5)
    $bw.Write($data[4]); $bw.Write([byte]0); $bw.Write([byte]0); $bw.Write([byte]0)
    $bw.Write([uint16]$rc); $bw.Write([uint16]$ac)
    $offset = $headerSize
    for ($i = 0; $i -lt $rc; $i++) {
        $bw.Write([uint16]$ids[$i]); $bw.Write([uint32]$offset)
        $offset += $resources[$i].Length
    }
    $bw.Write([uint16]0); $bw.Write([uint32]$offset)
    $bw.Write($data, $aliasStart, 4 * $ac)
    foreach ($raw in $resources) { $bw.Write($raw) }
    $bw.Flush()
    [IO.File]::WriteAllBytes($path, $ms.ToArray())
    $bw.Dispose(); $ms.Dispose()
}

function Patch-VillamScheme($browserDir) {
    $dll = Join-Path $browserDir 'chrome.dll'
    [IO.File]::WriteAllBytes($dll, (Patch-VillamBytes ([IO.File]::ReadAllBytes($dll)) $true))
    foreach ($name in @('resources.pak', 'chrome_100_percent.pak', 'chrome_200_percent.pak')) {
        $p = Join-Path $browserDir $name
        if (Test-Path $p) { Patch-VillamPak $p }
    }
    Get-ChildItem (Join-Path $browserDir 'locales') -Filter '*.pak' |
        ForEach-Object { Patch-VillamPak $_.FullName }
}

Write-Host 'Legujabb stabil kiadas keresese...'
$releases = Invoke-RestMethod -Uri 'https://api.github.com/repos/imputnet/helium-windows/releases?per_page=10' -Headers @{ 'User-Agent' = 'VANTA-PC' }
$candidates = $releases | Where-Object { -not $_.prerelease } | Sort-Object { [version]$_.tag_name } -Descending
if (-not $candidates) { throw 'Nem talaltam stabil kiadast.' }
$rel = $candidates[0]
$asset = $rel.assets | Where-Object { $_.name -match '^helium_[\d\.]+_x64-windows\.zip$' } | Select-Object -First 1
if (-not $asset) { throw "Nincs Windows x64 portable zip a $($rel.tag_name) kiadasban." }
$current = ''
$verFile = Join-Path $Root 'VERZIO.txt'
if (Test-Path $verFile) { $current = (Get-Content $verFile -Raw) }
Write-Host "Elerheto: VANTA $($rel.tag_name)  ($($asset.name))"
if ($current -match [regex]::Escape($rel.tag_name)) { Write-Host 'Mar a legujabb van fent.'; exit 0 }
$tmp = Join-Path $env:TEMP ('vanta-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null
$zip = Join-Path $tmp $asset.name
Write-Host 'Letoltes...'
Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $zip -Headers @{ 'User-Agent' = 'VANTA-PC' }
if ($asset.digest -match '^sha256:([0-9a-f]+)$') {
    $hash = (Get-FileHash -Path $zip -Algorithm SHA256).Hash.ToLower()
    if ($hash -ne $Matches[1]) { throw "SHA256 elteres! Vart: $($Matches[1]) Kapott: $hash" }
    Write-Host 'SHA256 rendben.'
}
Write-Host 'Kicsomagolas...'
Expand-Archive -Path $zip -DestinationPath (Join-Path $tmp 'uj') -Force
$inner = Get-ChildItem (Join-Path $tmp 'uj') -Directory | Select-Object -First 1
if (-not $inner -or -not (Test-Path (Join-Path $inner.FullName 'chrome.exe'))) { throw 'A csomagban nincs chrome.exe, leallok.' }
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$backup = Join-Path $Root "Browser-regi-$stamp"
if (Test-Path $BrowserDir) { Move-Item $BrowserDir $backup }
Move-Item $inner.FullName $BrowserDir
# Nyelvek szurese hu/en-re, mint az eredeti csomagban
Get-ChildItem (Join-Path $BrowserDir 'locales') -File -ErrorAction SilentlyContinue |
    Where-Object { $_.Name -notmatch '^(hu|en-)' } | Remove-Item -Force
# VANTA nev: exe atnevezes + nyelvi feliratok csereje
Rename-Item (Join-Path $BrowserDir 'chrome.exe') 'VantaBrowser.exe'
if (Test-Path (Join-Path $BrowserDir 'chrome.exe.sig')) {
    Rename-Item (Join-Path $BrowserDir 'chrome.exe.sig') 'VantaBrowser.exe.sig'
}
if (Test-Path (Join-Path $BrowserDir 'helium_update_helper.exe')) {
    Rename-Item (Join-Path $BrowserDir 'helium_update_helper.exe') 'VantaUpdateHelper.exe'
}
Get-ChildItem (Join-Path $BrowserDir 'locales') -Filter '*.pak' | ForEach-Object { Patch-Pak $_.FullName }
try {
    Patch-VillamScheme $BrowserDir
} catch {
    Write-Host "HIBA a villam:// patch alkalmazasakor: $_"
    Write-Host 'Visszaallitom a regi Browser mappat.'
    $failed = Join-Path $Root "Browser-sikertelen-$stamp"
    Move-Item $BrowserDir $failed
    Move-Item $backup $BrowserDir
    throw "Frissites megszakadt, a regi bongeszo visszaallitva. Sikertelen csomag: $failed"
}
Set-Content -Path $verFile -Value "VANTA $($rel.tag_name) - frissitve: $stamp`nRegi Browser mentese: Browser-regi-$stamp (torolheto, ha minden jo)"
Remove-Item $tmp -Recurse -Force
Write-Host "Kesz: VANTA $($rel.tag_name). A Profile es Extensions mappa valtozatlan maradt."
Write-Host "A regi bongeszo mentese: $backup"
