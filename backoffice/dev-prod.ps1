$cloudflared = 'D:\Programfile\cloudflared\cloudflared.exe'
$site = 'https://gallery.siggumaseven.men'

if (-not (Test-Path -LiteralPath $cloudflared)) { throw "cloudflared not found at $cloudflared" }
& $cloudflared access login --quiet $site
if ($LASTEXITCODE -ne 0) { throw 'Cloudflare Access login failed' }

$token = (& $cloudflared access token $site | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $token -notmatch '^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$') { throw 'Could not read Cloudflare Access token' }

$env:CF_ACCESS_TOKEN = $token
try { npm run dev -- --host 127.0.0.1 --port 5174 --strictPort }
finally { Remove-Item Env:CF_ACCESS_TOKEN -ErrorAction SilentlyContinue }
