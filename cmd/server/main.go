package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/hongyanca/Mahjong-AI/internal/server"
)

func main() {
	var cfg server.Config
	flag.StringVar(&cfg.Host, "host", "0.0.0.0", "Listen host")
	flag.IntVar(&cfg.TCPPort, "port", 9999, "Raw TCP port for CLI client")
	flag.IntVar(&cfg.WSPort, "ws-port", 8888, "WebSocket port for web client (0 to disable)")
	flag.IntVar(&cfg.HTTPPort, "http-port", 8080, "HTTP static port for web client (0 to disable)")
	flag.StringVar(&cfg.WebDir, "web-dir", "online_game/web_client", "Static web client directory")
	flag.IntVar(&cfg.AICount, "ai", 3, "Number of AI players (0-4)")
	flag.IntVar(&cfg.MinScore, "min-score", 0, "Minimum score before bankruptcy ends the match")
	flag.BoolVar(&cfg.Fast, "fast", false, "Skip AI thinking delays")
	flag.BoolVar(&cfg.AllowObserve, "ob", false, "Allow spectator mode")
	flag.BoolVar(&cfg.Debug, "debug", false, "Enable debug logging")
	flag.StringVar(&cfg.AIConfig.ModelDir, "model-dir", "model/onnx", "Directory containing exported ONNX models and meta.json")
	flag.StringVar(&cfg.AIConfig.SharedLibPath, "onnx-lib", "", "Path to libonnxruntime shared library (or set ONNXRUNTIME_LIB)")
	flag.BoolVar(&cfg.AIConfig.UseCUDA, "cuda", false, "Enable NVIDIA CUDA execution provider for ONNX Runtime")
	flag.Parse()

	srv := server.New(cfg)
	defer srv.Close()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("Server shutdown")
		srv.Close()
		os.Exit(0)
	}()

	if err := srv.Run(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
