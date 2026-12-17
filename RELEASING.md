# Releasing fan2go-tui

fan2go-tui follows [semantic versioning](https://semver.org/):

- **major** (`1.4.2` → `2.0.0`): breaking changes,
- **minor** (`1.4.2` → `1.5.0`): new features, without breaking changes,
- **patch** (`1.4.2` → `1.4.3`): bug fixes only.

Releases up to `0.4.0` were pre-1.0 releases, without these rules. The first release with breaking changes after
`0.4.0` is `1.0.0`; from then on, the rules above apply strictly.

## During development: the changelog

Every pull request with a change users notice adds an entry under `## [Unreleased]` in
[`CHANGELOG.md`](CHANGELOG.md) (see "Writing the changelog" in [AGENTS.md](AGENTS.md)). At the release, that section
becomes the text of the GitHub release.

A change is breaking if an existing user may notice it after upgrading without changing anything: config semantics or
defaults, CLI flags, output or exit codes, key bindings, the saved UI state, or which versions of the fan2go daemon are
supported. For a breaking change:

1. describe what users have to do under `### Upgrade notes` in `[Unreleased]`: what changes, who is affected, what
   they have to do, and
2. add the `breaking-change` label to the PR.

The pull request template has a "Breaking changes / upgrade notes" section for the review; the changelog entry is what
users read.

## Cutting a release

1. **Check the changelog.** Read `[Unreleased]` in [`CHANGELOG.md`](CHANGELOG.md) against the PRs merged since the
   last release:

   ```shell
   gh pr list --state merged --search "merged:>$(git log -1 --format=%cI $(git describe --tags --abbrev=0))"
   ```

   Add missing entries and a sentence on the highlights before the first heading, and merge that before the release.
   `releasekit release notes` shows the text the release will get.

2. **Add an upgrade warning for the Arch packages** if there are upgrade notes. Append an entry for the new version
   at the end of the notes in [`packaging/aur/fan2go-tui.install`](packaging/aur/fan2go-tui.install):

   ```text
   == 1.0.0
   ui.updateInterval was renamed to ui.refreshInterval. Rename it in your fan2go-tui.yaml.
   ```

   pacman shows these lines when a user upgrades across that version (both `fan2go-tui` and `fan2go-tui-git`). Keep
   each entry short and actionable; link to the release notes for details. Merge this change before the release.

3. **Prepare the release.** On an up-to-date `main` without local changes:

   ```shell
   releasekit release prepare
   ```

   It proposes the version from `[Unreleased]` (major for upgrade notes, minor for `### Added`, else patch; give the
   version as an argument to override it), sets `VERSION :=` in the [`Justfile`](Justfile) (so local builds from the
   tag report it; CI and the Arch packages pass the version explicitly), makes `[Unreleased]` the dated section of the
   version, shows the diff and commits and pushes it to `main` after you confirm (see
   [`releasekit.toml`](releasekit.toml)).

4. **Publish the release.**

   ```shell
   releasekit release publish 1.0.0
   ```

   It shows the release notes (the section of the version in the changelog, with GitHub's list of all pull requests
   folded away), and after you confirm creates the published GitHub release, which creates the tag. The tag push
   triggers:
   - the [Go workflow](.github/workflows/go.yml): builds the binaries (with the version from the tag) and attaches
     them to the release (a few minutes later), and
   - the [AUR Packages workflow](.github/workflows/aur-packages.yml): test-builds the `fan2go-tui` (from the tag's
     source tarball) and `fan2go-tui-git` packages from [`packaging/aur`](packaging/aur). It doesn't publish anything.

   releasekit waits for the Go workflow, then publishes the AUR packages (next step). Don't push a tag yourself: the Go
   workflow would then create a release without notes.

5. **Publish the AUR packages.** `releasekit release publish` does it after the Go workflow, on an Arch Linux machine
   with your AUR SSH key. On its own, once the AUR Packages workflow for the tag has passed:

   ```shell
   releasekit aur publish 1.0.0
   ```

   It reads the packages from [`releasekit.toml`](releasekit.toml), updates your AUR clones (`fan2go-tui` and
   `fan2go-tui-git` in releasekit's AUR directory; missing clones are created), sets `pkgver` and the checksum of the
   stable package, test-builds both packages in a temporary directory, shows the diff and pushes after you confirm.
   Answering "no" restores the clones; so does an error, for the packages that were not pushed. The packaging files
   come from git, not from your checkout: those of the stable package from the release tag, those of `fan2go-tui-git`
   from `origin/main`. A packaging-only fix of the same version is published with
   `releasekit aur publish 1.0.0 --ref origin/main --pkgrel 2`.

## AUR packages

The PKGBUILDs live in [`packaging/aur`](packaging/aur) and are the source of truth; don't edit them on the AUR
directly, the next release overwrites them.

- `fan2go-tui`: built from the release tarball. Its `pkgver` and checksum are set by releasekit.
- `fan2go-tui-git`: built from `main`. It contains unreleased changes, including breaking ones; its upgrade warnings
  only fire once the corresponding version has been tagged.

Publishing is deliberately manual (`releasekit aur publish`): an AUR SSH key grants push access to every package of
the account, and a PKGBUILD runs code on users' machines, so the key is not stored in GitHub.

Pull requests that change `packaging/aur` and release tags build both packages in CI.
