# winget manifests

`manifests/n/Nivtras/Kota/<version>/` mirrors the layout of
[microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs). For a new release, copy the
folder, update `PackageVersion`, `InstallerUrl`, `InstallerSha256` (the `Kota.exe` line of the
release's SHA-256 list), `ReleaseDate` and `ReleaseNotesUrl`, then:

```powershell
winget validate --manifest packaging/winget/manifests/n/Nivtras/Kota/<version>
```

and open a pull request with the folder in winget-pkgs.

The package is `portable`: winget puts `Kota.exe` under `%LOCALAPPDATA%\Microsoft\WinGet` and adds
a `kota` command. Kota recognises that location, skips its own install prompt and leaves upgrades
to `winget upgrade Nivtras.Kota`.
