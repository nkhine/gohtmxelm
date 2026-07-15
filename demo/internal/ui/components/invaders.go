package components

import (
	"strconv"

	"github.com/a-h/templ"

	"github.com/nkhine/gohtmxelm"
)

func invadersCanvas() templ.Component {
	html, _ := gohtmxelm.CanvasIsland("invaders-canvas", "ArcadeInvaders", map[string]any{}, gohtmxelm.CanvasOptions{
		CommandURL: "/api/invaders/command",
		Events:     []string{"invaders-state"},
		Class:      "invaders-canvas",
		Label:      "Immediate-mode space invaders arcade canvas",
	})
	return templ.Raw(html)
}

func formatScore(v int) string {
	return strconv.Itoa(v)
}
