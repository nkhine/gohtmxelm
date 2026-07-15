package components

import (
	"github.com/a-h/templ"

	"github.com/nkhine/gohtmxelm"
)

func gridWarsCanvas() templ.Component {
	html, _ := gohtmxelm.CanvasIsland("gridwars-canvas", "GridWars", map[string]any{}, gohtmxelm.CanvasOptions{
		CommandURL: "/api/gridwars/command",
		Events:     []string{"gridwars-state"},
		Class:      "arcade-canvas gridwars-canvas",
		Label:      "Immediate-mode grid wars canvas",
	})
	return templ.Raw(html)
}

func canyonCanvas() templ.Component {
	html, _ := gohtmxelm.CanvasIsland("canyon-canvas", "CanyonDefense", map[string]any{}, gohtmxelm.CanvasOptions{
		CommandURL: "/api/canyon/command",
		Events:     []string{"canyon-state"},
		Class:      "arcade-canvas canyon-canvas",
		Label:      "Immediate-mode canyon defense canvas",
	})
	return templ.Raw(html)
}
