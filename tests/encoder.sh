#!/bin/bash
set -eu
cd "$(dirname "$0")"
work="${1:?provide output directory}"
mkdir -p "$work"
xcrun clang -O2 -mmacosx-version-min=14.0 encoder.m -o "$work/encoder" -framework Cocoa -framework CoreText -framework CoreMedia -framework VideoToolbox -framework CoreVideo -framework ScreenCaptureKit -framework QuartzCore -framework ImageIO
cd "$work"
./encoder "${2:-2560}"
