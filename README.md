# Librarian

A small, portable photo and video library for an external drive. Put the app on the drive next to your media, open it on Mac or Windows, and browse everything on one scrolling timeline instead of clicking through folders.

- One grid of every photo and video, grouped by month
- Sidebar with All, Recents (what you opened or changed lately), Tags, Trash, Smart Folders and a Folders tree
- Tags and notes stored in a SQLite database inside the library, not in folder names
- Smart folders that fill themselves from rules (type, tags, dates, text)
- Search and filter by type
- Camera, lens, exposure, location (with a Show in Maps button), frame rate, bit depth and audio details in the info panel. A small map shows where it was taken, in the same style as Places.
- Places: a 3D globe of everything with a location, clustered as thumbnails (MapLibre GL, map data © OpenStreetMap via OpenFreeMap). Search filters apply to it too. The Home button (or H) flies back out to show everything.
- Videos stream straight away: clips with audio browsers can't play (Sony's PCM) have only the sound converted on the fly; anything else gets a cached preview.
- GPS tracks: import GPX files recorded on your phone (+ → GPS Tracks…, or `Librarian gpx day1.gpx`) and every photo and video without GPS gets its location from the track at the moment it was taken. Without a track, shots borrow an approximate location from a shot with GPS taken within 30 minutes. Both are stored in the database only, never in your files
- HEIC photos and videos preview in the browser; formats a browser can't play (10-bit 4:2:2, PCM audio) get a one-time preview conversion
- Import with duplicate detection (md5) and verified copies
- Originals are never re-encoded, compressed or modified

It is a single Go binary. On Mac it opens in a native window; on Windows it serves a local web UI on `127.0.0.1` and opens your browser. No Docker, no server, no account.

## Libraries

Like an Obsidian vault, a library is just a folder. The first time you open the app it asks you to create a new library or open a folder you already have. Switch between libraries from the library name at the top of the sidebar.

```
<library>/
  2026/2026-07/          all files taken that month
  unsorted/              files with no readable date
  .librarian/            hidden; the app's own data
    library.db           tags, notes, smart folders, trash
    thumbs/ previews/    generated, safe to delete (Empty Cache rebuilds them)
```

The list of libraries you've opened is kept per computer, in `~/Library/Application Support/Librarian/` on Mac and `%AppData%\Librarian\` on Windows.

## Trash

Move to Trash (⌘⌫) only hides an item in the app. Empty Trash moves the files to the Finder Trash on Mac, and deletes them on Windows.

## Requirements

[ffmpeg](https://ffmpeg.org) and ffprobe, for thumbnails and previews.

- **Mac:** `brew install ffmpeg`
- **Windows:** `winget install ffmpeg`, or put `ffmpeg.exe` and `ffprobe.exe` in `Librarian/bin/windows/` to keep the drive self-contained.

Without ffmpeg the app still runs, but without thumbnails or previews.

## Usage

**Mac:** double-click `Librarian.app`. It opens in its own window (a native window with a WebKit view, like Safari's engine) with the usual menus; closing the window quits it. The first time, macOS asks to let it access files on a removable volume: click Allow. Its log is in `~/Library/Application Support/Librarian/librarian.log`.

**Windows:** double-click `Librarian-windows.exe` and keep its window open while you use it.

Commands, from a terminal (on Mac the program is `Librarian.app/Contents/MacOS/Librarian`):

```bash
Librarian scan --library /Volumes/MyDrive/library     # pick up files added or moved on disk
Librarian describe IMG_0001.HEIC                      # print the date and details Librarian reads from a file
Librarian import --library /Volumes/MyDrive/library --source ../ingest --dry-run
Librarian import --library /Volumes/MyDrive/library --source ../ingest --tags 2026-china
Librarian zones                                       # show camera files whose time zone would change; "zones apply" saves it
```

Without `--library`, commands use the library the app opened last. Time zones are worked out per file (below); `--tz Asia/Shanghai` forces one zone instead.

### How files are dated

1. Photo EXIF capture time (camera wall clock)
2. DJI filename timestamp
3. iPhone `com.apple.quicktime.creationdate`
4. Video container creation time (UTC), put in the right time zone
5. File modification time, the same way

Camera clocks are often left on home time while travelling, so camera files whose real moment is known (a UTC time, or a time with its offset) get their zone from evidence, in this order:

- an iPhone shot (in the library or the same import): one up to 6 hours later, else the last one up to 14 days before, else one up to 36 hours later
- the zone the camera recorded (Sony clips and photos), unless it is within an hour of home, which usually means the camera missed daylight saving
- home: this computer's time zone

Only the database changes; files are not moved. Rescans apply the same rules to new files.

### Search

Click the search field to see the filters. Pick one (or type it), then pick a value; it becomes a chip, and Backspace removes the last chip. Filters combine with each other and with plain text.

| Filter | Example |
| --- | --- |
| `tag:` | `tag:2026-china` (several tags must all match) |
| `type:` | `type:video` |
| `in:` | `in:july 2026`, `in:2025` |
| `before:` / `after:` | `after:may 2026` |
| `camera:` | `camera:Sony` (every Sony), `camera:Apple iPhone 17` |
| `lens:` | `lens:E PZ 16-50mm F3.5-5.6 OSS` |
| `fps:` | `fps:60` |
| `res:` | `res:4K`, `res:1080p` (videos) |
| `has:` | `has:location`, `has:nolocation`, `has:caption`, `has:notags` |

Plain text works too: typing `iphone`, `60fps` or `4k` suggests the matching filter, and Enter turns it into a chip.

Plain text matches file names, folders, tags, captions and month names.

### Shortcuts

| Key | Action |
| --- | --- |
| Click, Shift-click, Cmd/Ctrl-click | Select |
| Space / Enter | Open |
| Arrows | Move selection (Shift extends) |
| T | Add tags |
| Cmd+Delete | Move to Trash (Put Back in Trash) |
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
