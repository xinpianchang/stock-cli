# 新片场素材 CLI（xpc-stock）安装：Windows PowerShell
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$src = Join-Path $PSScriptRoot "bin\xpc-stock-windows-amd64.exe"
if (-not (Test-Path $src)) {
  Write-Error "未找到 Windows 安装文件：$src"
  exit 1
}

$dest = Join-Path $env:LOCALAPPDATA "Programs\xpc-stock\bin"
New-Item -ItemType Directory -Force -Path $dest | Out-Null
Copy-Item -Force $src (Join-Path $dest "xpc-stock.exe")

$claudeRoot = if ($env:CLAUDE_CONFIG_DIR) { $env:CLAUDE_CONFIG_DIR } else { Join-Path $HOME ".claude" }
$skillTargets = @(
  (Join-Path $claudeRoot "skills\xpc-stock"),
  (Join-Path $HOME ".agents\skills\xpc-stock")
)
foreach ($t in $skillTargets) {
  New-Item -ItemType Directory -Force -Path (Split-Path $t) | Out-Null
  if (Test-Path $t) { Remove-Item -Recurse -Force $t }
  Copy-Item -Recurse -Force (Join-Path $PSScriptRoot "skills\xpc-stock") $t
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
$pathItems = if ($userPath) { $userPath -split ';' | Where-Object { $_ -ne '' } } else { @() }
$destNorm = $dest.TrimEnd('\')
$hasDest = $false
foreach ($p in $pathItems) {
  if ($p.TrimEnd('\').Equals($destNorm, [System.StringComparison]::OrdinalIgnoreCase)) {
    $hasDest = $true
    break
  }
}
if (-not $hasDest) {
  $newUserPath = if ($userPath) { "$userPath;$dest" } else { $dest }
  [Environment]::SetEnvironmentVariable("Path", $newUserPath, "User")
  $sessionHasDest = $false
  foreach ($p in ($env:Path -split ';')) {
    if ($p -and $p.TrimEnd('\').Equals($destNorm, [System.StringComparison]::OrdinalIgnoreCase)) {
      $sessionHasDest = $true
      break
    }
  }
  if (-not $sessionHasDest) {
    $env:Path = if ($env:Path) { "$env:Path;$dest" } else { $dest }
  }
}

$exe = Join-Path $dest "xpc-stock.exe"
Write-Host ("已安装：" + (& $exe --version))
Write-Host ("Skill：" + $skillTargets[0] + "（Claude Code）、" + $skillTargets[1] + "（Codex）")
if (-not $hasDest) {
  Write-Host "已将 $dest 自动加入用户环境变量 PATH（新开终端生效）。"
}
Write-Host "下一步：运行  xpc-stock auth login --begin  ，按提示在浏览器里授权。"
