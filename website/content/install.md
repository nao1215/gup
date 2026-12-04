---
title: Install
description: Install gup with go install, Homebrew, winget, Scoop, mise, nix, aqua, the AUR, or a prebuilt .deb/.rpm/.apk package, and verify the release signatures.
---

gup runs on Linux, macOS, and Windows. It shells out to `go`, so a Go toolchain
has to be on `PATH` whichever way you install gup itself.

## Supported Go versions

Unit tests run on Go 1.26 and 1.27 on Linux, macOS, and Windows, and a
separate job runs the latest Go release. `go.mod` declares Go 1.26 as the
minimum, so building from source needs Go 1.26 or newer.

The prebuilt release binaries are built with the latest Go 1.27 patch release.
Go 1.27 dropped support for macOS 12 and earlier, so the macOS release binaries
require macOS 13 Ventura or newer; on an older macOS, build from source with a Go
version that still supports it.

## go install

```shell
go install github.com/nao1215/gup@latest
```

Building from source needs Go 1.26 or newer. On an older Go, take a prebuilt
binary or a package below.

## Package managers

gup is in homebrew-core, so Homebrew needs no tap:

```shell
brew install gup
```

The tap `nao1215/tap` also has a GoReleaser-built formula that installs the
prebuilt release binary:

```shell
brew install nao1215/tap/gup
```

```shell
winget install --id nao1215.gup
```

gup v1.9.0 and v1.9.1 had a bucket of the same name in the gup repository.
If you added that one, remove it first:

```shell
scoop bucket rm nao1215
```

```shell
scoop bucket add nao1215 https://github.com/nao1215/scoop-bucket
```

```shell
scoop install gup
```

```shell
mise use -g gup@latest
```

```shell
nix profile install nixpkgs#gogup
```

gup is in the [aqua](https://aquaproj.github.io/) standard registry:

```shell
aqua g -i nao1215/gup
```

On Arch Linux, two community-maintained AUR packages exist:
[`gup`](https://aur.archlinux.org/packages/gup) builds from source and
[`gup-bin`](https://aur.archlinux.org/packages/gup-bin) installs the release
binary.

```shell
paru -S gup      # or: yay -S gup
paru -S gup-bin  # prebuilt binary
```

## Prebuilt packages and binaries

[The release page](https://github.com/nao1215/gup/releases) carries `.deb`,
`.rpm`, and `.apk` packages plus `.tar.gz` (Linux, macOS) and `.zip` (Windows)
archives. Every artifact is built for `amd64` and `arm64`.

Download the one matching your distribution and architecture, then:

```shell
sudo dpkg -i gup_1.8.1_linux_amd64.deb                 # Debian, Ubuntu
sudo rpm -Uvh gup_1.8.1_linux_amd64.rpm                # Fedora, RHEL, openSUSE
sudo apk add --allow-untrusted gup_1.8.1_linux_amd64.apk  # Alpine Linux
```

Substitute the release you downloaded for `1.8.1`, and `arm64` for `amd64` where
applicable. The packages also install the bash, fish, and zsh completion files.

## Verify what you downloaded

Every release ships a cosign-signed `checksums.txt`, an SPDX SBOM per archive,
and SLSA build provenance attested through GitHub OIDC and attached to the
release as `multiple.intoto.jsonl`.

```shell
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp 'https://github.com/nao1215/gup/\.github/workflows/release\.yml@refs/tags/.*' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  checksums.txt
sha256sum --check --ignore-missing checksums.txt
```

```shell
gh attestation verify gup_1.0.0_linux_amd64.tar.gz --repo nao1215/gup
```

```shell
slsa-verifier verify-artifact gup_1.0.0_linux_amd64.tar.gz \
  --provenance-path multiple.intoto.jsonl \
  --source-uri github.com/nao1215/gup \
  --source-tag v1.0.0
```

## Shell completion

```shell
gup completion --install
```

On Linux and macOS that writes bash, fish, and zsh completion into the paths your
shell already reads.

On Windows the same command sets up PowerShell:

```powershell
gup completion --install
. $PROFILE   # or open a new PowerShell window
```

It writes `gup.completion.ps1` beside your PowerShell profile and adds one
guarded dot-source line to the profile, inside a block marked
`# setting for gup command (auto generate)`. The rest of the profile stays as
it was, a missing profile is created, and re-running the command never
duplicates the entry. gup uses `$PROFILE` when it is exported, and
otherwise wires up every profile that already exists under
`Documents\PowerShell` (PowerShell 7) and `Documents\WindowsPowerShell`
(Windows PowerShell 5.1), creating the PowerShell 7 one when neither does. Those
paths resolve under `USERPROFILE`, falling back to `HOME`; with neither set the
command fails and names both.

See [Completion and man pages](/cookbook/#completion-and-man-pages).

## If `gup` runs `git pull --rebase`

oh-my-zsh ships a `gup` alias. Remove or rename it, or bypass it once:

```shell
\gup update
```
