# gotty-play: play audio/video or view images in the GoTTY browser UI.
# Install: eval "$(gotty --print-media-helper)" or append to ~/.bashrc.
gotty-play() {
    if [ $# -lt 1 ]; then
        echo "usage: gotty-play <file> [file...]" >&2
        return 2
    fi
    local p real json payload esc len_orig len_stripped
    for p in "$@"; do
        real=$(realpath -- "$p" 2>/dev/null) || { echo "gotty-play: cannot resolve: $p" >&2; continue; }
        [ -f "$real" ] || { echo "gotty-play: not a regular file: $real" >&2; continue; }
        # Reject control characters (including newline) rather than emitting invalid JSON.
        len_orig=$(printf '%s' "$real" | wc -c)
        len_stripped=$(printf '%s' "$real" | tr -d '\000-\037\177' | wc -c)
        if [ "$len_orig" != "$len_stripped" ]; then
            echo "gotty-play: control characters in path not supported: $real" >&2; continue
        fi
        # JSON string escaping: backslash first, then double quote.
        esc=$(printf '%s' "$real" | sed 's/\\/\\\\/g; s/"/\\"/g')
        json=$(printf '{"v":1,"app":"gotty-media","id":"%s-%s","path":"%s","token":"%s"}' \
            "$(date +%s)" "$RANDOM$RANDOM" "$esc" "${GOTTY_MEDIA_TOKEN:-}")
        payload=$(printf '%s' "$json" | base64 | tr '+/' '-_' | tr -d '=\n')
        printf '\033]5399;%s\007' "$payload"
    done
}
