com0com 3.0.0.0 (signed driver) setup, embedded into WifiSerialBridge.exe.

Source: https://github.com/vovsoft/com0com
File:   com0com v.3.0.0 setup 32+64-bit signed.exe
SHA256: ae0dd19472f92bab3165d370c3713616a3ffb708fad785684759b04653705a71
Size:   246941 bytes

The NSIS installer itself is not Authenticode-signed; the com0com.sys /
com0com.cat files it installs are signed by Christos Nikolaou (verified valid
via Get-AuthenticodeSignature on Windows 11). com0com is open-source software
released under the GPL; see https://sourceforge.net/projects/com0com/ .
