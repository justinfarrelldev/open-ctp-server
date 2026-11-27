#!/bin/bash
# Bounded startup probe, not a turn timer. Debian multiarch / merged usr.
set -euo pipefail
src=${1:?Usage: retail-round-probe.sh /path/to/licensed/ctp2}
exe=ctp2_program/ctp/ctp2.exe
[[ -f $src/$exe ]] || { echo 'Missing retail executable' >&2; exit 1; }
umask 077
scratch=$(mktemp -d /tmp/ctp2-probe.XXXXXXXX)
trap 'rm -rf -- "$scratch"' EXIT
mkdir "$scratch/game"
# No existing saves, profiles, links to host files, or Windows registry imports.
(cd "$src" && tar --exclude='./ctp2_program/ctp/save' --exclude='userprofile.txt' --exclude='usercritmsgs.txt' -cf - .) | tar -xf - -C "$scratch/game"
if [[ -n $(find "$scratch/game" ! -type d ! -type f -print -quit) ]]; then echo 'Nonregular asset' >&2; exit 1; fi
sha256sum "$scratch/game/$exe"
# Only scratch is writable on the host. No WSL interop, X socket, user home,
# audio device, host processes or networking is mounted into the namespace.
timeout -k 3 110 bwrap --unshare-all --die-with-parent --new-session --clearenv \
  --ro-bind /usr /usr --symlink usr/bin /bin --symlink usr/lib /lib \
  --symlink usr/lib64 /lib64 --symlink usr/sbin /sbin \
  --ro-bind /etc/alternatives /etc/alternatives --ro-bind /etc/fonts /etc/fonts \
  --ro-bind /etc/ld.so.cache /etc/ld.so.cache --ro-bind /etc/passwd /etc/passwd \
  --dev /dev --proc /proc --tmpfs /tmp --bind "$scratch" /work --chdir /work \
  --setenv PATH /usr/bin:/bin --setenv HOME /work/home --setenv WINEPREFIX /work/prefix \
  --setenv WINEARCH win32 --setenv LC_ALL C --setenv WINEDEBUG fixme-all \
  /bin/bash -eu <<'PROBE'
mkdir -p "$HOME" /tmp/.X11-unix
chmod 1777 /tmp/.X11-unix
export DISPLAY=:71
Xvfb "$DISPLAY" -screen 0 1024x768x24 -nolisten tcp >/work/x.log 2>&1 &
for i in {1..50}; do xdpyinfo >/dev/null 2>&1 && break; sleep .1; done
xdpyinfo >/dev/null
wine --version
wineboot -u >/work/boot.log 2>&1 || { tail -30 /work/boot.log; exit 1; }
# Use the install path keys specified by the shipped installscript.vdf.
key='HKLM\Software\Activision\CalltoPowerII'
for entry in 'InstallPath|Z:\work\game' 'version|1.0' 'ExePath|Z:\work\game\ctp2_program\ctp\ctp2.exe'; do
  wine reg add "$key" /v "${entry%%|*}" /d "${entry#*|}" /f >/dev/null
done
cd game/ctp2_program/ctp
mkdir -p save/{games,maps,mp,queues,scen}
# Supply a null output, never host sound hardware or a desktop audio socket.
export ALSA_CONFIG_PATH=/work/alsa.conf
printf 'pcm.!default { type null }\n' >"$ALSA_CONFIG_PATH"
wine ctp2.exe >/work/game.log 2>&1 &
game=$!
sleep 15
windows=$(xwininfo -root -tree)
printf '%s\n' "$windows"
if ! kill -0 "$game" 2>/dev/null; then
  wait "$game" || echo "Game exit: $?"
  tail -30 /work/game.log
  exit 2
fi
tail -30 /work/game.log
if grep -q 'Unhandled page fault' /work/game.log; then echo 'Startup fault; no round measured' >&2; exit 2; fi
if grep -Eq '"[^"]+ line [0-9]+: Error": \("ctp2[.]exe"' <<<"$windows"; then
  echo 'Startup error dialog; no round measured' >&2
  exit 2
fi
echo 'Process still present (not proof of gameplay)'
PROBE
