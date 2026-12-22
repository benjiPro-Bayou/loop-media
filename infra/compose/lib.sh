# Small helpers for the development scripts that work on Linux and macOS.
uuid() { # lower case, as core-api returns them
  if [ -r /proc/sys/kernel/random/uuid ]; then cat /proc/sys/kernel/random/uuid; else uuidgen | tr '[:upper:]' '[:lower:]'; fi
}
filesize() { wc -c <"$1" | tr -d ' '; }
