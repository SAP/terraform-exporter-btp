#!/usr/bin/env bash
set -euo pipefail

tag=${1:-}
darwin_sha_amd64=${2:-}
darwin_sha_arm64=${3:-}
linux_sha_amd64=${4:-}
linux_sha_arm64=${5:-}

# The values end up in Ruby code of the formula, so only accept the expected formats.
if [[ ! "${tag}" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "release tag is missing or has an invalid format"
  exit 1
fi

check_sha() {
  if [[ ! "$2" =~ ^[0-9a-f]{64}$ ]]; then
    echo "$1 binary sha256sum is missing or not a 64 character hex string"
    exit 1
  fi
}

check_sha "darwin amd64" "${darwin_sha_amd64}"
check_sha "darwin arm64" "${darwin_sha_arm64}"
check_sha "linux amd64" "${linux_sha_amd64}"
check_sha "linux arm64" "${linux_sha_arm64}"

echo "${tag}"
echo "${darwin_sha_amd64}"
echo "${darwin_sha_arm64}"
echo "${linux_sha_amd64}"
echo "${linux_sha_arm64}"

# Remove the 'v' prefix from the tag if it exists
version=${tag#v}

cat > btptf.rb << EOF
# typed: true
# frozen_string_literal: true

# Btptf is a formula for installing BTPTFExporter CLI
class Btptf < Formula
  desc "Command-line tool for Exporting SAP BTP Resources to Terraform"
  homepage "https://sap.github.io/terraform-exporter-btp/"
  version "$version"

  if OS.mac?
    if Hardware::CPU.arm?
      url "https://github.com/SAP/terraform-exporter-btp/releases/download/$tag/btptf_${version}_darwin_arm64"
      sha256 "$darwin_sha_arm64"
    else
      url "https://github.com/SAP/terraform-exporter-btp/releases/download/$tag/btptf_${version}_darwin_amd64"
      sha256 "$darwin_sha_amd64"
    end
  elsif OS.linux?
    if Hardware::CPU.arm?
      url "https://github.com/SAP/terraform-exporter-btp/releases/download/$tag/btptf_${version}_linux_arm64"
      sha256 "$linux_sha_arm64"
    else
      url "https://github.com/SAP/terraform-exporter-btp/releases/download/$tag/btptf_${version}_linux_amd64"
      sha256 "$linux_sha_amd64"
      depends_on arch: :x86_64
    end
  end

  def install
    bin.install stable.url.split("/")[-1] => "btptf"
  end

  def caveats
    <<~EOS
      [HINT]
      Please ensure you have Terraform or OpenTofu installed.
      Run:
         btptf --help for more information.
    EOS
  end

  test do
     system "#{bin}/btptf", "--version"
  end
end
EOF