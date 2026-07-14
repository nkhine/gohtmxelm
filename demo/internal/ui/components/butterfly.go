package components

import (
	"strconv"

	"github.com/a-h/templ"

	"github.com/nkhine/gohtmxelm"
)

func butterflyCanvas() templ.Component {
	html, _ := gohtmxelm.CanvasIsland("butterfly-canvas", "OrigamiButterfly", map[string]any{
		"paperTexture": true,
	}, gohtmxelm.CanvasOptions{
		CommandURL: "/api/butterfly/command",
		Events:     []string{"butterfly-state"},
		Class:      "butterfly-canvas",
		Label:      "Immediate-mode origami butterfly flight canvas",
	})
	return templ.Raw(html)
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
