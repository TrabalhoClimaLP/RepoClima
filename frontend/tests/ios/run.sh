#!/bin/sh
set -eu
qa_device=${1:?Uso: sh frontend/tests/ios/run.sh UDID_DO_IPHONE_SIMULADO}
qa_repo=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)
qa_output=$(mktemp -d "${TMPDIR:-/tmp}/repoclima-ios.XXXXXX")
cd "$qa_repo"
command -v xcodegen >/dev/null
curl --fail --silent http://localhost:5173/ >/dev/null
xcodegen generate --spec frontend/tests/ios/project.yml --project frontend/tests/ios
xcrun simctl bootstatus "$qa_device" -b
xcrun simctl location "$qa_device" set -15.7939,-47.8828
xcrun simctl privacy "$qa_device" grant location com.apple.mobilesafari
xcrun simctl openurl "$qa_device" http://127.0.0.1:5173/
# A live stream keeps watchPosition fresh, as on a physical device. Only the
# Simulator receives these coordinates; production code has no GPS simulation.
(
  while :; do
    xcrun simctl location "$qa_device" set -15.7939,-47.8828
    sleep 2
  done
) &
qa_gps_pid=$!
trap 'kill "$qa_gps_pid" 2>/dev/null || true' EXIT HUP INT TERM
xcodebuild test -quiet \
  -project frontend/tests/ios/RepoClimaQA.xcodeproj -scheme RepoClimaQA \
  -destination "platform=iOS Simulator,id=$qa_device" \
  -parallel-testing-enabled NO \
  -derivedDataPath "$qa_output/DerivedData" \
  -resultBundlePath "$qa_output/RepoClimaQA.xcresult" \
  CODE_SIGNING_ALLOWED=NO
printf '\nResultado e screenshots: %s/RepoClimaQA.xcresult\n' "$qa_output"
