# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build and Run Commands

```bash
# Build the binary
go build -o andrewwillettedotcom .
```

## Verifying Changes

Run the local integration test to verify all endpoints work:

```bash
./scripts/local-integration-test.sh
```

This script builds the app, starts the server, tests all endpoints return expected status codes, and cleans up.

## Production Deploy

```bash
./scripts/deploy-prod-podman.sh
```

## Local Deploy

```
air
```

## CLI Commands

The application uses Cobra for CLI. Available subcommands:
- `list-audio`, `list-sheet-music`, `list-shows`, `list-dropbox` - Print `key<TAB>name` lines
- `serve` - Start the web server (uses `ENV=PROD` for SSL/TLS)
- `upload-audio <file...>` or `-d <dir>` - Upload audio to S3
- `upload-sheet-music`, `upload-show` - Upload sheet music / show entries to S3
- `delete-audio`, `delete-sheet-music`, `delete-show` `[key...]` - Delete by key (fzf picker without one)
- `fetch-dropbox <id|path|url>` - Write a Dropbox file to stdout or `-o`
- `format-chord-charts [--check]` - Line up the bars in local `.chord` files
- `sync-chord-charts [--dry-run] [--yes]` - Validate local `.chord` files and make S3 match (never edits them)

Conventions: data on stdout, diagnostics on stderr, `-v` for logs, prompts only on a terminal, `--yes` to skip confirmation.

Scripts: `publish-chords.sh` (format + sync), `delete-many.sh` (multi-select delete), and the deploy steps `build-image.sh`, `push-image.sh`, `remote-deploy.sh` (health check and rollback). Pass an image to `deploy-prod-podman.sh` to roll back by hand.

`BACKGROUND_JOBS_ENABLED` must stay false outside prod: dev and prod share the bucket and SQS queue. Tests that touch real S3 need `LIVE_S3_TESTS=1`.

## Architecture

### Server (Echo Framework)
The web server uses Echo v4 with Go templates. Entry point is `server/server.go:StartServer()`.

Routes:
- `/` - Homepage
- `/music` - Audio recordings page (served from S3 with presigned URLs)
- `/sheet-music` - Sheet music page (PDFs from S3)
- `/blog`, `/blog/:blog`, `/blog/rss` - Blog system with RSS
- `/key-of-the-day` - Daily musical key feature
- `/resume` - Redirects to S3-hosted resume
- `git.andrewwillette.com` - Any request for this host is reverse-proxied to a self-hosted Forgejo (`server/gitproxy`), enabled by `GIT_HOST`/`GIT_UPSTREAM_URL`. In prod, Forgejo runs as a second container in the same Podman pod (`site`) as the website; its data lives in `/home/ubuntu/forgejo` on the instance. Git is HTTPS only (no SSH).

Templates use a base layout pattern (`server/templates/base.tmpl`) with page-specific content blocks in `server/templates/*.tmpl`.

### AWS Integration
- **EC2**: The production server runs on an EC2 instance. The binary is deployed via `./scripts/deploy-prod-podman.sh`, which runs the app in a Podman container on the instance.
- **S3**: Stores audio files, sheet music PDFs, and images. Uses presigned URLs with 60-minute expiry.
- **SQS**: Polls for S3 events to trigger cache updates when audio/sheet music changes.
- Audio and sheet music are cached in memory with periodic refresh before presigned URLs expire.

### Blog System
Blogs are defined in `server/blog/blog.go` with markdown files in `server/blog/posts/`. Adding a new blog requires adding an entry to the `uninitializedBlogs` slice.

### Configuration
Uses Viper with `.env` files. Looks for `nonprod.env` (dev) or `prod.env` (when `ENV=PROD`). Config can also be in `~/.config/andrewwillette.com/`. Neither file is tracked in git (they hold real secrets) — copy `nonprod.env.example`/`prod.env.example` to get started.

Key config values: S3 bucket names/prefixes, SQS URL, logging settings, pprof toggle.

### Admin Support
This website has some admnistration workflows. An echo middleware layer tracks incoming ip traffic and displays it.

Admin data is persisted to a sqlite database which is mounted on the podman container.

## TODO
See `./TODO.md`
