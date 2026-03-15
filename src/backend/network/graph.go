package network

// Graph represents a social network using CSR (Compressed Sparse Row) format
// for memory-efficient storage of large sparse graphs
type Graph struct {
	NumNodes  int
	Edges     []int // Flattened adjacency list
	Offsets   []int // Start index for each node's neighbors
	Followers []int // Number of followers per node
}

// NewGraph creates an empty graph with n nodes
func NewGraph(n int) *Graph {
	return &Graph{
		NumNodes:  n,
		Edges:     make([]int, 0),
		Offsets:   make([]int, n+1),
		Followers: make([]int, n),
	}
}

// Neighbors returns the neighbors of node i
func (g *Graph) Neighbors(i int) []int {
	if i < 0 || i >= g.NumNodes {
		return nil
	}
	start := g.Offsets[i]
	end := g.Offsets[i+1]
	return g.Edges[start:end]
}

// Degree returns the number of connections for node i
func (g *Graph) Degree(i int) int {
	if i < 0 || i >= g.NumNodes {
		return 0
	}
	return g.Offsets[i+1] - g.Offsets[i]
}

// IsInfluencer returns true if the node has significantly more followers
func (g *Graph) IsInfluencer(i int, threshold int) bool {
	return g.Followers[i] >= threshold
}

// TotalEdges returns the total number of edges
func (g *Graph) TotalEdges() int {
	return len(g.Edges)
}
