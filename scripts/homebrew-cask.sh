#!/usr/bin/env bash
#
# Prints the Homebrew cask for a protoc-gen-transcode release, from that release's
# SHA256SUMS. The release workflow writes it to the-protobuf-project/homebrew-tap
# as Casks/protoc-gen-transcode.rb, in the shape GoReleaser gives the other casks.
#
#   scripts/homebrew-cask.sh 0.2.1 dist/SHA256SUMS
set -euo pipefail
v=$1; sums=$2
sha() { awk -v f="protoc-gen-transcode-v${v}-$1.tar.gz" '{ sub(/^\.\//, "", $2) } $2 == f { print $1 }' "$sums"; }
cat <<CASK
cask "protoc-gen-transcode" do
  postflight_steps do
    on_macos do
      run "/usr/bin/xattr", args: ["-dr", "com.apple.quarantine", "protoc-gen-transcode"], chdir: "."
    end
  end

  version "${v}"

  on_macos do
    on_arm do
      sha256 "$(sha darwin-arm64)"
      url "https://github.com/the-protobuf-project/transcode/releases/download/v#{version}/protoc-gen-transcode-v#{version}-darwin-arm64.tar.gz"
    end
    on_intel do
      sha256 "$(sha darwin-amd64)"
      url "https://github.com/the-protobuf-project/transcode/releases/download/v#{version}/protoc-gen-transcode-v#{version}-darwin-amd64.tar.gz"
    end
  end
  on_linux do
    on_arm do
      sha256 "$(sha linux-arm64)"
      url "https://github.com/the-protobuf-project/transcode/releases/download/v#{version}/protoc-gen-transcode-v#{version}-linux-arm64.tar.gz"
    end
    on_intel do
      sha256 "$(sha linux-amd64)"
      url "https://github.com/the-protobuf-project/transcode/releases/download/v#{version}/protoc-gen-transcode-v#{version}-linux-amd64.tar.gz"
    end
  end

  name "protoc-gen-transcode"
  desc "Generate HTTP/JSON transcoding for gRPC services from google.api.http"
  homepage "https://github.com/the-protobuf-project/transcode"

  livecheck do
    skip "Auto-generated on release."
  end

  binary "protoc-gen-transcode"

  zap :not_required
end
CASK
