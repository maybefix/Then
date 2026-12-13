package main

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTerminalThemeSelectedTreeRow checks that, in the terminal-style
// themes, everything on the selected file row (name, disclosure, menu,
// count and progress mark) is drawn in the accent's text colour: every
// pixel lies between the accent fill and that text colour.
func TestTerminalThemeSelectedTreeRow(t *testing.T) {
	for _, theme := range []string{"modus-light", "modus-dark", "console-light", "console-dark"} {
		t.Run(theme, func(t *testing.T) {
			fixture := newSessionFixture(t)
			h := startSessionWork(t, portalModes[0], fixture)
			a, v := h.app, h.view
			v.Resize(900, 520)
			h.open(fixture.first)
			a.theme = theme
			a.openPanel(&a.panels.outline)
			a.snapPanel(&a.panels.outline, snapLeft)
			a.setFileProgress(fixture.first, "writing")
			a.toggleFileOutline(projectSearchPath(fixture.first))
			a.refreshUI()
			h.settle()
			name := filepath.Base(fixture.first)
			row, ok := v.AccessByRole(ui.RoleTreeItem, name)
			if !ok {
				t.Fatalf("tree row %q is missing", name)
			}
			panel := h.panelBox("ファイル・見出し")
			fill, ink := a.palette.theme.Accent, a.palette.theme.AccentText
			fr, fg, fb := fill.R, fill.G, fill.B
			ir, ig, ib := ink.R, ink.G, ink.B
			img := v.Image()
			worst, wx, wy := 0.0, 0, 0
			for y := int(row.Bounds.Y) + 3; y < int(row.Bounds.Y+row.Bounds.H)-3; y++ {
				for x := int(panel.X) + 4; x < int(panel.X+panel.W)-6; x++ {
					// Average three pixels across, so subpixel text fringes cancel out.
					var p [3]float64
					for dx := -1; dx <= 1; dx++ {
						c := img.RGBAAt(x+dx, y)
						p[0] += float64(c.R) / 3
						p[1] += float64(c.G) / 3
						p[2] += float64(c.B) / 3
					}
					if d := distanceToSegment(
						p,
						[3]float64{float64(fr), float64(fg), float64(fb)},
						[3]float64{float64(ir), float64(ig), float64(ib)}); d > worst {
						worst, wx, wy = d, x, y
					}
				}
			}
			if worst > 60 {
				t.Fatalf("%s: pixel %v at (%d,%d) is %.0f away from the blend of %v and %v (row %+v)", theme, img.RGBAAt(wx, wy), wx, wy, worst, fill, ink, row.Bounds)
			}
		})
	}
}

func distanceToSegment(p, a, b [3]float64) float64 {
	var ab, ap [3]float64
	dot, len2 := 0.0, 0.0
	for i := range p {
		ab[i], ap[i] = b[i]-a[i], p[i]-a[i]
		dot += ab[i] * ap[i]
		len2 += ab[i] * ab[i]
	}
	k := 0.0
	if len2 > 0 {
		k = math.Max(0, math.Min(1, dot/len2))
	}
	d := 0.0
	for i := range p {
		e := ap[i] - k*ab[i]
		d += e * e
	}
	return math.Sqrt(d)
}
