# Use the installer, not the tree.
#
# Both defects reported for 0.1.5 were in a build that had passed every test,
# because the tests ran against dist\app and the person reporting ran an
# installer. Then 0.1.6 shipped a model the app could not see, the same way: a
# layout that only existed inside the build. So this script takes the file
# people download, checks its bytes, installs it quietly, and looks at what is
# actually on disk and on screen.
#
#   pwsh -File scripts/verify-installed.ps1 -Installer <setup.exe> `
#     -ExpectedSha256 <hex> -Fixture <wav> -OutDir <folder>
#
# It throws on the first thing that is wrong, and says what it saw.
param(
  [Parameter(Mandatory = $true)][string]$Installer,
  [Parameter(Mandatory = $true)][string]$ExpectedSha256,
  [Parameter(Mandatory = $true)][string]$Fixture,
  [Parameter(Mandatory = $true)][string]$OutDir,
  # Optional: install this release first, then upgrade over it with -Installer.
  # Nobody uninstalls before an upgrade, so the interesting layout is the one
  # that comes out of the two installers, not the one a fresh install makes.
  [string]$UpgradeFromInstaller = '',
  [string]$UpgradeFromSha256 = ''
)

$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
function Step($name) { Write-Host "`n== $name" }

# ---------------------------------------------------------------- the bytes
Step 'the installer is the one we published'
if (-not (Test-Path $Installer)) { throw "no installer at $Installer" }
$hash = (Get-FileHash $Installer -Algorithm SHA256).Hash.ToLower()
$want = $ExpectedSha256.Trim().ToLower()
if (-not $want) { throw 'no expected sha256 was given, so this check cannot tell this installer from any other' }
if ($hash -ne $want) { throw "the installer is not the published one: $hash, expected $want" }
Write-Host "$(Split-Path $Installer -Leaf): $((Get-Item $Installer).Length) bytes, sha256 $hash"

# ------------------------------------------------------- what he has already
$upgrading = [bool]$UpgradeFromInstaller
if ($upgrading) {
  Step 'the release he already has'
  # The fresh-install check runs first in the same job and leaves 0.1.7 on the
  # machine; MSI refuses to put an older product over a newer one and answers
  # 1638. Clear the machine so this is the state a person is actually in: the
  # previous release, and nothing else.
  $installed = @()
  foreach ($root in @(
      'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall',
      'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall',
      'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall')) {
    if (-not (Test-Path $root)) { continue }
    $installed += @(Get-ChildItem $root -ErrorAction SilentlyContinue |
      ForEach-Object { Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue } |
      Where-Object { $_.DisplayName -like 'Midad*' })
  }
  foreach ($app in $installed) {
    $cmd = if ($app.QuietUninstallString) { $app.QuietUninstallString } else { "$($app.UninstallString) /quiet" }
    Write-Host "clearing an installed copy first: $($app.DisplayName) $($app.DisplayVersion)"
    Start-Process -FilePath cmd.exe -ArgumentList "/c $cmd" -Wait
  }
  if (-not (Test-Path $UpgradeFromInstaller)) { throw "no installer at $UpgradeFromInstaller" }
  $oldHash = (Get-FileHash $UpgradeFromInstaller -Algorithm SHA256).Hash.ToLower()
  if ($oldHash -ne $UpgradeFromSha256.Trim().ToLower()) { throw "the previous installer is not the published one: $oldHash" }
  $p0 = Start-Process -FilePath $UpgradeFromInstaller -ArgumentList '/quiet', '/norestart' -Wait -PassThru
  if ($p0.ExitCode -ne 0 -and $p0.ExitCode -ne 3010) { throw "the previous release failed to install: $($p0.ExitCode)" }
  $oldDir = Join-Path $env:LOCALAPPDATA 'Midad'
  Write-Host 'what the old release put on disk:'
  Get-ChildItem -Recurse $oldDir | ForEach-Object { Write-Host "  $($_.FullName.Substring($oldDir.Length)) $($_.Length)" }

  # The old build's own answer about its models, so the upgrade is measured
  # against something: if it already found the model, this run would prove
  # nothing about the fix.
  $oldCore = Join-Path $oldDir 'midad-core.exe'
  $psi0 = New-Object System.Diagnostics.ProcessStartInfo
  $psi0.FileName = $oldCore
  $psi0.RedirectStandardInput = $true
  $psi0.RedirectStandardOutput = $true
  $psi0.RedirectStandardError = $true
  $psi0.UseShellExecute = $false
  $psi0.WorkingDirectory = $oldDir
  $before = [System.Diagnostics.Process]::Start($psi0)
  $before.StandardInput.WriteLine((ConvertTo-Json @{ id = 1; cmd = 'env' } -Compress))
  $before.StandardInput.Flush()
  # The old core answers "env" with a ready event; read it as the protocol says.
  $envLine = ''
  $envDeadline = (Get-Date).AddSeconds(30)
  $envTask = $before.StandardOutput.ReadLineAsync()
  while ((Get-Date) -lt $envDeadline) {
    if ($envTask.Wait(500)) {
      $line = $envTask.Result
      if ($null -eq $line) { break }
      $evt = ''
      try { $evt = ($line | ConvertFrom-Json).event } catch {}
      if ($evt -eq 'ready' -or $evt -eq 'result' -or $evt -eq 'error') { $envLine = $line; break }
      $envTask = $before.StandardOutput.ReadLineAsync()
    }
    if ($before.HasExited -and $envTask.IsCompleted) { break }
  }
  try { $before.StandardInput.Close() } catch {}
  & taskkill /T /F /PID $before.Id 2>&1 | Out-Null
  if (-not $envLine) { throw 'the previous release did not answer with its model list' }
  $beforeModels = ($envLine | ConvertFrom-Json).result.models
  $baseBefore = $beforeModels | Where-Object { $_.name -eq 'base' }
  Write-Host "the old release says base is downloaded=$($baseBefore.downloaded) path='$($baseBefore.path)' while $(Join-Path $oldDir 'ggml-base.bin') is $([bool](Test-Path (Join-Path $oldDir 'ggml-base.bin')))"
  if ($baseBefore.downloaded) { throw 'the previous release already found its model, so this upgrade would prove nothing' }
}

# -------------------------------------------------------------- the install
Step 'it installs the way he would'
$p = Start-Process -FilePath $Installer -ArgumentList '/quiet', '/norestart' -Wait -PassThru
Write-Host "installer exit code $($p.ExitCode)"
if ($p.ExitCode -ne 0 -and $p.ExitCode -ne 3010) { throw "the installer failed with $($p.ExitCode)" }
$dir = Join-Path $env:LOCALAPPDATA 'Midad'
if (-not (Test-Path (Join-Path $dir 'midad-shell.exe'))) { throw "nothing was installed into $dir" }
Get-ChildItem -Recurse $dir | ForEach-Object { "$($_.FullName.Substring($dir.Length)) $($_.Length)" } | Sort-Object | Tee-Object -FilePath (Join-Path $OutDir 'installed-files.txt')

# ------------------------------------------------------------ what Windows sees
Step 'the installed programs are Windows programs'
function Get-Subsystem([string]$path) {
  $fs = [System.IO.File]::OpenRead($path)
  try {
    $br = New-Object System.IO.BinaryReader($fs)
    $fs.Position = 0x3C
    $peOffset = $br.ReadInt32()
    $fs.Position = $peOffset + 4 + 20 + 68
    return $br.ReadUInt16()
  } finally { $fs.Close() }
}
foreach ($exe in @('midad-shell.exe', 'midad-core.exe')) {
  $path = Join-Path $dir $exe
  if (-not (Test-Path $path)) { throw "$exe is not in the installed folder" }
  $sub = Get-Subsystem $path
  Write-Host "$exe subsystem $sub"
  if ($sub -ne 2) { throw "the installed $exe is a console program (subsystem $sub): Windows opens a console window for it" }
}

Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public class Win {
  public delegate bool EnumProc(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc cb, IntPtr l);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  public struct RECT { public int Left, Top, Right, Bottom; }
  public static List<object[]> All() {
    var list = new List<object[]>();
    EnumWindows((h, l) => {
      uint pid; GetWindowThreadProcessId(h, out pid);
      var c = new StringBuilder(256); GetClassName(h, c, 256);
      var t = new StringBuilder(512); GetWindowText(h, t, 512);
      RECT r; GetWindowRect(h, out r);
      list.Add(new object[] { h.ToInt64(), (int)pid, c.ToString(), t.ToString(), IsWindowVisible(h), r.Left, r.Top, r.Right, r.Bottom });
      return true;
    }, IntPtr.Zero);
    return list;
  }
}
'@

# A console window belongs to conhost, whose parent is whatever was started as a
# console program, so the whole process tree has to be walked rather than the
# shell alone.
function Get-Tree([int]$root) {
  $all = Get-CimInstance Win32_Process | Select-Object ProcessId, ParentProcessId, Name
  $seen = @{}
  $queue = New-Object System.Collections.Queue
  $queue.Enqueue($root)
  $out = @()
  while ($queue.Count -gt 0) {
    $id = $queue.Dequeue()
    if ($seen.ContainsKey($id)) { continue }
    $seen[$id] = $true
    $me = $all | Where-Object { $_.ProcessId -eq $id }
    if ($me) { $out += $me }
    $all | Where-Object { $_.ParentProcessId -eq $id } | ForEach-Object { $queue.Enqueue($_.ProcessId) }
  }
  return $out
}

$console = @('ConsoleWindowClass', 'CASCADIA_HOSTING_WINDOW_CLASS', 'PseudoConsoleWindow')

# ------------------------------------------------------------------ the window
Step 'it opens a window, and nothing opens beside it'
$shell = Start-Process -FilePath (Join-Path $dir 'midad-shell.exe') -PassThru
$deadline = (Get-Date).AddSeconds(60)
$window = $null
while ((Get-Date) -lt $deadline -and -not $window) {
  Start-Sleep -Milliseconds 500
  $mine = @([Win]::All() | Where-Object { $_[1] -eq $shell.Id -and $_[4] })
  if ($mine.Count -gt 0) { $window = $mine | Sort-Object { ($_[7] - $_[5]) * ($_[8] - $_[6]) } -Descending | Select-Object -First 1 }
}
if (-not $window) { throw "the app started but no window appeared; the log is at $env:APPDATA\Midad\midad.log" }
$w = [int]($window[7] - $window[5]); $h = [int]($window[8] - $window[6])
Write-Host "app window: class '$($window[2])' title '$($window[3])' ${w}x${h}"
if ($window[3] -ne 'Midad') { throw "the window is titled '$($window[3])', which is not the app" }
if ($w -lt 400 -or $h -lt 300) { throw "the app window is ${w}x${h}, too small to be the app" }
[void]([Win]::SetForegroundWindow([IntPtr]$window[0]))
Start-Sleep -Seconds 3

$tree = Get-Tree $shell.Id
$pids = @($tree | ForEach-Object { $_.ProcessId })
$bad = @([Win]::All() | Where-Object { $pids -contains $_[1] -and $console -contains $_[2] })
foreach ($b in $bad) { Write-Host "CONSOLE WINDOW: pid $($b[1]) class $($b[2]) title '$($b[3])'" }
if ($bad.Count -gt 0) { throw "$($bad.Count) console window(s) opened beside the app" }
$hosts = @($tree | Where-Object { $_.Name -eq 'conhost.exe' })
if ($hosts.Count -gt 0) { throw "$($hosts.Count) conhost.exe in the app's process tree" }
Write-Host "no console window anywhere in the tree: $($tree.Count) processes ($($tree.Name -join ', '))"

# What the window shows, so a person can look at it.
Add-Type -AssemblyName System.Drawing
$shot = Join-Path $OutDir 'installed-window.png'
$bmp = New-Object System.Drawing.Bitmap($w, $h)
$g = [System.Drawing.Graphics]::FromImage($bmp)
try { $g.CopyFromScreen([int]$window[5], [int]$window[6], 0, 0, $bmp.Size) } catch { Write-Host "screen capture failed: $($_.Exception.Message)" }
$g.Dispose()
$bmp.Save($shot, [System.Drawing.Imaging.ImageFormat]::Png)
$bmp.Dispose()
# A headless session hands back an all-black image, which would look like a dark
# window rather than a failure. Say which it is.
$probe = [System.Drawing.Bitmap]::FromFile($shot)
$dark = 0; $seen = 0
for ($x = 0; $x -lt $probe.Width; $x += 40) {
  for ($y = 0; $y -lt $probe.Height; $y += 40) {
    $seen++
    if ($probe.GetPixel($x, $y).GetBrightness() -lt 0.05) { $dark++ }
  }
}
$probe.Dispose()
Write-Host "screenshot $shot, $dark of $seen sampled pixels dark"
if ($seen -gt 0 -and $dark -eq $seen) { Write-Host '::warning::the screenshot is black: this runner has no visible desktop, so the picture is not evidence' }

# ----------------------------------------------------------- the transcription
Step 'it transcribes with the model it came with'
if (-not (Test-Path $Fixture)) { throw "the fixture is missing: $Fixture" }
$psi = New-Object System.Diagnostics.ProcessStartInfo
$psi.FileName = Join-Path $dir 'midad-core.exe'
$psi.RedirectStandardInput = $true
$psi.RedirectStandardOutput = $true
$psi.RedirectStandardError = $true
$psi.UseShellExecute = $false
$psi.WorkingDirectory = $dir
$core = [System.Diagnostics.Process]::Start($psi)
$core.StandardInput.WriteLine((ConvertTo-Json @{ id = 1; cmd = 'transcribe'; path = $Fixture; lang = 'en'; model = 'base' } -Compress))
$core.StandardInput.Flush()

$seenPids = @{}
$seenPids[[int]$core.Id] = $true
$badWindows = @()
$children = @{}
$sr = $core.StandardOutput
# stderr is read on its own thread with a deadline: ReadToEnd blocks while a
# process that inherited the handle is alive, and whisper-cli outlives the core.
$errTask = $core.StandardError.ReadToEndAsync()
$deadline = (Get-Date).AddMinutes(3)
# Read whole lines and stop on the event the protocol documents, rather than on
# a substring that happens to appear in one. See docs/core-protocol.md.
$lines = New-Object System.Collections.Generic.List[string]
$lineTask = $sr.ReadLineAsync()
while ((Get-Date) -lt $deadline) {
  # ffmpeg and whisper-cli live for seconds, so the tree is sampled while it
  # runs: a console window that appears and closes still counts.
  $all = Get-CimInstance Win32_Process | Select-Object ProcessId, ParentProcessId, Name
  foreach ($proc in $all) {
    if ($proc.ParentProcessId -eq $core.Id -or $seenPids.ContainsKey([int]$proc.ParentProcessId)) {
      $seenPids[[int]$proc.ProcessId] = $true
      $children[$proc.Name] = $true
    }
  }
  foreach ($win in ([Win]::All())) {
    if ($seenPids.ContainsKey($win[1]) -and $console -contains $win[2]) { $badWindows += "$($win[1]):$($win[2])" }
  }
  if ($lineTask.Wait(500)) {
    $text = $lineTask.Result
    if ($null -eq $text) { break }
    $lines.Add($text)
    $obj = $null
    try { $obj = $text | ConvertFrom-Json } catch {}
    if ($obj) {
      # A reply to a request carries id; an event a job emits does not. The first
      # result after a transcribe is the acknowledgement {"job":"j1","queued":0},
      # not the transcript.
      if ($obj.event -eq 'error' -or $obj.event -eq 'needs-model') { break }
      if ($obj.event -eq 'result' -and -not $obj.id) { break }
    }
    $lineTask = $sr.ReadLineAsync()
  }
  if ($core.HasExited -and $lineTask.IsCompleted) { break }
}
try { $core.StandardInput.Close() } catch {}
# The whole tree, or whisper-cli keeps the pipes open and the check hangs.
& taskkill /T /F /PID $core.Id 2>&1 | Out-Null
$out = ($lines -join "`n")
$err = ''
if ($errTask.Wait(5000)) { $err = $errTask.Result }
# Everything a diagnosis could need, on disk, before any check decides whether
# it passed. A check that has to embed its own diagnosis is a check that will
# eventually be wrong about it.
Set-Content -Path (Join-Path $OutDir 'core-stdout.txt') -Value $out
Set-Content -Path (Join-Path $OutDir 'core-stderr.txt') -Value $err
$appLog = Join-Path $env:APPDATA 'Midad\midad.log'
if (Test-Path $appLog) { Copy-Item $appLog (Join-Path $OutDir 'app-log.txt') -Force }
Get-ChildItem -Path $env:APPDATA\Midad -Recurse -Include *.json,*.srt,*.vtt,*.wav -ErrorAction SilentlyContinue |
  ForEach-Object { "$($_.FullName) $($_.Length)" } | Set-Content -Path (Join-Path $OutDir 'transcript-files.txt')
Write-Host "processes it started: $(($children.Keys | Sort-Object) -join ', ')"
if ($badWindows.Count -gt 0) { throw "console windows appeared while it transcribed: $($badWindows -join ', ')" }

# The core answers in JSON lines. Read them as events rather than trusting one
# substring: a job that fails says so in one of them, and that sentence is the
# whole diagnosis.
$events = @()
foreach ($line in ($out -split "`n")) {
  $t = $line.Trim()
  if (-not $t.StartsWith('{')) { continue }
  try { $events += ($t | ConvertFrom-Json) } catch {}
}
# The transcript rides in the result of a result event, not at the top level:
# reading the envelope's own fields found nothing and reported "no segments" for
# a transcription that had in fact finished.
$tr = $events | Where-Object { $_.event -eq 'result' -and -not $_.id -and $_.result -and @($_.result.segments).Count -ge 1 } | Select-Object -Last 1
if (-not $tr) {
  $said = @($events | ForEach-Object {
      if ($_.error) { "error: $($_.error)" }
      elseif ($_.event) { "$($_.event): $($_.stage) $($_.detail)" }
    })
  $logTail = ''
  $log = Join-Path $env:APPDATA 'Midad\midad.log'
  if (Test-Path $log) { $logTail = (Get-Content $log -Tail 15) -join ' | ' }
  throw "the installed app did not transcribe. It said: $($said -join '; ') :: log: $logTail"
}
$tr = $tr.result
if (-not $tr.text) { throw "the transcript is empty: $($tr | ConvertTo-Json -Compress)" }
if (-not $tr.model) { throw "the transcript does not say which model produced it" }
if ($tr.engine -notmatch 'whisper') { throw "the transcript came from '$($tr.engine)', not the speech engine" }
$flat = ($tr.text.ToLower() -replace '[^\p{L}\s]', ' ')
$expect = @('marina', 'bought', 'three', 'lemons', 'and', 'a', 'copper', 'kettle', 'on', 'thursday', 'morning')
$missing = @()
foreach ($word in $expect) { if ($flat -notmatch "\b$word\b") { $missing += $word } }
if ($missing.Count -gt 0) { throw "the installed app's transcript is missing: $($missing -join ', ')" }
Write-Host "transcript: $($tr.text.Trim())"
Write-Host "model $($tr.model), engine $($tr.engine), $($tr.segments.Count) segments"

# ------------------------------------------------- what the upgrade left behind
if ($upgrading) {
  Step 'nothing from the old layout is left lying beside the exe'
  # 0.1.6 kept the model, ffmpeg and whisper in the install root. If the old
  # product's uninstall did not take them away, they are dead weight for the
  # life of the install, and the release notes have to say so - so they are
  # counted rather than assumed.
  $stale = @()
  foreach ($name in @('ggml-base.bin', 'ffmpeg.exe', 'ffprobe.exe', 'whisper-cli.exe')) {
    $path = Join-Path $dir $name
    if (Test-Path $path) { $stale += (Get-Item $path) }
  }
  $bytes = ($stale | Measure-Object -Property Length -Sum).Sum
  Get-ChildItem -Recurse $dir | ForEach-Object { Write-Host "  $($_.FullName.Substring($dir.Length)) $($_.Length)" }
  if ($stale.Count -gt 0) {
    throw "the upgrade left $($stale.Name -join ', ') in the install root, $bytes bytes nothing will ever read again"
  }
  if (-not (Test-Path (Join-Path $dir 'models\ggml-base.bin'))) { throw 'the upgrade did not put the model in models\' }
  Write-Host 'the upgrade replaced the flattened layout with the one the app expects'
}

# ------------------------------------------------------------------- tidy up
Get-Process midad-shell, midad-core -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Write-Host "`nThe installed app does what the tree does: a window, no console, and a transcript."
# The last native command here is taskkill, which exits 128 when there was
# nothing left to kill - and the caller reads $LASTEXITCODE. Say the answer
# rather than leaving it to whatever ran last.
exit 0
