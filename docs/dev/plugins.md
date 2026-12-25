---
title: Plugins
description: The plugin manifest, the sandbox plugins run in, and how a plugin version is published.
level: Expert
sidebar: { order: 8 }
---

A plugin is one Linux program that HolyArrs downloads, checks and runs in a locked-down sandbox. Only plugins signed by HolyArrs install. Users see them on the Plugins page; see [Plugins](../run/plugins.md).

## Where plugin code lives

Plugins live in the [HolyArrs-Plugins](https://github.com/HolyArrs/HolyArrs-Plugins) repo, not in this one. Ours sit in its `plugins/<id>/` folders (Tailscale is `plugins/tailscale`); community plugins live in their authors' own repos and are listed in its `catalog/`. Each plugin folder holds its Go source and a `holyarrs-plugin.json` file. The release tools turn that folder into a published version.

## The manifest

Each published version has a `manifest.json`. The release tools build it from `holyarrs-plugin.json` plus the built file.

| Field | Content |
|---|---|
| `id` | Lowercase letters, digits and dashes, up to 64 characters |
| `name` | Shown on the Plugins page |
| `version` | Plain `X.Y.Z`. A published version never changes |
| `author` | Who made it |
| `access.hosts` | Websites the plugin may reach, up to 100. Plain lowercase names; `*.example.com` covers every name under `example.com` but not `example.com` itself. No addresses, ports or paths |
| `access.folders` | Folders the owner picks for it at install, up to 100. Either a name (read only), or `{"name": "music", "mode": "read" or "read_write", "why": "...", "required": true}` |
| `access.actions` | HolyArrs actions it may call |
| `access.events` | Optional. What happens in HolyArrs that the plugin wants to be told, such as `["library.add"]`. See [Events](#events) |
| `min_app_version` | Oldest HolyArrs that may install it |
| `sha256` | Hash of the plugin file. Added by the release tools |
| `description` | Optional. One short line |
| `icon` | Optional. A PNG or SVG data URL under 48 KB. In `holyarrs-plugin.json`, set `icon_file` to a `.png` or `.svg` next to it instead |
| `support_email`, `support_url` | How people reach the author for help. A listed plugin needs at least one; the URL must be https. The Plugins page shows them under Contact |
| `size` | Size of the plugin file in bytes for that CPU type. Added by the release tools |
| `download_types` | Optional. Download types the plugin brings itself, beyond torrent and usenet, such as `["soulseek"]`. Up to 4, each 2 to 31 lowercase letters, digits and dashes, starting with a letter. See [Own download types](#own-download-types) |
| `themes` | Optional, HolyArrs 1.4.0 or newer. Theme files the plugin brings, such as `["themes/sunset.json"]`. See [Themes](#themes) |

The Plugins page shows these lists to the owner before install. Installing approves the websites and events; each folder gets a real folder only once the owner picks one. An update that asks for more (a new website, event or folder, or `read_write` where `read` was approved) is installed but held until the owner approves it. An update that asks for less starts at once.

### Themes

A plugin can bring up to 10 themes. List them in `themes`; each path is `themes/<name>.json` (lowercase letters, digits, `-` and `_`) and the file is published next to `manifest.json` in the same version folder. For a developer-folder plugin, put the files in a `themes` folder beside `holyarrs-plugin.json`.

Each file is a normal theme file, the same format people import in Settings > Look & Language, checked the same way when the plugin installs or updates: unknown keys are dropped, colours are checked and text is nudged until it reads well. A file over 8 KB, one that is not a theme, a path of another shape, an id that a built-in theme uses or that the plugin already used, and anything past the tenth is skipped. The owner sees a plain warning for each skipped file when they open the plugin; the install itself never fails because of a theme.

Good themes show under **From plugins** on the Add-ons page, Themes tab, and in Settings > Look & Language, with the plugin's name. They are read-only. While the plugin is stopped, or once it is removed, its themes are gone, and anyone using one gets the server's default theme.

### What a plugin gets

- `HTTPS_PROXY`, `HTTP_PROXY` and `ALL_PROXY` point at the plugin's own proxy in HolyArrs. Use your HTTP library's standard proxy support. A connect that ignores them still ends at the proxy, which then reads the TLS server name.
- `HOLYARRS_PLUGIN_FOLDER_<NAME>` for each approved folder (the name in capitals, other characters as `_`), and `HOLYARRS_PLUGIN_FOLDERS` as a JSON map of name to path.
- `HOLYARRS_PLUGIN_NO_UDP=1`: UDP is not available. Only TCP to the listed websites on ports 443 and 80 works.

### Own download types

A plugin that serves an Indexer (`plugin://<id>`) and a Downloader can bring a download type of its own, for downloads that are neither torrent nor usenet:

- List it in `download_types`, for example `["soulseek"]`.
- The owner adds the plugin's Indexer with that type as its protocol, and a Downloader of kind `plugin` (address `plugin://<id>`) with the same type. HolyArrs refuses a type the plugin did not list.
- Every result from that Indexer carries the type. A Release of that type only ever goes to a Downloader of the same type, never to a torrent or usenet client, and torrent or usenet Releases never go to it.
- Releases of the type wait like usenet ones in the pick rules. When a protocol is preferred, two Releases that are both not on it tie on that step.
- Sonarr- and Radarr-style API clients see the protocol as `unknown`.

The `plugin-torrent` and `plugin-usenet` Downloader kinds keep working as before.

## Events

A plugin that lists `access.events` is told each one as it happens: one line of JSON on its standard input per event.

```json
{"event":"library.add","id":4182,"delivery":"c562d0875d914e3b","at":"2026-11-24T06:15:47Z","payload":{"moment":"add","event_kind":"title_added","subject":"Added: Arrival (2016)","text":"Added Arrival","movie":{"id":1,"name":"Arrival","year":2016,"tmdb":"329865","imdb":"tt2543164"},"data":{}}}
```

- Read standard input line by line. Each line is one event. `id` is the event's number in HolyArrs's history: it only grows, survives restarts and stays the same when an event is sent again. Keep the highest `id` you handled and skip anything at or below it. `delivery` is unique per line.
- `payload` has the title it is about (`movie`, `show` with `episodes`, or `artist` with `tracks`) and, for most events, `text` and `data`. Links in them read `[link]` and full paths of the server are cut to their last name.
- Events about a download include its id in `payload.data.download_id`, including during catch-up. Use it for `/api/v1/downloads/{id}/...` calls; the line's `id` identifies the History event instead. The field is absent when no download is associated with the event.
- Requests and reports carry their ids and the title only, never who asked, who decided or what anyone wrote.
- Events from different things can arrive out of order. A plugin that reads too slowly loses lines (up to 256 wait); HolyArrs never waits for it, and lost lines are not sent again. Delivery is at most once: if the plugin or HolyArrs stops suddenly, lines written but not yet read can be lost, and catch-up may skip an event that arrived just before a newer one. Use the `id` to skip any line you have already handled.
- **Catch-up:** when a plugin starts again (after a stop, an update or a HolyArrs restart), it first gets the events it missed, up to 1000, then the live ones. The very first start, and the first start after the owner approved other events, begin with what happens from then on. If more than 1000 were missed, a line `{"event":"missed","payload":{"after":<id>}}` follows the 1000: read what you need from scratch.
- Standard input ends (EOF) when HolyArrs stops the plugin.
- Plugins that list no events get nothing on standard input, as before.

| Event | When |
|---|---|
| `library.add` | A title is added |
| `library.delete` | A title, or some of its episodes, is deleted |
| `library.import` | Files are placed in the Library |
| `library.upgraded` | A file is replaced by a better one |
| `library.rename` | Files get new names |
| `library.artwork` | A title gets new cover art |
| `library.subtitle` | A subtitle is saved or upgraded, or could not be |
| `library.needs_decision` | Something needs the owner's decision |
| `library.edited` | A title's details are changed by hand |
| `library.refreshed` | A title's details are refreshed |
| `library.moved` | A title moves to another Library folder |
| `library.episodes_changed` | A show's episodes or an artist's albums are added or changed |
| `library.adopted` | A folder found on disk is added to the Library |
| `library.file_missing`, `library.file_back` | A file goes missing, or is back |
| `download.grab` | A Release is sent to a Downloader |
| `download.done` | A download finishes |
| `download.failed` | A download fails |
| `download.rejected` | A finished download is turned down at import |
| `download.vanished` | A download disappears from its Downloader |
| `search.done`, `search.failed` | A search finishes, or fails |
| `search.release_held` | A Release is held back |
| `request.made`, `request.approved`, `request.declined`, `request.available` | A request moves along (ids and title only) |
| `report.made`, `report.fixed` | A problem is reported or fixed (ids, kind and title only) |
| `system.health` | A health check breaks or recovers |
| `system.media_server_updated` | A media server is told about new files |
| `system.list_synced` | An Outside list is synced |
| `system.folder_unreachable` | A Library folder can't be reached |
| `system.disk_low` | An import was refused because the disk is too full |

## Bot-check solver hook

A plugin can open the bot check (Cloudflare, DDoS-Guard) that some sites put in front of their feed, for example by asking a FlareSolverr or Byparr the owner runs. HolyArrs runs no browser itself; with no such plugin, an Indexer behind a bot check stays **Blocked** as before.

The plugin asks for the `sources.botcheck` action. The Plugins page shows it with the "Sees everything sent through it" warning, because it is handed the Indexer's page address, key included.

The plugin polls for work with its token and answers each job:

- `GET /api/v1/plugin-hooks/botcheck` waits up to 25 seconds and answers `200` with a job, or `204` when none came. Ask again.
- `POST /api/v1/plugin-hooks/botcheck` with `{"job": "<id>", "data": <answer>}`, or `{"job": "<id>", "error": "<why>"}` when it could not pass the check. HolyArrs waits up to 75 seconds for the answer.

A job has `op` `"open"` and this payload:

```json
{"url": "https://site.example/api?t=search&q=dune&apikey=...", "proxy": {"url": "socks5://vpn:1080", "username": "me", "password": "..."}}
```

`proxy` is the Indexer's own proxy, when it has one, so the page comes from the same address as every other call to that Indexer. Open `url` with a plain GET. The answer:

```json
{"url": "https://site.example/api?t=search&q=dune&apikey=...", "status": 200, "body": "<html>...</html>", "cookies": [{"name": "cf_clearance", "value": "..."}], "user_agent": "Mozilla/5.0 ..."}
```

`url` is where the browser ended, `body` the page as text (up to 16 MB). HolyArrs takes the feed back out of a browser page itself: JSON or text in a `<pre>`, and XML shown by Chrome's XML viewer.

What HolyArrs checks, so a plugin can't widen what an Indexer reaches:

- Only a plain GET that meets a bot check is handed over. A POST, a call with its own headers (a site sign-in cookie) and a plugin Indexer never are.
- The page must be on the Indexer's own site, and the Indexer's address rule (local network or not, never cloud metadata addresses) is checked before the plugin is asked and again on `url`. Another site (`www.` aside), or a name that now leads somewhere the Indexer may not go, is refused and nothing is kept.
- The cookies and User-Agent are kept per host and sent straight to the site on later calls, until the site checks again. Cookies that could break the header are left out.
- An Indexer with a key, passkey or proxy password is only handed to the plugin it was saved with. Its pin is the plugin id plus the hosts it may reach, so installing another solver, or adding a host to it, needs the key typed again on the Indexer. An Indexer with no key needs nothing.
- With more than one solver, the first by id serves.

### A FlareSolverr plugin

The FlareSolverr plugin ([holyarrs-flaresolverr](https://github.com/wozniakpawel/holyarrs-flaresolverr), listed in [HolyArrs-Plugins](https://github.com/HolyArrs/HolyArrs-Plugins)) does this; see [Get past bot checks with FlareSolverr](../downloads/flaresolverr.md). It needs one setting, the FlareSolverr address (such as `http://flaresolverr.home.arpa:8191`), and that host added by the owner on the Plugins page, since only hosts the owner adds may reach the LAN. For each job it sends FlareSolverr `POST /v1` with `{"cmd": "request.get", "url": <url>, "maxTimeout": 60000, "proxy": <proxy>}` and maps the answer's `solution` (`url`, `status`, `response`, `cookies`, `userAgent`) to the answer above. When FlareSolverr's `status` is not `"ok"`, it answers with `error` set to its `message`, any address taken out. It also answers with `error` when FlareSolverr does not answer (it then leaves FlareSolverr alone for 10 seconds, doubling up to 2 minutes), takes over 68 seconds, or ends on the check page still. It opens up to 3 pages at once, and when HolyArrs does not answer the poll it waits 1 second, doubling up to a minute.

## Import check hook

A plugin can look at a finished download before it is imported and say pass, review or reject: a music check that the files decode and the track count matches, a virus scan, an audio-language check.

The plugin asks for the `sources.import-check` action. The Plugins page shows it with the "Can stop imports" warning. It works for every download, including ones another plugin brought.

- `GET /api/v1/plugin-hooks/import-check` waits up to 25 seconds and answers `200` with a job, or `204` when none came. Ask again.
- The job's `payload` has `download_id`, `release_id`, `protocol`, `kind` (`movie`, `show` or `album`), `title`; for an album also `artist`, `album` and `tracks` (`disc`, `number`, `title`, `seconds` when known, in order); and `files`: each file as `folder` and `path`, only where it sits in a folder the owner gave this plugin (the `access.folders` setting). A file outside every approved folder is not listed.
- `POST /api/v1/plugin-hooks/import-check` with `{"job": "<id>", "data": {"answer": "pass" | "wait" | "replace" | "review" | "reject", "reason": "<short why>"}}`, or `{"job": "<id>", "error": "<why>"}`.

`pass` imports as usual. `review` leaves the files where they are and puts the download in Review with the reason; a person importing it again skips the check. `reject` turns the Release down and searches again, like any other rejected import, and the reason names the plugin. With several plugins the strictest answer wins (reject, review, wait, replace, then pass).

Every plugin is asked at once, and an import waits up to 10 minutes for the answers. When a plugin is stopped, too slow, or answers with an error or anything else, Health shows a warning for that plugin until its next good answer, and the import goes on unchecked. The owner can turn on **Hold downloads when it can't check them** for the plugin on the Plugins page; the download then waits in Review instead. It also goes to Review, rather than being imported, when such a plugin still answers `wait` after 48 hours.

### Working on a download first

A plugin can change what is imported, for example by re-encoding the video. The download itself is never touched: if one of its files changes, or a side file is added, while you are asked, that import stops and you are asked again later. If they change after you answered `wait`, a later `pass` or `replace` puts the download in Review instead.

`wait` says the plugin is still working. Nothing is placed, and HolyArrs asks again in a minute without holding anything up, so start the work and answer straight away. Ask by `download_id` whether it is done. A plugin that answered `wait` is still waited for while it restarts or answers with an error. After 48 hours the original is imported. Meanwhile the Downloads screen shows the download as **Processing**, followed by the first 60 characters of `reason`, so say there what you are doing, such as `encoding, 40%`.

The job's `files` are everything in the download. `import_files` are the ones HolyArrs would import as it stands: the videos and the side files that go with them. Work on those only. It is empty when HolyArrs would not import every part the download was taken for, such as a fake, a sample or a file still being copied, so answer `pass`.

`replace` hands back the files to import: `{"answer": "replace", "folder": "<name>", "path": "<folder inside it>"}`. It needs the `sources.import-replace` action as well, and `folder` must be a folder from `access.folders` with read and write access. Everything under `path` is imported as the download, so copy over the files you did not change. The files are moved into the Library, so do not hand back links into the download. If the original download is far smaller than its Release claimed, it is imported instead and refused as usual. It is enough to hand back what `import_files` listed. If HolyArrs would not import what you hand back for everything the download was taken for, it imports the originals. A plugin that is turned off or removed while waiting is no longer waited for.

## File change hook

Held back: it exists only while `process_files` is on (see [Setup](setup.md#turn-on-a-held-back-feature)).

A plugin can change new files after import, for example to mark the audio track in the owner's language as default or to drop audio tracks they don't want. HolyArrs owns the timing, the check and the swap; the plugin only writes a new file.

The plugin asks for the `files.process` action. The Plugins page shows it with the "Can replace your new videos" warning. It needs a folder in `access.folders` that holds the Library folder, with `"mode": "read_write"`, so it can write in the work folder. With several such plugins, the first by id serves.

- `GET /api/v1/plugin-hooks/process` waits up to 25 seconds and answers `200` with a job, or `204` when none came. Ask again.
- `POST /api/v1/plugin-hooks/process` with `{"job": "<id>", "data": {"name": "<file name>"}}`, or `{"job": "<id>", "error": "<why>"}`.

The job's op is `"process"`:

```json
{"file_id": 4182, "file": {"folder": "media", "path": "movies/Arrival (2016)/Arrival (2016).mkv"},
 "work": {"folder": "media", "path": "movies/.holyarrs-processing/4182"},
 "audio": {"keep": [0, 1], "default": 1, "languages": ["en", "fr", "de"]}}
```

- `file` is the video, inside one of the plugin's folders. Read it; never change it.
- `work` is an empty folder on the same disk. Write the new file there, with the same extension, and answer its name. HolyArrs empties the folder afterwards.
- `audio.keep` lists the audio tracks to keep, in order, counted from 0 among the audio tracks only (ffmpeg's `0:a:N`). `audio.default` is the one to mark default, or `-1` to leave the marks. `audio.languages` is each original audio track's language, `""` when it names none. Copy every other track as it is.

HolyArrs waits up to 6 hours, in a Job of its own. Then it checks the new file: a regular file in the work folder, the same video, a length within 1% of the original, the same number of subtitle tracks, and the audio tracks asked for, in order, with the right default. Only then does it rename the file into place and move the original to Recently deleted. Any other answer, an `error`, or a failed check leaves the original as it was, and History shows why; the Job is not tried again. A plugin that is stopped or restarting is asked again about once a minute, for a day.

## Subtitle site hook

A plugin can be a subtitle site that HolyArrs searches, scores and saves from like any other, for example one that writes subtitles from the video's audio with a Whisper server the owner runs.

The plugin asks for the `sources.subtitles` action. The Plugins page shows it with the "Adds subtitles it makes beside your videos" warning, and offers **Also allow your own server** for it, so the owner can add their Whisper server. The owner then adds a subtitle site of kind **Plugin** with the address `plugin://<id>`.

The plugin polls for work with its token and answers each job, as for the other hooks:

- `GET /api/v1/plugin-hooks/subtitles` waits up to 25 seconds and answers `200` with a job, or `204` when none came. Ask again.
- `POST /api/v1/plugin-hooks/subtitles` with `{"job": "<id>", "data": <answer>}`, or `{"job": "<id>", "error": "<why>"}`.

Keep polling while you work on a job: a plugin that has not asked for work in 90 seconds is not a live site.

### Search

Op `"search"`. HolyArrs waits up to 30 seconds, since a search asks every site in turn. Only look here; make nothing.

```json
{"kind": "movie", "title": "Arrival", "year": 2016, "imdb": "tt2543164", "tmdb": "329865", "release_name": "Arrival.2016.1080p.BluRay.x264-GRP",
 "languages": ["en", "fr"], "file_id": 4182, "folder": "movies", "path": "Arrival (2016)/Arrival (2016) 1080p BluRay.mkv"}
```

`folder` is the name of one of the plugin's own folders in its manifest, and `path` the video's place inside it, with forward slashes: open `HOLYARRS_PLUGIN_FOLDER_<FOLDER>` joined with `path`. Both are left out when the video is in none of its folders. The full path on the server and the file hash are never sent. Episodes also carry `season` and `episode`, and shows `tvdb`.

The answer is a list of what the plugin can make, up to 20:

```json
[{"key": "track-2:en", "language": "en", "hearing_impaired": false, "forced": false, "format": "srt"}]
```

`key` is the plugin's own id for the offer, up to 200 characters, handed back unchanged; `language` a two-letter code. An empty list means nothing to offer.

### Make

Op `"make"`, when HolyArrs picks an offer. HolyArrs waits up to an hour, in a Job of its own, so a long transcription never holds up other searches.

```json
{"key": "track-2:en", "language": "en", "file_id": 4182, "folder": "movies", "path": "Arrival (2016)/Arrival (2016) 1080p BluRay.mkv"}
```

The answer is the file, up to 8 MB, base64 in `body`:

```json
{"format": "srt", "body": "MQowMDowMDowMSwwMDAgLS0+IC4uLg=="}
```

What HolyArrs does with it:

- Every offer counts as machine-made (**Written from the audio**), whatever the plugin says. It is used only when no subtitle made by a person passes, scores at most 45, and a later search replaces it with a person's file. With the owner's translator set up and a subtitle to translate from, HolyArrs translates first.
- The make link is the video's id, set by HolyArrs; a plugin can't point a make at another file.
- Before it saves, HolyArrs reads the File again. A subtitle that arrived while the plugin worked wins, and the made file is dropped.
- An `error` answer, or no answer within the hour, ends the Job for good: HolyArrs searches again without the plugin and leaves that language for a day. A plugin that stops or restarts mid-make (saving its settings restarts it), or isn't polling yet, is asked again about once a minute until it's back. After a day, HolyArrs stops asking for that make.
- If HolyArrs restarts mid-make, the Job runs again by itself and the plugin is asked for the same `key` once it polls again. Keep finished files in the data folder by `key` and `file_id` for a while, so a second ask answers at once.
- The site's **Downloads per day** caps how many made files HolyArrs takes. A make that found the plugin not running doesn't count.
- Searches queue at most 3 makes at a time, so a large backlog doesn't line up in front of one GPU; the rest wait for a later search. While the scheduled search for missing subtitles runs, the makes it queued wait until it's done. An offer the owner picks in **Choose** is never held back.

To line up a saved subtitle with the audio, a plugin with `files.subtitles.change` calls `POST /api/v1/subtitles/{id}/sync` with one `offset_ms`, or with `breaks` when the offset changes partway through, as it does for an extended cut or a recording with ad gaps. See [Subtitles](../library/subtitles.md#for-experts) for the rules. `POST /api/v1/subtitles/{id}/sync/undo` takes a fix back.

To read a file before its torrent finishes, for example to check its tracks with MediaInfo, a plugin with `downloads.change` calls `PUT /api/v1/downloads/{id}/piece-order`. `{"first_last": true}` makes the Downloader fetch each file's first and last pieces first, and `{"sequential": true}` makes it fetch the pieces in order. Send `false` to turn one off; a switch left out stays as it is. The call sets the state rather than flipping it, so sending the same body twice changes nothing. It answers the torrent's order after the change, and `GET /api/v1/downloads/{id}/piece-order` (`downloads.read`) reads it. Only qBittorrent has these switches; other Downloaders answer `409`. `PUT /api/v1/downloads/{id}/files` sets which files to fetch and how soon.

## Metadata hook

A plugin can add to a title's page. It asks for the `sources.metadata` action and polls like the other hooks:

- `GET /api/v1/plugin-hooks/metadata` waits up to 25 seconds and answers `200` with a job, or `204` when none came. Ask again.
- `POST /api/v1/plugin-hooks/metadata` with `{"job": "<id>", "data": <answer>}`, or `{"job": "<id>", "error": "<why>"}`.

The job's `op` says what is asked.

**`ratings`** (`payload`: `kind`, `id`) answers `{"scores": [{"source": "Letterboxd", "value": 4.1, "max": 5, "votes": 900}]}`: up to 5 scores shown beside the server's own. A source the server already rates is never replaced.

**`details`** (`payload`: `kind`, `ids`) is a fallback for a title in the Library that has no saved copy and whose metadata lookup failed, for example when the metadata server cannot be reached. `ids` are the Library's own ids for the title (`tmdb`, and `imdb` or `tvdb` when it has them). Answer with the texts your media server holds:

```json
{
  "ids": {"tmdb": "438631", "imdb": "tt1160419"},
  "overview": "A noble family...",
  "tagline": "Long live the fighters.",
  "genres": ["Science Fiction", "Adventure"],
  "rating": "PG-13",
  "runtime_minutes": 155,
  "score": 8.0,
  "votes": 1200,
  "people": [{"name": "Ana Reyes", "role": "actor", "character": "Lead"}]
}
```

The rules:

- It is asked only when both hold: no saved copy exists and the lookup failed. A page the metadata server can answer never asks you.
- Your answer fills gaps only. The page starts from what the Library already stores for the title (overview, genres, runtime, age rating, score, poster and backdrop), and your texts go only where that is empty. Your cast is used, since the Library keeps names without roles.
- Your answer is never saved. The page is marked partial and asks the metadata server again once it is back.
- `ids` must name at least one of the asked ids exactly (the `tmdb`, `tvdb` or `imdb` match is exact, not by name or year), and none you name may differ. Otherwise the answer is skipped.
- The title's name and year stay the Library's. They drive file naming and release matching, so they are never taken from a plugin.
- Texts are plain: no markup, an overview up to 4000 characters, up to 30 `people` with a `role` of `actor`, `director` or `creator`. Links and person ids in `people` are dropped. All metadata plugins together get 3 seconds; a slower answer is left out. When no plugin has the title, it is not asked again for a minute.
- Pictures are not part of this answer. Send them with `POST /api/v1/plugin-hooks/artwork` (the `library.artwork.set` action) as bytes.
- Keep your media server's address and token in your own plugin settings. HolyArrs never hands a token to a plugin, and your plugin needs the owner to add the media server's host on the Plugins page, as for any LAN address.

### A Jellyfin or Plex details plugin

For each `details` job the plugin looks the title up on the owner's media server by the asked id (Jellyfin `GET /Items?AnyProviderIdEquals=tmdb.438631&Fields=Overview,People,Genres,Taglines,ProviderIds`, Plex `GET /library/all?guid=tmdb://438631`, using the token kept in the plugin's settings), reads the first item, and answers with its `ProviderIds` as `ids` and its texts. When the server holds no such item the plugin answers `error`, and the page fails as before.

## Media server hook

A plugin can be a media server that HolyArrs tells about new files, reads libraries, people and watch history from, and links titles to, like Plex or Jellyfin.

The plugin asks for the `media-servers.provider` action. The Plugins page shows it as "Act as a media server: refresh its library, list its people and share what they watched". The owner then adds a media server of kind **From a plugin** (`"kind": "plugin"`) with the address `plugin://<id>`. It has no token, address for browsers or local network switch: the plugin holds whatever its server needs.

The plugin polls for work with its token and answers each job:

- `GET /api/v1/plugin-hooks/mediaserver` waits up to 25 seconds and answers `200` with a job `{"id": "<id>", "op": "<op>", "payload": {...}}`, or `204` when none came. Ask again.
- `POST /api/v1/plugin-hooks/mediaserver` with `{"job": "<id>", "data": <answer>}`, or `{"job": "<id>", "error": "<why>"}`.

HolyArrs waits up to 30 seconds for each answer. A plugin that has not asked for work in 90 seconds counts as not running: the server's card then says **plugin not running**, and nothing read before is lost.

| Op | Payload | Answer |
| --- | --- | --- |
| `health` | none | `{"name": "My server", "version": "2.1"}` |
| `libraries` | none | `[{"key": "1", "title": "Movies", "kind": "movie", "paths": ["/media/movies"]}]` |
| `refresh` | `{"folders": [{"path": "/media/movies/Arrival (2016)", "change": "Created", "kind": "movie"}]}` | anything; only an `error` counts |
| `people` | none | `[{"id": "u1", "name": "Ana"}]` |
| `watch_history` | `{"cursor": ""}` | `{"plays": [...], "next": "<cursor>"}` |
| `item_link` | `{"kind": "movie", "ids": ["tmdb:329865", "imdb:tt2543164"]}` | `{"url": "https://media.example.com/item/42"}` |

- **health**: answers **Test**. Name and version are cut to 60 characters each.
- **libraries**: `kind` is `movie`, `show` or `music`; other kinds and empty keys are skipped. At most 200 libraries with 50 paths each; a longer list is turned down whole. Keys are up to 200 characters.
- **refresh**: `change` is `Created`, `Modified` or `Deleted`, `kind` is `movie`, `show` or `artist`. Paths are on the server's side, after the owner's [path pair](../library/media-servers.md#paths). A library scan the owner starts sends each folder of the picked libraries as `Modified`.
- **people**: up to 5000 accounts; ids up to 200 characters, repeats dropped. The owner links each person in **Settings > People**. Plugin servers never offer sign-in, and a person's link shows as `plugin:<id>`.
- **watch_history**: pages of up to 5000 `plays`, each `{"account": "u1", "account_name": "Ana", "kind": "movie" | "episode", "ids": ["tmdb:329865"], "season": 1, "episode": 2, "plays": 3, "last_played": "2026-11-30T20:15:00Z"}`. `ids` are `tmdb:`, `tvdb:` or `imdb:` ids, at most 5 used, the show's ids for an episode. An episode needs `episode` 1 or more; `last_played` is RFC 3339 or a plain date. Give `next` for the next page, or `""` on the last; the cursor is up to 500 characters, and a pass reads at most 200 pages. Rows for titles not in the Library are skipped.
- **item_link**: the title's page on the server, `http` or `https` only, up to 2000 characters. Answer `{"url": ""}` when the server doesn't have the title. The **Open in** button is named after the media server.

A watch history pass that comes back empty, or with under half the rows the last pass kept, is not saved: the old rows stay and the card says how many came back. So send the whole history in every pass, never only what changed.

## Outside list hook

A plugin can read Outside lists for HolyArrs, for example the lists of a site HolyArrs doesn't read itself. The plugin only fetches the entries. Everything after stays in HolyArrs: the Never-add list, Requests and who they are made as, 4K, the Library folder, Quality Rules and the list's result line.

This hook is held back. It works only on a server started with `plugin_lists` in `HOLYARRS_FLAGS`; see [Setup](setup.md#turn-on-a-held-back-feature).

The plugin asks for the `requests.list-source` action. The owner then adds an Outside list of kind **From a plugin** (`"kind": "plugin_list"`) and picks one of the lists the plugin offers. The list is saved with the ref `plugin://<id>/<list>`, the last part being the plugin's own name for it.

The plugin polls for work with its token and answers each job:

- `GET /api/v1/plugin-hooks/lists` waits up to 25 seconds and answers `200` with a job, or `204` when none came. Ask again.
- `POST /api/v1/plugin-hooks/lists` with `{"job": "<id>", "data": <answer>}`, or `{"job": "<id>", "error": "<why>"}`.

| Op | Payload | Answer |
| --- | --- | --- |
| `lists` | none | `[{"ref": "ana/top", "name": "Ana's top", "title_kind": "movie"}]` |
| `entries` | `{"ref": "ana/top", "title_kind": "movie", "since": "<time>"}` | `{"entries": [{"tmdb": "329865", "imdb": "tt2543164", "name": "Arrival"}], "unchanged": false}` |

- **lists**: what the Outside list form offers. `title_kind` is `movie` or `show`; others and empty refs are skipped. Refs are up to 200 characters, names are cut to 80. At most 200 lists. HolyArrs waits 5 seconds and leaves out a plugin that doesn't answer.
- **entries**: the list's movies or shows. Each entry has a `tmdb`, `imdb` or `tvdb` id; an id of another shape is dropped and an entry left with no id counts as skipped. At most 5000 entries; a longer answer is refused whole, so a read never adds half a list. `since` is when the list's last read with no failure started; after the list is edited it is left out. When it is there and nothing changed since, answer `{"unchanged": true}`: the list keeps its last result. Without `since`, send the whole list. HolyArrs waits up to 30 seconds.

A plugin that has not asked for work in 90 seconds counts as not running. Its lists then say **plugin not running** and keep what they added.

## Other hooks

These work the same way. Each needs its action in `access.actions`. A hook that hands out jobs is polled at `GET /api/v1/plugin-hooks/<hook>`, which waits up to 25 seconds and answers `200` with `{"id", "op", "payload"}` or `204`. Answer with `POST` to the same path: `{"job": "<id>", "data": <answer>}` or `{"job": "<id>", "error": "<why>"}`, up to 20 MB, and HolyArrs replies `204`. An answer that comes too late gets `404`. A plugin that has not polled in 90 seconds gets no new jobs, and at most 64 jobs wait for each hook.

### Downloader

`sources.downloader`, hook `downloader`. The plugin is a download client. The owner adds a Downloader with the address `plugin://<id>`, of kind `plugin-torrent`, `plugin-usenet` or `plugin` (see [Own download types](#own-download-types)). HolyArrs waits up to 30 seconds for each answer.

| Op | Payload | Answer |
| --- | --- | --- |
| `health` | `null` | `{"version": "1.2"}` |
| `add` | `{"name", "category", "file", "magnet", "info_hash", "stopped"}` | `{"id": "<your id>"}` |
| `list` | `{"category"}` | a list of downloads |
| `get` | `{"id"}` | one download; `error` means not found |
| `remove` | `{"id", "delete_files"}` | anything |
| `pause`, `resume` | `{"id"}` | anything |

`add` carries the .torrent or .nzb in `file` (base64) or a `magnet` link, never the Indexer's own link. Empty fields are left out. The `id` must not be empty and is cut to 200 characters.

A download's fields are written as `ID`, `Name`, `Category`, `SavePath`, `ContentPath`, `Size`, `Progress` (0 to 1), `Speed` (bytes per second), `ETA` (seconds), `State` (`queued`, `downloading`, `paused`, `finished` or `failed`), `Detail` and `Files` (`name`, `size`, `progress`, `priority`). The full set is `Job` in `app/backend/internal/downloads/client.go`.

If you can't remove something, such as the files, answer `remove` with an `error` containing `not supported` or `unsupported`.

### Releases

`sources.releases`, hook `releases`. The plugin is an Indexer with the address `plugin://<id>`, in Torznab or Newznab format. Op `"fetch"` hands you each request HolyArrs would send it:

```json
{"method": "GET", "path": "/api", "query": "t=search&q=dune"}
```

`path` `/api` is a Torznab or Newznab call; any other path is a release file. Answer like a web server, with the body in base64:

```json
{"status": 200, "type": "application/rss+xml", "body": "PD94bWwgdmVyc2lvbj0iMS4wIj8+..."}
```

A release link in your feed must be a magnet link or lead back to your own plugin, such as `plugin://<id>/get?id=1`. The body may be up to 16 MB, within the 20 MB limit of the whole answer. HolyArrs waits for the Indexer's own time limit (30 seconds unless changed), and never more than 60.

### Release policy

`sources.release-policy`, hook `release-policy`. The plugin advises which releases to take. It is used where the Quality Rules name it in `release_policy`. Op `"evaluate"`:

```json
{"candidates": [{"id": 1, "name": "Arrival.2016.1080p.BluRay.x264-GRP", "slots": [1]}],
 "slots": [{"id": 1, "current_name": "Arrival.2016.720p.WEB-DL-GRP"}]}
```

A slot is something a release could fill; `current_name` is the release name of the copy there now, when known. The answer:

```json
{"candidates": [{"id": 1, "prefer": true, "gate": "hold_auto", "reason": "waiting for a check", "badge": "Checked"}],
 "upgrades": [{"candidate": 1, "slot": 1, "reason": "better audio"}]}
```

Every part is optional. `gate` is `reject` (refused) or `hold_auto` (never grabbed automatically). `reason` is up to 200 characters, `badge` up to 24; no `<`, `>` or control characters.

- A job has up to 100 candidates. One lookup has up to 2000 candidates and 2000 slots, and all its jobs share 5 seconds.
- The answer is read strictly, up to 1 MB: no unknown or repeated members, only ids you were sent, each candidate and candidate-slot pair once, and only slots sent with that candidate.
- Any fault or timeout drops the advice for the whole lookup.
- A hold stays while your plugin is only down. It ends when the plugin is removed, turned off by the owner, loses the action, or is no longer selected.

### Assistant tools

`assistant.tools`, hook `tools`. The plugin offers tools to AI apps. Declare them on every start with `PUT /api/v1/plugin-hooks/tools`:

```json
[{"name": "lyrics", "about": "Find the lyrics of a song", "scopes": ["library.read"],
  "input": {"type": "object", "properties": {"song": {"type": "string"}}}}]
```

Up to 20 tools. `name` is up to 40 of `a-z`, `0-9` and `_`, starting with a letter; `about` up to 200 characters with no markup; `scopes` must list at least one known action. The body is up to 256 KB and unknown fields are refused.

A person sees a tool, as `plugin.<id>.<name>`, only if your plugin holds all its `scopes` and their own rights cover them and every action your plugin holds beyond reading. A tool with a scope that does not end in `.read` needs the person's approval before it runs.

Op `"call"`: `{"tool": "lyrics", "args": {...}, "token": "..."}`. `token` holds the tool's scopes; use it for your API calls during this call only. Answer any JSON up to 1 MB within 60 seconds.

### Events hook

`alerts.events.subscribe`, hook `events`. This is separate from `access.events` ([Events](#events)): jobs rather than standard input, with no catch-up. Only `GET` it; nothing is answered. Op is `"event"`:

```json
{"topic": "event", "kind": "title_added", "at": "2026-11-24T06:15:47Z", "title_id": 12, "summary": "Added Arrival"}
```

The other fields are `id`, `slot_id` and `download_id`; empty ones are left out. You get a topic only if you also hold its read action:

| Topic | Action |
| --- | --- |
| `title`, `slot`, `library_folder` | `library.read` |
| `download` | `downloads.read` |
| `downloader` | `downloads.clients.read` |
| `source` (an Indexer) | `downloads.sources.read` |
| `job` | `system.jobs.read` |
| `health` | `system.health.read` |
| `outside_list` | `discover.lists.read` |
| `ask`, `ask_removed` | `requests.read` |

Topic `event` is a History entry, with `kind` and `summary`:

- `requests.read`: `ask_made`, `ask_available`.
- `downloads.read`: `import_done`, `import_failed`, `import_partly_done`, `import_rejected`, `grabbed`, `release_chosen`, `download_sent`, `download_failed`, `download_vanished`, `download_changed`, `download_downloading`.
- `library.read`: `title_added`, `renamed`, `file_replaced`.
- `system.health.read`: `disk_space`.

### Title page sections

`pages.title-section`, hook `sections`. When a title page loads, you get op `"section"` with `{"title_id": 12}` and have 2 seconds. Answer a card, or `null` for nothing:

```json
{"title": "On your shelf", "rows": [{"value": "12", "text": "Copies", "sub": "since 2024", "title_id": 12, "link": "/library"}]}
```

A card is plain data. `title` and each row's `text` are needed. Text is up to 200 characters with no `<` or `>`; `value` is one line of up to 12. Up to 20 rows, and unknown fields are refused. `link` is a HolyArrs page or a website the owner approved for your plugin. A slow or invalid answer is left out.

### Home widget

`pages.home-widget`. There are no jobs: send one card, shaped as above, with `PUT /api/v1/plugin-hooks/home-widget`. It replaces the last one and answers `204`, or `400` with why. Send it again on every start. A link to a website the owner later removes is dropped from the row.

### Users

`requests.users.read`. `GET /api/v1/plugin-hooks/users` answers at once with `{"users": [{"id": 1, "name": "Ana"}]}`.

### Stream

`media.stream`. `POST /api/v1/plugin-hooks/stream` with `{"file_id": 123}` answers `{"url": "/api/v1/plugin-stream/...", "expires": "<time>"}`. The file must be in a folder the owner gave your plugin. The link lasts 10 minutes and supports ranges, but plays only in a browser signed in to HolyArrs, reached without a proxy; your plugin can't fetch it itself.

A [plugin page](#plugin-pages) can't get the link. It asks HolyArrs to play instead, which also needs `pages.add`: `window.parent.postMessage({id: 1, player: "play", file_id: 123}, "*")`. `player` can also be `pause`, `resume`, `close`, or `seek` with `time` in seconds. People with an age limit can't play.

### Notify

`alerts.webhooks.send`. `POST /api/v1/plugin-hooks/notify` with `{"subject": "...", "text": "..."}` sends a message through every Alert that has plugin messages ticked, with your plugin named in the subject. `subject` is needed, up to 100 characters; `text` up to 1000; no `<` or `>`. It answers `204`, `429` after 20 messages in an hour, or `502` if sending failed.

### Email

`alerts.email`. Sends an email your plugin wrote, with HTML and pictures, through the owner's email Alert. The owner ticks **Emails from plugins** on an email Alert, which sends them, and turns on the people who get them. Your plugin gets an id for each. It doesn't get the addresses, the mail server or the password from this permission. (`alerts.read` is another matter: it reads the Alerts with their mail server and staff addresses, without the password. Ask for it only if you need it.) All plugins with this permission write to the same people.

`GET /api/v1/plugin-hooks/email` says whether you can send:

```json
{"ready": true, "why": "", "recipients": ["5f0c2a91d7be4438"], "owner": "5f0c2a91d7be4438", "left_out": 0, "left_today": 97, "max_bytes": 5242880}
```

`why` is `no_alert` (no Alert that is on has it ticked) or `no_recipients` (the owner has turned on nobody). An id belongs to your plugin and stays the same for a person, also when their address changes. `owner` is the id whose address is the owner's own (**My account**), or `""` when it isn't one of the recipients: send a test or a preview to nobody else. `left_out` is how many came after the first 50. People can leave at any time, so ask for the list before each round. An address two people share is in it once: when the first of them leaves, it comes back with the id of the other one, and can get the same email twice.

`POST /api/v1/plugin-hooks/email` sends one email to one recipient. The answer can take 2 minutes with a slow mail server, so give the call that long:

```json
{
  "send_id": "2026-w52",
  "to": "5f0c2a91d7be4438",
  "from_name": "What's new",
  "subject": "New this week",
  "address": "https://arrs.example.com",
  "text": "Two new movies ...\nUnsubscribe: {unsubscribe}",
  "html": "<p>Two new movies</p><img src=\"cid:p1\" alt=\"\"><a href=\"{unsubscribe}\">Unsubscribe</a>",
  "pictures": [{"id": "p1", "type": "image/jpeg", "data": "<base64>"}]
}
```

| `result` | What happened | What to do |
| --- | --- | --- |
| `sent` | The mail server took it | Go on |
| `refused` | It said no; `why` is `address`, `from`, `sign_in`, `security`, `local_network` or `message` | Don't repeat it until something changed. After anything but `address`, stop: the others will go the same way |
| `again` | No answer, or it asked to try later. Nothing went out | Ask again later with the same `send_id` |
| `unclear` | HolyArrs can't tell: the connection broke after the whole email was handed over, or HolyArrs stopped or couldn't save the result meanwhile. It may have arrived | Go on. It isn't sent again |

- Asking again with the same `send_id` and recipient never sends twice: `sent` and `unclear` answer the same as before, also after a restart. HolyArrs remembers this for 40 days. When the owner removes an address and adds it again, its id changes and that protection starts again. A restored backup also forgets the emails sent after it was made.
- `text` is needed, up to 100 KB; `html` up to 500 KB. `subject` is up to 200 characters, `from_name` up to 60, without `@`, `<` or `>`. Neither may hold `=?`.
- Up to 50 pictures, PNG or JPEG, up to 500 KB each. Show one with `cid:` and its id. A request may be up to 5 MB.
- `address` is optional: where the owner's HolyArrs opens from outside, with its URL base if it has one. HolyArrs doesn't know this itself, so ask for it in your settings. It must be `http` or `https`, up to 200 characters, without a user name, `?` or `#`.
- With `address`, HolyArrs puts each reader's own link wherever `text` and `html` say `{unsubscribe}`. The link opens a page with one question and a button, without a sign-in. Opening it changes nothing, pressing the button takes them off the list for all plugins, and the owner hears about it. `{unsubscribe}` without `address`, or more than 10 times in one email, is refused.
- HolyArrs sets the other headers, among them `List-Unsubscribe` and `X-HolyArrs-Plugin` with your plugin's id. `List-Unsubscribe` is a mail to the Alert's From address; with an `https` address the link comes first, so mail apps such as Gmail can show their own button. Apart from `{unsubscribe}` it sends your HTML as it is.
- `429` means that another email is on its way (one goes out at a time for all plugins), or that your plugin reached 100 emails in 24 hours; `Retry-After` says how long to wait. `404` means the recipient is gone: ask for the list again. `413` means too large. While another email is on its way, a large request may also end in a broken connection instead of `429`: ask again a little later.

## Plugin pages

A plugin with the `pages.add` scope can add its own pages; each opens in a sandboxed frame. The frame fills the whole area under the top bar, edge to edge, and on phones it runs down to the tab bar. HolyArrs adds no padding around it, so give your page its own padding, and let the page itself scroll when its content is taller than the window.

You declare your pages with `PUT /api/v1/plugin-hooks/pages` on every start:

```json
[
  {"id": "gallery", "title": "Gallery", "file": "index.html"},
  {"id": "pick-poster", "title": "Choose poster", "file": "pick.html", "on_titles": ["movie", "show"]}
]
```

### An action on a title

Add `on_titles` (`movie`, `show`, or both) and the page is also offered in the More menu of those titles in the library. The entry reads as the page's `title` with your plugin's name under it (its id if the manifest has no name). Choosing it opens the page with the title in its address, such as `pick.html?theme=dark&title_id=123&kind=movie`.

- Only people who may open the page see the entry: the owner, plus whoever the owner chose for that page.
- The same page can still be opened without a title, so handle a missing `title_id`.
- Treat `title_id` as a hint from the address bar: your calls are still held to your permissions.
- HolyArrs before 1.4.0 refuses a list with `on_titles` (400). If you support it, send the list again without it.

### A place in the sidebar

The owner can put a page in the sidebar with its **In the sidebar** switch, in the plugin's details. No page is there until they do. A plugin can suggest where it goes, and the owner can move it:

```json
{"id": "live", "title": "Live activity", "file": "live.html", "sidebar": {"section": "activity", "weight": 2}}
{"id": "guide", "title": "Guide", "file": "guide.html", "sidebar": {"section": "live-tv", "heading": "Live TV", "section_weight": 3}}
```

- `section` is one of HolyArrs' own (`top`, `library`, `yours`, `activity`, `system`) or a new one of yours. A new one needs a `heading` of at most 40 characters.
- Lower weights come first, from 0 to 1000. HolyArrs' sections and links weigh their place in the sidebar, counted from 0: in the `activity` section, Downloads is 0 and History is 1. At the same weight HolyArrs' own comes first.
- Without a `weight` the page goes last in its section; without a `section_weight` a new section goes last. Without `sidebar` the page goes under **Plugin pages**.
- Plugins that name the same new section share it. The lowest `section_weight` counts, and the heading comes from the plugin whose id sorts first.
- A pinned link shows only to people who may open the page, and only while the plugin runs with `pages.add`.
- HolyArrs before 1.4.1 refuses a list with `sidebar` (400). If you support it, send the list again without it.

A page can send you to one of HolyArrs' own pages, for example the album it is talking about:

```js
window.parent.postMessage({id: 7, open: "/library/412/albums/61208"}, "*");
```

HolyArrs answers `{id, status: 200}` and opens the page, or `{id, status: 400}` and does nothing. It opens `/library`, `/downloads`, `/requests`, `/calendar`, `/explore`, `/popular`, `/search` and the pages under them, plus pages under `/title/`, `/music/`, `/people/` and `/plugins/`. Settings, account and sign-in pages are refused, and so are query strings, `#`, dots and outside addresses. Send it from a click or key press: a page can't move you on its own.

A page can load its own files (scripts, module scripts, style sheets, pictures and fonts) by relative path, such as `app.js` or `fonts/body.woff2`; HolyArrs fetches each from your plugin. Nothing outside your plugin's files loads, and the page reaches HolyArrs only through the bridge.

- The page's address lasts 10 minutes. Its files load only while the person who opened the page is signed in and may still open it.
- All your pages share their files, except that the `file` of a page loads only for people who may open that page. If your page links to another of your pages, expect that some people can't open it.

Your page is told the theme the person picked in HolyArrs, `light` or `dark`. Use it rather than `prefers-color-scheme`: inside the sandboxed frame that always follows the device, so it is wrong for anyone who picked a theme in HolyArrs that differs from their device's.

- The page's address ends in `?theme=light` or `?theme=dark`, so you can draw in the right theme from the first paint.
- The page gets a `{"theme": "dark"}` message when it has loaded and each time the person switches theme. The page is not reloaded.

```html
<script>
  function setTheme(t) { document.documentElement.dataset.theme = t; document.documentElement.style.colorScheme = t; }
  setTheme(new URLSearchParams(location.search).get('theme') === 'dark' ? 'dark' : 'light');
  addEventListener('message', (e) => {
    if (e.source === parent && (e.data?.theme === 'light' || e.data?.theme === 'dark')) setTheme(e.data.theme);
  });
</script>
```

Then style both with `:root[data-theme='dark'] { ... }`.

### Theme colours and fonts

From HolyArrs 1.4.0 your page also gets the whole theme the person picked, with nothing to add to your script. HolyArrs puts a small style sheet and script at the start of every HTML file of your page; they set these CSS variables on `<html>` before your page first paints, and update them when the person changes theme or mode.

| Variable | What it is |
|---|---|
| `--ha-bg` | The page background |
| `--ha-surface`, `--ha-surface-2`, `--ha-surface-3` | Cards, fields, raised parts |
| `--ha-line`, `--ha-line-strong` | Borders |
| `--ha-text`, `--ha-text-muted` | Text and quieter text |
| `--ha-accent` | The accent colour, for marks and outlines |
| `--ha-accent-fill`, `--ha-on-accent` | A button's background and the words on it |
| `--ha-accent-text` | Links and other accent-coloured words |
| `--ha-good`, `--ha-warn`, `--ha-bad`, `--ha-info` | Status colours |
| `--ha-radius` | Corner radius of cards |
| `--ha-font`, `--ha-font-title` | Text and title fonts |

`<html>` also carries `data-ha-mode` (`light` or `dark`) and `data-ha-theme` (the theme's name; `Custom` for a theme the person made). Give each variable a fallback so your page still looks right on older versions:

```css
body { color: var(--ha-text, #1d1d1f); font-family: var(--ha-font, system-ui); }
button { background: var(--ha-accent-fill, #d42d24); color: var(--ha-on-accent, #fff); border-radius: var(--ha-radius, 12px); }
```

- Leave `body` without a background to show the theme's own background behind your page. A background you set yourself is kept.
- With a theme other than the default, HolyArrs also sets the names it uses itself (`--bg`, `--surface-1` to `--surface-3`, `--line`, `--line-strong`, `--text`, `--text-muted`, `--accent`, `--accent-fill`, `--accent-text`, `--on-accent`, `--ok`, `--wait`, `--fail`, `--info`, `--r-card`, `--font-ui`), so a page already written with those names follows the theme. A page with no styles of its own gets the theme's text colour and font and a see-through background.
- Your own CSS always wins over what HolyArrs adds, variables of the same name included. With a theme other than the default, text in the theme's colour that lands on a background you painted and can't be read there is turned black or white.
- With the default theme only the `--ha-*` variables are set.
- The font files of the built-in fonts are handed to your page; if one doesn't arrive, the next name in the font list is used.

## The sandbox

Plugins run only when HolyArrs runs on Linux, which includes the Docker image. Each running plugin gets:

- Memory: up to 512 MB.
- Processor: up to 1 CPU core.
- Processes: up to 256.
- Files: its own data folder, plus the folders the owner approved, read only or read and write as approved. A read-write folder can't get new symlinks, and a symlink in a folder that points outside it is not followed.
- Network: only the listed websites, through the proxy. HolyArrs resolves each name itself, refuses addresses written as numbers, and refuses a name that points at a private, loopback or link-local address. UDP, raw sockets, listening sockets and io_uring are refused; only hosts the owner adds may reach the LAN. A plugin with no websites gets no network sockets at all.

How the network lock works: a seccomp user-notify filter catches every `connect()`. HolyArrs opens its own socket to the plugin's proxy (or to the app's address, for a plugin handed it), puts it in place of the plugin's socket (`SECCOMP_IOCTL_NOTIF_ADDFD`) and reports success. The address the plugin passed is only read as a hint, so swapping it during the call changes nothing. This needs Linux 5.9 or newer and works in Docker's and Podman's default security profiles, rootless included, with no extra capabilities. Without it, plugins that list websites stay stopped unless the owner turns the network lock off on the Plugins page; UDP and raw sockets stay blocked even then.

The memory, processor and process caps need cgroups v2 and a cgroup HolyArrs may write to. Docker's default setup mounts `/sys/fs/cgroup` read-only inside the container, so there the caps are not applied: the log says so at startup and each plugin's page shows it under the caps it asks for. Don't mount the host's `/sys/fs/cgroup` read-write to get around this: that hands the container the whole host's cgroup tree. The other locks (files, network, the process group stop) work either way.

Stopping: HolyArrs sends the plugin's process group SIGTERM and waits up to 5 seconds, so it can finish writing its files and exit. Anything still running after that is killed with SIGKILL, along with everything it started. Handle SIGTERM in your plugin.

### Graphics card

A plugin that asks for the `system.gpu` action can use the graphics card once the owner approves it and HolyArrs runs with `HOLYARRS_PLUGIN_GPU=true`. Without that setting the plugin starts without the card, and the log says so. With it, the sandbox also lets the plugin:

- open `/dev/nvidia*`, `/dev/dri` and `/dev/dxg` (Docker Desktop on Windows);
- read and run files in the system library folders (`/lib`, `/lib64`, `/usr/lib`, `/usr/lib64`), so a driver and a dynamically linked program load;
- read `/proc` and the hardware folders under `/sys` that drivers look at;
- write files that already exist under `/proc`, because NVIDIA's library names its threads there. HolyArrs marks itself not dumpable while such a plugin runs, so its own files there belong to root and the plugin cannot change it. In rootless Docker or Podman with `PUID=0` the plugin is that root, so it can also change small settings of HolyArrs, such as having it stopped first when memory runs out, never its memory or files. Other plugins of the same user stay reachable for small settings such as their thread names or which is stopped first when memory runs out, never their memory or files;
- call `listen()`, which NVIDIA's library needs on a local socket as it starts. The filter cannot tell socket kinds apart, so HolyArrs makes such a plugin's TCP sockets itself, bound to the loopback address: a listening one can be reached only from the same machine (inside the container, unless HolyArrs uses the host's network), never from the network. Without the network lock (the owner turned it off) it can also accept network connections.

HolyArrs gives no card while it runs as root (`PUID=0`): as root, `/proc` reaches the kernel's own settings. In rootless Docker or Podman, `PUID=0` is an ordinary account of the host, which cannot change those settings, so the card works there.

This reaches well beyond the normal sandbox, so ask for it only when the plugin needs the card.

In Docker, also start HolyArrs with NVIDIA's container toolkit (`--gpus all`, or `runtime: nvidia`) and set `NVIDIA_VISIBLE_DEVICES=all` and `NVIDIA_DRIVER_CAPABILITIES=compute,video,utility`. The image has no system libraries: a plugin brings its own glibc.

## Developer mode

Developer mode lets you run a plugin you're building on your own server, without publishing or signing it.

1. On the **Plugins** page, open **Add** (the + button), choose **Build with code**, and select **Turn on developer mode**. A banner stays on the page while it is on.
2. Build your plugin for Linux on the server's CPU type, for example `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o plugin .`.
3. Copy two files into `<config folder>/plugins/_dev/<plugin id>/`. In the Docker image the config folder is `/config`.
   - `holyarrs-plugin.json`: the same file you will publish with. Its `id` must match the folder name.
   - `plugin`: the built program.
   Copy real files; links are refused.
4. The plugin shows on the Plugins page with an **Unsigned** tag. Select **Install from folder**, then approve what it asks for, as for any plugin.
5. After each new build, copy the file again and select **Reload**. Nothing needs a restart or a new version number.
6. A plugin that lists `access.events` gets a **Send a test event** button while it runs. It sends one line for the first event it asks for, with `"test": true` in the payload and a made-up movie.

What stays the same: the plugin runs in the same sandbox, reaches only the websites, folders and events you approved, and is checked against the program's hash at each start. What changes: it is not on the signed list, it never updates on its own, and it starts only while developer mode is on. Turning developer mode off stops every developer plugin.

## Test versions

A test version lets a few people try a plugin before everyone gets it. It is signed like a normal version but sits on separate test lists, so only people who ask for it see it.

- To publish one, run the publish job with `--test` and a version such as `1.1.0-test.1`.
- On the Plugins page, an owner opens the plugin and selects **Get test versions**. From then on, its update offers the newest test version when it is newer than the newest normal one. **Stop test versions** goes back to normal versions at the next update.
- Apps before 1.3.1 never read the test lists.

## Languages

Translating your plugin is not required, but it is encouraged. Write it in English; when a plugin is listed, its catalog description is translated into every HolyArrs language for you. If you'd like, you can also translate your plugin's own text; anything left untranslated shows in English.

## How publishing works

Plugins are served from `https://api.holyarrs.com/addons/plugins/`, backed by the Cloudflare R2 bucket `holyarrs-plugins`. The `HolyArrs/HolyArrs-Plugins` repo holds the workflows that fill it. The bucket holds:

- `plugins.json`: the signed list of every installable version for linux/amd64.
- `plugins-linux-arm64.json` and `plugins-linux-arm-v7.json`: the same list for the other CPU types.
- `blocklist.json`: the signed list of blocked versions, shared by every CPU type.
- `plugins-test.json`, `plugins-test-linux-arm64.json` and `plugins-test-linux-arm-v7.json`: the signed lists of test versions, with their own counter. Only there after a `--test` publish.
- `plugins/<id>/<version>/manifest.json` and `plugins/<id>/<version>/plugin` (linux/amd64), and `plugins/<id>/<version>/<platform>/...` for `linux-arm64` and `linux-arm-v7`.
- `source/<id>/<version>.tar.xz`: the exact source each version was built from.

Every version is built for the same CPU types as the app image. HolyArrs reads the list for the machine it runs on and installs that build. The amd64 files keep the first layout, so older apps still find them.

Each list has a counter that goes up with every change; all the plugin lists of one run share the same counter. HolyArrs refuses a list older than one it has seen, and the plugin list names the oldest blocklist it accepts.

The `publish.yml` workflow in `HolyArrs/HolyArrs-Plugins`:

1. Checks out the app repo at `app_ref`: a release tag, or a full commit on `main`.
2. Builds the plugin folder named in its catalog entry for linux/amd64, linux/arm64 and linux/arm/v7 (`publish.py build --src <dir> --out <dir>` does only this step, with nothing signed).
3. Runs `deploy/release/plugins/publish.py`, which writes the manifest, adds the version to the list and raises the counter. It starts from the live lists, and refuses when the version already exists.
4. Signs the lists with the signing key from the `plugin-signing` environment (it has no passphrase, so the run needs nobody), then runs `pluginkey check`, the same install check the app runs.
5. Uploads the new files to R2, the version files first and the lists last. A file already on R2 is never overwritten.
6. Fetches the live `plugins.json` and checks it again.

`block.yml` adds a version to the blocklist the same way. To run either one, see [Publish plugins](releasing.md#publish-plugins). For the keys, see `docs/plugin-signing-key.md`.

## Try it locally

To run your own plugin, use [Developer mode](#developer-mode).

To try the publishing job, `app/backend/tools/pluginkey/publishjob_test.go` runs the whole job with a throwaway key that has no passphrase, like the real one: first lists, two publishes, a test version, a block, a stale tree and a repeat publish.

```sh
cd app/backend
go test ./tools/pluginkey/
```

You should see `ok`.

## Related

- [Plugins](../run/plugins.md)
- [Releasing](releasing.md)
