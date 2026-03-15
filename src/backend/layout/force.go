package layout

import (
	"math"
	"math/rand"
	"sort"
	"sync"

	"sns-viral-spread/network"
)

// Layout holds 2D positions for all nodes
type Layout struct {
	X      []float64
	Y      []float64
	Width  float64
	Height float64
}

// NewLayout creates a layout for n nodes
func NewLayout(n int, width, height float64) *Layout {
	return &Layout{
		X:      make([]float64, n),
		Y:      make([]float64, n),
		Width:  width,
		Height: height,
	}
}

// ComputeLayout calculates node positions using a radial layout based on influence
// This is optimized for large graphs (100k+ nodes)
func ComputeLayout(g *network.Graph, width, height float64, rng *rand.Rand) *Layout {
	n := g.NumNodes
	layout := NewLayout(n, width, height)

	centerX := width / 2
	centerY := height / 2
	maxRadius := math.Min(width, height) * 0.42

	// Sort nodes by follower count
	type nodeRank struct {
		id        int
		followers int
	}
	ranks := make([]nodeRank, n)
	for i := 0; i < n; i++ {
		ranks[i] = nodeRank{id: i, followers: g.Followers[i]}
	}
	sort.Slice(ranks, func(i, j int) bool {
		return ranks[i].followers > ranks[j].followers
	})

	// Use square root distribution for more even spread
	// Influencers at center, regular users spread outward
	for i := 0; i < n; i++ {
		nodeIdx := ranks[i].id
		// Square root gives more even area distribution
		t := float64(i) / float64(n-1)
		radius := math.Sqrt(t) * maxRadius

		// Golden angle for even distribution
		goldenAngle := math.Pi * (3.0 - math.Sqrt(5.0))
		angle := float64(i) * goldenAngle

		// Add small random offset
		radius += (rng.Float64() - 0.5) * 8
		angle += (rng.Float64() - 0.5) * 0.1

		layout.X[nodeIdx] = centerX + radius*math.Cos(angle)
		layout.Y[nodeIdx] = centerY + radius*math.Sin(angle)
	}

	// Apply local force-directed adjustments in parallel
	refineLayoutParallel(g, layout, rng, 10)

	return layout
}

// refineLayoutParallel applies force-directed refinement using parallel processing
func refineLayoutParallel(g *network.Graph, layout *Layout, rng *rand.Rand, iterations int) {
	n := g.NumNodes
	numWorkers := 8

	for iter := 0; iter < iterations; iter++ {
		// Calculate forces in parallel
		forceX := make([]float64, n)
		forceY := make([]float64, n)

		var wg sync.WaitGroup
		chunkSize := (n + numWorkers - 1) / numWorkers

		for w := 0; w < numWorkers; w++ {
			start := w * chunkSize
			end := start + chunkSize
			if end > n {
				end = n
			}

			wg.Add(1)
			go func(start, end int) {
				defer wg.Done()
				calculateForces(g, layout, forceX, forceY, start, end)
			}(start, end)
		}
		wg.Wait()

		// Apply forces with damping
		damping := 0.1 / float64(iter+1)
		for i := 0; i < n; i++ {
			layout.X[i] += forceX[i] * damping
			layout.Y[i] += forceY[i] * damping

			// Keep within bounds
			layout.X[i] = clamp(layout.X[i], 10, layout.Width-10)
			layout.Y[i] = clamp(layout.Y[i], 10, layout.Height-10)
		}
	}
}

// calculateForces computes attraction forces between connected nodes
func calculateForces(g *network.Graph, layout *Layout, forceX, forceY []float64, start, end int) {
	idealDistance := 5.0

	for i := start; i < end; i++ {
		neighbors := g.Neighbors(i)
		for _, j := range neighbors {
			dx := layout.X[j] - layout.X[i]
			dy := layout.Y[j] - layout.Y[i]
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist > idealDistance {
				// Attraction force
				force := (dist - idealDistance) * 0.01
				forceX[i] += dx / dist * force
				forceY[i] += dy / dist * force
			}
		}
	}
}

func clamp(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// GetNodeSize returns the visual size for a node based on its influence
func GetNodeSize(g *network.Graph, nodeIdx int, baseSize, maxSize float64) float64 {
	followers := g.Followers[nodeIdx]
	if followers < 10 {
		return baseSize
	}
	// Logarithmic scaling for influencers
	scale := 1.0 + math.Log10(float64(followers))*0.5
	size := baseSize * scale
	if size > maxSize {
		return maxSize
	}
	return size
}
