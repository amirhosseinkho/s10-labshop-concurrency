#!/usr/bin/env bash
# Concurrency checks for the LabShop exercise.
#
#   bash race.sh            rebuild what changed, then run every check (under a minute)
#   bash race.sh CON-2      only one problem
#   bash race.sh --clean    start from an empty database first
#
# Windows: run it in Git Bash. It needs docker, nothing else.
set -u
cd "$(dirname "$0")"
mkdir -p race-results

ONLY=""
CLEAN=0
for a in "$@"; do
  case "$a" in
    --clean) CLEAN=1 ;;
    CON-[1-7]|con-[1-7]) ONLY=$(echo "$a" | tr a-z A-Z) ;;
    *) echo "usage: bash race.sh [--clean] [CON-1 ... CON-7]"; exit 2 ;;
  esac
done

if [ "$CLEAN" = 1 ]; then
  echo "Removing the old containers and database ..."
  docker compose down -v --remove-orphans > race-results/down.log 2>&1
fi

echo "Building and starting LabShop (db, shop-1, shop-2) ..."
if ! docker compose up -d --build --wait db shop-1 shop-2 > race-results/up.log 2>&1; then
  echo
  echo "LabShop did not start. The end of race-results/up.log:"
  tail -n 25 race-results/up.log
  echo
  echo "The shop log (a failed migration shows up here):"
  docker compose logs --no-color --tail 15 shop-1 2>/dev/null
  exit 1
fi

docker compose run --rm --no-deps checker $ONLY 2>&1 | tee race-results/last-run.txt
exit "${PIPESTATUS[0]}"
