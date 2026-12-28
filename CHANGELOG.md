## Unreleased

### Changed

* gup is in Scoop's main bucket, so `scoop install gup` works without adding a bucket first. The README and the install page now show that one command.

### Fixed

* The usage line of `gup update`, `gup check` and `gup remove` now shows the binary names they accept, e.g. `gup update [BINARY...] [flags]`.

## [v1.12.3](https://github.com/nao1215/gup/compare/v1.12.2...v1.12.3) (2026-12-22)

### Changed

* gup depends on fewer modules. `github.com/hashicorp/go-version`, `github.com/fatih/color`, `github.com/mattn/go-colorable` and `github.com/mattn/go-isatty` are gone, so the Linux binary contains 12 outside modules instead of 16. Output and colors are the same, including in Git Bash and MSYS2 terminals. A Windows console in legacy mode now gets plain text, because gup no longer translates escape sequences for it.

### Fixed

* gup now sees `v2.0.0-beta.hotfix` as newer than `v2.0.0-beta`, as the go command does. When a word was appended to a prerelease like this, gup had the order reversed and called the older version up to date.

## [v1.12.2](https://github.com/nao1215/gup/compare/v1.12.1...v1.12.2) (2026-12-04)

### Fixed

* gup now finds binaries when `GOPATH` lists more than one directory. `go install` writes into the `bin` directory of the first entry, but gup appended `bin` to the whole list (`/a:/b/bin`), so `gup list` said no binaries were installed and `update` and `remove` could not find any. gup now uses the first entry, skipping empty ones, with `:` as the separator on Unix and `;` on Windows.

* gup now reads a `GOBIN` set with `go env -w GOBIN=...`. It used to check the `GOBIN` environment variable only, fall back to `$GOPATH/bin`, and miss every binary that `go install` had put in the configured directory. The environment still comes first, as it does for the go command. `gup update --dry-run` now always points `GOBIN` at its scratch directory, so a configured `GOBIN` cannot receive the dry run's binaries, and afterwards it restores `GOBIN` and `GOPATH` exactly as they were, unset ones included.

* When the go command fails because `GOROOT` points at a Go installation it does not belong to (`cannot find GOROOT directory`, or `compile: version "go1.25.3" does not match go tool version "go1.26.4"`), `gup update` and `gup check` add a hint, also in the `--json` `hint` field: a `GOROOT` left in the shell after upgrading Go is the usual cause, so unset it or point it at the current Go.

## [v1.12.1](https://github.com/nao1215/gup/compare/v1.12.0...v1.12.1) (2026-12-03)

### Fixed

* When `go install` fails after the go command switched to the Go release a module asks for, gup no longer tells you to upgrade Go or set `GOTOOLCHAIN=auto`. The go command prints `requires go >= 1.26.10; switching to go1.26.11` and goes on, so that line is progress, not the cause, but gup took it as a too-old toolchain and printed the toolchain hint over the real error. The hint now appears only when Go is too old and no switch happened (`GOTOOLCHAIN=local`), or when the switch failed with `toolchain not available`.

* A module version holding file names that Go modules do not allow (a quote, semicolon or backquote, reported as `malformed file path ... invalid char`) gets its own hint: no Go release can install that version, and `gup pin` keeps the tool on one that installs until the module is fixed. Before, this failure got either no hint or the toolchain hint above.

## [v1.12.0](https://github.com/nao1215/gup/compare/v1.11.0...v1.12.0) (2026-12-02)

### Fixed

* `gup check` and `gup update` skip a binary whose recorded version is `(devel)`, which is what `go install .` records outside a VCS checkout, instead of failing on it. For such a binary gup asked the module proxy for a module that is usually not published, printed an error and exited 1, even when every other binary was fine. It now prints `skip <name>: local build (devel), ...`, reports `"status": "skipped"` with `latest_version` equal to `current_version` in `--json`, counts it as skipped in the `--quiet` summary, and exits 0. A local build inside a Git checkout records a pseudo-version and is looked up as before, and a pinned local build is still installed at its pin. `gup export` still writes a `(devel)` binary as `latest` and now warns on stderr that `import` will fetch that module path instead of building the local source.

* `gup update` rebuilds a binary that was renamed after `go install` under the name it has. It used to run a plain `go install`, which wrote a second binary under the import path's name, printed the update as done and left the renamed file at the old version, so `gup check` kept reporting it as outdated. The build now goes to a scratch directory inside `$GOBIN` and replaces the renamed file; the file named after the import path is not created or touched. This also covers pinned binaries and a module that moved to a new path. `gup import` installs each entry under its `name` in `gup.json` (dropping or adding `.exe` for the current OS) and rejects a file in which two entries would install to the same file, and `gup migrate` keeps the file name in the new directory.

* The binary name gup expects for an import path ending in a major version suffix, such as `example.com/tool/v2`, is now `tool`, the name `go install` writes, instead of `v2`.

* `gup check go` and `gup update gofmt`, when Go is installed into `$GOBIN`, used to fail with only `unable to check package: no package information`, and naming such a binary next to others dropped it without a word. gup now says why on stderr: `'go' is a command of the Go toolchain (cmd/go); gup does not manage it`, or, for a binary built with `go build main.go`, that it records no module. Exit codes are unchanged.

### Changed

* `gup import` skips an entry whose binary is already in `$GOBIN` under the entry's name, from the same import path, at the recorded version, with the same `build` flags and for the same `GOOS`, `GOARCH` and CPU level, and prints `skip <name>: already installed at <version>`. Running `import` again on a machine that already has the tools used to rebuild every one of them. Entries recorded as `latest` or as a branch are installed as before.

* When some binaries fail in a run of `gup update`, `check`, `import` or `migrate` over more than one, the last line on stderr names them: `gup:ERROR: 2 of 14 failed: tool-a, tool-b`. Before, each error appeared once among the progress lines and only `--quiet` printed a count, so finding the failed tools in a long run meant searching the output. The line is printed with `--quiet` and `--json` as well, and the exit code is unchanged.

* `gup list` on an empty `$GOBIN` now prints its notice (`no binaries are installed under $GOPATH/bin or $GOBIN`) on stderr as a warning instead of on stdout, whether or not stdout is a terminal. stdout holds the list and nothing else, so a script that reads binary names from `gup list` gets no lines instead of the notice. The exit code is still 0. `gup list --json` is unchanged and prints `[]`.

* More end-to-end tests: `gup completion`, `gup version` and `gup man` with no `$HOME`, `$GOBIN`, go command or network, which is how package builds run them; loading the completion with `eval` in bash (and zsh on macOS); `gup completion --install` run twice; `GOFLAGS` and the CPU level variable set for one `gup update` reaching `go install`; and exit codes of `update`, `check`, `version` and `import` checked on Windows too. A unit test fixes the release archive and checksum file names, and the artifact smoke check now fails an archive that is not named `gup_<version>_<os>_<arch>.<ext>` or is missing from `checksums.txt`.

## [v1.11.0](https://github.com/nao1215/gup/compare/v1.10.5...v1.11.0) (2026-12-02)

### Added

* `gup update` and `gup migrate` keep a binary's build flags, and `gup export`/`gup import` carry them to another machine. A tool installed with `go install -tags=netgo,osusergo` used to come back from `gup update` without those tags, and `GOFLAGS` could not give different tools different tags in one run. gup now reads the flags recorded in each binary and passes `-tags`, `-trimpath`, and `-ldflags`/`-gcflags` made only of `-s`/`-w` and `-N`/`-l` to `go install` again. `export` writes them to an optional `build` entry in `gup.json`, `import` installs with them, and `pin`, `unpin` and `update` keep the entry. The file stays schema 1 or 2: v1.10.5 reads it and installs without the flags, and drops the entry if it rewrites the file. `GOOS`, `GOARCH`, the CPU level, `CGO_ENABLED`, `-buildmode`, `-X` and `-buildid` are not carried over, and a `build` entry with anything else is rejected. A flag set in `GOFLAGS` replaces the recorded one, and `GOFLAGS=-tags=` removes the tags. A binary built for another platform is rebuilt as before, and a tool whose module moved to a new path keeps its flags. If a tool does not build with the flags, gup installs it without them, exits 0 and prints a warning on stderr. `--timeout` bounds both builds together, and a timeout during the first one names the command with its flags. No flag is added. A binary whose build info already records such flags, including ones that came from a `GOFLAGS` set only for the original install, is now rebuilt with them, and `gup export` now writes a `build` entry for it, so a `gup.json` kept in version control shows a diff on the next export. Run `go version -m <binary>` to see what a binary records; `go install` it again without the flags, or set `GOFLAGS=-tags=` (or `-trimpath=false`) for one update, to stop carrying them. (#579)

### Changed

* Mutation testing runs gomagi instead of gremlins, over the whole module on every pull request that changes Go code instead of only the changed lines; the run takes about a minute.

* CI uses atago v0.26.3 (through setup-atago v0.1.5) for the end-to-end tests and himorime v0.6.1 (through setup-himorime v0.2.1, which comments on pull requests) for the benchmarks. Mutation testing caps each mutant at 4 GiB of memory, so a mutant that allocates without bound fails as killed instead of taking the runner down.

## [v1.10.5](https://github.com/nao1215/gup/compare/v1.10.4...v1.10.5) (2026-11-19)

### Deprecated

* The Go packages `github.com/nao1215/gup/cmd` and `github.com/nao1215/gup/e2e` are deprecated and will be removed in v2. gup is a command, not a library: the implementation moved to `internal/cmd` and `e2e/internal/osmatrix`, and the two packages now forward to it so that v1 importers keep building. Neither pkg.go.dev nor GitHub lists any importer. The `gup` command, its flags and its output are unchanged.

### Changed

* CI scans the repository with gosec and Trivy (dependency vulnerabilities, committed secrets and misconfigurations) on every pull request, and Trivy also runs daily. Workflow actions are recorded in `.github/workflows/actions.lock`, which CI verifies against the pinned commits.

* Update github.com/gen2brain/beeep to v0.12.0, golang.org/x/mod to v0.43.0, golang.org/x/sys to v0.50.0 and golang.org/x/term to v0.48.0.

* The gitleaks secret scan also runs on pushes to main, so a secret committed without a pull request is still scanned. CI uses atago v0.26.2 for the end-to-end tests, himorime v0.6.0 for the benchmarks and govulncheck v1.10.0.

* Tests compare gup's reading of build information with `go version -m` and its Go version order with `go/version.Compare`, and gremlins mutation testing runs on changed lines and weekly. CI caches the race and release snapshot builds separately, splits the benchmark over three jobs and cancels superseded pull request runs.

## [v1.10.4](https://github.com/nao1215/gup/compare/v1.10.3...v1.10.4) (2026-11-09)

### Fixed

* Release archives include gup's own LICENSE, README.md and CHANGELOG.md again. They had been missing since the shell completions were added to the archives, because listing files there replaces goreleaser's default set. The release smoke check now fails an archive without them.

* Commands now fail when writing their messages fails, including redirected output to a full device. Interactive questions stop before reading input when the question cannot be displayed.

* File cleanup and lock release failures are now returned to callers instead of being discarded, and filesystem inspection failures no longer look like missing symlink targets.

### Changes

* Release archives and Linux packages now include the license texts of linked dependencies under THIRD_PARTY_LICENSES/. CI checks dependency licenses on Linux, Windows, and macOS.

* Update github.com/gen2brain/beeep to v0.11.3.

* Update github.com/mattn/go-colorable to v0.1.16, golang.org/x/mod to v0.42.0, golang.org/x/sys to v0.49.0 and golang.org/x/term to v0.47.0.

## [v1.10.3](https://github.com/nao1215/gup/compare/v1.10.2...v1.10.3) (2026-09-28)

### Bug Fixes

* `gup pin TOOL@VERSION` with more than one `@`, such as `gup pin tool@v1@v1.2.3`, is rejected with `specify the version once`, the error `gup pin tool@v1 v1.2.3` already gave. Only the last `@` split the argument, so the target became `tool@v1` and the command failed with `'tool@v1' is not managed by gup`, which does not name the mistake.

### Changes

* Release artifacts now ship with SLSA build provenance as a release asset (`multiple.intoto.jsonl`), which `slsa-verifier verify-artifact` checks against a downloaded archive, verifying its signature against the Sigstore transparency log. The release run verifies every published archive against it before finishing. The GitHub attestation checked by `gh attestation verify` is still published.

## [v1.10.2](https://github.com/nao1215/gup/compare/v1.10.1...v1.10.2) (2026-09-26)

### Bug Fixes

* `gup update` no longer lowers the Go a binary is built with. It ran `go install` with the local go command, so a binary built with go1.26.6 and updated on a machine with go1.26.4 came back built with go1.26.4, losing the fixes of the newer Go. gup now asks the go command for at least the Go the binary was built with (`GOTOOLCHAIN=<that version>+auto`), which the go command downloads like any toolchain a module requires. This covers every reinstall: a new module version, a Go-only rebuild, a pinned version and `gup migrate`. When `GOTOOLCHAIN` rules out downloads (`local`, `path` or a fixed version), gup keeps that setting and prints a warning that the Go went down. When that Go cannot be downloaded, or the go command's toolchain setting cannot be read, the package fails with an error instead of being rebuilt with the older Go.
* For a binary `gup update` reinstalls from its `latest`, `main` or `master` channel, the Go version it reports, in the line and in `installed_go_version` with `--json`, is now read from the rebuilt binary. gup printed the local Go version, so a binary the go command built with a newer toolchain because its module requires one was shown as built with the older local Go, e.g. `go1.26.8 to go1.26.4` for a binary still built with go1.26.8.

## [v1.10.1](https://github.com/nao1215/gup/compare/v1.10.0...v1.10.1) (2026-09-25)

### Bug Fixes

* A pin now has to name one fixed Go module version. `gup pin` accepted any string that was not empty or a channel keyword, so `gup pin tool v1`, `gup pin tool v1.2`, a branch name such as `release`, a commit hash, or a query such as `>=v1.2.0` was saved, and every later `gup update` ran `go install <path>@<that>`, which the go command resolves to whatever it points at that day: a pin to `v1` installed the newest v1.x.y. `gup pin` and every command that reads or writes `gup.json` (so a hand-edited file cannot bypass it) now accept only a canonical Go module version, checked with golang.org/x/mod: a full `vMAJOR.MINOR.PATCH`, optionally with a prerelease, `+incompatible` for major version 2 or later, or a well-formed pseudo-version, which is how to pin a commit. The check is still syntactic and offline, so it needs neither the network nor the go command. An existing `gup.json` with such a pin now makes `update`, `import`, `check` and the other readers fail with the file, the tool, the value and the fix (set the entry's `version` to a full version or pseudo-version, or its `channel` to `latest` to unpin it), instead of installing it; gup never falls back to `@latest` or unpins on its own.

## [v1.10.0](https://github.com/nao1215/gup/compare/v1.9.4...v1.10.0) (2026-09-22)

### Bug Fixes

* `gup update --exclude ...` on a machine with no Go binaries exits 0, the same first-run success it is without `--exclude`, and excluding every installed binary is reported as nothing to update (exit 0) rather than a usage error ([#422](https://github.com/nao1215/gup/issues/422)). `--exclude` is a filter: it only takes binaries away, so what it leaves cannot be the user's mistake. The exit 1 mattered most to [Topgrade](https://github.com/topgrade-rs/topgrade), which passes the user's `gup_exclude` list on every machine and reports the whole Go step as failed on a non-zero exit, so a fresh machine with gup installed from a package manager and an exclude list failed every run. Naming a binary that is not installed as a positional target is still a usage error.
* `gup import` of a `gup.json` with no packages succeeds as a no-op and names the file it read, instead of failing with `unable to import package: no package information`. That is the file `gup export` writes on an empty `$GOBIN`, so the export/import round trip now holds there too ([#422](https://github.com/nao1215/gup/issues/422)). Thanks to [@pentaoa](https://github.com/pentaoa), who proposed this fix first in [#477](https://github.com/nao1215/gup/pull/477).

### Changes

* A binary name that matches nothing now comes with the closest installed name when there is a likely one, found by edit distance with adjacent swaps counted as one typo: `not found 'lazygti' ...; did you mean 'lazygit'?` for `update` and `check` targets, and `--exclude 'lazygti' matches no installed binary; did you mean 'lazygit'?` on STDERR for `update --exclude`, where a typo would otherwise update the very tool it meant to hold back. An excluded name with nothing close stays silent, so an exclude list shared between machines does not warn on every run.

## [v1.9.4](https://github.com/nao1215/gup/compare/v1.9.3...v1.9.4) (2026-09-21)

### Changes

* Building from source now needs Go 1.26 or newer (was 1.25). The golang.org/x/sys and golang.org/x/term releases this update takes declare `go 1.26.0`, and Go 1.26 and 1.27 are the two releases the Go team still supports. Prebuilt binaries and packages are unaffected.

## [v1.9.3](https://github.com/nao1215/gup/compare/v1.9.2...v1.9.3) (2026-09-16)

### Bug Fixes

* `gup update --dry-run` and `gup import --dry-run` remove their temporary directory again when `$GOBIN` is unset, instead of failing at the end with `temporary directory for dry run remains: unlinkat ...: permission denied` and leaving a whole module cache behind in `$TMPDIR` ([#488](https://github.com/nao1215/gup/issues/488)). Without `$GOBIN`, a dry run points `$GOPATH` at the temporary directory so nothing is installed into the real one, which also puts the module cache there, and the go command extracts every module read-only. `os.RemoveAll` cannot unlink an entry of a read-only directory, so the removal stopped at the first module. gup now restores the owner's write bits across that tree first, the way `go clean -modcache` does, without following symbolic links out of it. A shared `GOMODCACHE` or a set `$GOBIN` never put the cache there, which is why the end-to-end suite, which sets both, never saw it; it now has a scenario with neither.

## [v1.9.2](https://github.com/nao1215/gup/compare/v1.9.1...v1.9.2) (2026-09-12)

### Bug Fixes

* `gup remove <tool> < /dev/null` refuses up front and names `--force`, instead of printing the confirmation prompt and then failing on the EOF that comes straight back. Whether a confirmation may be asked for was decided from stdin's file mode, and `/dev/null` carries the same `ModeDevice|ModeCharDevice` bits a terminal does, so the guard added for a non-TTY stdin never fired for it. The distinction between a terminal and any other character device exists only in the kernel, and gup now asks it. A redirect from a regular file or a pipe was already refused correctly; a device file was the one shape that reached the prompt.
* The Scoop bucket is gone, and `scoop bucket add nao1215 https://github.com/nao1215/gup` no longer has anything to install. It reached nobody: a bucket hosted in its own repository is not in Scoop's known-bucket list, so `scoop search gup` never found it, and getting to it meant reading gup's README, already using Scoop, and preferring it to winget. Meanwhile Windows users were being served without it — v1.8.1's Windows archives were downloaded 113 times while the bucket held no gup manifest at all, because the first one only shipped with v1.9.1. Against that, it was the only publishing step a release could not finish on its own, and it is what failed v1.9.0 partway through, costing that tag the build provenance it can never be given now. `winget install --id nao1215.gup` and the release archives are unaffected, and anyone who added the bucket can drop it with `scoop bucket rm nao1215`.

## [v1.9.1](https://github.com/nao1215/gup/compare/v1.9.0...v1.9.1) (2026-08-31)

### Bug Fixes

* v1.9.0's artifacts carry no build provenance, and this release is how that is put right. Nothing about v1.9.0's binaries is in doubt - `checksums.txt` and its cosign signature verify as always, and the SBOMs are attached - but the attestation step never ran, so `gh attestation verify` has nothing to check against for that tag and the release notes' promise of build provenance does not hold for it. Provenance is a claim the workflow run that produced an artifact makes about it, and that run has ended, so v1.9.0's binaries cannot be given one that says anything about how they were built. v1.9.1 builds the same code again and attests that.
* The release publishes its Scoop manifest again. `bucket/gup.json` was committed straight to `main`, which is protected with admin enforcement, so v1.9.0's release job was refused with "Changes must be made through a pull request" — after the release itself had published, and before the step that attests build provenance, which therefore never ran. The Scoop bucket had been added since the previous tag, so v1.9.0 was the first release to exercise it. The manifest now arrives as a `scoop-gup-<version>` pull request, opened by a personal access token rather than the workflow's own: GitHub starts no workflow runs for events that token causes, so a pull request it opened would have every required check reported as never-run and could not be merged by anyone.

## [v1.9.0](https://github.com/nao1215/gup/compare/v1.8.1...v1.9.0) (2026-08-31)

### Features

* The commands that change state — `update`, `import`, `export`, `remove`, `migrate`, `pin`, `unpin` — now take a lock on every resource the operation involves, so a second gup refuses to start rather than interleaving with the first and losing one of the two results. That includes resources a command only reads when what it writes is derived from them: `export` and `pin` lock the `$GOBIN` they describe, and `migrate` locks `BEFORE_PATH` as well as `AFTER_PATH`, because a `gup remove` running halfway through the scan would otherwise produce a result describing a tool set that never existed. Locks are scoped to the resource (a `$GOBIN`, a `gup.json`) rather than to the config directory, so processes started from different config directories still serialize over a shared `$GOBIN` or a shared `--file`. Read-only commands and `--dry-run` runs take no lock and never wait.
* The lock is the operating system's own — `flock` on Linux and macOS, `LockFileEx` on Windows — held on a file gup keeps open for as long as it holds the resource. It is therefore released by the kernel the moment the holding process ends, however it ends: a gup killed with `kill -9`, a machine that lost power mid-update, or a lock file copied from another machine blocks nothing, and there is never a stale lock for anyone to delete by hand. `gup` leaves the empty `.gup.lock` / `gup.json.lock` file in place between runs on purpose — deleting a file another gup may already have opened is what would let two processes lock two different files at one path.
* `gup completion --install` sets up PowerShell completion on Windows instead of refusing and printing three manual steps. PowerShell has no completion directory the way bash, fish and zsh do, so gup writes `gup.completion.ps1` beside your profile and dot-sources it from one marked block in the profile itself. Nothing outside the markers is touched, a re-run replaces the block in place rather than appending a second copy, and the dot-source is guarded so a profile copied to a machine without gup still opens a working shell. Which profile it is matters more than it looks: PowerShell 5.1 and 7 read different paths, so gup honors an exported `$PROFILE`, otherwise prefers whichever standard location already has one (including a OneDrive-redirected `Documents`), and creates the PowerShell 7 path only when there is nothing to prefer.

### Bug Fixes

* `gup remove .gup.lock --force` no longer deletes gup's own lock file. `.gup.lock` is now a reserved name that `gup remove` refuses on every platform. Removing it did not free the running command's lock — that lives on an open descriptor — but it freed the *name*, so the next gup created its own file there and locked that instead, and two commands rewrote one `$GOBIN` each believing it had exclusive access.
* A lock file is never opened through a symbolic link. gup truncates its lock file to record who holds it, so a lock path replaced with a link — `gup.json.lock` pointing at any file gup can write — used to empty that file, with the command reporting success. The lock path is now opened with the operating system's own no-follow open (`O_NOFOLLOW` on Linux and macOS, `FILE_FLAG_OPEN_REPARSE_POINT` on Windows), which refuses the link inside the open rather than after a check something could race, and the file kind is read back from the descriptor so a FIFO or a device at the lock path is refused too.
* A lock file is never taken on a file that has another name. A symbolic link at the lock path is refused inside the open, but a *hard* link is not a link an open can see through: `gup.json.lock` made a second name for `gup.json` lands on an ordinary regular file, passes every check a symlink fails, and gup then truncates it to record who holds the lock — emptying the user's config, writing owner JSON over it, and reporting success. It also left the lock held on the config file's own inode, which the next atomic rewrite of `gup.json` orphans, so the lock stopped naming the resource it guarded. gup now refuses a lock path whose file has more than one name (`st_nlink` on Linux and macOS, `NumberOfLinks` on Windows, both read from the open descriptor rather than from the path), because a lock file gup created has exactly one. Two spellings that reach one file — a symlinked directory, a `$GOBIN` capitalized differently — are still one lock, not a refusal.
* `gup remove` refuses gup's lock file by the file it reaches, not only by the name typed. The name check was a string comparison, and a name reaches a file in ways a string comparison does not cover: Windows strips trailing dots and spaces before the filesystem sees the name (so `.gup.lock.` *is* `.gup.lock`, and `$GOEXE=.` made gup compose that spelling itself), NTFS answers to an 8.3 alias, and a hard link is a second name by construction. The last question asked before the delete is now whether the file is the lock file. The name check also folds trailing dots and spaces on every platform, so the refusal reads the same everywhere.
* Two names for one resource are one lock. Locks were deduplicated by path string, so `gup migrate BEFORE AFTER` with `AFTER` a symlink to `BEFORE` — or a `$GOBIN` spelled two ways on the case-insensitive filesystems macOS and Windows use — put the same file in the set twice: gup took the kernel lock, asked for the same file again on a second descriptor, waited out the whole timeout and reported *itself* as another gup process, so the command could never succeed. A lock is now identified by the filesystem's identity for the file (`st_dev`/`st_ino`, the volume serial and file index on Windows) rather than by its path, and a set of them is taken in the order of those identities — the one order every gup agrees on however each of them spelled the paths. Ordering by the sorted paths only held while two processes spelled them alike: a `$GOBIN` reached as `/home/you/go/bin` by one and through a symlinked home by another sorted the pair in opposite orders, so each took the resource the other was waiting for and both ended in a busy error over a contention that was theirs alone.
* The lock guarding a `gup.json` follows the file, not the spelling of `--file`. The lock is a neighboring file named after the resource, so the name gup was given decided which file the lock was — and one file answers to many names. On Windows, NTFS keeps an 8.3 alias for every long name (`GUP~1.JSO`, whose lock would be `GUP~1.JSO.lock`), and Win32 strips trailing dots and spaces before the filesystem sees a name, so `--file gup.json.` wrote `gup.json` while locking `gup.json..lock`, which has no trailing dot to strip and is a different file. Either way two gups rewrote one configuration, each holding a lock the other could not see, and one of the two results was lost with nothing left to see. `--file` is now resolved to the single name the operating system agrees the file has (`GetFinalPathNameByHandle` on Windows) before the lock is derived from it. A hard link is the one alias with no such name — the two are equally real — so a `--file` whose file has a second name is refused rather than locked at a name that only sometimes means it; gup could not have rewritten it correctly either, because the atomic rename that replaces `gup.json` breaks the link.
* A command whose lock target cannot be worked out no longer runs unlocked. Failing to create the directory a lock lives in — a parent that refuses the mkdir, a read-only filesystem, a full disk — was treated as "nothing to guard", and the command then ran to completion with no lock at all, which is precisely the case where another gup may be creating or already holding that same `$GOBIN`. That is now an error. A path that can never *be* a directory (a regular file where `$GOBIN` or `AFTER_PATH` should be) is still left to the command, which reports it better than a lock error would and writes nothing either way.
* A read-only `gup.json` on Windows is replaced in place rather than moved aside. gup's readers take no lock, on the promise that a write is an atomic rename - `gup check`, `gup list` and `gup import` see either the whole previous file or the whole next one. The fallback for a destination that refuses to be replaced moved the old file away first, so `gup.json` did not exist in between and an unlocked reader landing there read it as "no config". The read-only bit is now cleared for the length of one rename and put back on the file that replaces it, so the file is continuously present and the read-only intent survives the write instead of being silently dropped.
* `gup check` and `gup update` no longer treat a Go toolchain suffix as a version difference. `-X:nodwarf5` and `-X:jsonv2` are toolchain metadata rather than part of the Go release version, and reading them as SemVer prerelease identifiers reported binaries as out of date and rebuilt them for nothing. (#447)

### Documentation

* Document `brew install gup` from homebrew-core alongside the tap, and the AUR packages (`gup`, `gup-bin`) and the nixpkgs `gogup` attribute. (#453)
* Note the [Topgrade](https://github.com/topgrade-rs/topgrade) integration, which runs gup as one of the updaters it drives. (#452)
* Credit the people who package gup outside this repository, so the channels gup does not publish itself have a name attached. (#459)
* Drop the translated READMEs and the Star History chart. The translations had drifted from the English one release by release, and a README that is wrong in four languages is worse than one that is right in one; the [documentation site](https://nao1215.github.io/gup/) is where the long-form material lives now. (#449)
* Make punctuation visible in the documentation site's dark mode. (#451)
* Add hpsbranco to the contributor list. (#448)

## [v1.8.1](https://github.com/nao1215/gup/compare/v1.8.0...v1.8.1) (2026-08-15)

### Features

* Windows installs are published to winget from the release. `nao1215.gup` already existed in the community repository, but a third-party bot submitted the manifests on its own schedule and missed v1.5.1, v1.6.0, and v1.7.0 outright; v1.8.0 arrived five days after the tag carrying v1.7.1's release notes. A tagged release now generates the manifests and opens the pull request against microsoft/winget-pkgs itself, so `winget install --id nao1215.gup` tracks the release page. The identifier is unchanged, so nothing changes for anyone who already installed gup that way. (#445)

## [v1.8.0](https://github.com/nao1215/gup/compare/v1.7.1...v1.8.0) (2026-08-09)

### Features

* Add a documentation website at [nao1215.github.io/gup](https://nao1215.github.io/gup/), built and deployed from the repository via GitHub Pages. (#432)
* `gup --help` now prints the documentation and GitHub Sponsors links. (#433)
* `gup migrate` completes its positional arguments: directories while `BEFORE_PATH` and `AFTER_PATH` are being typed, then the binaries that actually live under the given `BEFORE_PATH`. (#438, #439)

### Bug Fixes

* Toolchain commands such as `go` and `gofmt` are skipped by their `cmd/...` import path, not only by their missing main module. Installing Go through mise and similar tools places them in `$GOBIN`, where gup used to try to reinstall them with `go install cmd/go@latest`. (#206, #413)
* `gup pin` and `gup unpin` complete a binary name only where one can still be accepted: not for pin's `VERSION`, and not past unpin's single argument. (#438)
* `--timeout` no longer completes file names; a duration is not a path. (#438, #439)
* Correct the license shown in the website footer. (#434)

### Documentation

* Document the [aqua](https://aquaproj.github.io/) installation method in all translated READMEs. (#415)
* Update the repository badges. (#424)

### Tests

* Replace the ShellSpec end-to-end suite with [atago](https://github.com/nao1215/atago)-driven specs that run the real CLI against a self-contained offline module proxy, and extend them with pty and snapshot scenarios. (#418, #421, #427, #428, #429, #430)
* Combine unit and end-to-end coverage into a single report and raise the acceptable threshold to 90%. (#419, #420)

### Chore

* Bump `actions/attest-build-provenance` from 4.1.0 to 4.1.1, `golangci/golangci-lint-action` from 9.2.1 to 9.3.0, `goreleaser/goreleaser-action` from 7.2.2 to 7.2.3, `actions/setup-go` from 6.5.0 to 7.0.0, `reviewdog/action-actionlint` from 1.72.0 to 1.73.0, `actions/checkout` from 7.0.0 to 7.0.1, `k1LoW/octocov-action` from 1.5.1 to 1.5.2, `actions/configure-pages` from 5 to 6, `actions/deploy-pages` from 4 to 5, and `actions/upload-pages-artifact` from 3 to 5.

## [v1.7.1](https://github.com/nao1215/gup/compare/v1.7.0...v1.7.1) (2026-06-26)

### Bug Fixes

* `gup export` now preserves channels saved under an alternate config file (`--output`) instead of dropping them when exporting back to a non-default `gup.json`. (#411)
* `gup` validates an auto-detected `gup.json` on otherwise empty environments so a malformed config fails fast rather than being silently ignored. (#410)
* A missing `$GOBIN` directory is treated as an empty environment instead of an error. (#409)
* Generated manpages now respect the process umask when their permissions are set, and are written atomically so a crash can never leave a truncated page behind. (#407, #408)
* `gup import` rejects directory paths explicitly instead of failing later with an opaque error. (#406)
* The `gup bug-report` browser launch no longer reports false success when the browser open times out. (#405)
* Atomic config writes preserve a symlinked `gup.json` (writing through the link rather than replacing it), and completion-file writes preserve dangling symlinks; completion files and `.zshrc` are written atomically. (#402, #403, #404)
* Completion install rejects relative `XDG_*` and `ZDOTDIR` paths rather than resolving them against the wrong base. (#401)
* Human-readable output stays consistent with `--ignore-go-update`. (#400)
* `gup` fails fast when an auto-detected `gup.json` is a directory. (#399)
* `gup list`, `gup export`, and `gup pin` no longer require the `go` command for local-only work.
* `gup migrate --dry-run` validates that `AFTER_PATH` is creatable so a dry run surfaces the same failure a real run would.
* `gup remove` treats a failed confirmation read as an error instead of a silent cancel.
* The shared `Printer` serializes writes across parallel workers so concurrent output is no longer interleaved. (#393)
* `gup.json` persists the version for the effective channel when merging packages.

### Code Refactoring

* Thread a `Printer` through all commands and inject it via Cobra's `SetOut`/`SetErr` instead of redirecting `os.Stdout`, and inject `update`/`check` operations and other dependencies instead of mutating global seams. No user-visible behavior change. (#393)
* Internal cleanups across `cmd`, `goutil`, `configstate`, and `completion` (shared empty-environment and progress-rendering helpers, centralized Cobra flag-registration panics, version-display separation, per-shell completion sync, and a split of the monolithic `configstate` file). No user-visible behavior change.

### Chore

* Bump `sigstore/cosign-installer` from 3.9.1 to 4.1.2.

## [v1.7.0](https://github.com/nao1215/gup/compare/v1.6.0...v1.7.0) (2026-06-25)

### Features

* Add version pinning. `gup pin <tool> <version>` (also `gup pin <tool>@<version>`) records a tool in `gup.json` under a new `pinned` channel with a concrete version, and `gup unpin <tool>` clears it. `gup update` installs a pinned tool at its exact version with `go install <import_path>@<version>` (never `@latest`), keeps it there, and reinstalls it only when the installed version differs or the Go toolchain changed (suppressible with `--ignore-go-update`), while unpinned tools still update in parallel. `gup check` reports `pinned`/`pin-mismatch` without querying `@latest`, and `--json` gains a `pinned_version` field and the `pinned`/`pin-mismatch` statuses. Pinned state is preserved across `export`/`import`. (#384)

### Bug Fixes

* `gup.json` now uses `schema_version` `2` only when a package is pinned and otherwise stays at `1`, so older gup releases keep reading pin-free configs; channels are parsed strictly so an unknown channel, a `pinned` entry without a concrete version, or `channel: "pinned"` under `schema_version: 1` fails fast instead of being silently downgraded to `@latest`. (#384)

### Code Refactoring

* Split the `internal/goutil` monolith into concern-focused files and reuse `internal/parallel.Run` for package-information collection. No user-visible behavior change. (#380)
* Consolidate the `update`/`check` flag parsing into `parseUpdateFlags`/`parseCheckFlags` so a flag error is handled in one place. No user-visible behavior change. (#381)

### Docs

* Refresh the README introduction and structure, rewrite `SECURITY.md` to fit gup, split the `go tool` comparison into its own section, fold the benchmark result into the feature-comparison table, and mirror the version-pinning documentation across all translated READMEs. (#383, #384)

### CI

* Pin GitHub Actions to commit SHAs, disable persisted checkout credentials, and cache the release smoke build. (#383)

## [v1.6.0](https://github.com/nao1215/gup/compare/v1.5.1...v1.6.0) (2026-06-24)

### Features

* `gup update` and `gup check` now turn the Go toolchain's failure output into a short, actionable next-step hint printed on STDERR right after the error (and exposed as a per-package `hint` field in `--json` output). Hints cover module renames/major-version moves, relocated commands, `go.mod` `replace` directives, binaries not installed via `go install`, missing branch/tag for the selected channel, unresolvable/private/deleted repositories, SSH/auth and network/proxy errors, and an out-of-date Go toolchain. gup stays silent when it has nothing reliable to add (e.g. a timeout, whose message already names the remedy). (#378)

### Bug Fixes

* `gup update` and `gup check` no longer mislabel a binary that exists in `$GOBIN` but whose build info cannot be read (or that was not installed by `go install`) as "not found": such a binary is reported as unreadable, not missing. The "not found" notice is now derived from the installed binary paths rather than the resolved packages. (#378)
* `gup update` no longer prints two "not found" notices for the same name when it is supplied both as a positional target and in `--main`/`--master`/`--latest`; the duplicate channel-flag notice is suppressed once the name has already been reported. (#378)

### Code Refactoring

* Extract package selection, online-version caching, and the parallel worker pool out of the `cmd/` layer into new reusable `internal/pkgselect`, `internal/vercache`, and `internal/parallel` packages, keeping `cmd/` a thin wiring/output shell. No user-visible behavior change. (#377)
* Replace the archived `github.com/pkg/errors` dependency with the standard library `errors`/`fmt`. No user-visible behavior change. (#376)

### CI

* Tighten the golangci-lint configuration and modernize the codebase for Go 1.25. (#376)

## [v1.5.1](https://github.com/nao1215/gup/compare/v1.5.0...v1.5.1) (2026-06-23)

### Bug Fixes

* `gup check`, `gup update`, and `gup list --json` now fail fast when the resolved `gup.json` is malformed or has an unsupported `schema_version`, instead of silently falling back to `@latest`, and reject a directory passed where a `gup.json` file is expected instead of clobbering it. (#370)
* `--json` output for the parallel commands (`check`/`update`/`import`/`migrate`) is now emitted in the original input order, making machine-readable output deterministic across runs without changing exit codes, status values, or error semantics. (#371)
* `gup completion --install` now honors `XDG_DATA_HOME` (bash), `XDG_CONFIG_HOME` (fish), and `ZDOTDIR` (zsh) when choosing where to write completion files and the `.zshrc` snippet. (#372)
* `gup completion --install` now repairs a deleted, stale, or hand-broken zsh `.zshrc` fpath block on re-install instead of leaving zsh completion broken; an already-correct block is left byte-for-byte unchanged. (#373)
* Fix a config data-loss case in `gup update`: persisting `gup.json` after a binary rename that kept the same `import_path` could drop the package from the saved config entirely. (#374)

### Code Refactoring

* Centralize the config/state logic that was spread across the `cmd/` commands into a new `internal/configstate` package (config-path resolution, update-channel resolution/merge, and persistence) and unify binary-name matching in `internal/binname`, so `update`/`check`/`list`/`export` interpret the same `gup.json` entry through one consistent package-identity model. No user-visible behavior change. (#374)

### CI

* Generate sigstore bundles during release signing. (#363)

## [v1.5.0](https://github.com/nao1215/gup/compare/v1.4.0...v1.5.0) (2026-06-22)

### Features

* Add a `--file`/`-f` flag to `check` and `update` to select which `gup.json` to read saved update channels from (and write back to, for `update`), consistent with `import`/`export`. (#342)

### Changes

* Treat an empty global environment (no binaries installed by `go install` yet) as a normal first-run condition rather than an error: `list`, `check`, `export`, and `update` now exit 0. `list`/`check`/`update` print an informational note (or emit a valid empty `[]` in `--json` mode), and `export` writes an empty `gup.json`. Naming a non-existent binary or excluding everything is still treated as a usage error (exit 1). (#350)

### Bug Fixes

* `gup update --main` and `check` now fall back from `@main` to `@master` only when the `main` branch does not exist. Build, network, proxy, authentication, timeout, and cancellation failures on `@main` are surfaced as-is instead of silently installing `@master`. (#340)
* `gup export` now preserves each package's saved update channel (`latest`/`main`/`master`) regardless of `--file`/`--output`. Channels are always resolved from the canonical user-level `gup.json`, matched by `import_path` first (with Windows `.exe` name differences normalized), so exporting to a new destination no longer resets channels to `latest`. (#341)
* `gup check` and `gup update` now fail fast when both the user-level `gup.json` and `./gup.json` exist and `--file` is omitted, instead of silently picking one — matching the existing `gup import` behavior. (#342)
* `gup completion --install` now exits non-zero when a completion file cannot be written (previously it could print an error but still exit 0), and fails fast with a clear message when `HOME` is unset instead of writing completion files into relative paths under the current directory. (#343)
* `gup man` now creates the target `man1` directory when it does not exist (e.g. for a valid custom `MANPATH`) instead of failing, and reports a clear error for unwritable targets. (#344)
* `gup bug-report` no longer pre-fills a generic placeholder issue title (so reports are less likely to be filed with an empty/placeholder title), now includes the OS alongside the gup version in the generated body, and its help text no longer claims to include broader system information than is actually present. The bug-report issue template is aligned with the command. (#345)
* `gup update --file <path>` now persists update channels and rename bookkeeping to the explicitly named file even when it does not exist yet, instead of silently writing them to the user-level `gup.json`. The export-side saved-channel matching also normalizes the `.exe`/`.EXE` suffix case-insensitively so hand-edited or upper-cased config entries keep their channel. (#358)

### Documentation

* Fix the Homebrew install command in the README to the correct tap form `brew install nao1215/tap/gup`, and rewrite the feature-comparison table so the force-reinstall row is command-scoped (`update` never reinstalls up-to-date binaries; `migrate --force` reinstalls when the target already exists), removing the previously misleading row. (#349)
* Sync the newer feature sections into all translated READMEs (`doc/{ja,ru,zh-cn,ko,es,fr}`): Quiet output (`--quiet`/`-q`), machine-readable JSON output (`--json`), disable-colorized output (`NO_COLOR`/`--no-color`), and the feature-comparison table; remove the stale `v1.0.0` breaking-change note. `doc_sync_test.go` now guards these sections so future drift fails CI. (#339)
* Finish syncing the translated READMEs with the English source: the config-resolution rules (`import`/`check`/`update` fail-fast on an ambiguous `gup.json`, and `export` always resolving saved channels from the canonical user-level config), the empty-environment behavior, `man` honoring `MANPATH`, and `completion --install` requiring `HOME`. (#359)

### Tests

* Add an offline end-to-end test suite (ShellSpec) under `e2e/` that exercises the real `gup` binary in an isolated temp `HOME`/`XDG_CONFIG_HOME`/`GOBIN`, with no network access. It covers `list`, `export --output`, `import --file`, `migrate`, and non-TTY `remove`. Run it with `make e2e`; it also runs in CI (`.github/workflows/e2e.yml`). (#346)
* Extend the offline E2E suite to cover real `check` and `update` flows through the actual `go` toolchain against a self-contained local module proxy (`e2e/testproxy`): up-to-date vs. update-available, installing a newer version, `--main` success, `@main`→`@master` fallback only on branch-not-found, and no fallback when `@main` exists but fails to build. (#347)
* Strengthen the README-sync test to assert the `MANPATH` and `HOME` payloads verbatim across every translation, and extend the E2E suite to cover `update --file` persisting the channel to a not-yet-existing destination and the multiple-`gup.json` ambiguity fail-fast. (#359)

### CI

* Smoke-test the GoReleaser artifacts before publishing a release: the release workflow now builds a snapshot and runs `scripts/smoke_artifacts.sh` (extracted archive runs `gup --version`, every archive ships the completion files, and the Linux `.deb` installs and runs) before the real `goreleaser release`, so a packaging regression blocks publication. A `Release Smoke` workflow runs the same check on every PR. (#348)

## [v1.4.0](https://github.com/nao1215/gup/compare/v1.3.1...v1.4.0) (2026-06-22)

### Features

* Add a top-level `--version`/`-V` flag in addition to the existing `gup version` subcommand. (#326)
* Add a `--quiet`/`-q` output mode to `check` and `update` that hides the up-to-date lines and prints only changed/updatable binaries, failures, and a one-line summary. Errors still go to STDERR. (#290)
* Respect the [`NO_COLOR`](https://no-color.org/) environment variable and add a `--no-color` flag to disable colorized output. (#309)
* Show concise, actionable guidance (the correct usage line) when a required argument is missing, instead of dumping the full help. (#324)

### Bug Fixes

* `gup remove` now fails fast with a clear message in non-interactive execution (when stdin is not a TTY, e.g. CI or a pipe) instead of blocking on stdin or surfacing a raw `EOF`. `--force` still skips confirmation. (#323)
* Normalize an `unknown`/`(devel)`/empty binary version to `latest` before persisting it to `gup.json`, so later `gup update` runs resolve the package correctly. (#300)
* Classify binaries by their main module path instead of a dotless-import-path heuristic, fixing the misclassification of tools whose host has no dot (e.g. internal registries). (#299)

### Documentation

* Sync the Benchmark, release-integrity, and Migrate sections into all five translated READMEs, and add a test that fails when a translation is missing one of these sections. (#306)
* Document the top-level `--version` flag, the non-TTY `remove` behavior, and the `--json`/`--quiet` precedence in the README.

### Tests

* Add a helper-process test seam for `goExe`-based subprocess calls, plus property-based tests for version comparison, name normalization, and config round-trip. (#301, #305)
* Cover parallel-execution invariants: result count, timeout isolation, and CPU clamping. (#304)
* Make `config_file` rename injectable and cover the backup-swap restore-failure worst case. (#302)
* Add a property-based test for the path-traversal guard in `gup remove`. (#303)

### Others

* Tidy help-text consistency (flag-description casing, `Short` punctuation, example indentation) and give the non-interactive `remove` error a labeled STDERR message.

## [v1.3.1](https://github.com/nao1215/gup/compare/v1.3.0...v1.3.1) (2026-06-21)

### Bug Fixes

* The per-package `--timeout` added in v1.3.0 is now opt-in and disabled by default (default `0`), so a slow but healthy `go install` is no longer killed as a timeout; this restores the pre-v1.3.0 behavior. Pass `--timeout 5m` (or any duration) to re-enable a bound. (#318)
* When a `--timeout` bound is hit, the error now names the exact command to rerun (`go install <path>@<version>` or `go list -m <module>@<ref>`) and hints at `--timeout`, so a slow build is easy to diagnose. (#318)
* `gup update` now decides whether to skip a package using its resolved update channel, so binaries tracked on `@main`/`@master` are no longer skipped or updated based on `@latest`. (#292)
* `gup update --json` keeps STDOUT valid JSON when `--exclude` is used, instead of leaking a human-readable "Exclude ..." line that broke machine-readable output. (#291)
* When the installed Go version cannot be detected, gup disables the Go-version comparison for that run (and warns once) instead of treating every binary as outdated and reinstalling all of them. (#296)
* Dry-run mode now always removes its temporary directory, even when restoring `GOBIN`/`GOPATH` fails, and runs cleanup via `defer` so it is panic-safe. (#297)
* A killed `go install`/`go list` subprocess that writes nothing to stderr now reports a cause (e.g. `signal: killed`) instead of an empty error message. (#298)

## [v1.3.0](https://github.com/nao1215/gup/compare/v1.2.0...v1.3.0) (2026-06-21)

### Features

* Add a per-package `--timeout` to `update`, `check`, `import`, and `migrate` so a stuck `go` subprocess fails instead of hanging forever (default `5m`; `--timeout 0` disables). Signal-based cancellation still aborts in-flight work, and timeouts are reported distinctly from cancellations.

### Bug Fixes

* `gup import` now fails with a clear error when both the user-level `gup.json` and `./gup.json` exist and `--file` is omitted, instead of silently picking one.
* Read-only commands (`gup version`, `gup help`, `gup completion <shell>`) no longer create notification asset files under the user profile at startup; icons are deployed lazily only when a desktop notification is actually sent.
* `gup completion --install` now returns a clear error on Windows (where it was a silent no-op) and points users to `gup completion powershell` for stdout generation.

### Performance

* `list`, `export`, and `migrate` no longer run the `go version` subprocess they never used, cutting their package scan by up to ~97% on small `$GOBIN` sets.
* Added a measurement-driven performance investigation in [doc/performance.md](./doc/performance.md), including a reproducible harness and optimizations that were measured and explicitly rejected (e.g. batching `go list -m`, which was slower than the existing parallel resolution).

### Code Refactoring

* Extracted a shared package-operation engine (cancellation, worker-pool execution, per-package result reporting) used by `update`, `check`, `import`, and `migrate`, shrinking the command files without changing behavior.

### Docs

* Added a benchmark table comparing `gup` with `go-global-update` and a sequential `go install` loop, and replaced the v1.0.0 breaking-change note with it.
* Replaced the static `gup update` example and `gup list` screenshot with VHS-recorded GIFs.

### Others

* Restored a clean `golangci-lint` baseline (goconst/nolintlint/govet) and made `golangci-lint` an enforced CI gate; aligned the module with its declared `go1.25` policy by dropping a `go1.26`-constrained dependency.
* Added focused tests for the platform-dependent `internal/completion`, `internal/assets`, and `internal/notify` packages.

## [v1.2.0](https://github.com/nao1215/gup/compare/v1.1.4...v1.2.0) (2026-06-05)

### Features

* Add `gup migrate BEFORE_PATH AFTER_PATH [BINARY...]` subcommand to reinstall `go install` binaries from one `$GOBIN` directory into another
  * Reinstalls using the exact `import path@version` recorded in each binary's build info (no implicit upgrade to `@latest`)
  * Add-only semantics: never deletes files in `AFTER_PATH`, skips binaries that already exist there unless `--force` is given
  * Refuses to run when `BEFORE_PATH` and `AFTER_PATH` resolve to the same directory, and never mutates the filesystem on a validation failure
  * Skips binaries with no resolvable import path, `command-line-arguments` builds, and `devel`/`(devel)` versions instead of upgrading them
  * Follows module-path renames, warns about missing targets, and supports `--dry-run`, `--notify`, `--jobs`, and `--force` (parallelized like `import`/`update`)
  * Useful when a Go version manager such as `mise` changes the real path of `$GOBIN` per Go version

### Docs

* Replace the static README screenshot with a `gup update` GIF recorded via VHS and document the `gup migrate` use case (including `mise`)

### Build

* Bump `github.com/hashicorp/go-version` from 1.8.0 to 1.9.0
* Bump `github.com/mattn/go-colorable` from 0.1.14 to 0.1.15
* Bump `gitleaks/gitleaks-action` from 2 to 3

### Tests

* Add table-driven tests for `migrate` covering path validation, add-only/force semantics, binary filtering, skip conditions, module-path-mismatch retry, dry-run, and `--jobs` boundaries

## [v1.1.4](https://github.com/nao1215/gup/compare/v1.1.3...v1.1.4) (2026-03-22)

### Build

* Bump minimum Go version from 1.24 to 1.25
* Add Go 1.26 to CI test matrix
* Bump `github.com/fatih/color` from 1.18.0 to 1.19.0

## [v1.1.3](https://github.com/nao1215/gup/compare/v1.1.2...v1.1.3) (2026-02-23)

### Fixes

* Harden browser launch behavior in `bug-report` with command timeout/wait handling
* Make interactive confirmation flow iterative and robust against repeated invalid input
* Strengthen `remove` target validation and normalization (including Windows-specific suffix handling)
* Improve `man` generation success logging and config swap error reporting in failure recovery paths
* Fix Windows `remove` regression test expectation and resolve `-race` failure in `bug-report` fallback output test

### Build

* Bump `goreleaser/goreleaser-action` from v6 to v7

### Docs

* Highlight installation availability via winget, mise, and nix

### Tests

* Add and expand regression tests for browser launcher behavior, remove target edge cases, and fallback output handling
* Keep overall statement coverage from dropping while adding the new hardening changes

## [v1.1.2](https://github.com/nao1215/gup/compare/v1.1.1...v1.1.2) (2026-02-20)

### Fixes

* Treat equal custom Go toolchain versions (e.g. `go1.26.0-X:nodwarf5`) as up-to-date in `check` and `update`
* Normalize custom Go version separators for comparison and apply Go-aware comparison to version colorization

### Tests

* Add regression tests for custom Go toolchain tags across `internal/goutil`, `check`, and `update`, including output color behavior

## [v1.1.1](https://github.com/nao1215/gup/compare/v1.1.0...v1.1.1) (2026-02-16)

### Fixes

* Make config writes atomic and harden replacement flow to avoid data loss on failed updates
* Fix Windows rename/update edge cases when `GOEXE` is unset
* Fix Windows target matching for `update` with case-insensitive name handling
* Fix `remove` behavior on Windows when `GOEXE` is empty and handle `.exe` suffix checks robustly
* Propagate cancellation to running `go install` / `go list` subprocesses
* Unify signal-based cancellation behavior across update/import/check flows

### Performance

* Speed up completion generation script by building once and reusing the binary

### Refactoring

* Centralize Go command availability checks and jobs clamping
* Simplify update internals toward context-aware operation paths

### Docs

* Consolidate contributor guidance and align README/CONTRIBUTING workflow instructions

### Tests

* Add and expand regression tests for atomic config writes, completion comparison, Windows suffix handling, and cancellation behavior

## [v1.1.0](https://github.com/nao1215/gup/compare/v1.0.0...v1.1.0) (2026-02-16)

### Features

* Add PowerShell completion generation via `gup completion powershell`
* Generate `completions/gup.ps1` in `scripts/completions.sh`

### Docs

* Clarify that `completion --install` targets bash/fish/zsh only
* Add PowerShell completion usage examples to README (en/es/fr/ja/ko/ru/zh-cn)

### Tests

* Strengthen completion output tests by capturing `os.Stdout` and verifying PowerShell header output

## [v1.0.0](https://github.com/nao1215/gup/compare/v0.28.3...v1.0.0) (2026-02-15)

### ⚠ BREAKING CHANGES

* Config format changed from plain-text `gup.conf` (`<name> = <import-path>`) to JSON `gup.json` with versioned schema
* `gup import` now installs the exact version recorded in `gup.json`
* `gup import` flag changed from `--input` to `--file`
* `gup export` flag changed from `--output` to `--file`

### Features

* Store update channels (`latest` / `main` / `master`) in `gup.json`
* Auto-adapt to module path changes (detect and follow import path renames)
* Add config path resolution (`$XDG_CONFIG_HOME/gup/gup.json` first, then `./gup.json`)
* Add `--file` option to both import and export
* Always include version in bug-report template

### Fixes

* Persist dry-run temp path for proper cleanup and cancel workers on interrupt signals
* Validate binary names in `removeOldBinaryIfRenamed` to prevent path traversal
* Block path traversal in remove targets
* Warn instead of failing when `gup.json` is corrupt during update
* Surface `gup.json` parse errors during update
* Normalize binary names in `--main`/`--master`/`--latest` flag resolution for Windows
* Remove stale config entries when binary is renamed during update
* Return original importPath when prefix does not match in `replaceImportPathPrefix`
* Trim whitespace in `--exclude` package names
* Require explicit `--install` for completion file writes
* Validate go command availability in import
* Exit with status 1 when command execution fails
* Version coloring: yellow=outdated, green=up-to-date
* Reject malformed `gup.conf` lines early (legacy format migration)
* Normalize devel version to latest during import

### Performance

* Use a fixed worker-pool implementation for package processing
* Deduplicate `GetLatestVer` calls and parallelize binary info collection
* Filter binary completions by typed prefix

### Refactoring

* Replace `golang.org/x/exp/slices` with standard `slices` package
* Share config file writing logic across commands
* Remove unused update wrapper function and unused first argument from `shouldPersistChannels`

### Tests

* Add tests to increase coverage from 79.6% to 88.7%
* Stub update operations in root command tests

## [v0.28.3](https://github.com/nao1215/gup/compare/v0.28.2...v0.28.3) (2026-02-15)

* Fix bug fixes and CI improvements [#230](https://github.com/nao1215/gup/pull/230) ([nao1215](https://github.com/nao1215))
* Fix address review findings across codebase [#229](https://github.com/nao1215/gup/pull/229) ([nao1215](https://github.com/nao1215))
* Fix issue #206 [#228](https://github.com/nao1215/gup/pull/228) ([nao1215](https://github.com/nao1215))
* Remove gorky package [#227](https://github.com/nao1215/gup/pull/227) ([nao1215](https://github.com/nao1215))
* Bump pointer v1.4.0 [#226](https://github.com/nao1215/gup/pull/226) ([nao1215](https://github.com/nao1215))

## [v0.28.2](https://github.com/nao1215/gup/compare/v0.28.1...v0.28.2) (2025-12-23)

* docs: add mise alternate installation instructions (en/fr) and fix shell quoting in README [#222](https://github.com/nao1215/gup/pull/222) ([jylenhof](https://github.com/jylenhof))
* Refactor bug report URL construction to fix the bug-report command [#221](https://github.com/nao1215/gup/pull/221) ([shogo82148](https://github.com/shogo82148))
* docs: add shogo82148 to all-contributors [#220](https://github.com/nao1215/gup/pull/220) ([nao1215](https://github.com/nao1215))
* docs: fix typo in README [#219](https://github.com/nao1215/gup/pull/219) ([shogo82148](https://github.com/shogo82148))
* Bump golang.org/x/sync from 0.18.0 to 0.19.0 [#217](https://github.com/nao1215/gup/pull/217) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/hashicorp/go-version from 1.7.0 to 1.8.0 [#214](https://github.com/nao1215/gup/pull/214) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump actions/checkout from 5 to 6 [#213](https://github.com/nao1215/gup/pull/213) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.28.1](https://github.com/nao1215/gup/compare/v0.28.0...v0.28.1) (2025-11-16)

* Use MANPATH when installing man pages and fix lints [#211](https://github.com/nao1215/gup/pull/211) ([nao1215](https://github.com/nao1215))
* docs: update contributors [#210](https://github.com/nao1215/gup/pull/210) ([nao1215](https://github.com/nao1215))
* Return the original error when latest version lookup fails [#205](https://github.com/nao1215/gup/pull/205) ([peczenyj](https://github.com/peczenyj))
* Bump golang.org/x/sync from 0.17.0 to 0.18.0 [#207](https://github.com/nao1215/gup/pull/207) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.28.0](https://github.com/nao1215/gup/compare/v0.27.9...v0.28.0) (2025-10-27)

* Add --ignore-go-update flag and refine updater error handling [#201](https://github.com/nao1215/gup/pull/201) ([iTrooz](https://github.com/iTrooz))
* Refactor tests to isolate environments and add helpers [#203](https://github.com/nao1215/gup/pull/203) ([iTrooz](https://github.com/iTrooz))
* Bump golang.org/x/sync from 0.16.0 to 0.17.0 [#200](https://github.com/nao1215/gup/pull/200) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump actions/setup-go from 5 to 6 [#199](https://github.com/nao1215/gup/pull/199) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.27.9](https://github.com/nao1215/gup/compare/v0.27.8...v0.27.9) (2025-09-04)

* docs: add README translations (es, fr, ko, ru, zh-cn) [#195](https://github.com/nao1215/gup/pull/195) ([nao1215](https://github.com/nao1215))
* Trim potential GOEXPERIMENT flag in build info [#197](https://github.com/nao1215/gup/pull/197) ([mcha-forks](https://github.com/mcha-forks))
* Update contributors [#198](https://github.com/nao1215/gup/pull/198) ([nao1215](https://github.com/nao1215))
* Support Go 1.24 or later [#188](https://github.com/nao1215/gup/pull/188) ([nao1215](https://github.com/nao1215))
* Bump github.com/spf13/cobra from 1.9.1 to 1.10.1 [#196](https://github.com/nao1215/gup/pull/196) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump actions/checkout from 4 to 5 [#194](https://github.com/nao1215/gup/pull/194) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/gen2brain/beeep [#192](https://github.com/nao1215/gup/pull/192) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.15.0 to 0.16.0 [#193](https://github.com/nao1215/gup/pull/193) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.14.0 to 0.15.0 [#190](https://github.com/nao1215/gup/pull/190) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.13.0 to 0.14.0 [#189](https://github.com/nao1215/gup/pull/189) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.27.8](https://github.com/nao1215/gup/compare/v0.27.7...v0.27.8) (2025-03-12)

* Bump golang.org/x/sync from 0.11.0 to 0.12.0 [#185](https://github.com/nao1215/gup/pull/185) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.27.7](https://github.com/nao1215/gup/compare/v0.27.6...v0.27.7) (2025-02-25)

* Add Go 1.24 to CI and fix unit tests [#182](https://github.com/nao1215/gup/pull/182) ([nao1215](https://github.com/nao1215))
* Bump github.com/google/go-cmp from 0.6.0 to 0.7.0 [#184](https://github.com/nao1215/gup/pull/184) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/spf13/cobra from 1.8.1 to 1.9.1 [#183](https://github.com/nao1215/gup/pull/183) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.10.0 to 0.11.0 [#181](https://github.com/nao1215/gup/pull/181) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.27.6](https://github.com/nao1215/gup/compare/v0.27.5...v0.27.6) (2025-01-13)

* Bump github.com/mattn/go-colorable from 0.1.13 to 0.1.14 [#180](https://github.com/nao1215/gup/pull/180) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.9.0 to 0.10.0 [#179](https://github.com/nao1215/gup/pull/179) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.8.0 to 0.9.0 [#178](https://github.com/nao1215/gup/pull/178) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/adrg/xdg from 0.5.2 to 0.5.3 [#177](https://github.com/nao1215/gup/pull/177) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/adrg/xdg from 0.5.1 to 0.5.2 [#176](https://github.com/nao1215/gup/pull/176) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/fatih/color from 1.17.0 to 1.18.0 [#175](https://github.com/nao1215/gup/pull/175) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/adrg/xdg from 0.5.0 to 0.5.1 [#174](https://github.com/nao1215/gup/pull/174) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.27.5](https://github.com/nao1215/gup/compare/v0.27.4...v0.27.5) (2024-09-10)

* Fix: check sub command prints incorrect path [#172](https://github.com/nao1215/gup/pull/172) ([nao1215](https://github.com/nao1215))
* Add go 1.23 [#170](https://github.com/nao1215/gup/pull/170) ([nao1215](https://github.com/nao1215))

## [v0.27.4](https://github.com/nao1215/gup/compare/v0.27.3...v0.27.4) (2024-08-10)

* Feat: Integrate completions into Homebrew formula (Issue #168) [#169](https://github.com/nao1215/gup/pull/169) ([nao1215](https://github.com/nao1215))
* Bump golang.org/x/sync from 0.7.0 to 0.8.0 [#167](https://github.com/nao1215/gup/pull/167) ([dependabot[bot]](https://github.com/apps/dependabot))
* Specify Language for Fenced Code Blocks [#166](https://github.com/nao1215/gup/pull/166) ([nao1215](https://github.com/nao1215))
* Bump github.com/adrg/xdg from 0.4.0 to 0.5.0 [#165](https://github.com/nao1215/gup/pull/165) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.27.3](https://github.com/nao1215/gup/compare/v0.27.2...v0.27.3) (2024-06-27)

* Output current rather than latest version in up-to-date messages [#164](https://github.com/nao1215/gup/pull/164) ([scop](https://github.com/scop))

## [v0.27.2](https://github.com/nao1215/gup/compare/v0.27.1...v0.27.2) (2024-06-24)

* Update: change version compare logic [#162](https://github.com/nao1215/gup/pull/162) ([nao1215](https://github.com/nao1215))
* Update README output wrt added Go versions [#161](https://github.com/nao1215/gup/pull/161) ([scop](https://github.com/scop))

## [v0.27.1](https://github.com/nao1215/gup/compare/v0.27.0...v0.27.1) (2024-06-19)

* Remove deprecated option [#158](https://github.com/nao1215/gup/pull/158) ([nao1215](https://github.com/nao1215))

## [v0.27.0](https://github.com/nao1215/gup/compare/v0.26.2...v0.27.0) (2024-06-19)

* Output and consider Go toolchain version, too [#156](https://github.com/nao1215/gup/pull/156) ([scop](https://github.com/scop))
* Bump github.com/spf13/cobra from 1.8.0 to 1.8.1 [#155](https://github.com/nao1215/gup/pull/155) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump goreleaser/goreleaser-action from 5 to 6 [#153](https://github.com/nao1215/gup/pull/153) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.26.2](https://github.com/nao1215/gup/compare/v0.26.1...v0.26.2) (2024-05-22)

* Fix goreleaser quoting [#151](https://github.com/nao1215/gup/pull/151) ([nao1215](https://github.com/nao1215))
* Update GitHub Actions [#150](https://github.com/nao1215/gup/pull/150) ([nao1215](https://github.com/nao1215))

## [v0.26.1](https://github.com/nao1215/gup/compare/v0.26.0...v0.26.1) (2024-05-15)

* Update project rules [#149](https://github.com/nao1215/gup/pull/149) ([nao1215](https://github.com/nao1215))
* Bump github.com/fatih/color from 1.16.0 to 1.17.0 [#148](https://github.com/nao1215/gup/pull/148) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.26.0](https://github.com/nao1215/gup/compare/v0.25.2...v0.26.0) (2024-05-08)

* Fix issue148: Confirmation with [Y/n] should default to "yes" [#147](https://github.com/nao1215/gup/pull/147) ([nao1215](https://github.com/nao1215))

## [v0.25.2](https://github.com/nao1215/gup/compare/v0.25.1...v0.25.2) (2024-05-01)

* Auto generate homebrew tap [#145](https://github.com/nao1215/gup/pull/145) ([nao1215](https://github.com/nao1215))

## [v0.25.1](https://github.com/nao1215/gup/compare/v0.25.0...v0.25.1) (2024-04-11)

* Argument validation and completion improvements [#144](https://github.com/nao1215/gup/pull/144) ([scop](https://github.com/scop))
* docs: add scop as a contributor for code [#143](https://github.com/nao1215/gup/pull/143) ([allcontributors[bot]](https://github.com/apps/allcontributors))

## [v0.25.0](https://github.com/nao1215/gup/compare/v0.24.3...v0.25.0) (2024-04-09)

* Generate cobra's v2 bash completions [#141](https://github.com/nao1215/gup/pull/141) ([scop](https://github.com/scop))
* Various completion improvements [#140](https://github.com/nao1215/gup/pull/140) ([scop](https://github.com/scop))
* Update bash completion path [#139](https://github.com/nao1215/gup/pull/139) ([scop](https://github.com/scop))
* Add ability to output completions to stdout [#138](https://github.com/nao1215/gup/pull/138) ([scop](https://github.com/scop))
* Bump golang.org/x/sync from 0.6.0 to 0.7.0 [#137](https://github.com/nao1215/gup/pull/137) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.24.3](https://github.com/nao1215/gup/compare/v0.24.2...v0.24.3) (2024-03-24)

* Polishing [#136](https://github.com/nao1215/gup/pull/136) ([rkscv](https://github.com/rkscv))

## [v0.24.2](https://github.com/nao1215/gup/compare/v0.24.1...v0.24.2) (2024-03-23)

* Update README and unit test [#135](https://github.com/nao1215/gup/pull/135) ([nao1215](https://github.com/nao1215))
* Get `GOPATH` with `go env` [#133](https://github.com/nao1215/gup/pull/133) ([rkscv](https://github.com/rkscv))
* Use buildinfo [#132](https://github.com/nao1215/gup/pull/132) ([rkscv](https://github.com/rkscv))
* Drop go 1.18, support go 1.19 to 1.22 [#134](https://github.com/nao1215/gup/pull/134) ([nao1215](https://github.com/nao1215))
* Bump k1LoW/octocov-action from 0 to 1 [#131](https://github.com/nao1215/gup/pull/131) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.5.0 to 0.6.0 [#130](https://github.com/nao1215/gup/pull/130) ([dependabot[bot]](https://github.com/apps/dependabot))
* Add all contributors [#129](https://github.com/nao1215/gup/pull/129) ([nao1215](https://github.com/nao1215))
* docs: add nao1215 as a contributor for code [#128](https://github.com/nao1215/gup/pull/128) ([allcontributors[bot]](https://github.com/apps/allcontributors))
* Introduce all contributors section [#127](https://github.com/nao1215/gup/pull/127) ([nao1215](https://github.com/nao1215))
* Bump actions/setup-go from 4 to 5 [#126](https://github.com/nao1215/gup/pull/126) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.24.1](https://github.com/nao1215/gup/compare/v0.24.0...v0.24.1) (2023-12-05)

* Add remove subcommand alias: rm [#125](https://github.com/nao1215/gup/pull/125) ([nao1215](https://github.com/nao1215))
* introduce hottest action [#124](https://github.com/nao1215/gup/pull/124) ([nao1215](https://github.com/nao1215))
* Good bye BSD family [#123](https://github.com/nao1215/gup/pull/123) ([nao1215](https://github.com/nao1215))

## [v0.24.0](https://github.com/nao1215/gup/compare/v0.23.0...v0.24.0) (2023-10-17)

* Downgrade BSD test and add unit test [#114](https://github.com/nao1215/gup/pull/114) ([nao1215](https://github.com/nao1215))
* chore: improve windows ux [#113](https://github.com/nao1215/gup/pull/113) ([lincolnthalles](https://github.com/lincolnthalles))
* (auto merged) Bump github.com/google/go-cmp from 0.5.9 to 0.6.0 [#112](https://github.com/nao1215/gup/pull/112) ([dependabot[bot]](https://github.com/apps/dependabot))
* (auto merged) Bump cross-platform-actions/action from 0.19.0 to 0.19.1 [#111](https://github.com/nao1215/gup/pull/111) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump golang.org/x/sync from 0.3.0 to 0.4.0 [#109](https://github.com/nao1215/gup/pull/109) ([dependabot[bot]](https://github.com/apps/dependabot))
* Update auto-merged.yml [#110](https://github.com/nao1215/gup/pull/110) ([nao1215](https://github.com/nao1215))
* auto merged github actions for pr that created dependabot [#108](https://github.com/nao1215/gup/pull/108) ([nao1215](https://github.com/nao1215))
* Bump cross-platform-actions/action from 0.15.0 to 0.19.0 [#107](https://github.com/nao1215/gup/pull/107) ([dependabot[bot]](https://github.com/apps/dependabot))
* NetBSD unit test [#106](https://github.com/nao1215/gup/pull/106) ([nao1215](https://github.com/nao1215))
* Change codecov to octocov [#105](https://github.com/nao1215/gup/pull/105) ([nao1215](https://github.com/nao1215))
* Add github actions for dragonfly [#103](https://github.com/nao1215/gup/pull/103) ([nao1215](https://github.com/nao1215))
* Bump actions/checkout from 2 to 4 [#99](https://github.com/nao1215/gup/pull/99) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump actions/setup-go from 3 to 4 [#98](https://github.com/nao1215/gup/pull/98) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump codecov/codecov-action from 1 to 4 [#101](https://github.com/nao1215/gup/pull/101) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump cross-platform-actions/action from 0.15.0 to 0.19.0 [#100](https://github.com/nao1215/gup/pull/100) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.23.0](https://github.com/nao1215/gup/compare/v0.22.0...v0.23.0) (2023-09-15)

* Bump goreleaser/goreleaser-action from 2 to 5 [#102](https://github.com/nao1215/gup/pull/102) ([dependabot[bot]](https://github.com/apps/dependabot))
* Support FreeBSD, OpenBSD [#97](https://github.com/nao1215/gup/pull/97) ([nao1215](https://github.com/nao1215))
* Create FUNDING.yml [#96](https://github.com/nao1215/gup/pull/96) ([nao1215](https://github.com/nao1215))
* Update README.md [#95](https://github.com/nao1215/gup/pull/95) ([nao1215](https://github.com/nao1215))
* Bump golang.org/x/sync from 0.2.0 to 0.3.0 [#94](https://github.com/nao1215/gup/pull/94) ([dependabot[bot]](https://github.com/apps/dependabot))
* Add git-leak [#93](https://github.com/nao1215/gup/pull/93) ([nao1215](https://github.com/nao1215))

## [v0.22.0](https://github.com/nao1215/gup/compare/v0.21.1...v0.22.0) (2023-05-27)

* Add --main option and --main-all option [#91](https://github.com/nao1215/gup/pull/91) ([nao1215](https://github.com/nao1215))

## [v0.21.1](https://github.com/nao1215/gup/compare/v0.21.0...v0.21.1) (2023-05-05)

* Bump golang.org/x/sync from 0.1.0 to 0.2.0 [#90](https://github.com/nao1215/gup/pull/90) ([dependabot[bot]](https://github.com/apps/dependabot))
* Add default openBrowser function [#89](https://github.com/nao1215/gup/pull/89) ([memreflect](https://github.com/memreflect))

## [v0.21.0](https://github.com/nao1215/gup/compare/v0.20.1...v0.21.0) (2023-05-02)

* Refactor exclude option [#87](https://github.com/nao1215/gup/pull/87) ([nao1215](https://github.com/nao1215))
* * added option to exclude binaries from gup update [#86](https://github.com/nao1215/gup/pull/86) ([hueuebi](https://github.com/hueuebi))
* Bump github.com/spf13/cobra from 1.6.1 to 1.7.0 [#84](https://github.com/nao1215/gup/pull/84) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.20.1](https://github.com/nao1215/gup/compare/v0.20.0...v0.20.1) (2023-03-21)

* Delete internal file package. use gorky/file pacakage instead [#83](https://github.com/nao1215/gup/pull/83) ([nao1215](https://github.com/nao1215))
* Ignore hidden file in $GOBIN [#82](https://github.com/nao1215/gup/pull/82) ([nao1215](https://github.com/nao1215))

## [v0.20.0](https://github.com/nao1215/gup/compare/v0.19.0...v0.20.0) (2023-03-14)

* Bump github.com/fatih/color from 1.14.1 to 1.15.0 [#79](https://github.com/nao1215/gup/pull/79) ([dependabot[bot]](https://github.com/apps/dependabot))
* add bug-report command [#80](https://github.com/nao1215/gup/pull/80) ([nao1215](https://github.com/nao1215))
* Fix gosec and update go version to 1.20 [#78](https://github.com/nao1215/gup/pull/78) ([nao1215](https://github.com/nao1215))

## [v0.19.0](https://github.com/nao1215/gup/compare/v0.18.0...v0.19.0) (2023-03-05)

* Fix Issue #76: Limit the number of goroutines [#77](https://github.com/nao1215/gup/pull/77) ([nao1215](https://github.com/nao1215))

## [v0.18.0](https://github.com/nao1215/gup/compare/v0.17.1...v0.18.0) (2023-02-26)

* Delete update-go subcommand [#75](https://github.com/nao1215/gup/pull/75) ([nao1215](https://github.com/nao1215))
* fix: Use canonical name for bash_completion.d [#74](https://github.com/nao1215/gup/pull/74) ([jlec](https://github.com/jlec))

## [v0.17.1](https://github.com/nao1215/gup/compare/v0.17.0...v0.17.1) (2023-02-23)

* Issue #72: Change bash completion file path [#73](https://github.com/nao1215/gup/pull/73) ([nao1215](https://github.com/nao1215))
* Add download progress bar [#70](https://github.com/nao1215/gup/pull/70) ([nao1215](https://github.com/nao1215))

## [v0.17.0](https://github.com/nao1215/gup/compare/v0.16.0...v0.17.0) (2023-02-20)

* Add update-go subcommand [#69](https://github.com/nao1215/gup/pull/69) ([nao1215](https://github.com/nao1215))

## [v0.16.0](https://github.com/nao1215/gup/compare/v0.15.1...v0.16.0) (2023-02-13)

* Support XDG_CONFIG_HOME for configuration files path [#68](https://github.com/nao1215/gup/pull/68) ([nao1215](https://github.com/nao1215))
* Bump github.com/fatih/color from 1.13.0 to 1.14.1 [#65](https://github.com/nao1215/gup/pull/65) ([dependabot[bot]](https://github.com/apps/dependabot))
* Bump github.com/spf13/cobra from 1.6.0 to 1.6.1 [#63](https://github.com/nao1215/gup/pull/63) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.15.1](https://github.com/nao1215/gup/compare/v0.15.0...v0.15.1) (2022-10-22)

* Update dbus version [#61](https://github.com/nao1215/gup/pull/61) ([nao1215](https://github.com/nao1215))
* Add description for --notify option at README [#58](https://github.com/nao1215/gup/pull/58) ([nao1215](https://github.com/nao1215))

## [v0.15.0](https://github.com/nao1215/gup/compare/v0.14.0...v0.15.0) (2022-10-18)

* Bump github.com/spf13/cobra from 1.5.0 to 1.6.0 [#55](https://github.com/nao1215/gup/pull/55) ([dependabot[bot]](https://github.com/apps/dependabot))
* Add an option to enable notifications (-N, --notify) and disable them by default. [#57](https://github.com/nao1215/gup/pull/57) ([nao1215](https://github.com/nao1215))
* Add awesome go badge [#54](https://github.com/nao1215/gup/pull/54) ([nao1215](https://github.com/nao1215))

## [v0.14.0](https://github.com/nao1215/gup/compare/v0.13.0...v0.14.0) (2022-10-02)

* Add completion subcommand [#53](https://github.com/nao1215/gup/pull/53) ([nao1215](https://github.com/nao1215))

## [v0.13.0](https://github.com/nao1215/gup/compare/v0.12.0...v0.13.0) (2022-09-24)

* Detailed error message when go install fails. [#52](https://github.com/nao1215/gup/pull/52) ([nao1215](https://github.com/nao1215))
* Add --input option to import subcommand [#51](https://github.com/nao1215/gup/pull/51) ([nao1215](https://github.com/nao1215))

## [v0.12.0](https://github.com/nao1215/gup/compare/v0.11.0...v0.12.0) (2022-09-24)

* Added output option to Export subcommand [#50](https://github.com/nao1215/gup/pull/50) ([nao1215](https://github.com/nao1215))
* Add test for gotuil.GetPackageVersion() function [#49](https://github.com/nao1215/gup/pull/49) ([KEINOS](https://github.com/KEINOS))

## [v0.11.0](https://github.com/nao1215/gup/compare/v0.10.5...v0.11.0) (2022-09-19)

* Update contributors [#48](https://github.com/nao1215/gup/pull/48) ([nao1215](https://github.com/nao1215))
* Add unit test for goutil package [#41](https://github.com/nao1215/gup/pull/41) ([KEINOS](https://github.com/KEINOS))
* update unit test status badge [#46](https://github.com/nao1215/gup/pull/46) ([nao1215](https://github.com/nao1215))
* Add platform test workflow [#45](https://github.com/nao1215/gup/pull/45) ([nao1215](https://github.com/nao1215))
* Fixed unit-test that produced different test results on mac and linux [#43](https://github.com/nao1215/gup/pull/43) ([nao1215](https://github.com/nao1215))
* Add unit test for all subcommand [#42](https://github.com/nao1215/gup/pull/42) ([nao1215](https://github.com/nao1215))
* Add unit test for check subcommand [#40](https://github.com/nao1215/gup/pull/40) ([nao1215](https://github.com/nao1215))
* Add unit test [#38](https://github.com/nao1215/gup/pull/38) ([nao1215](https://github.com/nao1215))
* fix: avoid fall back if current is newer than latest version (issue #36) [#39](https://github.com/nao1215/gup/pull/39) ([KEINOS](https://github.com/KEINOS))
* Add coverage workflow [#37](https://github.com/nao1215/gup/pull/37) ([nao1215](https://github.com/nao1215))
* Bump github.com/mattn/go-colorable from 0.1.12 to 0.1.13 [#35](https://github.com/nao1215/gup/pull/35) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.10.5](https://github.com/nao1215/gup/compare/v0.10.4...v0.10.5) (2022-08-11)

* FIx remove subcomand for windows [#34](https://github.com/nao1215/gup/pull/34) ([nao1215](https://github.com/nao1215))

## [v0.10.4](https://github.com/nao1215/gup/compare/v0.10.3...v0.10.4) (2022-08-08)

* Changed to get version information from ldflags [#33](https://github.com/nao1215/gup/pull/33) ([nao1215](https://github.com/nao1215))
* Update readme and more [#32](https://github.com/nao1215/gup/pull/32) ([nao1215](https://github.com/nao1215))
* Bump github.com/spf13/cobra from 1.4.0 to 1.5.0 [#31](https://github.com/nao1215/gup/pull/31) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.10.3](https://github.com/nao1215/gup/compare/v0.10.2...v0.10.3) (2022-05-03)


## [v0.10.2](https://github.com/nao1215/gup/compare/v0.10.1...v0.10.2) (2022-05-03)


## [v0.10.1](https://github.com/nao1215/gup/compare/v0.10.0...v0.10.1) (2022-04-17)


## [v0.10.0](https://github.com/nao1215/gup/compare/v0.9.4...v0.10.0) (2022-04-17)

* Auto-generate shell completion file [#26](https://github.com/nao1215/gup/pull/26) ([nao1215](https://github.com/nao1215))

## [v0.9.4](https://github.com/nao1215/gup/compare/v0.9.3...v0.9.4) (2022-04-16)


## [v0.9.3](https://github.com/nao1215/gup/compare/v0.9.2...v0.9.3) (2022-04-16)

* Parallelized check subcommand process [#25](https://github.com/nao1215/gup/pull/25) ([nao1215](https://github.com/nao1215))
* Improved error messages [#24](https://github.com/nao1215/gup/pull/24) ([nao1215](https://github.com/nao1215))
* Faster update speeds due to parallel processing [#23](https://github.com/nao1215/gup/pull/23) ([nao1215](https://github.com/nao1215))

## [v0.9.2](https://github.com/nao1215/gup/compare/v0.9.1...v0.9.2) (2022-03-20)


## [v0.9.1](https://github.com/nao1215/gup/compare/v0.9.0...v0.9.1) (2022-03-19)


## [v0.9.0](https://github.com/nao1215/gup/compare/v0.8.0...v0.9.0) (2022-03-18)

* Added desktop notification [#22](https://github.com/nao1215/gup/pull/22) ([nao1215](https://github.com/nao1215))
* Add check subcommand. [#21](https://github.com/nao1215/gup/pull/21) ([nao1215](https://github.com/nao1215))

## [v0.8.0](https://github.com/nao1215/gup/compare/v0.7.4...v0.8.0) (2022-03-18)


## [v0.7.4](https://github.com/nao1215/gup/compare/v0.7.3...v0.7.4) (2022-03-13)


## [v0.7.3](https://github.com/nao1215/gup/compare/v0.7.2...v0.7.3) (2022-03-11)

* Bump github.com/spf13/cobra from 1.3.0 to 1.4.0 [#20](https://github.com/nao1215/gup/pull/20) ([dependabot[bot]](https://github.com/apps/dependabot))

## [v0.7.2](https://github.com/nao1215/gup/compare/v0.7.1...v0.7.2) (2022-03-06)

* Add version info [#19](https://github.com/nao1215/gup/pull/19) ([nao1215](https://github.com/nao1215))
* Add version info [#18](https://github.com/nao1215/gup/pull/18) ([nao1215](https://github.com/nao1215))

## [v0.7.1](https://github.com/nao1215/gup/compare/v0.7.0...v0.7.1) (2022-03-05)


## [v0.7.0](https://github.com/nao1215/gup/compare/v0.6.1...v0.7.0) (2022-03-04)

* Improve from "Suggestions for improvements #2" [#17](https://github.com/nao1215/gup/pull/17) ([nao1215](https://github.com/nao1215))

## [v0.6.1](https://github.com/nao1215/gup/compare/v0.6.0...v0.6.1) (2022-02-26)


## [v0.6.0](https://github.com/nao1215/gup/compare/v0.5.0...v0.6.0) (2022-02-26)

* Add review dog [#15](https://github.com/nao1215/gup/pull/15) ([nao1215](https://github.com/nao1215))

## [v0.5.0](https://github.com/nao1215/gup/compare/v0.4.4...v0.5.0) (2022-02-22)

* Add list subcommand: List up command name with package path and version under $GOPATH/bin or $GOBIN [#13](https://github.com/nao1215/gup/pull/13) ([nao1215](https://github.com/nao1215))

## [v0.4.4](https://github.com/nao1215/gup/compare/v0.4.3...v0.4.4) (2022-02-22)

* Use strings.HasPrefix instead of regular expression [#11](https://github.com/nao1215/gup/pull/11) ([matsuyoshi30](https://github.com/matsuyoshi30))
* --file option: Specified update target [#12](https://github.com/nao1215/gup/pull/12) ([nao1215](https://github.com/nao1215))

## [v0.4.3](https://github.com/nao1215/gup/compare/v0.4.2...v0.4.3) (2022-02-22)


## [v0.4.2](https://github.com/nao1215/gup/compare/v0.4.0...v0.4.2) (2022-02-22)


## [v0.4.0](https://github.com/nao1215/gup/compare/v0.2.1...v0.4.0) (2022-02-22)

* Revert "Use buildinfo" because  debug/buildinfo is not released [#9](https://github.com/nao1215/gup/pull/9) ([nao1215](https://github.com/nao1215))
* Use buildinfo [#6](https://github.com/nao1215/gup/pull/6) ([mattn](https://github.com/mattn))
* Add export subcommand [#7](https://github.com/nao1215/gup/pull/7) ([nao1215](https://github.com/nao1215))
* Add --dry-run option. [#5](https://github.com/nao1215/gup/pull/5) ([nao1215](https://github.com/nao1215))

## [v0.2.1](https://github.com/nao1215/gup/compare/v0.2.0...v0.2.1) (2022-02-22)

* Improve help message [#3](https://github.com/nao1215/gup/pull/3) ([nao1215](https://github.com/nao1215))

## [v0.2.0](https://github.com/nao1215/gup/compare/v0.1.1...v0.2.0) (2022-02-21)

* Add import command and Change logic [#1](https://github.com/nao1215/gup/pull/1) ([nao1215](https://github.com/nao1215))

## [v0.1.1](https://github.com/nao1215/gup/compare/v0.1.0...v0.1.1) (2022-02-21)


## [v0.1.0](https://github.com/nao1215/gup/compare/17a4faec4b36...v0.1.0) (2022-02-20)
