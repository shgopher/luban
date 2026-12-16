#!/bin/sh
cd /work || exit 9
printf '$ ./selector-docker -weights weights.json -candidates candidates-no-evidence.json\n'
./selector-docker -weights weights.json -candidates candidates-no-evidence.json
printf 'exit=%s\n' "$?"
