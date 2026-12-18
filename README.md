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
    Librarian.app        Mac app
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

**Mac:** double-click `Librarian.app`. It opens in its own window (a native window with a WebKit view, like Safari's engine) with the usual menus; closing the window quits it. The first time, macOS asks to let it access files on a removable volume: click Allow. Its log is in `data/librarian.log`.

**Windows:** double-click `Librarian-windows.exe` and keep its window open while you use it.

Commands, from a terminal (on Mac the program is `Librarian.app/Contents/MacOS/Librarian`):

```bash
Librarian scan                # pick up files added or moved on disk
Librarian import --source ../ingest --tz America/Toronto --dry-run
Librarian import --source ../ingest --tz Asia/Shanghai --trip 2026-china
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

Requires Go 1.26+ and, for the Mac app, the Xcode command line tools (the window uses Cocoa and WebKit). The Windows build is pure Go.

```bash
./build.sh                         # dist/Librarian.app (universal) and dist/Librarian-windows.exe
./build.sh /Volumes/MyDrive/Librarian
```

`tools/icongen` draws the app icon.

During UI work, set `LIBRARIAN_WEB=./web` to serve the UI from disk instead of the embedded copy.

## License

GPL-3.0. See [LICENSE](LICENSE). ffmpeg is a separate program with its own license.
