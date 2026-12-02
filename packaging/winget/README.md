# winget manifests

Kota is in the [winget community repository](https://github.com/microsoft/winget-pkgs) as
`Nivtras.Kota`. `manifests/n/Nivtras/Kota/<version>/` is the first submission (1.4.1), kept here
as a reference (with `PrivacyUrl` added: Kota reads local sign-ins, policy 1.5.1 asks for one).

## New releases

The `winget` job in `.github/workflows/ci.yml` runs after every tagged release and opens the
"Update: Nivtras.Kota" pull request itself (with
[winget-releaser](https://github.com/vedantmgoyal9/winget-releaser), starting from the version
already in winget). It needs a repository secret:

1. github.com → Settings → Developer settings → Personal access tokens → **Tokens (classic)** →
   Generate new token, scopes **public_repo** and **workflow** (fine-grained tokens don't work).
2. Kota repo → Settings → Secrets and variables → Actions → New repository secret,
   name **WINGET_TOKEN**.

Without the secret the job only leaves a notice. The `Nivtras/winget-pkgs` fork must stay.

## By hand

Copy the folder, update `PackageVersion`, `InstallerUrl`, `InstallerSha256` (the `Kota.exe` line
of the release's SHA-256 list), `ReleaseDate` and `ReleaseNotesUrl`, then:

```powershell
winget validate --manifest packaging/winget/manifests/n/Nivtras/Kota/<version>
```

and open a pull request with the folder in winget-pkgs.

Never replace the files of a published release: the manifests point at them by URL and SHA-256.

## Portable install

The package is `portable`: winget puts `Kota.exe` under `%LOCALAPPDATA%\Microsoft\WinGet` (or
`%ProgramFiles%\WinGet` with `--scope machine`) and adds a `kota` command. Kota recognises that location, skips its own install prompt and leaves upgrades
to `winget upgrade Nivtras.Kota`.
