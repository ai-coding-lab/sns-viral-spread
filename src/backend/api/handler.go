package api

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"sns-viral-spread/layout"
	"sns-viral-spread/network"
	"sns-viral-spread/render"
	"sns-viral-spread/spread"
	"sns-viral-spread/video"
)

// Server handles HTTP and WebSocket connections
type Server struct {
	OutputDir string
	upgrader  websocket.Upgrader
	jobs      map[string]*SimulationJob
	jobsMu    sync.RWMutex
}

// SimulationJob represents a running simulation
type SimulationJob struct {
	ID           string            `json:"id"`
	Status       string            `json:"status"` // "preparing", "running", "encoding", "completed", "error"
	Progress     float64           `json:"progress"`
	CurrentStep  int               `json:"currentStep"`
	TotalSteps   int               `json:"totalSteps"`
	VideoURL     string            `json:"videoUrl,omitempty"`
	Error        string            `json:"error,omitempty"`
	Stats        *spread.Stats     `json:"stats,omitempty"`
	Config       *SimulationConfig `json:"config,omitempty"`
	startTime    time.Time
	cancelChan   chan struct{}
}

// SimulationConfig holds simulation configuration
type SimulationConfig struct {
	NetworkSize  int     `json:"networkSize"`
	FakeSource   string  `json:"fakeSource"`   // "influencer" or "random"
	FactDelay    int     `json:"factDelay"`    // Steps before fact injection
	FactSource   string  `json:"factSource"`   // "influencer" or "random"
	BetaFake     float64 `json:"betaFake"`     // Fake spread rate
	BetaFact     float64 `json:"betaFact"`     // Fact spread rate
	Duration     int     `json:"duration"`     // Total simulation steps
	FPS          int     `json:"fps"`          // Video FPS
}

// DefaultSimulationConfig returns default configuration
func DefaultSimulationConfig() SimulationConfig {
	return SimulationConfig{
		NetworkSize: 100000,
		FakeSource:  "influencer",
		FactDelay:   30,
		FactSource:  "influencer",
		BetaFake:    0.12,
		BetaFact:    0.10,
		Duration:    300,
		FPS:         30,
	}
}

// NewServer creates a new API server
func NewServer(outputDir string) *Server {
	return &Server{
		OutputDir: outputDir,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
		jobs: make(map[string]*SimulationJob),
	}
}

// RegisterRoutes registers HTTP routes
func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/simulate", s.handleSimulate)
	mux.HandleFunc("/api/status/", s.handleStatus)
	mux.HandleFunc("/ws", s.handleWebSocket)
	mux.HandleFunc("/api/health", s.handleHealth)
}

// handleHealth returns server health status
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// handleSimulate starts a new simulation
func (s *Server) handleSimulate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var config SimulationConfig
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		// Use defaults
		config = DefaultSimulationConfig()
	}

	// Apply defaults for missing values
	defaults := DefaultSimulationConfig()
	if config.NetworkSize == 0 {
		config.NetworkSize = defaults.NetworkSize
	}
	if config.FakeSource == "" {
		config.FakeSource = defaults.FakeSource
	}
	if config.FactDelay == 0 {
		config.FactDelay = defaults.FactDelay
	}
	if config.FactSource == "" {
		config.FactSource = defaults.FactSource
	}
	if config.BetaFake == 0 {
		config.BetaFake = defaults.BetaFake
	}
	if config.BetaFact == 0 {
		config.BetaFact = defaults.BetaFact
	}
	if config.Duration == 0 {
		config.Duration = defaults.Duration
	}
	if config.FPS == 0 {
		config.FPS = defaults.FPS
	}

	// Validate config bounds
	if config.NetworkSize < 1000 {
		config.NetworkSize = 1000
	}
	if config.NetworkSize > 500000 {
		config.NetworkSize = 500000
	}
	if config.Duration < 100 {
		config.Duration = 100
	}
	if config.Duration > 1000 {
		config.Duration = 1000
	}
	if config.FPS < 15 {
		config.FPS = 15
	}
	if config.FPS > 60 {
		config.FPS = 60
	}

	// Create job
	jobID := fmt.Sprintf("sim_%d", time.Now().UnixNano())
	job := &SimulationJob{
		ID:         jobID,
		Status:     "preparing",
		Progress:   0,
		TotalSteps: config.Duration,
		Config:     &config,
		startTime:  time.Now(),
		cancelChan: make(chan struct{}),
	}

	s.jobsMu.Lock()
	s.jobs[jobID] = job
	s.jobsMu.Unlock()

	// Start simulation in background
	go s.runSimulation(job)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"jobId": jobID})
}

// handleStatus returns job status
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	jobID := r.URL.Path[len("/api/status/"):]

	s.jobsMu.RLock()
	job, exists := s.jobs[jobID]
	s.jobsMu.RUnlock()

	if !exists {
		http.Error(w, "Job not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(job)
}

// handleWebSocket handles WebSocket connections for real-time updates
func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	// Read job ID from first message
	_, msg, err := conn.ReadMessage()
	if err != nil {
		return
	}

	var subscribe struct {
		Type  string `json:"type"`
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal(msg, &subscribe); err != nil {
		return
	}

	if subscribe.Type != "subscribe" {
		return
	}

	// Send updates until job completes
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.jobsMu.RLock()
			job, exists := s.jobs[subscribe.JobID]
			s.jobsMu.RUnlock()

			if !exists {
				return
			}

			data, _ := json.Marshal(job)
			if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}

			if job.Status == "completed" || job.Status == "error" {
				return
			}
		}
	}
}

// runSimulation executes the full simulation pipeline
func (s *Server) runSimulation(job *SimulationJob) {
	defer func() {
		if r := recover(); r != nil {
			job.Status = "error"
			job.Error = fmt.Sprintf("Panic: %v", r)
		}
	}()

	config := job.Config
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// Phase 1: Generate network
	log.Printf("[%s] Generating network with %d nodes...", job.ID, config.NetworkSize)
	job.Status = "preparing"
	job.Progress = 0.05

	graph := network.GenerateBarabasiAlbert(config.NetworkSize, 3, rng)
	log.Printf("[%s] Network generated: %d nodes, %d edges", job.ID, graph.NumNodes, graph.TotalEdges())

	// Phase 2: Compute layout
	job.Progress = 0.1
	renderCfg := render.DefaultConfig()
	networkHeight := float64(renderCfg.Height) * renderCfg.NetworkArea

	log.Printf("[%s] Computing layout...", job.ID)
	nodeLayout := layout.ComputeLayout(graph, float64(renderCfg.Width), networkHeight, rng)
	log.Printf("[%s] Layout computed", job.ID)

	// Phase 3: Initialize simulation
	job.Progress = 0.15
	params := spread.DefaultParams()
	params.BetaFake = config.BetaFake
	params.BetaFact = config.BetaFact

	sim := spread.NewSimulation(graph, params, rng)

	// Inject fake news
	influencers := network.FindInfluencers(graph, 100)
	if config.FakeSource == "influencer" && len(influencers) > 0 {
		sim.InjectFake(influencers[0])
		log.Printf("[%s] Fake news injected at influencer node %d (followers: %d)",
			job.ID, influencers[0], graph.Followers[influencers[0]])
	} else {
		randomNode := rng.Intn(config.NetworkSize)
		sim.InjectFake(randomNode)
		log.Printf("[%s] Fake news injected at random node %d", job.ID, randomNode)
	}

	// Phase 4: Setup video encoder
	job.Status = "running"
	encoder, err := video.NewEncoder(s.OutputDir, renderCfg.Width, renderCfg.Height, config.FPS)
	if err != nil {
		job.Status = "error"
		job.Error = fmt.Sprintf("Encoder error: %v", err)
		return
	}

	if err := encoder.Start(); err != nil {
		job.Status = "error"
		job.Error = fmt.Sprintf("Encoder start error: %v", err)
		return
	}

	renderer := render.NewRenderer(renderCfg, graph, nodeLayout)

	// Phase 5: Run simulation and render frames
	factInjected := false
	for step := 0; step < config.Duration; step++ {
		select {
		case <-job.cancelChan:
			job.Status = "error"
			job.Error = "Cancelled"
			return
		default:
		}

		// Inject fact at specified delay
		if !factInjected && step >= config.FactDelay {
			if config.FactSource == "influencer" && len(influencers) > 1 {
				sim.InjectFact(influencers[1])
				log.Printf("[%s] Fact injected at influencer node %d at step %d",
					job.ID, influencers[1], step)
			} else {
				randomNode := rng.Intn(config.NetworkSize)
				sim.InjectFact(randomNode)
				log.Printf("[%s] Fact injected at random node %d at step %d",
					job.ID, randomNode, step)
			}
			factInjected = true
		}

		// Step simulation
		stats := sim.Step()
		job.CurrentStep = step
		job.Stats = &stats
		job.Progress = 0.15 + 0.7*float64(step)/float64(config.Duration)

		// Render frame
		frame := renderer.RenderFrame(sim, stats, sim.History)
		encoder.AddFrame(frame)

		// Check if simulation finished early
		if sim.IsFinished() && step > config.FactDelay+50 {
			log.Printf("[%s] Simulation finished early at step %d", job.ID, step)
			break
		}
	}

	// Phase 6: Encode video
	log.Printf("[%s] Encoding video...", job.ID)
	job.Status = "encoding"
	job.Progress = 0.9

	videoFile := fmt.Sprintf("%s.mp4", job.ID)
	if err := encoder.Finish(videoFile); err != nil {
		job.Status = "error"
		job.Error = fmt.Sprintf("Encoding error: %v", err)
		return
	}

	// Complete
	job.Status = "completed"
	job.Progress = 1.0
	job.VideoURL = "/videos/" + videoFile

	log.Printf("[%s] Simulation completed. Video: %s", job.ID, job.VideoURL)
}
