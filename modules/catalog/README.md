# Catalog

# Catalog

This is an organized list of all my bookmarks.

## Browse

The website build, scripts, and service config live in `~/.dev/modules/catalog`; see its README. This directory only holds the raw Markdown.

To add to it, follow these steps:

1. Backup bookmarks. Try to export as "Firefox Bookmarks .json" format. Otherwise, export it as HTML, then convert it to JSON using Firefox.
2. Use `parse_bookmarks.ts` like so: ~/.dev/modules/catalog/scripts/parse_bookmarks.ts ./bookmarks.json 'To Organize' > bookmarks.md
3. Organize it.

## What resources are here?

Both conceptual resources and practical tools are listed in this catalog.

This resource list leans heavily into "free or open-source Linux software".

If it's high-quality, Windows and MacOS resources should still be listed. Paid sources are shown if they are very popular or by a person, small company, or workers co-op.

## Tagging

There are two types of tags: concept tags and context tags. Concept tags are self-explanatory and context tags are sorted by the process that you may be doing.

## Common Headings

These should be used later to create a "virtual view".

- Blogs & Opinions
- A11Y
- Content Creators
- Books
- Textbooks
- Standards & Specifications
- All other categories
- Interviews
- News
- Formatting
- Linting
- Static Analysis
- Conferences
- Outdated
- Fun

## common things

- The ... Fiasco
- Falsehoods about ...
- ... considered harmful

## Website

A small Go server that renders my bookmark catalog as a website. It only listens on localhost.

- **Markdown**: `~/Documents/Knowledge/Catalog` (only the raw Markdown lives there; override with `CATALOG_CONTENT_DIR` if it lives elsewhere). Every top-level directory is a section, ordered in the sidebar by the `weight` in its `_index.md`. When adding a new one, also add it to `data/directory_order.yaml` so that it is listed on the home page. Top-level files are ignored, except for `~Other.md`.
- **Rendering**: pages are kept in memory. The server watches the Markdown and reloads open pages when it changes.
- **Open file**: the button on each page calls `POST /api/files/open` with `{ editor, path, line?, column? }`, where `editor` is `vscode`, `zed`, `sublime`, or `kate`. Requests from other sites are rejected.
- **Settings**: `/settings/` configures the browser extension. It saves to `~/.config/catalog/settings.json` (override with `-settings`).
- **Add to TODO**: `POST /api/todo` with `{ title, url, description }` appends `- [title](url) - description` to `TODO.md`, unless the URL is already in it. It requires the token from the settings page as `Authorization: Bearer <token>`.
- **Assets**: `static/`, `templates/`, and `data/` are embedded in the binary, so run `bake service-install` again after changing them. The styles and search come from the [Book theme](https://github.com/alex-shpak/hugo-book) (see `static/LICENSE.hugo-book`); local changes go in `static/styles/custom.css`.

```sh
bake dev             # serve on port 6007, and reload when templates or static files change
bake build           # build to ~/.dev/.data/catalog-server
bake test            # run the tests
bake commit          # commit the Markdown repository, using today's date as the message
```

## Run as a user service

Requires Go. `bake service-install` builds the server, renders `config/catalog.service` from `config/catalog.service.in`, symlinks it into `~/.config/systemd/user/`, then enables and (re)starts it. It serves on port 6006 by default.

```sh
bake service-install          # port 6006
bake service-install 8080     # custom port
PORT=8080 bake service-install
bake service-uninstall        # stop, disable, and remove
```

## Browser extension

`webextension/` adds the current website to `TODO.md`. It has no build step, and works in Firefox, Chrome, and Brave.

1. Install it:
   - **Chrome, Brave**: open `chrome://extensions`, turn on Developer mode, choose "Load unpacked", and pick the `webextension` directory.
   - **Firefox**: open `about:debugging#/runtime/this-firefox`, choose "Load Temporary Add-on", and pick `webextension/manifest.json`. Firefox removes temporary add-ons when it restarts; to keep it, have Mozilla sign it (`web-ext sign --channel unlisted`).
2. Open the settings page of the catalog (<http://localhost:6006/settings/>), and copy the server address and token to the settings of the extension.

## Scripts

These run from the Markdown directory, so relative paths are resolved from there.

```sh
bake search-duplicates-all [--fix] [paths...]        # links duplicated across the catalog
bake search-duplicates <original_file> [paths...]    # links in a file that are already in the catalog
bake organize-headings [--dry-run] <file-or-directory>  # requires deno on PATH
./scripts/parse_bookmarks.ts ./bookmarks.json 'To Organize' > bookmarks.md
```
