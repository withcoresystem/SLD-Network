param(
  [string] $ServerUrl = "",
  [string] $Token = "",
  [string] $ConfigFile = "",
  [string] $Source = ".\sld-agent.exe",
  [string] $InstallDir = "$env:ProgramFiles\SLD-Agent",
  [string] $DataDir = "$env:ProgramData\SLD-Agent",
  [string] $CaCert = ""
)

$ErrorActionPreference = "Stop"
$serviceName = "sld-agent"
$exe = Join-Path $InstallDir "sld-agent.exe"
$config = Join-Path $DataDir "config.json"

function Resolve-FullPath([string] $Path) {
  return [System.IO.Path]::GetFullPath($Path)
}

if (-not (Test-Path -LiteralPath $Source)) {
  throw "Agent binary not found: $Source"
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
New-Item -ItemType Directory -Force -Path $DataDir | Out-Null

if ($ConfigFile) {
  if (-not (Test-Path -LiteralPath $ConfigFile)) {
    throw "Agent config not found: $ConfigFile"
  }
  $raw = [System.IO.File]::ReadAllText($ConfigFile)
  try {
    $cfg = $raw | ConvertFrom-Json
  } catch {
    throw "Agent config is not valid JSON: $ConfigFile"
  }
  if (-not $cfg.serverUrl -or -not $cfg.token) {
    throw "Agent config must contain serverUrl and token"
  }
  if ($cfg.workDir) {
    New-Item -ItemType Directory -Force -Path $cfg.workDir | Out-Null
  }
  if ((Resolve-FullPath $ConfigFile) -ne (Resolve-FullPath $config)) {
    Copy-Item -Force $ConfigFile $config
  }
} else {
  if (-not $ServerUrl -or -not $Token) {
    throw "Provide -ConfigFile, or both -ServerUrl and -Token"
  }
  $workDir = Join-Path $DataDir "data"
  New-Item -ItemType Directory -Force -Path $workDir | Out-Null
  $body = [ordered]@{
    serverUrl = $ServerUrl.TrimEnd("/")
    token = $Token
    workDir = $workDir
    pollSeconds = 2
    insecureSkipVerify = $false
  }
  $json = $body | ConvertTo-Json
  [System.IO.File]::WriteAllText($config, $json, (New-Object System.Text.UTF8Encoding($false)))
}

if ($CaCert) {
  if (-not (Test-Path -LiteralPath $CaCert)) {
    throw "CA certificate not found: $CaCert"
  }
  Import-Certificate -FilePath $CaCert -CertStoreLocation "Cert:\LocalMachine\Root" | Out-Null
  Write-Host "Imported CA certificate: $CaCert"
}

# The config contains the agent token. Restrict it to SYSTEM and Administrators.
& icacls.exe $config /inheritance:r | Out-Null
& icacls.exe $config /grant:r "*S-1-5-18:(F)" "*S-1-5-32-544:(F)" | Out-Null

$existing = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
if ($existing) {
  Stop-Service -Name $serviceName -Force -ErrorAction SilentlyContinue
  sc.exe delete $serviceName | Out-Null
  Start-Sleep -Seconds 1
}

if ((Resolve-FullPath $Source) -ne (Resolve-FullPath $exe)) {
  Copy-Item -Force $Source $exe
}
$binPath = '"' + $exe + '" -config "' + $config + '"'
New-Service -Name $serviceName -BinaryPathName $binPath -StartupType Automatic -DisplayName "SLD-Network Print Agent" | Out-Null
sc.exe description $serviceName "SLD-Network Print Agent - Simple Label Designer - Network Edition" | Out-Null
sc.exe failure $serviceName reset= 86400 actions= restart/5000/restart/10000/restart/30000 | Out-Null
Start-Service -Name $serviceName
Write-Host "Installed and started $serviceName"
Write-Host "Config: $config"
