$ErrorActionPreference = 'Stop'
$projectRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$destination = Join-Path $projectRoot 'artifacts\Cuesor-portable'
$source = Join-Path $projectRoot 'artifacts\bin\release\windows-amd64\Cuesor.exe'
if (!(Test-Path -LiteralPath $source)) { throw "Missing $source; run 'go tool mygo build -skip-installer' first." }
New-Item -ItemType Directory -Path $destination -Force | Out-Null
Copy-Item -LiteralPath $source -Destination (Join-Path $destination 'Cuesor.exe') -Force
@'
Cuesor

双击 Cuesor.exe 打开设置。程序是单个可执行文件，后台组件由同一程序在后台启动。
托盘菜单可打开设置、暂停/恢复、退出。关闭设置窗口会继续驻留托盘，双击托盘图标可重新打开。
右键托盘的“退出 Cuesor”会正常结束并恢复终端光标颜色；也可运行 Cuesor.exe --quit 让正在运行的实例退出。
打开 Windows Terminal 后会自动接入，无需修改 shell 配置。
管理员终端需要在设置中以管理员身份重新启动，或开启“默认以管理员身份启动”并确认 Windows 授权提示。
颜色、启用状态、外观与窗口尺寸自动保存到 %LOCALAPPDATA%\Cuesor\，可用环境变量 CUESOR_DATA_DIR 指定其他目录。
六组配色按钮分别保存中英文颜色；选择后用“自定义颜色…”打开取色面板，可直接输入十六进制颜色。
登录启动默认关闭，可在设置中开启；默认以管理员身份启动默认关闭。
'@ | Set-Content -LiteralPath (Join-Path $destination '使用说明.txt') -Encoding utf8
Get-ChildItem -LiteralPath $destination | Select-Object Name, Length
