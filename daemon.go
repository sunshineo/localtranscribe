package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	defaultSocket      = "/tmp/localtranscribe.sock"
	defaultPIDFile     = "/tmp/localtranscribe.pid"
	defaultIdleTimeout = 2 * time.Hour
)

type Daemon struct {
	model       *WhisperModel
	socketPath  string
	pidFile     string
	idleTimeout time.Duration
	language    string
	listener    net.Listener
	mu          sync.Mutex
	lastRequest time.Time
	startTime   time.Time
}

func RunDaemon(modelPath, socketPath, language string, idleTimeout time.Duration) error {
	if socketPath == "" {
		socketPath = defaultSocket
	}

	// Clean stale socket
	os.Remove(socketPath)

	log.Printf("Loading model: %s", modelPath)
	model, err := LoadModel(modelPath)
	if err != nil {
		return fmt.Errorf("failed to load model: %w", err)
	}
	log.Printf("Model loaded successfully")

	d := &Daemon{
		model:       model,
		socketPath:  socketPath,
		pidFile:     defaultPIDFile,
		idleTimeout: idleTimeout,
		language:    language,
		lastRequest: time.Now(),
		startTime:   time.Now(),
	}

	os.WriteFile(d.pidFile, []byte(strconv.Itoa(os.Getpid())), 0644)

	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		model.Close()
		os.Remove(d.pidFile)
		return fmt.Errorf("failed to listen on %s: %w", socketPath, err)
	}
	d.listener = listener

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigCh
		log.Println("Shutting down...")
		d.shutdown()
	}()

	go d.idleWatcher()

	log.Printf("Listening on %s (PID %d)", socketPath, os.Getpid())

	for {
		conn, err := listener.Accept()
		if err != nil {
			if strings.Contains(err.Error(), "use of closed") {
				break
			}
			log.Printf("Accept error: %v", err)
			continue
		}
		go d.handleConnection(conn)
	}
	return nil
}

func (d *Daemon) handleConnection(conn net.Conn) {
	defer conn.Close()

	d.mu.Lock()
	d.lastRequest = time.Now()
	d.mu.Unlock()

	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil {
		fmt.Fprintf(conn, "ERR read failed: %v\n", err)
		return
	}
	line = strings.TrimSpace(line)

	if line == "__STATUS__" {
		d.mu.Lock()
		uptime := time.Since(d.startTime).Round(time.Second)
		lastReq := time.Since(d.lastRequest).Round(time.Second)
		d.mu.Unlock()
		fmt.Fprintf(conn, "OK\nrunning uptime=%s last_request=%s ago\n", uptime, lastReq)
		return
	}

	if line == "__PING__" {
		fmt.Fprintf(conn, "PONG\n")
		return
	}

	// line is audio file path
	log.Printf("Transcribing: %s", line)

	samples, err := AudioToFloat32(line)
	if err != nil {
		log.Printf("Error: %v", err)
		fmt.Fprintf(conn, "ERR %v\n", err)
		return
	}

	d.mu.Lock()
	text, err := d.model.Transcribe(samples, d.language)
	d.mu.Unlock()

	if err != nil {
		log.Printf("Error: %v", err)
		fmt.Fprintf(conn, "ERR %v\n", err)
		return
	}

	log.Printf("Done: %d samples -> %d chars", len(samples), len(text))
	fmt.Fprintf(conn, "OK\n%s\n", text)
}

func (d *Daemon) idleWatcher() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		d.mu.Lock()
		idle := time.Since(d.lastRequest)
		d.mu.Unlock()
		if idle > d.idleTimeout {
			log.Printf("Idle timeout (%s), shutting down", d.idleTimeout)
			d.shutdown()
			return
		}
	}
}

func (d *Daemon) shutdown() {
	if d.listener != nil {
		d.listener.Close()
	}
	os.Remove(d.socketPath)
	os.Remove(d.pidFile)
	os.Exit(0)
}
