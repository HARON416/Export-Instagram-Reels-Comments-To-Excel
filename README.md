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

When prompted:

```text
Enter Instagram post URL to scrape comments from:
```

Paste the Instagram post or reel URL and press Enter.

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
