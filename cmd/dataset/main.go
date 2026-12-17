package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/hongyanca/Mahjong-AI/internal/dataset"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: mahjong-dataset <logs|data|parse> [flags]")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "logs":
		fs := flag.NewFlagSet("logs", flag.ExitOnError)
		logDir := fs.String("log-dir", "logs", "Output directory for Tenhou logs")
		workers := fs.Int("workers", 8, "Concurrent download workers")
		_ = fs.Parse(os.Args[2:])
		if err := dataset.DownloadLogs(*logDir, *workers); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "data":
		fs := flag.NewFlagSet("data", flag.ExitOnError)
		logDir := fs.String("log-dir", "logs", "Input directory containing Tenhou log txt files")
		dataDir := fs.String("data-dir", "data", "Output directory for XML replays")
		workers := fs.Int("workers", 8, "Concurrent download workers")
		_ = fs.Parse(os.Args[2:])
		if err := dataset.DownloadData(*logDir, *dataDir, *workers); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "parse":
		fs := flag.NewFlagSet("parse", flag.ExitOnError)
		file := fs.String("file", "", "Path to a Tenhou XML replay file")
		mode := fs.String("mode", "discard", "Parse mode: discard or riichi")
		target := fs.Int("target", 0, "Target player seat (0-3)")
		_ = fs.Parse(os.Args[2:])
		if *file == "" {
			fmt.Fprintln(os.Stderr, "Error: -file is required")
			os.Exit(1)
		}
		replay, err := dataset.ParseTenhouFile(*file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		var samples []dataset.Sample
		switch *mode {
		case "discard":
			samples = replay.ParseDiscardData(*target)
		case "riichi":
			samples = replay.ParseRiichiData(*target)
		default:
			fmt.Fprintf(os.Stderr, "Unknown mode: %s\n", *mode)
			os.Exit(1)
		}
		featLen := 0
		if len(samples) > 0 {
			featLen = len(samples[0].Feature)
		}
		fmt.Printf("Parsed %s (%s, seat %d): %d samples (feature len=%d)\n",
			*file, *mode, *target, len(samples), featLen)
	default:
		fmt.Fprintf(os.Stderr, "Unknown subcommand: %s\n", os.Args[1])
		os.Exit(1)
	}
}
