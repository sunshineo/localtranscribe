# localtranscribe

A self-managing local speech-to-text tool using [whisper.cpp](https://github.com/ggml-org/whisper.cpp). Single Go binary that acts as both a transcription daemon (keeps the model resident in memory) and CLI client.

Designed as a drop-in backend for [OpenClaw](https://openclaw.ai)'s `type: "cli"` media transcription.

## How it works

```
localtranscribe audio.ogg
├─ daemon not running? → start self as daemon (loads model, listens on Unix socket)
└─ daemon running? → send file path over socket → get transcript → print to stdout
```

- **Daemon**: loads whisper model once, keeps it in GPU memory, listens on Unix domain socket
- **Client**: connects to daemon, sends audio file path, receives transcript
- **IPC**: Unix domain socket (`/tmp/localtranscribe.sock`) — no HTTP, no TCP overhead
- **Auto-shutdown**: daemon exits after 2 hours of inactivity (configurable)

## Requirements

- macOS with Apple Silicon (M1+)
- [whisper-cpp](https://github.com/ggml-org/whisper.cpp) installed via Homebrew: `brew install whisper-cpp`
- [ffmpeg](https://ffmpeg.org/) for audio format conversion: `brew install ffmpeg`
- Go 1.21+ for building

## Install

```bash
# Install dependencies
brew install whisper-cpp ffmpeg

# Build
go build .

# Download the model (~1.5GB)
./localtranscribe --download-model

# Copy to PATH
cp localtranscribe /usr/local/bin/
```

## Usage

```bash
# Transcribe a file (auto-starts daemon if needed)
localtranscribe recording.ogg

# Check daemon status
localtranscribe --status

# Stop the daemon
localtranscribe --stop

# Force a specific language
localtranscribe --language de audio.mp3
```

Supports all audio formats that ffmpeg can decode: WAV, FLAC, OGG, OPUS, MP3, M4A, WEBM, etc.

## OpenClaw Integration

Add to your OpenClaw config as the primary transcription backend:

```json5
{
  tools: {
    media: {
      audio: {
        models: [
          { type: "cli", command: "localtranscribe", args: ["{{MediaPath}}"] },
          { provider: "openai", model: "gpt-4o-transcribe" }  // fallback
        ]
      }
    }
  }
}
```

## Performance

With warm daemon (model already loaded) on Apple M4:

| Audio Length | Transcription Time |
|-------------|-------------------|
| 10 seconds  | ~1.5s             |

Cold start (first call, model loading): ~6-8 seconds, then instant for subsequent calls.

## Model

Default: `ggml-large-v3-turbo` (~1.5GB) — OpenAI's Whisper Large V3 Turbo, 100+ languages, optimized decoder for speed.

Model stored at: `~/.local/share/localtranscribe/ggml-large-v3-turbo.bin`

## Known Issues

- `--language auto` (auto-detect) may produce empty transcripts with whisper.cpp 1.8.3. Default is English. Use `--language <code>` for other languages.

## License

MIT
