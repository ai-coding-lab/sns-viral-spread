package render

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"sns-viral-spread/layout"
	"sns-viral-spread/network"
	"sns-viral-spread/spread"
)

// Config holds rendering configuration
type Config struct {
	Width       int
	Height      int
	NetworkArea float64 // Percentage of height for network (0.75 = 75%)
	GraphArea   float64 // Percentage of height for graph (0.25 = 25%)
	BaseSize    float64 // Base node size
	MaxSize     float64 // Maximum node size for influencers
	GlowRadius  int     // Glow effect radius
}

// DefaultConfig returns default rendering configuration for 9:16 aspect ratio
func DefaultConfig() Config {
	return Config{
		Width:       720,
		Height:      1280,
		NetworkArea: 0.75,
		GraphArea:   0.25,
		BaseSize:    1.5,
		MaxSize:     6.0,
		GlowRadius:  2,
	}
}

// Renderer handles frame rendering
type Renderer struct {
	Config  Config
	Graph   *network.Graph
	Layout  *layout.Layout
	Colors  map[spread.State][3]uint8
	bgColor color.RGBA
}

// NewRenderer creates a new renderer
func NewRenderer(cfg Config, g *network.Graph, l *layout.Layout) *Renderer {
	return &Renderer{
		Config:  cfg,
		Graph:   g,
		Layout:  l,
		Colors:  spread.GetStateColors(),
		bgColor: color.RGBA{0x0A, 0x0A, 0x14, 0xFF}, // Dark blue-black
	}
}

// RenderFrame renders a single frame with current simulation state and stats
func (r *Renderer) RenderFrame(sim *spread.Simulation, stats spread.Stats, history []spread.Stats) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, r.Config.Width, r.Config.Height))

	// Fill background
	draw.Draw(img, img.Bounds(), &image.Uniform{r.bgColor}, image.Point{}, draw.Src)

	// Calculate areas
	networkHeight := int(float64(r.Config.Height) * r.Config.NetworkArea)

	// Render network with glow effects
	r.renderNetwork(img, sim, networkHeight)

	// Render stats graph at bottom
	r.renderGraph(img, history, networkHeight)

	// Render legend
	r.renderLegend(img, stats, networkHeight)

	return img
}

// renderNetwork draws nodes with glow effects
func (r *Renderer) renderNetwork(img *image.RGBA, sim *spread.Simulation, maxY int) {
	n := r.Graph.NumNodes
	numWorkers := 8
	chunkSize := (n + numWorkers - 1) / numWorkers

	// Scale layout to fit in network area
	scaleX := float64(r.Config.Width-20) / r.Layout.Width
	scaleY := float64(maxY-20) / r.Layout.Height

	var wg sync.WaitGroup

	for w := 0; w < numWorkers; w++ {
		start := w * chunkSize
		end := start + chunkSize
		if end > n {
			end = n
		}

		wg.Add(1)
		go func(start, end int) {
			defer wg.Done()
			for i := start; i < end; i++ {
				x := int(r.Layout.X[i]*scaleX) + 10
				y := int(r.Layout.Y[i]*scaleY) + 10

				state := sim.States[i]
				col := r.Colors[state]
				size := layout.GetNodeSize(r.Graph, i, r.Config.BaseSize, r.Config.MaxSize)

				// Draw glow for infected nodes
				if state == spread.InfectedFake || state == spread.InfectedFact {
					r.drawGlow(img, x, y, int(size)+r.Config.GlowRadius, col)
				}

				// Draw node
				r.drawCircle(img, x, y, int(size), col)
			}
		}(start, end)
	}
	wg.Wait()
}

// drawCircle draws a filled circle
func (r *Renderer) drawCircle(img *image.RGBA, cx, cy, radius int, col [3]uint8) {
	c := color.RGBA{col[0], col[1], col[2], 0xFF}

	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dy*dy <= radius*radius {
				px, py := cx+dx, cy+dy
				if px >= 0 && px < r.Config.Width && py >= 0 && py < r.Config.Height {
					img.SetRGBA(px, py, c)
				}
			}
		}
	}
}

// drawGlow draws a soft glow around a point
func (r *Renderer) drawGlow(img *image.RGBA, cx, cy, radius int, col [3]uint8) {
	for dy := -radius * 2; dy <= radius*2; dy++ {
		for dx := -radius * 2; dx <= radius*2; dx++ {
			dist := math.Sqrt(float64(dx*dx + dy*dy))
			if dist <= float64(radius*2) {
				px, py := cx+dx, cy+dy
				if px >= 0 && px < r.Config.Width && py >= 0 && py < r.Config.Height {
					// Calculate alpha based on distance
					alpha := uint8(60 * (1.0 - dist/float64(radius*2)))
					existing := img.RGBAAt(px, py)

					// Additive blending
					newR := min255(int(existing.R) + int(col[0])*int(alpha)/255)
					newG := min255(int(existing.G) + int(col[1])*int(alpha)/255)
					newB := min255(int(existing.B) + int(col[2])*int(alpha)/255)

					img.SetRGBA(px, py, color.RGBA{uint8(newR), uint8(newG), uint8(newB), 0xFF})
				}
			}
		}
	}
}

func min255(v int) int {
	if v > 255 {
		return 255
	}
	return v
}

// renderGraph draws the time series graph at the bottom
func (r *Renderer) renderGraph(img *image.RGBA, history []spread.Stats, startY int) {
	if len(history) < 2 {
		return
	}

	graphY := startY + 10
	graphH := r.Config.Height - startY - 20
	graphW := r.Config.Width - 40
	graphX := 20

	// Draw graph background
	graphBg := color.RGBA{0x15, 0x15, 0x20, 0xFF}
	for y := graphY; y < graphY+graphH; y++ {
		for x := graphX; x < graphX+graphW; x++ {
			img.SetRGBA(x, y, graphBg)
		}
	}

	// Find max for scaling
	maxCount := 1
	for _, s := range history {
		total := s.InfectedFake + s.InfectedFact + s.RecoveredFake + s.RecoveredFact + s.Immune
		if total > maxCount {
			maxCount = total
		}
	}

	// Draw stacked area chart
	for i := 1; i < len(history); i++ {
		x1 := graphX + (i-1)*graphW/len(history)
		x2 := graphX + i*graphW/len(history)

		// Stack order: immune, recoveredFact, infectedFact, recoveredFake, infectedFake
		layers := []struct {
			val1, val2 int
			col        [3]uint8
		}{
			{history[i-1].InfectedFake, history[i].InfectedFake, r.Colors[spread.InfectedFake]},
			{history[i-1].RecoveredFake, history[i].RecoveredFake, r.Colors[spread.RecoveredFake]},
			{history[i-1].InfectedFact, history[i].InfectedFact, r.Colors[spread.InfectedFact]},
			{history[i-1].RecoveredFact, history[i].RecoveredFact, r.Colors[spread.RecoveredFact]},
			{history[i-1].Immune, history[i].Immune, r.Colors[spread.Immune]},
		}

		base1, base2 := 0, 0
		for _, layer := range layers {
			y1Start := graphY + graphH - (base1+layer.val1)*graphH/maxCount
			y1End := graphY + graphH - base1*graphH/maxCount
			y2Start := graphY + graphH - (base2+layer.val2)*graphH/maxCount
			y2End := graphY + graphH - base2*graphH/maxCount

			c := color.RGBA{layer.col[0], layer.col[1], layer.col[2], 0xCC}
			r.fillQuad(img, x1, y1Start, y1End, x2, y2Start, y2End, c)

			base1 += layer.val1
			base2 += layer.val2
		}
	}
}

// fillQuad fills a quadrilateral region
func (r *Renderer) fillQuad(img *image.RGBA, x1, y1Top, y1Bot, x2, y2Top, y2Bot int, c color.RGBA) {
	for x := x1; x <= x2; x++ {
		t := float64(x-x1) / float64(x2-x1+1)
		yTop := int(float64(y1Top) + t*float64(y2Top-y1Top))
		yBot := int(float64(y1Bot) + t*float64(y2Bot-y1Bot))

		for y := yTop; y <= yBot; y++ {
			if y >= 0 && y < r.Config.Height {
				img.SetRGBA(x, y, c)
			}
		}
	}
}

// renderLegend draws the legend with current stats
func (r *Renderer) renderLegend(img *image.RGBA, stats spread.Stats, graphStartY int) {
	scale := 3 // Scale factor for text

	// Draw time indicator at top left
	timeY := 50
	r.drawTextScaled(img, 25, timeY, "t=", color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}, scale)
	timeStr := formatNumber(stats.Time)
	r.drawTextScaled(img, 25+scale*12, timeY, timeStr, color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}, scale)

	// Legend items - horizontal layout above graph
	legendY := graphStartY - 60
	boxSize := 24
	legendItems := []struct {
		label string
		col   [3]uint8
		count int
	}{
		{"FAKE", r.Colors[spread.InfectedFake], stats.InfectedFake + stats.RecoveredFake},
		{"FACT", r.Colors[spread.InfectedFact], stats.InfectedFact + stats.RecoveredFact},
		{"IMMUNE", r.Colors[spread.Immune], stats.Immune},
	}

	x := 25
	for _, item := range legendItems {
		// Draw color box with glow effect
		c := color.RGBA{item.col[0], item.col[1], item.col[2], 0xFF}
		cGlow := color.RGBA{item.col[0], item.col[1], item.col[2], 0x40}

		// Glow
		for dy := -3; dy < boxSize+3; dy++ {
			for dx := -3; dx < boxSize+3; dx++ {
				px, py := x+dx, legendY+dy
				if px >= 0 && px < r.Config.Width && py >= 0 && py < r.Config.Height {
					if dx < 0 || dx >= boxSize || dy < 0 || dy >= boxSize {
						existing := img.RGBAAt(px, py)
						newR := min255(int(existing.R) + int(cGlow.R))
						newG := min255(int(existing.G) + int(cGlow.G))
						newB := min255(int(existing.B) + int(cGlow.B))
						img.SetRGBA(px, py, color.RGBA{uint8(newR), uint8(newG), uint8(newB), 0xFF})
					}
				}
			}
		}

		// Solid box
		for dy := 0; dy < boxSize; dy++ {
			for dx := 0; dx < boxSize; dx++ {
				img.SetRGBA(x+dx, legendY+dy, c)
			}
		}
		x += boxSize + 8

		// Draw label (scaled)
		r.drawTextScaled(img, x, legendY+boxSize-6, item.label, color.RGBA{0xDD, 0xDD, 0xDD, 0xFF}, 2)
		x += len(item.label)*8 + 8

		// Draw count (scaled, brighter)
		countStr := formatNumber(item.count)
		r.drawTextScaled(img, x, legendY+boxSize-6, countStr, c, 2)
		x += len(countStr)*8 + 30
	}
}

// drawText draws simple text (basic pixel font)
func (r *Renderer) drawText(img *image.RGBA, x, y int, text string, c color.RGBA) {
	// Simple 5x7 bitmap font for digits and basic chars
	charWidth := 6
	for i, ch := range text {
		r.drawChar(img, x+i*charWidth, y, ch, c)
	}
}

// drawTextScaled draws text at a specified scale
func (r *Renderer) drawTextScaled(img *image.RGBA, x, y int, text string, c color.RGBA, scale int) {
	charWidth := 4 * scale
	for i, ch := range text {
		r.drawCharScaled(img, x+i*charWidth, y, ch, c, scale)
	}
}

// drawCharScaled draws a single character at specified scale
func (r *Renderer) drawCharScaled(img *image.RGBA, x, y int, ch rune, c color.RGBA, scale int) {
	patterns := getCharPatterns()
	pattern, ok := patterns[ch]
	if !ok {
		return
	}

	for row, line := range pattern {
		for col, px := range line {
			if px == '#' {
				// Draw scaled pixel
				for sy := 0; sy < scale; sy++ {
					for sx := 0; sx < scale; sx++ {
						px := x + col*scale + sx
						py := y - 5*scale + row*scale + sy
						if px >= 0 && px < r.Config.Width && py >= 0 && py < r.Config.Height {
							img.SetRGBA(px, py, c)
						}
					}
				}
			}
		}
	}
}

func getCharPatterns() map[rune][]string {
	return map[rune][]string{
		'0': {"###", "# #", "# #", "# #", "###"},
		'1': {" # ", "## ", " # ", " # ", "###"},
		'2': {"###", "  #", "###", "#  ", "###"},
		'3': {"###", "  #", "###", "  #", "###"},
		'4': {"# #", "# #", "###", "  #", "  #"},
		'5': {"###", "#  ", "###", "  #", "###"},
		'6': {"###", "#  ", "###", "# #", "###"},
		'7': {"###", "  #", "  #", "  #", "  #"},
		'8': {"###", "# #", "###", "# #", "###"},
		'9': {"###", "# #", "###", "  #", "###"},
		't': {"   ", "###", " # ", " # ", " # "},
		'=': {"   ", "###", "   ", "###", "   "},
		'F': {"###", "#  ", "###", "#  ", "#  "},
		'A': {" # ", "# #", "###", "# #", "# #"},
		'K': {"# #", "## ", "#  ", "## ", "# #"},
		'E': {"###", "#  ", "###", "#  ", "###"},
		'C': {"###", "#  ", "#  ", "#  ", "###"},
		'T': {"###", " # ", " # ", " # ", " # "},
		'I': {"###", " # ", " # ", " # ", "###"},
		'M': {"# #", "###", "# #", "# #", "# #"},
		'U': {"# #", "# #", "# #", "# #", "###"},
		'N': {"# #", "###", "###", "# #", "# #"},
		' ': {"   ", "   ", "   ", "   ", "   "},
	}
}

// drawChar draws a single character (simplified)
func (r *Renderer) drawChar(img *image.RGBA, x, y int, ch rune, c color.RGBA) {
	patterns := getCharPatterns()
	pattern, ok := patterns[ch]
	if !ok {
		return
	}

	for row, line := range pattern {
		for col, px := range line {
			if px == '#' {
				img.SetRGBA(x+col, y-5+row, c)
			}
		}
	}
}

func formatNumber(n int) string {
	if n < 1000 {
		return intToStr(n)
	}
	if n < 1000000 {
		return intToStr(n/1000) + "K"
	}
	return intToStr(n/1000000) + "M"
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	result := ""
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}
