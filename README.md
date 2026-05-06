# Instagram Reels Comments Extractor

Interactive Go tool for exporting Instagram reels comments and replies to Excel.

It opens a real browser, waits for you to log in to Instagram, captures the rotating request values Instagram uses internally, then fetches comments through Instagram's GraphQL endpoints and writes the results to `.xlsx` files.

## What it does

- Accepts an Instagram post or reel URL at runtime
- Opens a browser window and reuses a local profile in `browser_profile/`
- Captures fresh session/request tokens from live Instagram traffic
- Scrapes top-level comments and nested replies
- Exports results to Excel in `exports/`
- Creates a smaller sample export when the dataset is larger than 100 rows

## Requirements

- Go `1.25.6` or newer
- A desktop environment where Chrome/Chromium can be launched
- A valid Instagram/Facebook login that can access the target post

## Project structure

- `main.go`: interactive entrypoint
- `utils/login.go`: launches the browser and handles login wait
- `utils/hijack.go`: captures Instagram request config from browser traffic
- `utils/instagram.go`: fetches comments/replies and exports Excel files
- `exports/`: generated Excel files
- `browser_profile/`: persistent browser session data

## How to run

Install dependencies and start the tool:

```bash
go mod tidy
go run main.go
```

Or use the make target:

```bash
make run
```

Print the embedded build version:

```bash
go run . -version
```

When prompted:

```text
Enter Instagram post URL to scrape comments from:
```

Paste the Instagram post or reel URL and press Enter.

You can also pass the URL directly:

```bash
go run . -url "https://www.instagram.com/reel/..."
```

## Windows build metadata

The repo includes Windows packaging metadata so the `.exe` can carry a product
name, version block, icon, and manifest:

- `app.manifest`: requested execution level and common Windows settings
- `app.rc`: icon, manifest, and version resource definitions
- `build.sh`: reproducible build entrypoint for release builds
- `version.go`: runtime version string populated through `-ldflags`

To build a Windows executable with embedded metadata:

```bash
chmod +x build.sh
TARGET_OS=windows TARGET_ARCH=amd64 VERSION=0.1.0 ./build.sh
```

Or use the make target:

```bash
make windows
```

The compiled executable is written to `dist/`, for example:

```text
dist/instagram-comments-extractor-0.1.0-windows-amd64.exe
```

If a compatible `windres` binary is available, `build.sh` generates a temporary
`rsrc_windows_<arch>.syso` file before `go build`. That generated `.syso` file
should usually not be committed; it is architecture-specific build output.

`dist/` is build output and should usually not be committed to the repository.
For people who just want to download the Windows executable, prefer attaching the
signed `.exe` to a GitHub Release or another release/download page instead of
checking binaries into git.

## Runtime flow

1. The tool opens a visible browser window using the local `browser_profile/` directory.
2. If you are not already logged in, complete the Instagram/Facebook login in the browser within 3 minutes.
3. The tool navigates Instagram reels until it finds one with enough comments to trigger the internal comments and replies requests it needs.
4. Once those request values are captured, it closes the browser and scrapes comments for the URL you entered.
5. The export is written to `exports/`.

## Output

Generated files are saved in `exports/` with names like:

```text
exports/instagram_comments_YYYYMMDD_HHMMSS_TOTAL.xlsx
exports/instagram_comments_YYYYMMDD_HHMMSS_TOTAL_sample.xlsx
```

The main workbook includes:

- `Comments` sheet with comment text, author, timestamps, likes, reply counts, depth, parent linkage, and comment URL
- `Metadata` sheet with source URL, extraction time, and totals

## Notes

- The browser profile is intentionally persisted so you do not have to log in every run.
- Scraping uses delays and retries, so large posts can take a while.
- If Instagram expires the session or blocks a request, the tool may save an HTML debug file in the project root.
- The tool currently runs as an interactive CLI; there are no command-line flags yet.

## Troubleshooting

If login never completes:

- Make sure the browser window opened successfully
- Finish any Instagram/Facebook checkpoints in the browser
- Re-run the tool if the 3-minute login window expires

If scraping fails with session or HTML errors:

- Delete `browser_profile/` only if the saved session is bad and you want a fresh login
- Log in again and retry
- Verify the target post is accessible from the logged-in account

If no export appears:

- Check the terminal for export errors
- Confirm the `exports/` directory is writable
