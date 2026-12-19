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

Move to Trash (Delete) only hides an item in the app. Empty Trash moves the files to the Finder Trash on Mac, and deletes them on Windows.

## Video playback

In the Mac app, videos play in the Mac's own player (AVPlayer, the same one QuickTime uses), so 4K 60 fps HEVC from an iPhone starts at once and plays smoothly. The page draws its controls over it. If the Mac's player can't open a file, it plays in the web player instead, converting it on the fly if needed. Windows and the browser always use the web player.

## Live Photos

An iPhone Live Photo is two files with the same name: the photo (`IMG_1234.HEIC`) and a clip of up to about 3 seconds (`IMG_1234.MOV`). Librarian pairs them by name and folder and shows the pair as one item with a Live badge. Rest the pointer on it in the grid to see it move. In the viewer, point at **LIVE** or press L to play it with sound. Tagging, captions, Trash and restore always act on both files, the clip is left out of Similar and auto-tagging, and `has:live` finds them all. The files on disk stay as they are.

## Devices: clearing your phone and cameras (Mac)

Plug in your iPhone (unlock it and tap **Trust** if it asks) or a camera with a cable. Each one shows under **Devices** in the sidebar, and several can be plugged in and working at once. A device's page counts what is already in your library and offers **Delete N Items from …**.

Librarian only deletes a photo or video from the phone when a file with the same name (or the import's clash name, like `IMG_1234_2.HEIC`) and exactly the same size is in the library, not in its Trash, and on the drive when you click. A Live Photo or edited copy counts only when every part of it is in the library (`.AAE` edit settings aren't kept as files). Everything else stays on the phone and is listed with the reason. Each deletion is written to the log.

The phone has to allow it: with iCloud Photos on, an iPhone doesn't let a Mac delete over the cable. Deleted items may not go to Recently Deleted on the phone, so treat it as permanent.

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
Librarian autotag 100                                 # tag up to 100 untagged items with Claude (0 or nothing = all)
Librarian tagcompare 10                               # try Opus and Haiku on 10 items and compare tags and cost (saves nothing)
Librarian similar                                     # list groups of near-duplicates
Librarian mcp --library /Volumes/MyDrive/library      # read-only MCP server for AI assistants (see below)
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
| `has:` | `has:location`, `has:nolocation`, `has:caption`, `has:notags`, `has:screenshot`, `has:notscreenshot` (also just type "screenshot") |

Plain text works too: typing `iphone`, `60fps` or `4k` suggests the matching filter, and Enter turns it into a chip.

Plain text matches file names, folders, tags, captions and month names.

### Auto-tagging

**Auto-Tag…** (in the Tags view, top right) tags every untagged photo and video ("street", "food", "shanghai", "hotel"…). Pick the model in the sheet:

- **Claude Opus 5.5 or Haiku 5.5** give the most specific tags (landmarks, signs, places). They need an [Anthropic API key](https://platform.claude.com) in a `.env` file next to Librarian (`ANTHROPIC_API_KEY=…`) or in the environment. The `.env` file is ignored by git.
- **On this computer (Qwen 3.5)** is free and private: nothing leaves your machine. It runs Qwen 3.5 4B through [Ollama](https://ollama.com), six items at a time, at about a second an item on an Apple-silicon Mac. Install Ollama, then click **Download Model** in the sheet (about 4 GB, once). Librarian starts Ollama when it needs it. Its tags are shorter and a little less accurate than Claude's.

With Claude:

- **What is sent:** each photo's grid thumbnail, plus its date, camera and place. For a video, one picture of up to six frames: Librarian checks a tiny frame every 5 seconds and keeps only the ones that look different, so a long static shot costs one frame and a busy clip gets its distinct scenes. Your files are never changed or uploaded.
- **Cost:** about half a cent an item on Claude Opus 5.5, or a fiftieth of a cent on Claude Haiku 5.5 (pick in the sheet). Runs of more than 25 items use the half-price Batch API and usually finish within an hour. You can quit Librarian meanwhile; it picks up the results when it next opens the library.
- **Tags view:** click a tag to select it, Cmd- or Shift-click to add more, or drag a box over several. Delete (or right-click) removes the selected tags; the items stay. Double-click opens a tag.
- **Tags added automatically** are kept out of the Tags view and the tag pickers, so those stay your own; search still finds them, and its suggestions mark them with ✦. On an item they show and a dashed outline. Click one to keep it as your own, or × to remove it. Tick **Tag new imports automatically** to tag each import as it lands.
- **Re-Tag Automatically** (right-click a selection) asks again with the chosen model; the new answer replaces the earlier automatic tags but keeps the ones you kept.

### Near-duplicates

**Similar** in the sidebar groups photos and videos that look almost the same: bursts, edits, resized or re-encoded copies. Librarian compares a perceptual hash of each thumbnail, all on your computer. The best copy (most pixels, then largest file) comes first, marked **Best**. **Select Extras** selects the rest of a group; press Delete to move them to Trash. Exact copies never get this far: import skips files it already has.

### Finding the best shots

Select the photos from a shoot, right-click, and choose **Find Best Shots**. Everything runs on your computer and nothing is sent anywhere. About 300 photos take under half a minute.

- Each photo is checked for **focus** (missed focus or motion blur) and **exposure** (blown out or too dark). On a Mac, Apple's on-device Vision framework also gives an **overall look** score and checks for **closed eyes** on faces big enough to see.
- Within each group of near-duplicates, the best frame is picked (one more for every six frames in a long run). Weaker frames are rejected with a reason ("a similar shot is better", "softer than a similar shot"). Clear failures are rejected on their own. Other strong shots are picked too.
- Results are the tags **pick** and **reject**, in the **Picks** and **Rejects** smart folders. The info panel's **Shot** section says why. Nothing is deleted: look through Rejects, then move what you don't want to Trash. Running it again replaces the earlier pick and reject tags.

From a terminal: `Librarian cull 2026-07-31` checks one day's photos.

### MCP server (read-only)

`Librarian mcp` lets AI assistants that speak the [Model Context Protocol](https://modelcontextprotocol.io) search and describe your library: summary, search by text, tag, camera, date or location, item details, near-duplicate groups, tags and smart folders. It opens the database read-only, and it has no tools that change anything. Make changes in the app.

Claude Desktop (`claude_desktop_config.json`):

```json
{ "mcpServers": { "librarian": {
  "command": "/Volumes/MyDrive/Librarian/Librarian.app/Contents/MacOS/Librarian",
  "args": ["mcp", "--library", "/Volumes/MyDrive/library"] } } }
```

Claude Code:

```bash
claude mcp add librarian -- /Volumes/MyDrive/Librarian/Librarian.app/Contents/MacOS/Librarian mcp --library /Volumes/MyDrive/library
```

### Shortcuts

| Key | Action |
| --- | --- |
| Click, Shift-click, Cmd/Ctrl-click | Select |
| Space / Enter | Open |
| Arrows | Move selection (Shift extends) |
| T | Add tags |
| Delete | Move the selected or open items to Trash (Put Back in Trash) |
| R / Shift+R | Rotate the selected or open item right / left, for a photo or video that shows sideways or upside down. The turn is saved in the library and the file isn't changed |
| Cmd+Z (Ctrl+Z) | Undo the last move to or out of Trash, or the last rotation |
| L (in the viewer) | Play the Live Photo's motion |
| X (in the viewer) | Select or unselect the open item; close the viewer and press Delete to trash all of them |
| Space (with several selected) | Open the viewer on just the selected items, for a second pass |
| / | Search |
| Cmd/Ctrl+A | Select all |
| Esc | Clear selection / close (in the viewer, clicking the dark space around the picture also closes it) |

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
