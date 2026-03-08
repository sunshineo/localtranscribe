package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const huggingFaceBaseURL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main"

// Known model mappings: short name -> filename
var modelFiles = map[string]string{
	"ggml-tiny":             "ggml-tiny.bin",
	"ggml-tiny.en":          "ggml-tiny.en.bin",
	"ggml-base":             "ggml-base.bin",
	"ggml-base.en":          "ggml-base.en.bin",
	"ggml-small":            "ggml-small.bin",
	"ggml-small.en":         "ggml-small.en.bin",
	"ggml-medium":           "ggml-medium.bin",
	"ggml-medium.en":        "ggml-medium.en.bin",
	"ggml-large-v1":         "ggml-large-v1.bin",
	"ggml-large-v2":         "ggml-large-v2.bin",
	"ggml-large-v3":         "ggml-large-v3.bin",
	"ggml-large-v3-turbo":   "ggml-large-v3-turbo.bin",
}

func DownloadModel(destPath string) error {
	return downloadModelFile("ggml-large-v3-turbo")
}

func downloadModelFile(name string) error {
	// Resolve filename
	filename, ok := modelFiles[name]
	if !ok {
		// Assume it's already a filename
		if strings.HasSuffix(name, ".bin") {
			filename = name
		} else {
			filename = name + ".bin"
		}
	}

	url := huggingFaceBaseURL + "/" + filename

	// Destination directory
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to get home directory: %w", err)
	}
	destDir := filepath.Join(home, ".local", "share", "localtranscribe")
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", destDir, err)
	}

	destPath := filepath.Join(destDir, filename)

	// Check if already exists
	if info, err := os.Stat(destPath); err == nil {
		fmt.Fprintf(os.Stderr, "Model already exists at %s (%d MB)\n", destPath, info.Size()/1024/1024)
		return nil
	}

	fmt.Fprintf(os.Stderr, "Downloading %s...\n", url)
	fmt.Fprintf(os.Stderr, "Destination: %s\n", destPath)

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	// Write to temp file first, then rename
	tmpPath := destPath + ".tmp"
	out, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}

	written, err := io.Copy(out, resp.Body)
	out.Close()
	if err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("download interrupted: %w", err)
	}

	if err := os.Rename(tmpPath, destPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to finalize download: %w", err)
	}

	fmt.Fprintf(os.Stderr, "Downloaded %s (%d MB)\n", filename, written/1024/1024)
	return nil
}
