package network

import (
	"math/rand"
	"sort"
)

// GenerateBarabasiAlbert creates a scale-free network using the Barabási-Albert model
// n: total number of nodes
// m: number of edges to attach from a new node to existing nodes
func GenerateBarabasiAlbert(n, m int, rng *rand.Rand) *Graph {
	if m < 1 {
		m = 1
	}
	if m > n-1 {
		m = n - 1
	}

	// Build adjacency lists first, then convert to CSR
	adjList := make([][]int, n)
	for i := range adjList {
		adjList[i] = make([]int, 0)
	}
	followers := make([]int, n)

	// Degree sum for preferential attachment
	degrees := make([]int, n)
	degreeSum := 0

	// Initialize with a small complete graph of m+1 nodes
	for i := 0; i <= m; i++ {
		for j := i + 1; j <= m; j++ {
			adjList[i] = append(adjList[i], j)
			adjList[j] = append(adjList[j], i)
			degrees[i]++
			degrees[j]++
			followers[i]++
			followers[j]++
			degreeSum += 2
		}
	}

	// Add remaining nodes with preferential attachment
	for newNode := m + 1; newNode < n; newNode++ {
		targets := selectTargets(degrees, degreeSum, m, newNode, rng)

		for _, target := range targets {
			adjList[newNode] = append(adjList[newNode], target)
			adjList[target] = append(adjList[target], newNode)
			degrees[newNode]++
			degrees[target]++
			followers[target]++ // newNode follows target
			degreeSum += 2
		}
	}

	// Convert adjacency list to CSR format
	return adjListToCSR(adjList, followers, n)
}

// selectTargets selects m distinct targets using preferential attachment
func selectTargets(degrees []int, degreeSum, m, exclude int, rng *rand.Rand) []int {
	selected := make(map[int]bool)
	targets := make([]int, 0, m)

	for len(targets) < m {
		// Preferential attachment: probability proportional to degree
		r := rng.Intn(degreeSum)
		cumulative := 0

		for i := 0; i < exclude; i++ {
			cumulative += degrees[i]
			if cumulative > r {
				if !selected[i] {
					selected[i] = true
					targets = append(targets, i)
				}
				break
			}
		}
	}

	return targets
}

// adjListToCSR converts adjacency list to CSR format
func adjListToCSR(adjList [][]int, followers []int, n int) *Graph {
	g := &Graph{
		NumNodes:  n,
		Offsets:   make([]int, n+1),
		Followers: followers,
	}

	// Calculate offsets
	totalEdges := 0
	for i := 0; i < n; i++ {
		g.Offsets[i] = totalEdges
		totalEdges += len(adjList[i])
	}
	g.Offsets[n] = totalEdges

	// Flatten edges
	g.Edges = make([]int, totalEdges)
	idx := 0
	for i := 0; i < n; i++ {
		// Sort neighbors for cache-friendly access
		sort.Ints(adjList[i])
		for _, neighbor := range adjList[i] {
			g.Edges[idx] = neighbor
			idx++
		}
	}

	return g
}

// FindInfluencers returns node indices sorted by follower count (descending)
func FindInfluencers(g *Graph, topN int) []int {
	type nodeFollowers struct {
		id        int
		followers int
	}

	nodes := make([]nodeFollowers, g.NumNodes)
	for i := 0; i < g.NumNodes; i++ {
		nodes[i] = nodeFollowers{id: i, followers: g.Followers[i]}
	}

	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].followers > nodes[j].followers
	})

	if topN > len(nodes) {
		topN = len(nodes)
	}

	result := make([]int, topN)
	for i := 0; i < topN; i++ {
		result[i] = nodes[i].id
	}

	return result
}
