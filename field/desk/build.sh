#!/bin/sh
set -eu
cd "$(dirname "$0")"
mygo build -skip-dmg -platform "${1:-web,darwin/arm64}"
case ",${1:-web,darwin/arm64}," in
  *,web,*)
    cp ../artwork/aumn.svg dist/web/aumn.svg
    sed -e 's/<html lang="en">/<html lang="zh-CN">/' \
        -e 's/color-scheme: light dark;/color-scheme: dark; background: #171716;/' \
        -e 's|</style>|@media (prefers-reduced-motion: reduce) { .spinner {animation: none} }</style>|' \
        -e 's|<title>|<link rel="icon" href="aumn.svg" /><title>|' dist/web/index.html > dist/web/tmp.html
    mv dist/web/tmp.html dist/web/index.html
    ;;
esac
case ",${1:-web,darwin/arm64}," in
  *,darwin/arm64,*)
    app='dist/darwin-arm64/calx.app'
    codesign --verify --strict --deep "$app"
    ;;
esac
