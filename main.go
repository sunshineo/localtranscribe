package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func defaultModelPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "localtranscribe", "ggml-large-v3-turbo.bin")
}

func main() {
	daemon := flag.Bool("daemon", false, "Run as daemon (foreground)")
	stop := flag.Bool("stop", false, "Stop running daemon")
	status := flag.Bool("status", false, "Show daemon status")
	download := flag.Bool("download-model", false, "Download whisper model")
	model := flag.String("model", "", "Model file path")
	socket := flag.String("socket", "", "Unix socket path")
	language := flag.String("language", "", "Force language (default: auto)")
	idle := flag.Duration("idle-timeout", defaultIdleTimeout, "Daemon idle timeout")
	flag.Parse()

	modelPath := *model
	if modelPath == "" {
		modelPath = defaultModelPath()
	}

	socketPath := *socket
	if socketPath == "" {
		socketPath = defaultSocket
	}

	if *download {
		if err := DownloadModel(modelPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *stop {
		if err := StopDaemon(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Daemon stopped.")
		return
	}

	if *status {
		s, err := GetDaemonStatus(socketPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(s)
		return
	}

	if *daemon {
		if err := RunDaemon(modelPath, socketPath, *language, *idle); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Client mode: transcribe a file
	args := flag.Args()
	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "Usage: localtranscribe <audio_file>\n")
		fmt.Fprintf(os.Stderr, "       localtranscribe --daemon\n")
		fmt.Fprintf(os.Stderr, "       localtranscribe --stop\n")
		fmt.Fprintf(os.Stderr, "       localtranscribe --status\n")
		fmt.Fprintf(os.Stderr, "       localtranscribe --download-model\n")
		os.Exit(1)
	}

	text, err := TranscribeFile(args[0], modelPath, socketPath, *language, *idle)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(text)
}
