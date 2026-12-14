param([string]$Mode,[string]$Root,[string]$Launcher,[string]$Backup,[ValidateSet("stable","ptb","canary")][string]$Channel="stable")
$ErrorActionPreference = 'Stop'
$Launcher=[IO.Path]::GetFullPath($Launcher)
$Root=[IO.Path]::GetFullPath($Root)
$Executable=@{stable="Discord.exe";ptb="DiscordPTB.exe";canary="DiscordCanary.exe"}[$Channel]
$RunName=@{stable="Discord";ptb="DiscordPTB";canary="DiscordCanary"}[$Channel]
$Display=@{stable="Phoenix";ptb="Phoenix PTB";canary="Phoenix Canary"}[$Channel]
$shell = New-Object -ComObject WScript.Shell
function Is-DiscordTarget([string]$Value) {
    if (-not $Value) { return $false }
    $path = [IO.Path]::GetFullPath($Value)
    return $path.Equals([IO.Path]::GetFullPath((Join-Path $Root $Executable)),[StringComparison]::OrdinalIgnoreCase) -or $path.Equals([IO.Path]::GetFullPath((Join-Path $Root 'Update.exe')),[StringComparison]::OrdinalIgnoreCase)
}
function Save-Original($File,$Link) {
    return [pscustomobject]@{Path=$File;Target=$Link.TargetPath;Arguments=$Link.Arguments;WorkingDirectory=$Link.WorkingDirectory;Icon=$Link.IconLocation;Style=$Link.WindowStyle;Created=$false}
}
$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$state = [pscustomobject]@{Shortcuts=@();Startup=$null;StartupReplacement=$null;Launcher=$Launcher}
if (Test-Path -LiteralPath $Backup) { $state = Get-Content -LiteralPath $Backup -Raw | ConvertFrom-Json }
if ($Mode -eq 'uninstall') {
    foreach ($item in $state.Shortcuts) {
        if (-not (Test-Path -LiteralPath $item.Path)) {continue}
        $link=$shell.CreateShortcut($item.Path)
        if (-not $link.TargetPath.Equals($Launcher,[StringComparison]::OrdinalIgnoreCase)) {continue}
        if ($item.Created) {Remove-Item -LiteralPath $item.Path;continue}
        $link.TargetPath=$item.Target;$link.Arguments=$item.Arguments;$link.WorkingDirectory=$item.WorkingDirectory;$link.IconLocation=$item.Icon;$link.WindowStyle=$item.Style;$link.Save()
    }
    $current=(Get-ItemProperty -LiteralPath $runKey -Name $RunName -ErrorAction SilentlyContinue).$RunName
    if ($state.Startup -and $current -eq $state.StartupReplacement) {Set-ItemProperty -LiteralPath $runKey -Name $RunName -Value $state.Startup}
    Write-Output 'Restored owned Discord launch entries'
    exit
}
$roots=@((Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs'),[Environment]::GetFolderPath('Desktop'),(Join-Path $env:APPDATA 'Microsoft\Internet Explorer\Quick Launch\User Pinned\TaskBar'))
foreach ($folder in $roots) {
    if (-not (Test-Path -LiteralPath $folder)) {continue}
    foreach ($file in (Get-ChildItem -LiteralPath $folder -Filter '*Discord*.lnk' -File -Recurse)) {
        $link=$shell.CreateShortcut($file.FullName)
        $owned=$state.Shortcuts | Where-Object Path -eq $file.FullName | Select-Object -First 1
        $alreadyManaged=$owned -and $link.TargetPath.Equals($Launcher,[StringComparison]::OrdinalIgnoreCase)
        if (-not (Is-DiscordTarget $link.TargetPath) -and -not $alreadyManaged) {continue}
        if (-not ($state.Shortcuts | Where-Object Path -eq $file.FullName)) {
            $state.Shortcuts=@($state.Shortcuts)+@(Save-Original $file.FullName $link)
            $state | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $Backup -Encoding UTF8
        }
        $original=$state.Shortcuts | Where-Object Path -eq $file.FullName | Select-Object -First 1
        $link.TargetPath=$Launcher;$link.Arguments=('--installed '+$original.Arguments).Trim();$link.WorkingDirectory=Split-Path $Launcher
        $link.IconLocation=(Join-Path $Root 'app.ico')+',0'
        $link.WindowStyle=7;$link.Save()
    }
}
$oldNamed=Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\Discord Phoenix (Vencord).lnk'
$oldOwned=$state.Shortcuts | Where-Object { $_.Path -eq $oldNamed -and $_.Created } | Select-Object -First 1
if ($oldOwned -and (Test-Path -LiteralPath $oldNamed)) {
    $oldLink=$shell.CreateShortcut($oldNamed)
    if ($oldLink.TargetPath.Equals($Launcher,[StringComparison]::OrdinalIgnoreCase)) {
        Remove-Item -LiteralPath $oldNamed
        $state.Shortcuts=@($state.Shortcuts | Where-Object Path -ne $oldNamed)
    }
}
$named=Join-Path $env:APPDATA ("Microsoft\Windows\Start Menu\Programs\"+$Display+" (Vencord).lnk")
if (-not (Test-Path -LiteralPath $named)) {
    New-Item -ItemType Directory -Force -Path (Split-Path $named) | Out-Null
    $state.Shortcuts=@($state.Shortcuts)+@([pscustomobject]@{Path=$named;Created=$true})
    $state | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $Backup -Encoding UTF8
    $link=$shell.CreateShortcut($named);$link.TargetPath=$Launcher;$link.Arguments='--installed';$link.WorkingDirectory=Split-Path $Launcher;$link.IconLocation=Join-Path $Root 'app.ico';$link.WindowStyle=7;$link.Save()
}
if (Test-Path -LiteralPath $named) {
    $namedLink=$shell.CreateShortcut($named)
    if ($namedLink.TargetPath.Equals($Launcher,[StringComparison]::OrdinalIgnoreCase)) {
        $namedLink.IconLocation=(Join-Path $Root 'app.ico')+',0';$namedLink.Save()
    }
}
$originalRun=(Get-ItemProperty -LiteralPath $runKey -Name $RunName -ErrorAction SilentlyContinue).$RunName
if ($originalRun) {
    $match=[regex]::Match($originalRun,'^"([^"]+)"(.*)$')
    if ($match.Success -and (Is-DiscordTarget $match.Groups[1].Value)) {
        if (-not $state.Startup) {$state.Startup=$originalRun}
        $state.StartupReplacement='"'+$Launcher+'" --installed'+$match.Groups[2].Value
        $state | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $Backup -Encoding UTF8
        Set-ItemProperty -LiteralPath $runKey -Name $RunName -Value $state.StartupReplacement
    }
}
$state | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $Backup -Encoding UTF8
Write-Output ('Registered persistent Phoenix bootstrap; shortcut records: '+@($state.Shortcuts).Count)
