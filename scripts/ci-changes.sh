#!/usr/bin/env bash
# Usage: ci-changes.sh <base> <head>
# Prints which CI jobs a change needs, as name=true|false lines. A file that no
# rule knows runs everything, so a new kind of file can't go untested.
set -euo pipefail

go=false web=false browser=false clients=false provider=false scim=false image=false upgrade=false
all() { go=true web=true browser=true clients=true provider=true scim=true image=true upgrade=true; }

while IFS= read -r file; do
	case $file in
	*.md | docs/* | LICENSE | NOTICE | .gitignore) ;;
	Dockerfile | .dockerignore | compose.yaml | scripts/notices.sh | scripts/smoke-compose.sh) image=true upgrade=true ;;
	scripts/smoke-upgrade.sh) upgrade=true ;;
	internal/store/migrations/*) go=true browser=true clients=true upgrade=true ;;
	web/embed.go) go=true browser=true ;;
	web/src/locales/*) go=true web=true browser=true provider=true ;;
	compat/authentik.sh) scim=true ;;
	compat/zeroauthy* | web/provider/*) web=true provider=true ;;
	web/src/pages/SignInPage.vue | web/src/pages/AccountPage.vue | web/src/people/SignInSettings.vue | web/src/account/* | web/src/stores/session.ts) web=true browser=true provider=true ;;
	web/e2e/* | web/playwright.config.ts) web=true browser=true ;;
	web/*.test.ts | web/scripts/* | web/types-canary/*) web=true ;;
	web/package.json | web/package-lock.json | web/licenses.ts | web/vite.config.ts) web=true browser=true image=true ;;
	web/*) web=true browser=true ;;
	compat/* | examples/*) clients=true ;;
	scripts/large/* | .github/workflows/large.yml) go=true ;;
	.github/workflows/security.yml | .github/dependabot.yml) ;;
	*_test.go) go=true ;;
	go.mod | go.sum) all ;;
	internal/auth/scim*.go | internal/auth/provision*.go | internal/auth/provider_groups.go) go=true browser=true clients=true provider=true scim=true ;;
	internal/auth/*.go | cmd/*.go) go=true browser=true clients=true provider=true ;;
	*.go) go=true browser=true clients=true ;;
	*) all ;;
	esac
done < <(git diff --name-only --no-renames "$1...$2")

printf 'go=%s\nweb=%s\nbrowser=%s\nclients=%s\nprovider=%s\nscim=%s\nimage=%s\nupgrade=%s\n' "$go" "$web" "$browser" "$clients" "$provider" "$scim" "$image" "$upgrade"
