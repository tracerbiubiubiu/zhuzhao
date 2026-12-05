#!/bin/sh
# PostgreSQL passes a completed WAL file and its absolute archive destination.
# Stage on the destination filesystem so link(2) publishes without replacing.
set -eu
source_file=$1
destination=$2
archive_dir=${destination%/*}

tmp=$(mktemp "$archive_dir/.wal.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
cp "$source_file" "$tmp"
sync "$tmp"

if ! link "$tmp" "$destination"; then
    # A concurrent publisher or a retry may already have archived this segment.
    # A mismatched file (including a partial archive from older versions) needs
    # operator attention. Keep both the archive and PostgreSQL's retry signal.
    cmp -s "$source_file" "$destination" || {
        echo "WAL archive conflict or inaccessible destination: $destination" >&2
        exit 1
    }
    sync "$destination"
fi
sync "$archive_dir"
