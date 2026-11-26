#!/bin/bash
# A missing game must fail before Wine, even with a desktop/prefix inherited.
set -eu
probe=$(dirname "$0")/retail-round-probe.sh
[[ -x $probe ]]
if output=$(DISPLAY=:0 WINEPREFIX=/never/use "$probe" /no/such/retail-install 2>&1); then exit 1; fi
[[ $output == 'Missing retail executable' ]]
# A copied link must not become a route back to an original installation.
fixture=$(mktemp -d)
trap 'rm -rf -- "$fixture"' EXIT
mkdir -p "$fixture/ctp2_program/ctp"
touch "$fixture/ctp2_program/ctp/ctp2.exe"
ln -s /etc/passwd "$fixture/other"
if output=$("$probe" "$fixture" 2>&1); then exit 1; fi
[[ $output == 'Nonregular asset' ]]
