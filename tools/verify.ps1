#Requires -Version 7.0
param(
    [Parameter(Mandatory)][ValidateSet('Launch','Doctor','Drive','Snapshot','Cleanup')][string]$Action,
    [Parameter(Mandatory)][ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$')][string]$RunId,
    [string]$Executable = (Join-Path $PSScriptRoot '..\artifacts\bin\release\windows-amd64\Cuesor.exe'),
    [ValidateSet('Appearance','Colors','Pause','Tray','Window','Background')][string]$Feature = 'Appearance'
)
$ErrorActionPreference = 'Stop'
if (!$IsWindows) { throw 'This driver needs an interactive Windows desktop and PowerShell 7.' }
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
Add-Type @'
using System;
using System.Text;
using System.Collections.Generic;
using System.Runtime.InteropServices;
public static class CuesorVerify {
    public delegate bool Callback(IntPtr window, IntPtr data);
    [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)]
    public struct Entry {
        public uint Size, Usage, Pid; public UIntPtr Heap; public uint Module, Threads, Parent;
        public int Priority; public uint Flags;
        [MarshalAs(UnmanagedType.ByValTStr,SizeConst=260)] public string Name;
    }
    public class ProcessEntry { public uint Pid, Parent; public string Name; }
    [DllImport("kernel32.dll")] static extern IntPtr CreateToolhelp32Snapshot(uint flags,uint pid);
    [DllImport("kernel32.dll",CharSet=CharSet.Unicode)] static extern bool Process32FirstW(IntPtr h,ref Entry e);
    [DllImport("kernel32.dll",CharSet=CharSet.Unicode)] static extern bool Process32NextW(IntPtr h,ref Entry e);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
    public static ProcessEntry[] Processes() {
        var h=CreateToolhelp32Snapshot(2,0);
        if(h==new IntPtr(-1)) throw new InvalidOperationException("Cannot enumerate processes.");
        try {
            var e=new Entry(); e.Size=(uint)Marshal.SizeOf(e);
            var entries=new List<ProcessEntry>();
            if(!Process32FirstW(h,ref e)) throw new InvalidOperationException("Cannot read process snapshot.");
            do { entries.Add(new ProcessEntry { Pid=e.Pid,Parent=e.Parent,Name=e.Name }); }
            while(Process32NextW(h,ref e));
            return entries.ToArray();
        } finally { CloseHandle(h); }
    }
    [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)]
    struct StartupInfo {
        public int cb; public string lpReserved, lpDesktop, lpTitle;
        public int dwX, dwY, dwXSize, dwYSize, dwXCountChars, dwYCountChars, dwFillAttribute, dwFlags;
        public short wShowWindow, cbReserved2;
        public IntPtr lpReserved2, hStdInput, hStdOutput, hStdError;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct ProcessInfo { public IntPtr hProcess, hThread; public uint dwProcessId, dwThreadId; }
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)]
    static extern bool CreateProcessW(string app, StringBuilder cmd, IntPtr pa, IntPtr ta, bool inherit, uint flags, IntPtr env, string cwd, ref StartupInfo si, out ProcessInfo pi);
    [DllImport("kernel32.dll", SetLastError=true)] static extern uint WaitForSingleObject(IntPtr h, uint ms);
    [DllImport("kernel32.dll", SetLastError=true)] static extern bool GetExitCodeProcess(IntPtr h, out uint code);
    static IntPtr EnvironmentBlock(string dataDir) {
        var vars = new SortedDictionary<string,string>(StringComparer.OrdinalIgnoreCase);
        foreach (System.Collections.DictionaryEntry e in Environment.GetEnvironmentVariables()) vars[(string)e.Key] = (string)e.Value;
        vars["CUESOR_DATA_DIR"] = dataDir;
        var sb = new StringBuilder();
        foreach (var kv in vars) sb.Append(kv.Key).Append('=').Append(kv.Value).Append('\0');
        sb.Append('\0');
        return Marshal.StringToHGlobalUni(sb.ToString());
    }
    static int Start(string exe, string args, string dataDir, out IntPtr process) {
        var si = new StartupInfo(); si.cb = Marshal.SizeOf<StartupInfo>();
        var cmd = new StringBuilder("\"" + exe + "\"" + (args.Length > 0 ? " " + args : ""));
        IntPtr env = EnvironmentBlock(dataDir);
        ProcessInfo pi;
        try {
            // No handle inheritance: the GUI and its workers must not keep a
            // caller's stdout pipe open.
            if (!CreateProcessW(exe, cmd, IntPtr.Zero, IntPtr.Zero, false, 0x00000400, env, null, ref si, out pi))
                throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
        } finally { Marshal.FreeHGlobal(env); }
        CloseHandle(pi.hThread);
        process = pi.hProcess;
        return (int)pi.dwProcessId;
    }
    public static int Launch(string exe, string args, string dataDir) {
        IntPtr process;
        int pid = Start(exe, args, dataDir, out process);
        CloseHandle(process);
        return pid;
    }
    public static int RunAndWait(string exe, string args, string dataDir, uint timeoutMs) {
        IntPtr process;
        Start(exe, args, dataDir, out process);
        try {
            if (WaitForSingleObject(process, timeoutMs) != 0) throw new TimeoutException("Process did not exit in time.");
            uint code;
            if (!GetExitCodeProcess(process, out code)) throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
            return (int)code;
        } finally { CloseHandle(process); }
    }
    [StructLayout(LayoutKind.Sequential)] public struct Rect { public int Left, Top, Right, Bottom; }
    [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr window, out Rect rect);
    [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
    [DllImport("user32.dll")] public static extern bool PostMessageW(IntPtr h,uint msg,UIntPtr w,IntPtr l);
    [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr h);
    [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h,IntPtr after,int x,int y,int cx,int cy,uint flags);
    [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h,int cmd);
}
'@
$repo = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$runDir = Join-Path $repo "artifacts\verify\$RunId"
$dataDir = Join-Path $runDir 'data'
$evidence = Join-Path $runDir 'evidence'
$statePath = Join-Path $runDir 'state.json'
$state = $null

function Write-Json($Value,[string]$Path) {
    $Value | ConvertTo-Json -Depth 15 | Set-Content -LiteralPath $Path -Encoding utf8NoBOM
}
function Read-Json([string]$Path) {
    $stream = [IO.FileStream]::new($Path,[IO.FileMode]::Open,[IO.FileAccess]::Read,([IO.FileShare]::ReadWrite -bor [IO.FileShare]::Delete))
    $reader = [IO.StreamReader]::new($stream)
    try { $reader.ReadToEnd() | ConvertFrom-Json } finally { $reader.Dispose() }
}
function Read-ActiveColors([string]$Path) {
    $settings = Read-Json $Path
    $settings.color_schemes[$settings.active_scheme]
}
function Record([string]$Event,$Detail) {
    [ordered]@{time_utc=[DateTime]::UtcNow.ToString('o'); event=$Event; detail=$Detail} |
        ConvertTo-Json -Depth 12 -Compress | Add-Content -LiteralPath (Join-Path $evidence 'actions.jsonl') -Encoding utf8NoBOM
}
function Wait-For([scriptblock]$Condition,[string]$Failure) {
    $deadline = [DateTime]::UtcNow.AddSeconds(20)
    while (!(& $Condition)) {
        if ([DateTime]::UtcNow -ge $deadline) { throw $Failure }
        Start-Sleep -Milliseconds 100
    }
}
function Identity($Process,[string]$LaunchedPath) {
    $current = Get-Process -Id $Process.Id -ErrorAction Stop
    $path = $current.Path
    if (!$path) { $path = $LaunchedPath }
    if (!$path) { throw "Cannot identify the executable for PID $($Process.Id)." }
    [pscustomobject]@{pid=$current.Id; start_ticks=$current.StartTime.ToUniversalTime().Ticks; path=$path}
}
function Get-Owned($Owner) {
    if (!$Owner) { return $null }
    $process = Get-Process -Id $Owner.pid -ErrorAction SilentlyContinue
    if (!$process) { return $null }
    if ($process.StartTime.ToUniversalTime().Ticks -ne $Owner.start_ticks -or $process.Path -ne $Owner.path) {
        throw "PID $($Owner.pid) no longer matches this run's recorded process."
    }
    $process
}
function Save-State { Write-Json $state $statePath }
function Remember-Children {
    $entries = [CuesorVerify]::Processes()
    $parents = @([uint32]$state.gui.pid)
    for ($depth=0; $depth -lt 6 -and $parents.Count; $depth++) {
        $children = @($entries | Where-Object { $_.Parent -in $parents -and $_.Name -ieq 'Cuesor.exe' })
        $parents = @($children | ForEach-Object Pid)
        foreach ($entry in $children) {
            $process = Get-Process -Id $entry.Pid -ErrorAction SilentlyContinue
            if ($process -and $process.Path -eq $state.executable) {
                $owner = Identity $process
                if (!@($state.children | Where-Object { $_.pid -eq $owner.pid -and $_.start_ticks -eq $owner.start_ticks }).Count) {
                    $state.children = @($state.children) + @($owner)
                }
            }
        }
    }
    $runtimePath = Join-Path $dataDir 'runtime.json'
    if (Test-Path -LiteralPath $runtimePath) {
        try {
            $runtime = Read-Json $runtimePath
            if ($runtime.controller_pid -eq $state.gui.pid) {
                foreach ($workerId in @($runtime.worker_pids)) {
                    $worker = Get-Process -Id $workerId -ErrorAction SilentlyContinue
                    if ($worker -and $worker.Path -eq $state.executable) {
                        $owner = Identity $worker
                        if (!@($state.children | Where-Object { $_.pid -eq $owner.pid -and $_.start_ticks -eq $owner.start_ticks }).Count) {
                            $state.children = @($state.children) + @($owner)
                        }
                    }
                }
            }
        } catch {}
    }
    Save-State
}
function Get-Gui {
    $process = Get-Owned $state.gui
    if (!$process) { throw 'The owned GUI is no longer running; inspect evidence and start a fresh run.' }
    $process.Refresh()
    $process
}
function Get-Root {
    $gui = Get-Gui
    [System.Windows.Automation.AutomationElement]::FromHandle($gui.MainWindowHandle)
}
function Get-Named([string]$Name) {
    $root = Get-Root
    $condition = [System.Windows.Automation.PropertyCondition]::new([System.Windows.Automation.AutomationElement]::NameProperty,$Name)
    $found = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants,$condition)
    $list = [System.Collections.Generic.List[object]]::new()
    for ($i=0; $i -lt $found.Count; $i++) { $list.Add($found.Item($i)) }
    $list
}
function Get-Control([string]$Name) {
    $matches = @(Get-Named $Name)
    if (!$matches.Count) { return $null }
    $matches[0]
}
function Get-ControlByType([string]$Name,[string]$ControlType) {
    foreach ($candidate in @(Get-Named $Name)) {
        if ($candidate.Current.ControlType.ProgrammaticName -eq "ControlType.$ControlType") { return $candidate }
    }
    $null
}
function Supports($Element,$Pattern) {
    $probe = $null
    $Element.TryGetCurrentPattern($Pattern,[ref]$probe)
}
function Invoke-Control([string]$Name) {
    Record 'action' @{method='UIAutomation'; name=$Name}
    Wait-For {
        foreach ($candidate in @(Get-Named $Name)) {
            if (!$candidate.Current.IsEnabled) { continue }
            $pattern = $null
            if ($candidate.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern,[ref]$pattern)) { $script:invokeTarget = $candidate; $script:invokePattern = 'Invoke'; return $true }
            if ($candidate.TryGetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern,[ref]$pattern)) { $script:invokeTarget = $candidate; $script:invokePattern = 'Toggle'; return $true }
            if ($candidate.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern,[ref]$pattern)) { $script:invokeTarget = $candidate; $script:invokePattern = 'Select'; return $true }
        }
        return $false
    } "Control is missing or disabled: $Name"
    $target = $script:invokeTarget
    switch ($script:invokePattern) {
        'Invoke' { $target.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() }
        'Toggle' { $target.GetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern).Toggle() }
        'Select' { $target.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select() }
    }
    Start-Sleep -Milliseconds 120
}
function Toggle-Control([string]$Name) {
    Record 'action' @{method='UIAutomation Toggle'; name=$Name}
    $target = $null
    Wait-For {
        foreach ($candidate in @(Get-Named $Name)) {
            if ($candidate.Current.IsEnabled -and (Supports $candidate ([System.Windows.Automation.TogglePattern]::Pattern))) { $script:toggleTarget = $candidate; return $true }
        }
        return $false
    } "Toggle control is missing or disabled: $Name"
    $script:toggleTarget.GetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern).Toggle()
    Start-Sleep -Milliseconds 120
}
function Select-Radio([string]$Name) {
    Record 'action' @{method='UIAutomation Select'; name=$Name}
    $target = $null
    Wait-For {
        $candidate = Get-ControlByType $Name 'RadioButton'
        if ($candidate) { $script:radioTarget = $candidate; return $true }
        return $false
    } "Radio control is missing: $Name"
    $script:radioTarget.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select()
    Start-Sleep -Milliseconds 150
}
function Is-Selected([string]$Name) {
    $candidate = Get-ControlByType $Name 'RadioButton'
    if (!$candidate) { throw "Radio control is missing: $Name" }
    $pattern = $null
    if ($candidate.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern,[ref]$pattern)) { return $pattern.Current.IsSelected }
    if ($candidate.TryGetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern,[ref]$pattern)) { return $pattern.Current.ToggleState -eq [System.Windows.Automation.ToggleState]::On }
    throw "Control has no selected state: $Name"
}
function Assert-Selected([string]$Name) {
    if (!(Is-Selected $Name)) { throw "Control was not selected: $Name" }
}
function Wait-Text([string]$Text) {
    Wait-For { $found = Get-Named $Text; @($found | Where-Object { $_.Current.ControlType.ProgrammaticName -eq 'ControlType.Text' -and $_.Current.Name -like "*$Text*" }).Count -gt 0 } "Text is missing: $Text"
}
function Doctor {
    $gui = Get-Gui
    if ((Get-FileHash -LiteralPath $state.executable).Hash -ne $state.exe_sha256) { throw 'Executable bytes changed since Launch; clean up and launch the intended build again.' }
    if (!$gui.MainWindowHandle -or ![CuesorVerify]::IsWindowVisible($gui.MainWindowHandle)) { throw 'The owned settings window is hidden or unavailable.' }
    foreach ($name in @('启用光标颜色指示','自定义中文输入光标颜色','自定义英文输入光标颜色','配色6：暖砂')) {
        if (!(Get-Named $name)) { throw "Expected accessible control is missing: $name" }
    }
    if (!(Get-ControlByType '深色' 'RadioButton')) { throw 'Appearance segmented control is missing.' }
    $settings = Read-Json (Join-Path $dataDir 'settings.json')
    $runtime = Read-Json (Join-Path $dataDir 'runtime.json')
    if ($settings.color_schemes.Count -ne 6 -or $runtime.controller_pid -ne $gui.Id) { throw 'Settings/runtime do not identify a ready owned instance.' }
    $entries = [CuesorVerify]::Processes()
    foreach ($workerId in @($runtime.worker_pids)) {
        $worker = Get-Process -Id $workerId -ErrorAction SilentlyContinue
        if (!$worker -or $worker.Path -ne $state.executable) { throw "Reported worker $workerId is not live at the expected path." }
        if (!@($entries | Where-Object { $_.Pid -eq $workerId -and $_.Parent -eq $gui.Id }).Count) { throw "Reported worker $workerId is not a child of the GUI." }
    }
    if (@($runtime.worker_pids).Count -ne @($runtime.sessions).Count) { throw 'Runtime worker and session counts differ.' }
    if (@($entries | Where-Object { $_.Parent -eq $gui.Id -and $_.Name -ieq 'cuesor-engine.exe' }).Count) { throw 'Legacy cuesor-engine.exe is still running.' }
    Remember-Children
    [pscustomobject]@{ready=$true; gui_pid=$gui.Id; executable=$state.executable; exe_sha256=$state.exe_sha256; source_head=$state.source_head; data_directory=$dataDir; sessions=@($runtime.sessions).Count; errors=$runtime.errors; elevated_terminal_pids=$runtime.elevated_terminal_pids; cursor_colors_visually_verified=$false}
}
function Snapshot([string]$Label) {
    $gui = Get-Gui
    $prefix = [DateTime]::UtcNow.ToString('HHmmssfff') + '-' + $Label
    Start-Sleep -Milliseconds 350
    & (Join-Path $PSScriptRoot 'capture-window.ps1') -ProcessId $gui.Id -OutputPath (Join-Path $evidence "$prefix.png")
    $root = [System.Windows.Automation.AutomationElement]::FromHandle($gui.MainWindowHandle)
    $controls = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants,[System.Windows.Automation.Condition]::TrueCondition)
    $names = @(for ($i=0; $i -lt $controls.Count; $i++) {
        $control = $controls.Item($i)
        $current = $control.Current
        if ($current.Name) {
            $selected = $null; $checked = $null; $value = $null
            $p = $null
            if ($control.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern,[ref]$p)) { $selected = $p.Current.IsSelected }
            if ($control.TryGetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern,[ref]$p)) { $checked = $p.Current.ToggleState.ToString() }
            if ($control.TryGetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern,[ref]$p)) { $value = $p.Current.Value }
            @{name=$current.Name; type=$current.ControlType.ProgrammaticName; enabled=$current.IsEnabled; offscreen=$current.IsOffscreen; selected=$selected; toggle=$checked; value=$value}
        }
    })
    Write-Json $names (Join-Path $evidence "$prefix.uia.json")
    foreach ($file in @('settings.json','runtime.json','window-state.json')) {
        $path = Join-Path $dataDir $file
        if (Test-Path -LiteralPath $path) { Write-Json (Read-Json $path) (Join-Path $evidence "$prefix.$file") }
    }
    Remember-Children
    Record 'snapshot' @{prefix=$prefix; feature=$Feature}
}
function Start-Gui([switch]$Background) {
    $arguments = @(); if ($Background) { $arguments = @('--background') }
    Record 'action' @{method='launch'; executable=$state.executable; data_directory=$dataDir; arguments=$arguments}
    $pidValue = [CuesorVerify]::Launch($state.executable, ($arguments -join ' '), $dataDir)
    $gui = Get-Process -Id $pidValue
    $state.gui = Identity $gui $state.executable
    Save-State
    Wait-For { $gui.Refresh(); $gui.HasExited -or ($gui.MainWindowHandle -ne 0) -or $Background } 'Settings did not create a window.'
    if ($gui.HasExited) { throw "GUI exited early with code $($gui.ExitCode); a singleton may already be running." }
    Wait-For { (Test-Path -LiteralPath (Join-Path $dataDir 'runtime.json')) -and (Read-Json (Join-Path $dataDir 'runtime.json')).controller_pid -eq $gui.Id } 'Background controller did not publish owned runtime status.'
    if (!$Background) {
        Wait-For { $gui.Refresh(); $gui.MainWindowHandle -ne 0 } 'Settings window handle did not appear.'
        Wait-For { $null -ne (Get-Named '启用光标颜色指示') } 'Settings controls did not become usable.'
    }
    Remember-Children
}
function Stop-Gui {
    Remember-Children
    $gui = Get-Gui
    Record 'action' @{method='graceful quit through single-instance --quit'; gui_pid=$gui.Id}
    $code = [CuesorVerify]::RunAndWait($state.executable, '--quit', $dataDir, 10000)
    if ($code -ne 0) { throw "Second instance --quit exited with code $code." }
    if (!$gui.WaitForExit(15000)) { throw 'Owned GUI did not exit through --quit.' }
    foreach ($owner in @($state.children)) {
        $child = Get-Owned $owner
        if ($child -and !$child.WaitForExit(10000)) { throw "Owned child $($owner.pid) survived normal exit." }
    }
    Record 'exit' @{gui_pid=$gui.Id; children_stopped=$true}
}
function Cleanup {
    $forced = @()
    if ($state -and (Get-Owned $state.gui)) {
        Remember-Children
        try { Stop-Gui } catch { Record 'graceful_cleanup_error' $_.Exception.Message }
    }
    if ($state) {
        foreach ($owner in @($state.gui) + @($state.children)) {
            $process = Get-Owned $owner
            if ($process) {
                $process.Kill()
                if (!$process.WaitForExit(10000)) { throw "Owned PID $($owner.pid) could not be stopped." }
                $forced += $owner.pid
            }
        }
        $state.cleaned = $true
        Save-State
    }
    $archive = Join-Path $evidence 'final-data'
    if (Test-Path -LiteralPath $dataDir) {
        New-Item -ItemType Directory -Path $archive -Force | Out-Null
        Get-ChildItem -LiteralPath $dataDir -File | Copy-Item -Destination $archive -Force
        $resolved = (Resolve-Path -LiteralPath $dataDir).Path
        if ($resolved -ne (Join-Path $runDir 'data') -or !(Test-Path -LiteralPath $statePath)) { throw 'Unexpected cleanup target.' }
        if (@(Get-Item -LiteralPath $resolved; Get-ChildItem -LiteralPath $resolved -Recurse -Force) | Where-Object { $_.Attributes -band [IO.FileAttributes]::ReparsePoint }) { throw 'Refusing to remove a data directory containing reparse points.' }
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
    $files = @(Get-ChildItem -LiteralPath $evidence -File -Recurse | Select-Object -ExpandProperty FullName)
    $result = [ordered]@{owned_processes_stopped=$true; forced_pids=$forced; data_removed=!(Test-Path -LiteralPath $dataDir); evidence_directory=$evidence; evidence_files=$files; evidence_preserved=($files.Count -gt 0)}
    Write-Json $result (Join-Path $evidence 'cleanup.json')
    Record 'cleanup' $result
    [pscustomobject]$result
}
function Set-Color([bool]$Chinese,[string]$Hex) {
    $button = if ($Chinese) { '自定义中文输入光标颜色' } else { '自定义英文输入光标颜色' }
    $field = if ($Chinese) { 'chinese_color' } else { 'english_color' }
    $expected = $Hex.ToUpperInvariant()
    Invoke-Control $button
    Wait-For { $hex = Get-ControlByType 'Hex' 'Edit'; $hex } 'Color picker did not open.'
    $hexControl = Get-ControlByType 'Hex' 'Edit'
    $hexControl.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($Hex.ToLowerInvariant())
    Wait-For { (Read-ActiveColors (Join-Path $dataDir 'settings.json')).$field -eq $expected } 'Color did not persist.'
    Invoke-Control $button
    Wait-For { -not (Get-ControlByType 'Hex' 'Edit') } 'Color picker did not close.'
    Record 'action' @{method='in-app color picker'; rgb=$expected; chinese=[bool]$Chinese; cancel=$false}
}
function Check-ColorPickerCancel([bool]$Chinese,[string]$Expected) {
    $button = if ($Chinese) { '自定义中文输入光标颜色' } else { '自定义英文输入光标颜色' }
    $field = if ($Chinese) { 'chinese_color' } else { 'english_color' }
    Invoke-Control $button
    Wait-For { $hex = Get-ControlByType 'Hex' 'Edit'; $hex } 'Color picker did not open.'
    Invoke-Control $button
    Wait-For { -not (Get-ControlByType 'Hex' 'Edit') } 'Color picker did not close.'
    if ((Read-ActiveColors (Join-Path $dataDir 'settings.json')).$field -ne $Expected) { throw 'Closing the color picker without edits changed the saved color.' }
    Record 'action' @{method='in-app color picker'; cancel=$true; chinese=[bool]$Chinese}
}
function Get-WindowSize {
    $gui = Get-Gui
    $rect = [CuesorVerify+Rect]::new()
    if (![CuesorVerify]::GetWindowRect($gui.MainWindowHandle,[ref]$rect)) { throw 'Cannot read window bounds.' }
    $rect
}
function Set-WindowDip([int]$Width,[int]$Height) {
    $gui = Get-Gui
    $scale = [CuesorVerify]::GetDpiForWindow($gui.MainWindowHandle)/96.0
    $w = [int][Math]::Round($Width*$scale); $h = [int][Math]::Round($Height*$scale)
    if (![CuesorVerify]::SetWindowPos($gui.MainWindowHandle,[IntPtr]::Zero,0,0,$w,$h,0x0002 -bor 0x0004)) { throw 'SetWindowPos failed.' }
    Start-Sleep -Milliseconds 500
}
try {
    if ($Action -eq 'Launch') {
        if (Test-Path -LiteralPath $runDir) { throw 'RunId already exists; keep its evidence and choose a new RunId.' }
        $conflicts = @([CuesorVerify]::Processes() | Where-Object { $_.Name -ieq 'Cuesor.exe' })
        if ($conflicts.Count) { throw "Existing Cuesor PIDs $($conflicts.Pid -join ', ') prevent isolated verification. Exit the daily app through its tray first." }
        $program = (Resolve-Path -LiteralPath $Executable).Path
        if ([IO.Path]::GetFileName($program) -cne 'Cuesor.exe') { throw 'Select the GUI entry Cuesor.exe.' }
        New-Item -ItemType Directory -Path $dataDir,$evidence | Out-Null
        $state = [pscustomobject]@{run_id=$RunId; executable=$program; exe_sha256=(Get-FileHash -LiteralPath $program).Hash; source_head=(& git -C $repo rev-parse HEAD); gui=$null; children=@(); cleaned=$false}
        Save-State
        Start-Gui
        $health = Doctor
        Record 'doctor' $health
        Snapshot 'launch'
        $health | ConvertTo-Json -Depth 8
    } else {
        $state = Read-Json $statePath
        if ($state.cleaned -and $Action -ne 'Cleanup') { throw 'This run was cleaned; use a new RunId for another launch.' }
        switch ($Action) {
            'Doctor' { Doctor | ConvertTo-Json -Depth 8 }
            'Snapshot' { $null = Doctor; Snapshot 'requested'; $evidence }
            'Cleanup' { Cleanup | Select-Object -ExcludeProperty evidence_files | ConvertTo-Json -Depth 8 }
            'Drive' {
                $health = Doctor
                Record 'doctor' $health
                Snapshot "$Feature-before"
                $settingsPath = Join-Path $dataDir 'settings.json'
                switch ($Feature) {
                    'Appearance' {
                        foreach ($pair in @(@('浅色','light'),@('深色','dark'),@('系统','system'),@('深色','dark'))) {
                            Select-Radio $pair[0]
                            Wait-For { (Read-Json $settingsPath).appearance -eq $pair[1] } 'Appearance did not persist.'
                            Assert-Selected $pair[0]
                            Snapshot ('appearance-' + $pair[1])
                        }
                        Stop-Gui
                        Start-Gui
                        $null = Doctor
                        Assert-Selected '深色'
                        if ((Read-Json $settingsPath).appearance -ne 'dark') { throw 'Dark appearance was lost after restart.' }
                        Snapshot 'appearance-reopened'
                    }
                    'Colors' {
                        $names = @('经典','珊瑚','暮紫','极光','柔粉','暖砂')
                        $pairs = @()
                        for ($i=0; $i -lt 6; $i++) {
                            Select-Radio ('配色{0}：{1}' -f ($i+1),$names[$i])
                            Wait-For { (Read-Json $settingsPath).active_scheme -eq $i } 'Scheme did not select.'
                            Assert-Selected ('配色{0}：{1}' -f ($i+1),$names[$i])
                            $saved = Read-Json $settingsPath
                            if ($saved.PSObject.Properties.Name -contains 'chinese_color' -or $saved.PSObject.Properties.Name -contains 'english_color') { throw 'Settings still contain duplicated active colors.' }
                            $cn = 0xCC3300 + $i*0x111
                            $en = 0x0077AA + $i*0x1010
                            Set-Color $true ('#{0:X6}' -f $cn)
                            Set-Color $false ('#{0:X6}' -f $en)
                            $pairs += @{cn=('#{0:X6}' -f $cn); en=('#{0:X6}' -f $en)}
                            Wait-For { (Get-Named ('#{0:X6}' -f $cn)).Count -gt 0 } 'Edited Chinese hex is not shown.'
                            Snapshot "scheme-$($i+1)-edited"
                        }
                        Check-ColorPickerCancel $true $pairs[5].cn
                        Stop-Gui
                        Start-Gui
                        $null = Doctor
                        Assert-Selected '配色6：暖砂'
                        if ((Read-Json $settingsPath).active_scheme -ne 5) { throw 'Active scheme was lost after restart.' }
                        for ($i=0; $i -lt 6; $i++) {
                            Select-Radio ('配色{0}：{1}' -f ($i+1),$names[$i])
                            Wait-For { $saved=Read-Json $settingsPath; $saved.active_scheme -eq $i -and $saved.color_schemes[$i].chinese_color -eq $pairs[$i].cn -and $saved.color_schemes[$i].english_color -eq $pairs[$i].en } 'An independent color pair was lost after restart.'
                            Assert-Selected ('配色{0}：{1}' -f ($i+1),$names[$i])
                        }
                        $beforeReset = Read-Json $settingsPath
                        Invoke-Control '重置当前配色'
                        Wait-For { (Read-ActiveColors $settingsPath).chinese_color -eq '#A18072' } 'Current scheme reset failed.'
                        $saved = Read-Json $settingsPath
                        if ($saved.color_schemes[$saved.active_scheme].english_color -ne '#3E63DD') { throw 'Reset failed to restore both default colors.' }
                        for ($i=0; $i -lt 5; $i++) {
                            if ($saved.color_schemes[$i].chinese_color -ne $beforeReset.color_schemes[$i].chinese_color -or $saved.color_schemes[$i].english_color -ne $beforeReset.color_schemes[$i].english_color) { throw "Reset changed nonactive scheme $($i+1)." }
                        }
                        Wait-For { !(Get-Control '重置当前配色').Current.IsEnabled } 'Reset stayed enabled for a scheme at its default colors.'
                        Wait-For { (Get-Named '#A18072').Count -gt 0 -and (Get-Named '#3E63DD').Count -gt 0 } 'Reset colors are not shown.'
                        Snapshot 'colors-restored-and-reset'
                    }
                    'Pause' {
                        $before = (Read-Json $settingsPath).enabled
                        Toggle-Control '启用光标颜色指示'
                        Wait-For { (Read-Json $settingsPath).enabled -ne $before } 'Pause switch did not save.'
                        $targetText = if ($before) { '已暂停' } else { '已启用' }
                        Wait-Text $targetText
                        Snapshot 'pause-toggled'
                        Toggle-Control '启用光标颜色指示'
                        Wait-For { (Read-Json $settingsPath).enabled -eq $before } 'Pause switch did not restore.'
                        Snapshot 'pause-restored'
                    }
                    'Tray' {
                        $gui = Get-Gui
                        Record 'action' @{method='settings close WM_CLOSE'; gui_pid=$gui.Id}
                        $null = [CuesorVerify]::PostMessageW($gui.MainWindowHandle,0x10,[UIntPtr]::Zero,[IntPtr]::Zero)
                        Wait-For { ![CuesorVerify]::IsWindowVisible($gui.MainWindowHandle) } 'Close did not hide settings.'
                        if ($gui.HasExited) { throw 'Closing settings stopped the GUI.' }
                        $runtime = Read-Json (Join-Path $dataDir 'runtime.json')
                        if ($runtime.controller_pid -ne $gui.Id) { throw 'Controller stopped with the window.' }
                        foreach ($workerId in @($runtime.worker_pids)) {
                            if (!(Get-Process -Id $workerId -ErrorAction SilentlyContinue)) { throw 'A worker stopped with the window.' }
                        }
                        Record 'hidden' @{gui_pid=$gui.Id; process_alive=$true; workers_alive=$true}
                        Record 'action' @{method='second executable launch'; executable=$state.executable}
                        $secondCode = [CuesorVerify]::RunAndWait($state.executable, '', $dataDir, 8000)
                        if ($secondCode -ne 0) { throw "Second GUI exited with code $secondCode." }
                        Wait-For { $gui.Refresh(); $gui.MainWindowHandle -ne 0 -and [CuesorVerify]::IsWindowVisible($gui.MainWindowHandle) } 'Second launch did not restore the original settings window.'
                        Snapshot 'tray-restored'
                    }
                    'Window' {
                        $gui = Get-Gui
                        Set-WindowDip 500 400
                        $scale = [CuesorVerify]::GetDpiForWindow($gui.MainWindowHandle)/96.0
                        $small = Get-WindowSize
                        $minW = [Math]::Round(760*$scale); $minH = [Math]::Round(520*$scale)
                        if (($small.Right-$small.Left) -lt $minW-2 -or ($small.Bottom-$small.Top) -lt $minH-2) { throw "Window shrank below its minimum: $($small.Right-$small.Left)x$($small.Bottom-$small.Top)." }
                        Set-WindowDip 920 640
                        $resized = Get-WindowSize
                        Record 'action' @{method='resize'; width=$resized.Right-$resized.Left; height=$resized.Bottom-$resized.Top}
                        Stop-Gui
                        $windowState = Read-Json (Join-Path $dataDir 'window-state.json')
                        if ([Math]::Abs($windowState.settings.width-920) -gt 2 -or [Math]::Abs($windowState.settings.height-640) -gt 2) { throw "window-state.json did not save the resized DIPs: $($windowState.settings.width)x$($windowState.settings.height)." }
                        Start-Gui
                        $null = Doctor
                        $restored = Get-WindowSize
                        $expectedW = [Math]::Round(920*$scale); $expectedH = [Math]::Round(640*$scale)
                        if ([Math]::Abs(($restored.Right-$restored.Left)-$expectedW) -gt 2 -or [Math]::Abs(($restored.Bottom-$restored.Top)-$expectedH) -gt 2) { throw "Window size was not restored: $($restored.Right-$restored.Left)x$($restored.Bottom-$restored.Top), expected ${expectedW}x${expectedH}." }
                        Snapshot 'window-restored'
                    }
                    'Background' {
                        Stop-Gui
                        Start-Gui -Background
                        $gui = Get-Gui
                        if ($gui.MainWindowHandle -ne 0 -and [CuesorVerify]::IsWindowVisible($gui.MainWindowHandle)) { throw 'Background launch showed the settings window.' }
                        Record 'hidden' @{gui_pid=$gui.Id; background=$true}
                        $secondCode = [CuesorVerify]::RunAndWait($state.executable, '', $dataDir, 8000)
                        if ($secondCode -ne 0) { throw "Second GUI exited with code $secondCode." }
                        Wait-For { $gui.Refresh(); $gui.MainWindowHandle -ne 0 -and [CuesorVerify]::IsWindowVisible($gui.MainWindowHandle) } 'Second launch did not show a background instance.'
                        Wait-For { $null -ne (Get-Named '启用光标颜色指示') } 'Settings controls did not become usable after showing.'
                        Snapshot 'background-shown'
                    }
                }
                $verdict = [ordered]@{feature=$Feature; passed=$true; entry_point=$(switch ($Feature) { 'Tray' {'WM_CLOSE, second executable launch'} 'Background' {'--background launch, second executable launch'} 'Window' {'SetWindowPos, --quit restart'} default {'Windows UI Automation settings controls'} }); evidence_directory=$evidence; exe_sha256=$state.exe_sha256; source_head=$state.source_head; source_rebuilt_by_driver=$false; cursor_colors_visually_verified=$false; explorer_tray_gestures_verified=$false; login_startup_verified=$false; uac_verified=$false}
                Write-Json $verdict (Join-Path $evidence 'verdict.json')
                Record 'verdict' $verdict
                $verdict | ConvertTo-Json -Depth 8
            }
        }
    }
} catch {
    if ($Action -ne 'Doctor' -and $state -and (Test-Path -LiteralPath $evidence)) {
        Record 'failure' @{action=$Action; feature=$Feature; message=$_.Exception.Message}
        if ($Action -in @('Launch','Drive')) {
            try { if (Get-Owned $state.gui) { Snapshot 'failure' } } catch { Record 'failure_snapshot_error' $_.Exception.Message }
            try { $null = Cleanup } catch { Record 'cleanup_failure' $_.Exception.Message }
        }
    }
    throw
}
