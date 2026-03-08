package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func daemonReady(socketPath string) bool {
	conn, err := net.DialTimeout("unix", socketPath, 2*time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	fmt.Fprintf(conn, "__PING__\n")
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	return strings.TrimSpace(line) == "PONG"
}

func pidAlive() bool {
	data, err := os.ReadFile(defaultPIDFile)
	if err != nil {
		return false
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	if pid == 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func startDaemon(modelPath, socketPath, language string, idleTimeout time.Duration) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot find executable: %w", err)
	}

	args := []string{"--daemon"}
	if modelPath != "" {
		args = append(args, "--model", modelPath)
	}
	if socketPath != "" && socketPath != defaultSocket {
		args = append(args, "--socket", socketPath)
	}
	if language != "" {
		args = append(args, "--language", language)
	}
	if idleTimeout != defaultIdleTimeout {
		args = append(args, "--idle-timeout", idleTimeout.String())
	}

	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start daemon: %w", err)
	}

	// Wait for ready (up to 30s for model loading)
	for i := 0; i < 300; i++ {
		time.Sleep(100 * time.Millisecond)
		if daemonReady(socketPath) {
			return nil
		}
	}
	return fmt.Errorf("daemon did not start within 30s")
}

func TranscribeFile(audioFile, modelPath, socketPath, language string, idleTimeout time.Duration) (string, error) {
	if socketPath == "" {
		socketPath = defaultSocket
	}

	absPath, err := filepath.Abs(audioFile)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path: %w", err)
	}
	if _, err := os.Stat(absPath); err != nil {
		return "", fmt.Errorf("file not found: %s", absPath)
	}

	// Ensure daemon is running
	if !daemonReady(socketPath) {
		if pidAlive() {
			// Model might still be loading
			fmt.Fprintf(os.Stderr, "Waiting for daemon...\n")
			for i := 0; i < 300; i++ {
				time.Sleep(100 * time.Millisecond)
				if daemonReady(socketPath) {
					break
				}
			}
			if !daemonReady(socketPath) {
				return "", fmt.Errorf("daemon not responding")
			}
		} else {
			os.Remove(socketPath)
			os.Remove(defaultPIDFile)
			fmt.Fprintf(os.Stderr, "Starting daemon...\n")
			if err := startDaemon(modelPath, socketPath, language, idleTimeout); err != nil {
				return "", err
			}
			fmt.Fprintf(os.Stderr, "Daemon ready.\n")
		}
	}

	// Connect and transcribe
	conn, err := net.DialTimeout("unix", socketPath, 5*time.Second)
	if err != nil {
		return "", fmt.Errorf("cannot connect: %w", err)
	}
	defer conn.Close()

	// Set read deadline for the transcription (up to 120s for long audio)
	conn.SetDeadline(time.Now().Add(120 * time.Second))

	fmt.Fprintf(conn, "%s\n", absPath)

	reader := bufio.NewReader(conn)
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read error: %w", err)
	}
	statusLine = strings.TrimSpace(statusLine)

	if strings.HasPrefix(statusLine, "ERR ") {
		return "", fmt.Errorf("%s", strings.TrimPrefix(statusLine, "ERR "))
	}
	if statusLine != "OK" {
		return "", fmt.Errorf("unexpected: %s", statusLine)
	}

	textLine, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read transcript error: %w", err)
	}

	return strings.TrimSpace(textLine), nil
}

func GetDaemonStatus(socketPath string) (string, error) {
	if socketPath == "" {
		socketPath = defaultSocket
	}
	if !daemonReady(socketPath) {
		if pidAlive() {
			return "starting (model loading)", nil
		}
		return "stopped", nil
	}

	conn, err := net.DialTimeout("unix", socketPath, 2*time.Second)
	if err != nil {
		return "stopped", nil
	}
	defer conn.Close()

	fmt.Fprintf(conn, "__STATUS__\n")
	reader := bufio.NewReader(conn)
	reader.ReadString('\n') // OK line
	body, _ := reader.ReadString('\n')
	return strings.TrimSpace(body), nil
}

func StopDaemon() error {
	data, err := os.ReadFile(defaultPIDFile)
	if err != nil {
		return fmt.Errorf("no daemon running")
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	if pid == 0 {
		return fmt.Errorf("invalid PID file")
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("process %d not found", pid)
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		os.Remove(defaultPIDFile)
		os.Remove(defaultSocket)
		return nil
	}
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if proc.Signal(syscall.Signal(0)) != nil {
			return nil
		}
	}
	return fmt.Errorf("daemon did not stop within 5s")
}
