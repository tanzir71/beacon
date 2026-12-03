param(
    [Parameter(Mandatory = $true)]
    [string[]]$Binaries,
    [Parameter(Mandatory = $true)]
    [string]$PreviewDirectory
)

# Load resources only: no executable entry point, tray window or installation.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$drawingReferences=@('System.Drawing.Common','System.Drawing.Primitives')
# Newer PowerShell runtimes split native drawing interfaces into these assemblies.
foreach ($assembly in [System.Drawing.Icon].Assembly.GetReferencedAssemblies()) {
    if ($assembly.Name.StartsWith('System.Private.Windows.')) { $drawingReferences += $assembly.Name }
}
Add-Type -ReferencedAssemblies $drawingReferences -TypeDefinition @'
using System;
using System.Drawing;
using System.Drawing.Imaging;
using System.Runtime.InteropServices;

public static class BeaconApplicationIconSmoke {
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true)]
    static extern IntPtr LoadLibraryExW(string path, IntPtr reserved, uint flags);
    [DllImport("kernel32.dll", SetLastError=true)]
    static extern bool FreeLibrary(IntPtr module);
    [DllImport("user32.dll", SetLastError=true)]
    static extern IntPtr LoadImageW(IntPtr module, IntPtr name, uint type, int cx, int cy, uint flags);
    [DllImport("user32.dll", SetLastError=true)]
    static extern bool DestroyIcon(IntPtr icon);

    public static void Check(string path, string preview) {
        IntPtr module=LoadLibraryExW(path, IntPtr.Zero, 0x22);
        if(module==IntPtr.Zero) throw new Exception("LoadLibraryExW failed: "+Marshal.GetLastWin32Error());
        try {
            foreach(int size in new int[]{16,24,32,48,64,128,256}) {
                IntPtr handle=LoadImageW(module, new IntPtr(1), 1, size, size, 0);
                if(handle==IntPtr.Zero) throw new Exception("LoadImageW failed: "+Marshal.GetLastWin32Error());
                try {
                    using(Icon icon=Icon.FromHandle(handle))
                    using(Bitmap bitmap=icon.ToBitmap()) {
                        if(bitmap.Width!=size || bitmap.Height!=size) throw new Exception("Wrong native icon dimensions");
                        Color dot=bitmap.GetPixel(36*size/120,84*size/120);
                        Color beam=bitmap.GetPixel(90*size/120,28*size/120);
                        if(dot.A<245 || beam.A<245 || dot.R<230 || dot.G<130 || dot.G>190 || dot.B>65 || beam.R<220 || beam.G<220 || beam.B<220)
                            throw new Exception("Embedded icon lost the Beam mark at "+size+"px: "+path);
                        if(size==256) bitmap.Save(preview, ImageFormat.Png);
                    }
                } finally { if(!DestroyIcon(handle)) throw new Exception("DestroyIcon failed: "+Marshal.GetLastWin32Error()); }
            }
        } finally { if(!FreeLibrary(module)) throw new Exception("FreeLibrary failed: "+Marshal.GetLastWin32Error()); }
    }
}
'@

$null=New-Item -ItemType Directory -Force -Path $PreviewDirectory
foreach ($binary in $Binaries) {
    $resolved=(Resolve-Path -LiteralPath $binary).Path
    $preview=Join-Path $PreviewDirectory ([IO.Path]::GetFileNameWithoutExtension($resolved)+'.png')
    [BeaconApplicationIconSmoke]::Check($resolved, $preview)
}
Write-Output "Windows app-icon smoke passed: $($Binaries.Count) PE files at seven sizes (16 to 256 px)."
