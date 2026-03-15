package video

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// Encoder handles video encoding using FFmpeg
type Encoder struct {
	OutputDir   string
	FrameDir    string
	Width       int
	Height      int
	FPS         int
	frameCount  int
	mu          sync.Mutex
	frameChan   chan frameJob
	done        chan struct{}
	wg          sync.WaitGroup
	frameWriter io.WriteCloser
	ffmpegCmd   *exec.Cmd
}

type frameJob struct {
	frame *image.RGBA
	index int
}

// NewEncoder creates a new video encoder
func NewEncoder(outputDir string, width, height, fps int) (*Encoder, error) {
	frameDir := filepath.Join(outputDir, "frames")
	if err := os.MkdirAll(frameDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create frame directory: %w", err)
	}

	return &Encoder{
		OutputDir:  outputDir,
		FrameDir:   frameDir,
		Width:      width,
		Height:     height,
		FPS:        fps,
		frameChan:  make(chan frameJob, 30),
		done:       make(chan struct{}),
		frameCount: 0,
	}, nil
}

// Start begins the encoding process
func (e *Encoder) Start() error {
	// Start frame writer goroutine
	e.wg.Add(1)
	go e.frameWriterLoop()

	return nil
}

// frameWriterLoop writes frames to disk
func (e *Encoder) frameWriterLoop() {
	defer e.wg.Done()

	for {
		select {
		case job := <-e.frameChan:
			filename := filepath.Join(e.FrameDir, fmt.Sprintf("frame_%05d.png", job.index))
			f, err := os.Create(filename)
			if err != nil {
				continue
			}
			png.Encode(f, job.frame)
			f.Close()
		case <-e.done:
			// Drain remaining frames
			for {
				select {
				case job := <-e.frameChan:
					filename := filepath.Join(e.FrameDir, fmt.Sprintf("frame_%05d.png", job.index))
					f, err := os.Create(filename)
					if err != nil {
						continue
					}
					png.Encode(f, job.frame)
					f.Close()
				default:
					return
				}
			}
		}
	}
}

// AddFrame adds a frame to the video
func (e *Encoder) AddFrame(frame *image.RGBA) {
	e.mu.Lock()
	index := e.frameCount
	e.frameCount++
	e.mu.Unlock()

	e.frameChan <- frameJob{frame: frame, index: index}
}

// Finish completes encoding and produces the final video
func (e *Encoder) Finish(outputFile string) error {
	close(e.done)
	e.wg.Wait()

	// Run FFmpeg to create video from frames
	outputPath := filepath.Join(e.OutputDir, outputFile)
	inputPattern := filepath.Join(e.FrameDir, "frame_%05d.png")

	cmd := exec.Command("ffmpeg",
		"-y",
		"-framerate", fmt.Sprintf("%d", e.FPS),
		"-i", inputPattern,
		"-c:v", "libx264",
		"-preset", "fast",
		"-crf", "23",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		outputPath,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg error: %w, output: %s", err, string(output))
	}

	// Clean up frame files
	os.RemoveAll(e.FrameDir)

	return nil
}

// GetFrameCount returns the current frame count
func (e *Encoder) GetFrameCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.frameCount
}

// StreamingEncoder encodes frames directly to FFmpeg via pipe
type StreamingEncoder struct {
	OutputPath string
	Width      int
	Height     int
	FPS        int
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	mu         sync.Mutex
	frameCount int
}

// NewStreamingEncoder creates an encoder that pipes directly to FFmpeg
func NewStreamingEncoder(outputPath string, width, height, fps int) (*StreamingEncoder, error) {
	return &StreamingEncoder{
		OutputPath: outputPath,
		Width:      width,
		Height:     height,
		FPS:        fps,
	}, nil
}

// Start begins the FFmpeg process
func (e *StreamingEncoder) Start() error {
	e.cmd = exec.Command("ffmpeg",
		"-y",
		"-f", "rawvideo",
		"-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", e.Width, e.Height),
		"-r", fmt.Sprintf("%d", e.FPS),
		"-i", "pipe:0",
		"-c:v", "libx264",
		"-preset", "fast",
		"-crf", "23",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		e.OutputPath,
	)

	var err error
	e.stdin, err = e.cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	if err := e.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start ffmpeg: %w", err)
	}

	return nil
}

// AddFrame writes a frame directly to FFmpeg
func (e *StreamingEncoder) AddFrame(frame *image.RGBA) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Write raw RGBA pixels
	bounds := frame.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		start := (y - bounds.Min.Y) * frame.Stride
		end := start + bounds.Dx()*4
		if _, err := e.stdin.Write(frame.Pix[start:end]); err != nil {
			return err
		}
	}

	e.frameCount++
	return nil
}

// Finish closes the encoder and waits for FFmpeg to complete
func (e *StreamingEncoder) Finish() error {
	if e.stdin != nil {
		e.stdin.Close()
	}
	if e.cmd != nil {
		return e.cmd.Wait()
	}
	return nil
}

// GetFrameCount returns the number of frames written
func (e *StreamingEncoder) GetFrameCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.frameCount
}
