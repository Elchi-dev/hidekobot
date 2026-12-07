#!/bin/sh
# Runs before every start of hidekobot (ExecStartPre).
# After an update the binary leaves <bin>.pending until it has run healthy for
# a while. If it fails to come up three times, the previous binary comes back
# and the commit is written to <bin>.skip so the updater does not fetch it again.
set -eu

bin=${HIDEKO_BINARY:-/srv/projects/hidekobot/bin/hidekobot}

[ -f "$bin.pending" ] || exit 0

starts=$(cat "$bin.starts" 2>/dev/null || echo 0)
starts=$((starts + 1))
echo "$starts" > "$bin.starts"

if [ "$starts" -gt 3 ] && [ -f "$bin.prev" ]; then
	cat "$bin.pending" >> "$bin.skip"
	mv -f "$bin.prev" "$bin"
	rm -f "$bin.pending" "$bin.starts"
	echo "hidekobot: update failed to start three times, back to the previous binary" >&2
fi
exit 0
