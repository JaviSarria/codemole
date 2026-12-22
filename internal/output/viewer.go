package output

import "embed"

//go:embed assets/viewer.html assets/svg-pan-zoom.min.js
var viewerAssets embed.FS

var viewerTemplate = mustViewerAsset("assets/viewer.html")
var svgPanZoomJS = mustViewerAsset("assets/svg-pan-zoom.min.js")

func mustViewerAsset(path string) string {
	b, err := viewerAssets.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return string(b)
}
