#!/usr/bin/env bash
# Install only the independent legacy audio and TV bundle.
set -euo pipefail
cd "$(dirname "$0")"
plugins="${PLEX_PLUGIN_DIR:-/var/lib/plexmediaserver/Library/Application Support/Plex Media Server/Plug-ins}"
restart=false
while (( $# )); do
  case "$1" in
    --plugins) plugins=${2:?Provide the Plex Plug-ins directory}; shift 2 ;;
    --restart) restart=true; shift ;;
    --help) echo "Usage: ./install-plugin.sh [--plugins /path/to/Plug-ins] [--restart]"; exit ;;
    *) echo "Invalid option. See --help." >&2; exit 1 ;;
  esac
done
[[ "$plugins" = /* && -d "$plugins" && -w "$plugins" ]] || {
  echo "Specify the existing, writable absolute Plex Plug-ins directory using --plugins." >&2; exit 1
}
dest="$plugins/PodMeta.bundle"
[[ ! -L "$dest" ]] || { echo "Refusing a symlinked destination." >&2; exit 1; }
stage=$(mktemp -d "$plugins/.podmeta.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
install -d -m 0755 "$stage/PodMeta.bundle" "$stage/PodMeta.bundle/Contents" "$stage/PodMeta.bundle/Contents/Code"
install -m 0644 PodMeta.bundle/Contents/{Info.plist,DefaultPrefs.json} "$stage/PodMeta.bundle/Contents/"
install -m 0644 PodMeta.bundle/Contents/Code/*.py "$stage/PodMeta.bundle/Contents/Code/"
backup="$plugins/.podmeta-backup-$(date +%s)-$$"
if [[ -e "$dest" ]]; then
  mv "$dest" "$backup"
  echo "Previous bundle saved in $backup"
fi
if ! mv "$stage/PodMeta.bundle" "$dest"; then
  if [[ -d "$backup" ]]; then mv "$backup" "$dest"; fi
  exit 1
fi
echo "Installed $dest"
if "$restart"; then systemctl restart plexmediaserver.service; else echo "Restart Plex Media Server to load PodMeta Agent."; fi
