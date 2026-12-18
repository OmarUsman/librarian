# Librarian

A small, portable photo and video library for an external drive. Put the app on the drive next to your media, open it on Mac or Windows, and browse everything on one scrolling timeline instead of clicking through folders.

- One grid of every photo and video, grouped by month
- Trips and tags stored in a SQLite database on the drive, not in folders
- Search, filter by type, ratings and notes
- HEIC photos and videos preview in the browser; formats a browser can't play (10-bit 4:2:2, PCM audio) get a one-time preview conversion
- Import with duplicate detection (md5) and verified copies
- Originals are never re-encoded, compressed or modified

It is a single Go binary that serves a local web UI on `127.0.0.1` and opens your browser. No Docker, no server, no account.

## Drive layout

```
<drive>/
  library/
    2026/2026-07/        all files taken that month
    unsorted/            files with no readable date
  Librarian/
    Librarian-mac
    Librarian-windows.exe
    bin/windows/         ffmpeg.exe, ffprobe.exe (Windows only)
    data/
      library.db         tags, trips, ratings, notes
      thumbs/ previews/  generated, safe to delete
  ingest/                staging folder for new footage
```

The app looks for `library/` in the folder above its own. Use `--root <path>` to point it elsewhere.

## Requirements

[ffmpeg](https://ffmpeg.org) and ffprobe, for thumbnails and previews.

- **Mac:** `brew install ffmpeg`
- **Windows:** `winget install ffmpeg`, or put `ffmpeg.exe` and `ffprobe.exe` in `Librarian/bin/windows/` to keep the drive self-contained.

Without ffmpeg the app still runs, but without thumbnails or previews.

## Usage

Double-click the app, or run it from a terminal:

```bash
./Librarian-mac                     # open the library in your browser
./Librarian-mac scan                # pick up files added or moved on disk
./Librarian-mac import --source ../ingest --tz America/Toronto --dry-run
./Librarian-mac import --source ../ingest --tz Asia/Shanghai --trip 2026-china
```

`--tz` is only used for videos that have no local time embedded. Photos use the camera's own clock.

### How files are dated

1. Photo EXIF capture time (camera wall clock)
2. DJI filename timestamp
3. iPhone `com.apple.quicktime.creationdate`
4. Video container creation time, converted to `--tz`
5. File modification time in `--tz`

### Shortcuts

| Key | Action |
| --- | --- |
| Click, Shift-click, Cmd/Ctrl-click | Select |
| Space / Enter | Open |
| Arrows | Move selection (Shift extends) |
| 1–5, 0 | Rate, clear rating |
| T | Add tags |
| / | Search |
| Cmd/Ctrl+A | Select all |
| Esc | Clear selection / close |

## Building

Requires Go 1.26+. The SQLite driver is pure Go, so cross-compiling needs no C toolchain.

```bash
GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o Librarian-mac .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o Librarian-windows.exe .
```

During UI work, set `LIBRARIAN_WEB=./web` to serve the UI from disk instead of the embedded copy.

## License

GPL-3.0. See [LICENSE](LICENSE). ffmpeg is a separate program with its own license.
