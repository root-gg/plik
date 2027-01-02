#!/usr/bin/env bash

set -e

VERSION=$(server/gen_build_info.sh version)
echo ""
echo " Releasing Plik $VERSION"
echo ""

echo "Using docker buildx version"
docker buildx version
echo ""

if ! make build-info | grep "mint=true" >/dev/null ; then
  echo "!!! Release is not mint !!!"
  echo "Here is the local diff"
  git status
fi

if [[ -z "$RELEASE" ]]; then
  if make build-info | grep "release=true" >/dev/null ; then
    RELEASE=true
  else
    echo "!!! Release is not tagged !!!"
  fi
fi

DOCKER_IMAGE=${DOCKER_IMAGE:-rootgg/plik}
DOCKER_TAG=${TAG:-dev}
TARGETS=${TARGETS:-linux/amd64,linux/i386,linux/arm64,linux/arm}

if [[ -n "$VERSION" ]]; then
  BUILD_ARGS="$BUILD_ARGS --build-arg VERSION=$VERSION"
fi

if [[ -n "$CLIENT_TARGETS" ]]; then
  BUILD_ARGS="$BUILD_ARGS --build-arg CLIENT_TARGETS=$CLIENT_TARGETS"
fi

if [[ -n "$CC" ]]; then
  BUILD_ARGS="$BUILD_ARGS --build-arg CC=$CC"
fi

# Build docker multi arch and push to docker hub (requires docker login first)
if [[ -n "$PUSH_TO_DOCKER_HUB" ]]; then
  if [[ "$RELEASE" == "true" ]]; then
    EXTRA_ARGS="-t $DOCKER_IMAGE:$VERSION"
    # Once 1.7.0-RC1 is out, 1.6.2 doesn't become the preview
    newest=$(git -c versionsort.suffix=- tag --list '[0-9]*' --sort=-version:refname | head -n 1)
    if [[ "$VERSION" == "$newest" ]]; then
      EXTRA_ARGS="$EXTRA_ARGS -t $DOCKER_IMAGE:preview"
    fi
    # Not for a pre-release like -RC1: it isn't stable, and can come from another branch than master
    if [[ ! "$VERSION" =~ - ]]; then
      EXTRA_ARGS="$EXTRA_ARGS -t $DOCKER_IMAGE:latest -t $DOCKER_IMAGE:$DOCKER_TAG"
    fi
  else
    EXTRA_ARGS="-t $DOCKER_IMAGE:$DOCKER_TAG"
  fi
  EXTRA_ARGS="$EXTRA_ARGS --push"
fi

# Clean release directory
mkdir -p releases
rm -rf releases/*

# Export client binaries
echo ""
echo " Exporting client binaries"
echo ""
docker buildx build --progress=plain --platform linux/amd64 $BUILD_ARGS --target plik-clients-archive -o releases/clients .

# Rename client binaries for release ( e.g. plik-1.4-RC1-linux-amd64 )
for dir in releases/clients/*/; do
  target=$(basename "$dir")

  # Copy the bash client as-is
  if [[ "$target" == "bash" ]]; then
    cp "$dir/plik.sh" "releases/plik-${VERSION}.sh"
    continue
  fi

  if [[ -f "$dir/plik.exe" ]]; then
    mv "$dir/plik.exe" "releases/plik-${VERSION}-${target}.exe"
  elif [[ -f "$dir/plik" ]]; then
    mv "$dir/plik" "releases/plik-${VERSION}-${target}"
  fi
done
rm -rf releases/clients

# Build release archives
docker buildx build --progress=plain --platform $TARGETS $BUILD_ARGS --target plik-release-archive -o releases .

# Flatten release directory
find releases -type f -exec mv -i '{}' releases ';'
find releases/* -type d -delete

# Generate release checksums
sha256sum releases/* > releases/sha256sum.txt

# Build and push docker images
docker buildx build --progress=plain --platform $TARGETS $BUILD_ARGS $EXTRA_ARGS .

echo ""
echo " Done. Release archives are available in the releases directory"
echo ""
ls -l releases