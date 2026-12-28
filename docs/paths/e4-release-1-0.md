# E4: Release 1.0.0

Issue: [#340](https://github.com/occupysaas/gidora/issues/340), part of [Before 1.0.0](README.md#before-100)

- **Track:** E, Release
- **Size:** Medium
- **Needs:** [E5](e5-upgrade-from-previews.md), [E6](e6-docs-for-1-0.md), [E7](e7-repository-page.md), [I12](i12-translate-new-messages.md), [K6](k6-code-scanning.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- 1.0.0-rc.3 is [published](https://github.com/occupysaas/gidora/releases/tag/v1.0.0-rc.3). Try it as new installation and as upgrade.
- Publish 1.0.0 once nothing in the way is left.

## Out of scope

- New features.

## Code areas

- `CHANGELOG.md`
- `.github/workflows/release.yml`

## Decisions needed

- How long the last release candidate is tried before 1.0.0.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/e4-release-1-0.md`.
3. Work on a branch named `e4-release-1-0`. The pull request says `Closes #340`.
