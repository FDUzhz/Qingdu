#!/bin/bash
set -eu
cd "${1:?provide output directory}"
for frame in old-1152.jpg old-1920.jpg decoded.png; do
  echo "$frame"
  ffmpeg -hide_banner -loglevel info -i "$frame" -i source.png -filter_complex '[0:v][1:v]scale2ref=iw:ih[scaled][orig];[scaled]format=gray[a];[orig]format=gray[b];[a][b]ssim' -f null - 2>&1 | grep "SSIM "
done
