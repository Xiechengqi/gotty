package main

import _ "embed"

// mediaHelperScript is the shell helper users install with:
//
//	eval "$(gotty --print-media-helper)"
//
//go:embed resources/media_helper.sh
var mediaHelperScript string
