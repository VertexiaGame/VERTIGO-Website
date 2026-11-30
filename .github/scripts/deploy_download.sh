set -euo pipefail

DEPLOY_PATH="${DEPLOY_PATH:?DEPLOY_PATH is required}"
ARCHIVE_SHA256="${ARCHIVE_SHA256:?ARCHIVE_SHA256 is required}"
ARTIFACT_URL="${ARTIFACT_URL:?ARTIFACT_URL is required}"

if [[ "$ARTIFACT_URL" != https://* || "$ARTIFACT_URL" == *[[:space:][:cntrl:]]* ||
      "$ARTIFACT_URL" == *\"* || "$ARTIFACT_URL" == *\\* ]]; then
  echo "::error::The release artifact URL is invalid."
  exit 1
fi

if ! command -v unzip >/dev/null 2>&1; then
  echo "::error::The deploy server requires unzip to extract the GitHub release artifact."
  exit 1
fi

staging=$(mktemp -d "$DEPLOY_PATH/.release-download.XXXXXX")
trap 'rm -f -- "$staging/artifact.zip" "$staging/release.tar.gz"; rmdir -- "$staging"' EXIT

echo "Downloading the release artifact from GitHub over HTTPS"
printf 'url = "%s"\n' "$ARTIFACT_URL" |
  curl --disable --config - --fail --silent --show-error --location \
    --proto '=https' --proto-redir '=https' --connect-timeout 15 \
    --speed-limit 1024 --speed-time 45 --max-time 720 \
    --output "$staging/artifact.zip" --write-out 'Downloaded %{size_download} bytes in %{time_total}s\n'

unzip -p "$staging/artifact.zip" release.tar.gz > "$staging/release.tar.gz"
if ! printf '%s  %s\n' "$ARCHIVE_SHA256" "$staging/release.tar.gz" | sha256sum --check --status; then
  echo "::error::The downloaded release archive failed SHA-256 verification."
  exit 1
fi

mv -f -- "$staging/release.tar.gz" "$DEPLOY_PATH/release-new.tar.gz"
echo "Release archive downloaded and verified"
