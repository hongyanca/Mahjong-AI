package ai

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

// Config controls how ONNX Runtime and the Suphx models are loaded.
type Config struct {
	ModelDir      string
	SharedLibPath string
	UseCUDA       bool
}

type modelMeta struct {
	File       string  `json:"file"`
	InChannels int64   `json:"in_channels"`
	NumLayers  int     `json:"num_layers"`
	Threshold  float64 `json:"threshold,omitempty"`
}

type onnxModel struct {
	session    *ort.DynamicAdvancedSession
	inChannels int64
	outSize    int64
	threshold  float64
	mu         sync.Mutex
}

// Agent runs neural network inference for AI players using ONNX Runtime.
// If ONNX Runtime or model files are unavailable, it gracefully falls back to random moves.
type Agent struct {
	discard *onnxModel
	riichi  *onnxModel
	chi     *onnxModel
	pon     *onnxModel
	kan     *onnxModel

	ortInitialized bool
}

var (
	ortEnvMu   sync.Mutex
	ortEnvInit bool
)

func detectSharedLib(override string) string {
	if override != "" {
		return override
	}
	if env := os.Getenv("ONNXRUNTIME_LIB"); env != "" {
		return env
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"lib/libonnxruntime.dylib",
			"/usr/local/lib/libonnxruntime.dylib",
			"/opt/homebrew/lib/libonnxruntime.dylib",
		}
	case "linux":
		candidates = []string{
			"lib/libonnxruntime.so",
			"/usr/local/lib/libonnxruntime.so",
			"/usr/lib/libonnxruntime.so",
			"/usr/lib/x86_64-linux-gnu/libonnxruntime.so",
		}
	case "windows":
		candidates = []string{
			"lib/onnxruntime.dll",
			"onnxruntime.dll",
		}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// NewAgent initializes ONNX Runtime and loads the exported Suphx ONNX models.
func NewAgent(cfg Config) *Agent {
	if cfg.ModelDir == "" {
		cfg.ModelDir = filepath.Join("model", "onnx")
	}
	a := &Agent{}

	metaPath := filepath.Join(cfg.ModelDir, "meta.json")
	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		log.Printf("[AI] %s not found (%v); falling back to random AI moves", metaPath, err)
		return a
	}

	var meta map[string]modelMeta
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		log.Printf("[AI] Failed to parse %s: %v; falling back to random AI moves", metaPath, err)
		return a
	}

	ortEnvMu.Lock()
	if !ortEnvInit {
		if libPath := detectSharedLib(cfg.SharedLibPath); libPath != "" {
			ort.SetSharedLibraryPath(libPath)
		}
		if err := ort.InitializeEnvironment(); err != nil {
			ortEnvMu.Unlock()
			log.Printf("[AI] ONNX Runtime init failed (%v); set -onnx-lib or ONNXRUNTIME_LIB. Falling back to random AI moves.", err)
			return a
		}
		ortEnvInit = true
	}
	ortEnvMu.Unlock()
	a.ortInitialized = true

	opts, err := ort.NewSessionOptions()
	if err != nil {
		log.Printf("[AI] Failed to create SessionOptions: %v", err)
		return a
	}
	defer opts.Destroy()

	if cfg.UseCUDA {
		cudaOpts, err := ort.NewCUDAProviderOptions()
		if err != nil {
			log.Printf("[AI] CUDA options unavailable (%v), using CPU", err)
		} else {
			if err := opts.AppendExecutionProviderCUDA(cudaOpts); err != nil {
				log.Printf("[AI] CUDA execution provider unavailable (%v), using CPU", err)
			} else {
				log.Printf("[AI] CUDA execution provider enabled")
			}
			cudaOpts.Destroy()
		}
	}

	load := func(name string, outSize int64) *onnxModel {
		m, ok := meta[name]
		if !ok {
			return nil
		}
		fullPath := filepath.Join(cfg.ModelDir, m.File)
		if _, err := os.Stat(fullPath); err != nil {
			return nil
		}
		sess, err := ort.NewDynamicAdvancedSession(fullPath, []string{"state"}, []string{"output"}, opts)
		if err != nil {
			log.Printf("[AI] Failed to load %s (%s): %v", name, fullPath, err)
			return nil
		}
		log.Printf("[AI] Loaded ONNX %s model (%s, in_channels=%d)", name, fullPath, m.InChannels)
		return &onnxModel{
			session:    sess,
			inChannels: m.InChannels,
			outSize:    outSize,
			threshold:  m.Threshold,
		}
	}

	a.discard = load("discard", 34)
	a.riichi = load("riichi", 1)
	a.chi = load("chi", 1)
	a.pon = load("pon", 1)
	a.kan = load("kan", 1)
	return a
}

// Close destroys all loaded ONNX Runtime sessions.
func (a *Agent) Close() {
	for _, m := range []*onnxModel{a.discard, a.riichi, a.chi, a.pon, a.kan} {
		if m != nil && m.session != nil {
			_ = m.session.Destroy()
		}
	}
}

func (m *onnxModel) run(input []float32) ([]float32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	inShape := ort.NewShape(1, m.inChannels, 34)
	inTensor, err := ort.NewTensor(inShape, input)
	if err != nil {
		return nil, fmt.Errorf("create input tensor: %w", err)
	}
	defer inTensor.Destroy()

	var outShape ort.Shape
	if m.outSize == 34 {
		outShape = ort.NewShape(1, 34)
	} else {
		outShape = ort.NewShape(1, 1)
	}
	outTensor, err := ort.NewEmptyTensor[float32](outShape)
	if err != nil {
		return nil, fmt.Errorf("create output tensor: %w", err)
	}
	defer outTensor.Destroy()

	if err := m.session.Run([]ort.Value{inTensor}, []ort.Value{outTensor}); err != nil {
		return nil, fmt.Errorf("run session: %w", err)
	}
	data := outTensor.GetData()
	cp := make([]float32, len(data))
	copy(cp, data)
	return cp, nil
}

func softmax34(logits []float32) [34]float64 {
	maxVal := float64(logits[0])
	for i := 1; i < 34; i++ {
		if v := float64(logits[i]); v > maxVal {
			maxVal = v
		}
	}
	var probs [34]float64
	sum := 0.0
	for i := 0; i < 34; i++ {
		e := math.Exp(float64(logits[i]) - maxVal)
		probs[i] = e
		sum += e
	}
	for i := 0; i < 34; i++ {
		probs[i] /= sum
	}
	return probs
}

func sigmoid(x float64) float64 {
	return 1.0 / (1.0 + math.Exp(-x))
}

// Discard selects a tile ID to discard from tiles given the 291x34 state feature.
func (a *Agent) Discard(state []float32, tiles []int) (int, float64) {
	if len(tiles) == 1 {
		return tiles[0], 1.0
	}
	if a.discard == nil {
		return tiles[rand.Intn(len(tiles))], 1.0 / float64(len(tiles))
	}
	logits, err := a.discard.run(state)
	if err != nil || len(logits) < 34 {
		return tiles[rand.Intn(len(tiles))], 1.0 / float64(len(tiles))
	}
	probs := softmax34(logits)

	bestType := tiles[0] / 4
	bestProb := probs[bestType]
	for _, id := range tiles[1:] {
		t := id / 4
		if probs[t] > bestProb {
			bestProb = probs[t]
			bestType = t
		}
	}
	// Prefer highest tile ID among matching type (avoids discarding aka fives 16/52/88 first).
	bestID := -1
	for _, id := range tiles {
		if id/4 == bestType && id > bestID {
			bestID = id
		}
	}
	return bestID, bestProb
}

// RiichiDecision returns a score >= 0.5 if the AI wants to declare riichi.
func (a *Agent) RiichiDecision(state []float32) float64 {
	if a.riichi == nil {
		return 1.0
	}
	out, err := a.riichi.run(state)
	if err != nil || len(out) == 0 {
		return 1.0
	}
	return sigmoid(float64(out[0])) / a.riichi.threshold / 2.0
}

func runFuroDecision(m *onnxModel, furoFeat, state []float32) float64 {
	if m == nil {
		return rand.Float64()
	}
	combined := make([]float32, len(furoFeat)+len(state))
	copy(combined, furoFeat)
	copy(combined[len(furoFeat):], state)
	out, err := m.run(combined)
	if err != nil || len(out) == 0 {
		return rand.Float64()
	}
	return sigmoid(float64(out[0])) / m.threshold / 2.0
}

// ChiDecision returns a score >= 0.5 if the AI wants to chi.
func (a *Agent) ChiDecision(furoFeat, state []float32) float64 {
	return runFuroDecision(a.chi, furoFeat, state)
}

// PonDecision returns a score >= 0.5 if the AI wants to pon.
func (a *Agent) PonDecision(furoFeat, state []float32) float64 {
	return runFuroDecision(a.pon, furoFeat, state)
}

// KanDecision returns a score >= 0.5 if the AI wants to kan.
func (a *Agent) KanDecision(furoFeat, state []float32) float64 {
	return runFuroDecision(a.kan, furoFeat, state)
}
