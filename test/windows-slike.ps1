# Slike aplikacije na Windows-u bez kartice. Upotreba: windows-slike.ps1 EXE FOLDER KLIKOVI
param($exe, $out, $clicks)
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Runtime.InteropServices;
public class U {
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int w, int g, bool r);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, int x, int y, uint d, UIntPtr e);
}
'@
[U]::SetProcessDPIAware() | Out-Null
function Shot($name) {
  $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $i = New-Object System.Drawing.Bitmap $b.Width, $b.Height
  [System.Drawing.Graphics]::FromImage($i).CopyFromScreen(0, 0, 0, 0, $i.Size)
  $i.Save("$out\$name.png"); $i.Dispose()
}
$p = Start-Process $exe -ArgumentList '--demo' -PassThru -RedirectStandardError "$out\greske.txt"
Start-Sleep 10; $p.Refresh()
"prozor: $($p.MainWindowTitle) ($($p.MainWindowHandle)), ekran: $([System.Windows.Forms.Screen]::PrimaryScreen.Bounds)"
[U]::MoveWindow($p.MainWindowHandle, 0, 0, 1000, 720, $true) | Out-Null
[U]::SetForegroundWindow($p.MainWindowHandle) | Out-Null
Start-Sleep 2; Shot '1-pocetna'
foreach ($c in $clicks) {
  $name, $x, $y, $wait = $c.Split(' ')
  [U]::SetCursorPos([int]$x, [int]$y) | Out-Null; Start-Sleep -Milliseconds 200
  [U]::mouse_event(2, 0, 0, 0, [UIntPtr]::Zero); [U]::mouse_event(4, 0, 0, 0, [UIntPtr]::Zero)
  Start-Sleep -Milliseconds ([int]([double]$wait * 1000)); Shot $name
}
if ($p.HasExited) { "aplikacija se ugasila: $($p.ExitCode)" } else { 'aplikacija radi do kraja'; $p.CloseMainWindow() | Out-Null }
