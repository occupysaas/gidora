# Gidora

Gidora is an open-source, clean-room issue tracker that aims to work with
clients written for the Jira Cloud REST API. It is licensed
[Apache-2.0](LICENSE).

Gidora is not affiliated with, endorsed by, or derived from Atlassian.

## Status

Gidora has projects, issues, boards, sprints, workflows, custom fields, permissions,
automation, reports, notifications and search, and can import from Jira Cloud. It is usable
today, at about 75% feature parity with Jira, and covers about three quarters of the
operations of the Jira Cloud REST API. The
[releases](https://github.com/occupysaas/gidora/releases) have the newest version, and the
[changelog](CHANGELOG.md) says what is new. The [known gaps](docs/known-gaps.md) say
what is missing, and the [roadmap](docs/paths/README.md) what you can build.
[Feedback on the interface](https://github.com/occupysaas/gidora/issues/new?template=interface-feedback.yml)
is very welcome.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/board-dark.png">
  <img src="docs/images/board-light.png" alt="The board of a bike shop's project, with cards in the columns To Do, In Progress and Done">
</picture>

<details>
<summary>More screenshots</summary>

![An issue with formatted text, comments and its details at the side](docs/images/issue.png)
![Search results in a table, with controls for project, type, status and person](docs/images/search.png)
![The backlog of a library's project in Hebrew, laid out from right to left](docs/images/backlog-hebrew.png)

</details>

## Built with

Go and PostgreSQL on the server; Vue, TypeScript, Pinia and Tailwind in the
browser. The interface comes in English, Brazilian Portuguese, Bulgarian,
Catalan, Croatian, Czech, Danish, Dutch, Finnish, French, German, Greek, Hebrew,
Hindi, Hungarian, Indonesian, Italian, Japanese, Korean, Norwegian, Polish,
Romanian, Simplified Chinese, Slovak, Slovenian, Spanish, Swedish, Thai,
Turkish, Ukrainian and Vietnamese.

## Try it

You need Docker with Compose, or Podman with `docker compose` and its socket
running (`systemctl --user start podman.socket`). In a copy of this repository,
start Gidora and its database:

```bash
docker compose up -d --build
```

Then load the demo, with made-up people, projects and issues in five languages.
It prints how to sign in:

```bash
docker compose run --rm gidora demo
```

Or start empty, with an account of your own. This asks for a password:

```bash
docker compose run --rm gidora add-user -email you@example.com -name "Your name" -admin
```

Then open <http://127.0.0.1:8080>. Only your computer can reach it. If the port is
taken, put another one in front, as in `GIDORA_PORT=9000 docker compose up -d`.

- `docker compose run --rm gidora demo -reset` starts the demo over, with a new
  password. It deletes accounts, projects and their contents, including your
  changes. Roles, statuses, workflows and fields survive. It refuses if the database has accounts
  other than the demo's.
- `docker compose down` stops everything and keeps the data.
  `docker compose down -v` deletes the data too.

## Upgrade

Make a copy of the database first. Gidora changes it when the new version starts,
and an older version then refuses to use it. With Docker Compose, in the folder
that has `compose.yaml`:

```bash
docker compose exec -T db pg_dump -U gidora -Fc gidora > gidora.dump
docker compose stop gidora
```

Check installed extensions with `\dx` in psql. If the source database uses
`citext` or `pg_trgm`, the destination PostgreSQL server needs it available to restore the dump.

Then get the new version: `compose.yaml` from its release, with the version in
`.env`, or `git pull` in a copy of the repository. Start it with the command that
you started with, such as `docker compose up -d`. Accounts, sessions and API tokens
keep working. CI checks this from 0.1.0 and from each preview since.

## Restore a copy

This brings back a copy made as [above](#upgrade), on this computer or another. Use the
version that the copy is from, or a newer one. In a new, empty folder, put its `compose.yaml`
and your `.env`. If this computer had a Gidora before, `docker compose down -v` removes
it **with all its data**. Then fill the empty database before Gidora starts:

```bash
docker compose up -d --wait db
docker compose exec -T db pg_restore -U gidora -d gidora --exit-on-error < gidora.dump
docker compose up -d
```

Everyone signs in as before. If your files are in a [bucket](#backups), check that they are
all there: `docker compose run --rm gidora check-files`.

## Run it from source

You need Go 1.27, Node 22.12 or later, and PostgreSQL 18. This starts a database
for trying things out:

```bash
docker run -d --name gidora-db -p 127.0.0.1:5432:5432 \
  -e POSTGRES_USER=gidora -e POSTGRES_PASSWORD=gidora docker.io/library/postgres:18
export GIDORA_DATABASE_URL=postgres://gidora:gidora@localhost:5432/gidora
```

Build the web app, add yourself as an administrator, and start the server:

```bash
(cd web && npm ci && npm run build)
go run ./cmd/gidora add-user -email you@example.com -name "Your name" -admin
go run ./cmd/gidora
```

Then open <http://127.0.0.1:8080>. For live reload, also run `npm run dev` in
`web/`. `go run ./cmd/gidora help` lists the settings.

Before others use it, read [Running Gidora safely](docs/security.md).
Behind a proxy, also set `GIDORA_PROXIES`, so that
[limits for sign-in attempts](docs/sign-in-limits.md) count for each visitor.

## Sign in with an OpenID Connect provider

People with an account can sign in through your identity providers instead of with
a password. [Single sign-on](docs/single-sign-on.md) says how to set it up, with
[zeroauthy](https://github.com/occupysaas/zeroauthy) as the example.

## Send email

Gidora can send notifications and password links through your mail server.
[Email](docs/email.md) says how.

[Notifications](docs/notifications.md) says what a proxy needs so that they appear at
once, and how to allow alerts on devices.

## Let rules change issues

[Automation rules](docs/automation.md) set fields, assign, move and comment by themselves.

## Bring projects from Jira

[Import from Jira](docs/import-from-jira.md) copies projects from a Jira Cloud site.

## Tell other systems

[Webhooks](docs/webhooks.md) send changes to a chat, a build server or a script.
`GIDORA_WEBHOOK_NETWORKS` says which networks they may reach besides public addresses.

## Pictures and categories

Each project shows a picture beside its name: the first letter of the name until
someone picks one of the drawings or uploads a picture in **Edit project**. Issue types
and priorities can have an uploaded picture too, chosen in their edit dialogs.
Uploads are PNG, JPEG or GIF files of at most 2 MB. The server cuts a square from
the top left, scales it to 128 by 128 pixels at most and keeps it as a new PNG. It
keeps nothing else from the file. People choose their own picture from the drawings
on the page Your account.

Server administrators make categories on the page Project categories, linked from
Projects. Whoever manages a project can put it in one with **Edit project**. The list
of projects is then grouped by category.

## Files on issues

By default files are stored in the database, so a backup of it is complete. Each can
have up to 25 MiB. `GIDORA_ATTACHMENT_MB` changes that, and 0 turns uploads off. A
proxy in front of Gidora may have a lower limit of its own.

Server administrators can limit what the files of each project use together: the page
Limits for files, linked from Projects, shows how much each uses. **Change limit** sets
the default or the limit of one project. A project at its limit takes no new files and
keeps the ones it has.

## Store files in a bucket

Gidora can keep files in a bucket of any service that speaks the Amazon S3 REST API
instead of in the database. Set the address of the bucket in `GIDORA_S3_URL`, in path
style such as `https://s3.example.com/bucket` or virtual-hosted style such as
`https://bucket.s3.example.com`, with `GIDORA_S3_REGION`, `GIDORA_S3_ACCESS_KEY` and
`GIDORA_S3_SECRET_KEY`. The address must use HTTPS. With Docker Compose, put them in `.env`.
Without these settings nothing changes: files stay in the
database.

Uploads still arrive in the database and are visible at once. The server then moves
each complete file to the bucket, oldest first, and deletes its pieces. Files that
were added before the settings were set move the same way. Previews stay in the
database. If the database names files in the bucket and the settings are missing,
the server says so and doesn't start.

### Backups

A backup is a copy of the database and of the bucket. **Copy the database first, then
the bucket.** Objects never change, and one stays in the bucket for 7 days after its
file is deleted; `GIDORA_S3_KEEP_DAYS` changes that. So the bucket, or a copy of it
made after the database copy, holds every file that a database copy of the last 7
days names.

After [restoring a copy](#restore-a-copy), run `gidora check-files`: it asks the bucket for every object
that the database names and lists the ones that are missing. It exits non-zero when
any is missing.

A database copy older than `GIDORA_S3_KEEP_DAYS` can name files that are gone, because
deleted files stay in the bucket only that long. After an older copy is restored,
files that were added later stay in the bucket and Gidora doesn't know them.

## Taking part

Read [CONTRIBUTING.md](CONTRIBUTING.md) and [CLEAN_ROOM.md](CLEAN_ROOM.md)
first. Report security problems as described in [SECURITY.md](SECURITY.md).
