# Local YouTube metadata for Plex

Use this optional integration for downloaded YouTube videos. Audio podcasts and the legacy Plex plugin are unchanged.

| Downloader | Shared file | Plex HTTP provider |
|---|---|---|
| PodArr | podarr.json | PodMeta |
| PlayArr | playarr.json | CreatorMeta |

1. Build and install the updated downloader and HTTP provider for each pair. The Python plugin installer does not update the Go service.
2. Create a dedicated, trusted directory on storage shared between the NAS and Plex. Give the downloader write access and the provider read access. Files are created with mode 0640. Use a shared group and a setgid directory or appropriate NAS ACLs. The systemd services use dynamic users, so add the reader group with SupplementaryGroups in their service overrides if needed.
3. Set ARR_METADATA_DIR to that directory in both processes. Each host may use its own absolute mount path. For example, the NAS may see /volume1/media/arr-metadata and Plex may see /shared/sth-ts-nas002.kladhest.se/arr-metadata. Use the actual path on each host. For containers, mount it read-only on the provider. Keep the directory out of web roots.
4. Restart the downloader. It exports existing downloads at startup and checks for changes every 30 seconds. Wait for the JSON file. Restart the HTTP provider. A systemd drop-in for the provider can look like this if the paths and group exist.

```ini
[Service]
Environment=ARR_METADATA_DIR=/shared/sth-ts-nas002.kladhest.se/arr-metadata
SupplementaryGroups=arr-metadata
```

5. Check the provider journal for Loaded podarr catalog or Loaded playarr catalog. The provider checks for updates every 30 seconds. In Plex, refresh the show metadata after the catalog loads. No media rewrite, library deletion or database edit is needed.

For Prof G Markets, run these checks on the Plex host using the correct shared path.

```sh
jq '.[] | select(.Title=="Prof G Markets") | {ID,Poster,Art,Summary,episodes:(.Episodes|length)}' /shared/sth-ts-nas002.kladhest.se/arr-metadata/podarr.json
curl -fsS http://127.0.0.1:18477/tv/library/metadata/show_yt_8846a352ddd1df0ce3360fcd7f08b559d9b1f8f815a2f6796c1b10040b20402a | jq '.MediaContainer.Metadata[0] | {title,thumb,art,summary}'
```

The catalog carries titles, descriptions, episode numbers, dates and approved public artwork URLs when available. It contains viewing library information. It does not contain media paths, authentication settings or playback progress. It does not copy images. Plex still needs access to image hosts. The provider preserves existing show information and episode numbering and fills gaps from the catalog. A cached fallback show needs the same normalized name and at least one matching video ID. Missing downloader metadata still needs another source. Catalogs larger than 64 MiB are rejected. Removing an entry does not delete cached Plex matches.

To stop syncing, unset ARR_METADATA_DIR and restart the affected processes. Previously saved matches remain.
