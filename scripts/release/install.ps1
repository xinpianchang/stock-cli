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

$skillTargets = @(
  (Join-Path $HOME ".claude\skills\xpc-stock"),
  (Join-Path $HOME ".agents\skills\xpc-stock")
)
foreach ($t in $skillTargets) {
  New-Item -ItemType Directory -Force -Path (Split-Path $t) | Out-Null
  if (Test-Path $t) { Remove-Item -Recurse -Force $t }
  Copy-Item -Recurse -Force (Join-Path $PSScriptRoot "skills\xpc-stock") $t
}

$exe = Join-Path $dest "xpc-stock.exe"
Write-Host ("已安装：" + (& $exe --version))
Write-Host "如需全局直接运行 xpc-stock，请将 $dest 加入用户环境变量 PATH。"
Write-Host "下一步：运行  xpc-stock auth login --begin  ，按提示在浏览器里授权。"
