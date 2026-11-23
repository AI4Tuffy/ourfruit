#!/bin/sh
set -e

if [ ! -f go.mod ] || [ ! -d snap ]; then
  echo "This script should be run from the root of the ourfruit repository"
  exit 1
fi

if [ -z "$SNAPCRAFT_PROJECT_NAME" ]; then
  echo "No snapcraft build env, continue with mocking ...."
  craftctl() { echo "* mocking craftctl: $*"; }
fi

# possible tag names:
# * v1.27.0-dev-205-gce089f498b
# * v1.26.1
# * v1.22.0-rc1-2816-gce089f498b
# then normalize it to semver format: v1.2.3+dev.205.gce089f498b
[ -z "$recent_tag" ] && recent_tag="$(git -c safe.directory="$PWD" describe --always --tags)"
echo "Use recent tag $recent_tag to determine version and grade"

version_main="$(echo "$recent_tag" | cut -d'-' -f1)"
version_ext="$(echo "$recent_tag" | cut -d'-' -s -f2- | sed -e 'y/-/./')"
[ -n "$version_ext" ] && grade=devel || grade=stable

version="${version_main}"
[ -n "$version_ext" ] && version="${version}+${version_ext}"

craftctl set version="$version"
craftctl set grade="$grade"
