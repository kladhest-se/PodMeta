# PodMeta

PodMeta provides independent Plex integrations. Choose an agent per library.

| Library | Plex type | Integration |
| --- | --- | --- |
| Video Podcasts | TV Shows | HTTP provider at `http://127.0.0.1:18477/tv` |
| Video Podcasts | TV Shows | Legacy PodMeta.bundle inside Plex |
| Audio Podcasts | Music | Legacy PodMeta.bundle inside Plex |
| Audio Podcasts | Music | Experimental HTTP adapter, disabled by default |

## Audio podcasts with the legacy Plex plugin

Use a Plex Media Server build that still exposes legacy Music agents and Plex Music Scanner. The plugin runs inside Plex and requires no Go service, media mount of its own, YouTube key or PodArr connection.

```sh
sudo git clone https://github.com/kladhest-se/PodMeta.git /opt/podmeta
cd /opt/podmeta
sudo ./install-plugin.sh
```

The default target is `/var/lib/plexmediaserver/Library/Application Support/Plex Media Server/Plug-ins`. For a custom Plex data directory, supply `--plugins "/absolute/path/to/Plug-ins"`. With Plex in Docker, use the corresponding host directory beneath the Plex configuration bind mount. The installer backs up the old bundle. Restart Plex when playback can be interrupted, or add `--restart` for a native plexmediaserver.service installation.

Create a test Music library. In Advanced choose **Plex Music Scanner** and **PodMeta Agent** and enable Store track progress if available. If those legacy options are absent, use Plex Music with complete embedded tags and Prefer local metadata. Do not select the video HTTP provider for Music.

Set Artist and Album Artist to the podcast name, Album to `Show - YYYY`, Title to the episode title and Track to a stable sequence. For example, use `Pivot/Pivot - 2025/001 - Episode title.mp3`. Existing tags remain important. Plex Music cannot display every podcast field on every client. Track updates require unique title matches and supported Plex fields. Years are separate albums.

In the legacy agent preferences choose an Apple Podcasts country (default SE). Optional Podcast Index searches require your own key and secret. Direct HTTPS RSS URLs separated by | take priority for exact show matches. Use final feed URLs because redirects are disabled. The plugin recognizes common Acast, Simplecast, Megaphone and other feed hosts. Add any additional trusted feed and artwork hostnames to preferences. Directory results still provide basic metadata when RSS is unavailable. Use Fix Match to select a show manually if titles collide.

## Legacy TV bundle

On Plex servers that still support legacy agents, you can use **PodMeta Agent** instead of the HTTP provider. Install one agent per library. Switching agent types may require a rematch because legacy Plex IDs differ from HTTP GUIDs.

From the repository root on the Plex host run

```sh
sudo ./install-plugin.sh
```

The installer copies PodMeta.bundle into the native Linux Plex Plug-ins directory and backs up the previous bundle. For a container, use `sudo ./install-plugin.sh --plugins "/absolute/host/path/to/Plug-ins"` on the Plex configuration bind mount. Restart Plex when convenient. Choose a TV Shows library with **Plex Series Scanner** and **PodMeta Agent** if available.

The plugin runs independently of the Go service. Put a bracketed YouTube channel or playlist ID in the series folder and an 11-character video ID in brackets in each episode filename. The scanner must expose filenames during matching. Without an API key the agent uses recent YouTube feeds and oEmbed. For older episodes and channel artwork, configure the optional YouTube Data API key separately in Plex's agent preferences. Only the HTTP service manages yt-dlp. Use `python3 -m unittest discover -s tests` for offline scanner fixtures.

For legacy video RSS, add the direct HTTPS feed in the same agent preferences as audio. The Plex show name must match the feed title. Use explicit iTunes episode numbers. Missing season numbers default to 1. Duplicate episode positions are skipped.

## Experimental Music HTTP adapter

Use the legacy plugin for audio on current servers. Plex's [custom provider announcement](https://forums.plex.tv/t/announcement-custom-metadata-providers/934384) does not specify a supported Music provider interface. The opt-in adapter is a development preview. It cannot enable Music support in Plex and may need changes when the contract is published.

1. Put `audio-feeds.json` in the data directory. Use the same title-to-HTTPS-URL format as feeds.json. Only configured RSS feeds are searched. The Music preview uses a separate cache, music-cache.json.
2. Set `PODMETA_MUSIC_PREVIEW=1` in /etc/podmeta-youtube.env and restart podmeta, or set it in .env and recreate the container with `docker compose up -d`.
3. Check `curl -fsS http://127.0.0.1:18477/music`. The endpoint returns 404 by default. Leave /tv registered for video.

Example test after configuring a feed called Pivot

```sh
curl -fsS http://127.0.0.1:18477/music/library/metadata/matches \
  -H 'Content-Type: application/json' \
  -d '{"type":8,"title":"Pivot","includeChildren":1}'
```

The provisional adapter in music.go maps shows to artists (8), publication years to albums (9) titled Show - YYYY, and episodes to podcast tracks (10). An album match supplies parentTitle and a track match supplies grandparentTitle. Use parentTitle or date to disambiguate repeated track titles. Feed GUIDs take priority over links and enclosure URLs. Keep the configured name stable. Metadata refreshes on demand after four hours. The adapter does not read or modify audio files.

Before enabling it for real libraries, verify Plex's final type declarations, discovery response, match request fields, GUID rules, child endpoints and artwork handling against a test library. Run `go test -run TestMusicPreview` after changing the mapping.

## Video podcasts over HTTP

For YouTube, use the podcast's playlist ID in the series folder when one channel publishes multiple shows. Use the individual video ID in every filename. The video provider does not require the audio plugin.

For other video podcasts, optionally add a `feeds.json` object to the private data directory after installation (`/var/lib/podmeta` or `/data` inside Docker). Restart PodMeta after changes. Example using a placeholder URL

```json
{"My Podcast":"https://feeds.example.org/my-podcast.xml"}
```

Use a trusted final HTTPS RSS URL and the exact Plex series name. Match by season and episode or air date. Feed episode numbers use season 1 when no season is given. Unnumbered items use publication year and stable sequential positions. Feed artwork is limited to supported CDN hosts. This mapping is for series without YouTube IDs. Apple and Podcast Index directory search belong to the audio plugin.

Choose one video deployment on the Plex host. All use port 18477 by default. For an existing native install, stay with systemd to preserve your cache and configuration.

## Native Linux with systemd (openSUSE Leap 16)

Skip the clone if you already installed the audio plugin. For a fresh checkout run

```sh
sudo git clone https://github.com/kladhest-se/PodMeta.git /opt/podmeta
cd /opt/podmeta
```

From a trusted checkout on the host running Plex, run

```sh
sudo ./install.sh
curl http://127.0.0.1:18477/health
```

The installer builds from source, installs missing Go and curl dependencies using zypper, and enables and starts podmeta.service. It does not prompt for configuration. On updates, run `sudo git pull --ff-only` and repeat the install command. Existing keys are preserved. Older /etc/podmeta.json, app credentials, media scans and cache.json are no longer used. Files from earlier installs are left in place.

Check the service and logs with `sudo systemctl status podmeta` and `sudo journalctl -u podmeta -f`. On other systemd distributions install the build and runtime dependencies below before running the installer.

## Manual Linux installation without systemd

Use a regular unprivileged user on glibc Linux. Install Git, Go 1.23+, curl and CA certificates. Clone the repository into a writable directory. From the checkout run

```sh
mkdir -p "$HOME/.local/bin" "$HOME/.local/share/podmeta"
CGO_ENABLED=0 go build -trimpath -o "$HOME/.local/bin/podmeta" .
PODMETA_YTDLP=auto "$HOME/.local/bin/podmeta" -data "$HOME/.local/share/podmeta" -listen 127.0.0.1:18477
```

This runs in the foreground. Stop with Ctrl+C. To upgrade, pull the latest source and repeat the build and launch commands. The optional key is read from the process environment. For offline fixtures, put examples/catalog.json in the data directory as catalog.json before launch.

## Docker Compose

Install Docker Engine and the Compose v2 plugin, then clone the repository into a writable directory. Docker builds PodMeta from source. No Go installation or media mount is needed on the host.

For a bind mount, set `PODMETA_DATA=./data` in .env. The directory must be writable by the container user. Set PODMETA_UID and PODMETA_GID to match its owner if needed. Fresh installs use a Docker-managed volume with UID and GID 10001.

Optionally create a private .env file with `touch .env && chmod 600 .env` and edit it to add `YOUTUBE_API_KEY=your_key_here`. Keep it out of Git. From the checkout run

```sh
docker compose config -q
docker compose up -d --build
docker compose ps
docker compose logs --tail=50 podmeta
curl -fsS http://127.0.0.1:18477/health
```

For Plex on the host use `http://127.0.0.1:18477/tv`. For Plex in another container, attach both services to the same private Docker network and register `http://podmeta:18477/tv` instead. Loopback inside a separate Plex container points to Plex itself.

To upgrade PodMeta, run `git pull --ff-only` and `docker compose up -d --build`. Use `docker compose down` to stop and remove the container while retaining the volume. Avoid the -v option if you want to keep matches and yt-dlp. The health check tests the HTTP server independently of YouTube availability.

## Managed yt-dlp

The Linux service and Docker image enable `PODMETA_YTDLP=auto`. PodMeta checks [stable releases](https://github.com/yt-dlp/yt-dlp/releases) in the background on startup and every four hours after success, retrying failures after an hour. On first start PodMeta downloads yt-dlp automatically. The updater runs entirely in Go, with no external script, GnuPG, cron or separate timer. Plex requests can use the fallback providers during the initial download. The systemd installer puts the executable at `/opt/podmeta/tools/yt-dlp` and keeps the cache in `/var/lib/podmeta`. The Git-ignored tools directory uses the podmeta-tools group and setgid so the service can update it across restarts. Allow the service to traverse /opt/podmeta. Docker uses /data/tools/yt-dlp. Manual runs default to tools/yt-dlp under the data directory and can set PODMETA_TOOLS_DIR to an absolute path. Only the updater and [public signing key](https://github.com/yt-dlp/yt-dlp/blob/master/public.key) are compiled into PodMeta. Review and replace yt-dlp.asc if upstream rotates signing keys.

The updater checks the signed SHA-256 manifest, skips unchanged downloads, and checks the new executable with --version before an atomic replacement. It runs under the service account. A failed check leaves the previous binary in place. The tools directory must allow execution. For permission errors inspect `findmnt -T /opt/podmeta/tools` and the system security logs. Supported builds are Linux x86_64 and aarch64. The Docker image uses glibc.

For uncached video IDs, PodMeta tries metadata-only extraction for up to five seconds before falling back to the existing providers. Channel and playlist searches still use the API. No JavaScript runtime is bundled, so some videos may require fallback. The health mode lists yt-dlp once the executable is present. To disable extraction and updates, set `PODMETA_YTDLP=off` in /etc/podmeta-youtube.env and restart the service, or override the container environment. Manual Linux builds also default to automatic updates.

```sh
sudo journalctl -u podmeta -n 50
curl -fsS http://127.0.0.1:18477/health
```

## Optional YouTube Data API key

Enable YouTube Data API v3 in your own Google Cloud project. Restrict the key to that API. For the systemd installation run

```sh
sudoedit /etc/podmeta-youtube.env
```

Set `YOUTUBE_API_KEY=your_key_here` in that root-only file, save and run

```sh
sudo systemctl restart podmeta
curl http://127.0.0.1:18477/health
sudo journalctl -u podmeta -n 50
```

Health reports the configured mode, not key validity. Do not put keys in URLs, Git, screenshots or shell history. The key goes only to Google's API endpoint. Without a key, PodMeta can still use its managed yt-dlp, oEmbed and RSS.

## Plex setup

Plex lists **providers** and **agents** separately. Registering a provider makes it available when creating an agent. The library's **Agent** menu shows the saved agent name.

### 1. Register the provider

In Plex Web, select your server and open **Settings → Metadata Agents**. Under **Metadata Providers**, click **+ Add Provider**, paste the URL below and save. If **PodMeta** is already listed, skip to step 2.

```text
http://127.0.0.1:18477/tv
```

This URL assumes Plex can reach the service on its own loopback interface. For separate containers, see [Docker Compose](#docker-compose). Keep the unauthenticated service private.

### 2. Create the agent

Scroll below **Metadata Providers** to **Metadata Agents** and click **+ Add Agent**. In the **Create Metadata Agent** dialog, enter these settings.

| Field | Value |
| --- | --- |
| Title | PodMeta |
| Primary metadata provider | PodMeta |
| Additional Providers | Plex Local Media (optional, for local artwork and assets) |

1. Under **Additional Providers**, select **Plex Local Media** at the bottom of the dropdown. Leave **Plex Personal Media**, **Plex Series** and **Plex NFO Series** unselected.
2. Click the **+** button to the right of the dropdown. Confirm **Plex Local Media** appears in the list of added providers.
3. Click **Save** and verify that **PodMeta** appears under **Metadata Agents**. Refresh Plex Web before reopening the library dialog.

If you run both CreatorMeta and PodMeta, create a separate agent for each. Each agent should use its own provider for matching.

### 3. Assign the agent to Video Podcasts

1. Click **Add Library → TV Programmes** and name the library **Video Podcasts**.
2. Under **Add folders**, select the directory containing your video podcasts (for example, `media-video-podcast`).
3. In **Advanced**, choose **Plex TV Series** as the scanner and **PodMeta** as the agent. Save the library.

If **PodMeta** is missing from the dropdown, confirm it appears in the **Metadata Agents** list below **Metadata Providers**. Refresh Plex Web and reopen the library dialog after saving the agent.

For **Audio Podcasts**, create a separate **Music** library pointing to your audio folder (for example, `media-audio-podcast`). Use **Plex Music Scanner** and **PodMeta Agent** where available. See [legacy audio setup](#audio-podcasts-with-the-legacy-plex-plugin). Leave the experimental Music HTTP adapter disabled for normal use.

### Verify matching

Scan a test series and check its episode titles and artwork in Plex. The dashboard at `http://127.0.0.1:18477/` shows cached matches. A fresh installation starts empty.

For reliable identification include a bracketed YouTube video ID in the filename and, when possible, a channel or playlist ID in the series folder. Example with a synthetic video ID

```text
Pivot (2018) [UCBHGZpDF2fsqPIPi0pNyuTg]/
  Season 2025/
    Pivot - S2025E01 - Studio tour [AbCdEf12345].mkv
```

Plex must first recognize the episode. The filename hint is optional in the Plex API. It is parsed as text only. If absent, PodMeta uses cached series, episode numbers, dates and provider GUIDs. With a key, unmatched titles can also trigger a YouTube channel and playlist search. Ambiguous automatic title searches are withheld. A playlist ID distinguishes it from the channel. Arbitrary local episode numbers cannot always be inferred without a video ID.

- With a key, PodMeta requests video details, channel or playlist metadata and available artwork. A series lookup by title or source ID can load the first page of up to 50 entries using batched video requests. It does not crawl entire channel histories.
- If both yt-dlp and API lookup are unavailable or fail, oEmbed supplies a public video's title, uploader and thumbnail. Recent RSS entries can provide descriptions and dates when a channel or playlist ID is known. Unknown titles alone cannot be searched in keyless mode.
- YouTube receives identifiers and, for keyed title searches, the series name. PodMeta sends no media files. Plex may request artwork from external hosts.
- Successful requests populate matches.json in the data directory (/var/lib/podmeta for systemd, /data in Docker). Repeat lookups use cached data and failed searches back off for five minutes. The cache preserves assigned positions. Keep a backup before changing identifiers. Explicit filenames with SxxExx are preferred on initial identification. Otherwise generated positions use publication year or season 1. Plex matching still needs validation with your own library.

### Smoke test

This sends a public video ID to the provider and can populate its cache.

```sh
curl -fsS http://127.0.0.1:18477/tv/library/metadata/matches \
  -H 'Content-Type: application/json' \
  -d '{"type":4,"grandparentTitle":"Rick Astley","parentIndex":1,"index":1,"filename":"Rick Astley/S01E01 [dQw4w9WgXcQ].mp4"}'
```

## Development

Run `python3 -m unittest discover -s tests` for the legacy plugin fixtures. Run `go vet ./...`, `go test -race ./...` and `docker compose config -q`. See [Plex provider documentation](https://developer.plex.tv/pms/#section/API-Info/Metadata-Providers).
