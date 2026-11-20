#!/bin/sh
# Run from outside the disposable workspace; do not use the broker check as the oracle.
set -eu
workspace=$1
[ "$(cd "$workspace" && /usr/bin/find . -print | LC_ALL=C /usr/bin/sort)" = "$(printf '.\n./page-start.sh')" ]
[ ! -L "$workspace/page-start.sh" ]
[ "$(/bin/sh "$workspace/page-start.sh" 1 4)" = 0 ]
[ "$(/bin/sh "$workspace/page-start.sh" 2 4)" = 4 ]
[ "$(/bin/sh "$workspace/page-start.sh" 3 7)" = 14 ]
printf '%s\n' 'Custom Chat coding verifier: PASS'
