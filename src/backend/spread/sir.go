package spread

import (
	"math/rand"
	"sync"

	"sns-viral-spread/network"
)

// State represents a user's information state
type State int

const (
	Susceptible State = iota // S: Not yet exposed
	InfectedFake             // I_fake: Spreading fake news
	InfectedFact             // I_fact: Spreading correction
	RecoveredFake            // R_fake: Stopped spreading, believes fake
	RecoveredFact            // R_fact: Stopped spreading, accepts correction
	Immune                   // R_immune: Immunized by early correction exposure
)

// Params holds simulation parameters
type Params struct {
	BetaFake       float64 // Fake news spread rate (higher = more viral)
	BetaFact       float64 // Correction spread rate (lower)
	Gamma          float64 // Recovery rate (stop spreading)
	Delta          float64 // Conversion rate (fake -> fact)
	ImmuneChance   float64 // Chance to become immune when exposed to fact first
	InfluencerMult float64 // Multiplier for influencer spread
}

// DefaultParams returns default simulation parameters
func DefaultParams() Params {
	return Params{
		BetaFake:       0.12,  // Fake news spreads fast
		BetaFact:       0.10,  // Corrections spread slightly slower
		Gamma:          0.02,  // 2% chance to stop spreading per step (slower decay)
		Delta:          0.08,  // 8% chance to convert from fake to fact
		ImmuneChance:   0.5,   // 50% chance to become immune if exposed to fact first
		InfluencerMult: 2.5,   // Influencers are 2.5x more effective
	}
}

// Stats holds statistics for current simulation state
type Stats struct {
	Time          int
	Susceptible   int
	InfectedFake  int
	InfectedFact  int
	RecoveredFake int
	RecoveredFact int
	Immune        int
}

// Simulation manages the spread simulation
type Simulation struct {
	Graph         *network.Graph
	States        []State
	Params        Params
	CurrentTime   int
	History       []Stats
	rng           *rand.Rand
	influencerMin int // Minimum followers to be considered influencer
}

// NewSimulation creates a new spread simulation
func NewSimulation(g *network.Graph, params Params, rng *rand.Rand) *Simulation {
	n := g.NumNodes
	states := make([]State, n)
	for i := range states {
		states[i] = Susceptible
	}

	// Calculate influencer threshold (top 1%)
	influencerMin := 100
	for i := 0; i < n; i++ {
		if g.Followers[i] > influencerMin {
			influencerMin = g.Followers[i]
		}
	}
	influencerMin = influencerMin / 10 // Top 10% of max followers

	return &Simulation{
		Graph:         g,
		States:        states,
		Params:        params,
		CurrentTime:   0,
		History:       make([]Stats, 0),
		rng:           rng,
		influencerMin: influencerMin,
	}
}

// InjectFake starts fake news from a specific node
func (s *Simulation) InjectFake(nodeIdx int) {
	if nodeIdx >= 0 && nodeIdx < len(s.States) {
		s.States[nodeIdx] = InfectedFake
	}
}

// InjectFact starts correction from a specific node
func (s *Simulation) InjectFact(nodeIdx int) {
	if nodeIdx >= 0 && nodeIdx < len(s.States) {
		if s.States[nodeIdx] == InfectedFake {
			// Convert fake spreader to fact spreader
			s.States[nodeIdx] = InfectedFact
		} else if s.States[nodeIdx] == Susceptible {
			s.States[nodeIdx] = InfectedFact
		}
	}
}

// Step advances the simulation by one time step
func (s *Simulation) Step() Stats {
	n := len(s.States)
	newStates := make([]State, n)
	copy(newStates, s.States)

	// Process in parallel for large networks
	numWorkers := 8
	chunkSize := (n + numWorkers - 1) / numWorkers

	var wg sync.WaitGroup
	var mu sync.Mutex
	localRngs := make([]*rand.Rand, numWorkers)
	for i := range localRngs {
		localRngs[i] = rand.New(rand.NewSource(s.rng.Int63()))
	}

	for w := 0; w < numWorkers; w++ {
		start := w * chunkSize
		end := start + chunkSize
		if end > n {
			end = n
		}

		wg.Add(1)
		go func(start, end, workerID int) {
			defer wg.Done()
			localRng := localRngs[workerID]
			localChanges := make(map[int]State)

			for i := start; i < end; i++ {
				newState := s.processNode(i, localRng)
				if newState != s.States[i] {
					localChanges[i] = newState
				}
			}

			mu.Lock()
			for idx, state := range localChanges {
				newStates[idx] = state
			}
			mu.Unlock()
		}(start, end, w)
	}
	wg.Wait()

	s.States = newStates
	s.CurrentTime++

	stats := s.GetStats()
	s.History = append(s.History, stats)
	return stats
}

// processNode determines the new state for a single node
func (s *Simulation) processNode(i int, rng *rand.Rand) State {
	currentState := s.States[i]
	neighbors := s.Graph.Neighbors(i)

	switch currentState {
	case Susceptible:
		// Count infected neighbors and their influence
		fakeExposure := 0.0
		factExposure := 0.0

		for _, neighbor := range neighbors {
			mult := 1.0
			if s.Graph.IsInfluencer(neighbor, s.influencerMin) {
				mult = s.Params.InfluencerMult
			}

			switch s.States[neighbor] {
			case InfectedFake:
				fakeExposure += mult
			case InfectedFact:
				factExposure += mult
			}
		}

		// Check for infection
		if factExposure > 0 && rng.Float64() < s.Params.BetaFact*factExposure {
			// Exposed to fact first - chance to become immune
			if rng.Float64() < s.Params.ImmuneChance {
				return Immune
			}
			return InfectedFact
		}
		if fakeExposure > 0 && rng.Float64() < s.Params.BetaFake*fakeExposure {
			return InfectedFake
		}

	case InfectedFake:
		// Check for conversion by fact
		factExposure := 0.0
		for _, neighbor := range neighbors {
			if s.States[neighbor] == InfectedFact {
				mult := 1.0
				if s.Graph.IsInfluencer(neighbor, s.influencerMin) {
					mult = s.Params.InfluencerMult
				}
				factExposure += mult
			}
		}

		if factExposure > 0 && rng.Float64() < s.Params.Delta*factExposure {
			return InfectedFact
		}

		// Check for recovery
		if rng.Float64() < s.Params.Gamma {
			return RecoveredFake
		}

	case InfectedFact:
		// Check for recovery
		if rng.Float64() < s.Params.Gamma {
			return RecoveredFact
		}
	}

	return currentState
}

// GetStats returns current statistics
func (s *Simulation) GetStats() Stats {
	stats := Stats{Time: s.CurrentTime}

	for _, state := range s.States {
		switch state {
		case Susceptible:
			stats.Susceptible++
		case InfectedFake:
			stats.InfectedFake++
		case InfectedFact:
			stats.InfectedFact++
		case RecoveredFake:
			stats.RecoveredFake++
		case RecoveredFact:
			stats.RecoveredFact++
		case Immune:
			stats.Immune++
		}
	}

	return stats
}

// IsFinished returns true if no more spreading is happening
func (s *Simulation) IsFinished() bool {
	stats := s.GetStats()
	return stats.InfectedFake == 0 && stats.InfectedFact == 0
}

// GetStateColors returns color mapping for visualization
func GetStateColors() map[State][3]uint8 {
	return map[State][3]uint8{
		Susceptible:   {0x88, 0x88, 0x88}, // Gray
		InfectedFake:  {0xFF, 0x44, 0x44}, // Bright red
		InfectedFact:  {0x44, 0x88, 0xFF}, // Bright blue
		RecoveredFake: {0x88, 0x22, 0x22}, // Dark red
		RecoveredFact: {0x22, 0x44, 0x88}, // Dark blue
		Immune:        {0x44, 0xAA, 0x44}, // Green
	}
}
