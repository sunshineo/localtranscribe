package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
)

// AudioToFloat32 converts any audio file to 16kHz mono float32 samples via ffmpeg.
func AudioToFloat32(inputPath string) ([]float32, error) {
	if _, err := os.Stat(inputPath); err != nil {
		return nil, fmt.Errorf("audio file not found: %s", inputPath)
	}

	tmpFile := filepath.Join(os.TempDir(), "localtranscribe_pcm.raw")
	defer os.Remove(tmpFile)

	cmd := exec.Command("ffmpeg",
		"-y", "-i", inputPath,
		"-ar", "16000", "-ac", "1", "-f", "s16le",
		tmpFile,
	)
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg conversion failed: %w", err)
	}

	data, err := os.ReadFile(tmpFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read converted audio: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("converted audio is empty")
	}

	numSamples := len(data) / 2
	samples := make([]float32, numSamples)
	for i := 0; i < numSamples; i++ {
		sample := int16(binary.LittleEndian.Uint16(data[i*2 : i*2+2]))
		samples[i] = float32(sample) / float32(math.MaxInt16)
	}

	return samples, nil
}
