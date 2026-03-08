package main

/*
#cgo CFLAGS: -I/opt/homebrew/include -I/opt/homebrew/Cellar/whisper-cpp/1.8.3/libexec/include
#cgo LDFLAGS: -L/opt/homebrew/lib -L/opt/homebrew/Cellar/whisper-cpp/1.8.3/libexec/lib -lwhisper -lggml -lggml-base -lggml-metal -lggml-cpu
#include <whisper.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>

// Fully C-side transcription to eliminate all CGo memory issues.
// Allocates C memory, constructs params in C, calls whisper_full in C.
// Returns malloc'd string (caller must free).
static char* whisper_do_transcribe(
	struct whisper_context *ctx,
	const float *go_samples,
	int n_samples,
	const char *language,
	int detect_language,
	int *out_ret
) {
	// Copy samples to C memory
	float *samples = (float*)malloc(sizeof(float) * n_samples);
	if (!samples) {
		*out_ret = -99;
		return NULL;
	}
	memcpy(samples, go_samples, sizeof(float) * n_samples);

	// Build params entirely in C
	struct whisper_full_params params = whisper_full_default_params(WHISPER_SAMPLING_BEAM_SEARCH);
	params.print_progress = false;
	params.print_special = false;
	params.print_realtime = false;
	params.print_timestamps = false;
	params.no_timestamps = true;
	params.single_segment = false;
	params.n_threads = 4;
	params.beam_search.beam_size = 5;
	params.greedy.best_of = 5;

	if (language && strlen(language) > 0) {
		params.language = language;
	} else {
		params.language = "en";
	}
	if (detect_language) {
		// NOTE: whisper.cpp 1.8.3 has a bug where detect_language + beam search
		// produces 0 segments. Default to "en" unless explicitly asked for auto.
		params.detect_language = true;
	}

	int ret = whisper_full(ctx, params, samples, n_samples);
	free(samples);

	*out_ret = ret;
	if (ret != 0) {
		return NULL;
	}

	// Collect segments
	int n_segments = whisper_full_n_segments(ctx);
	fprintf(stderr, "[whisper_do_transcribe] n_segments=%d\n", n_segments);

	if (n_segments == 0) {
		char *empty = (char*)malloc(1);
		empty[0] = '\0';
		return empty;
	}

	// Calculate total length
	size_t total = 0;
	for (int i = 0; i < n_segments; i++) {
		const char *t = whisper_full_get_segment_text(ctx, i);
		if (t) total += strlen(t);
	}

	char *result = (char*)malloc(total + 1);
	result[0] = '\0';
	for (int i = 0; i < n_segments; i++) {
		const char *t = whisper_full_get_segment_text(ctx, i);
		if (t) strcat(result, t);
	}

	return result;
}
*/
import "C"
import (
	"fmt"
	"strings"
	"unsafe"
)

type WhisperModel struct {
	ctx *C.struct_whisper_context
}

func LoadModel(path string) (*WhisperModel, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))

	params := C.whisper_context_default_params()
	params.use_gpu = true

	ctx := C.whisper_init_from_file_with_params(cpath, params)
	if ctx == nil {
		return nil, fmt.Errorf("failed to load whisper model from %s", path)
	}
	return &WhisperModel{ctx: ctx}, nil
}

func (m *WhisperModel) Close() {
	if m.ctx != nil {
		C.whisper_free(m.ctx)
		m.ctx = nil
	}
}

func (m *WhisperModel) Transcribe(samples []float32, language string) (string, error) {
	if m.ctx == nil {
		return "", fmt.Errorf("model not loaded")
	}
	if len(samples) == 0 {
		return "", fmt.Errorf("no audio samples")
	}

	var clang *C.char
	detectLang := C.int(0)
	if language != "" && language != "auto" {
		clang = C.CString(language)
		defer C.free(unsafe.Pointer(clang))
	} else {
		clang = C.CString("auto")
		defer C.free(unsafe.Pointer(clang))
		detectLang = 1
	}

	var ret C.int
	cresult := C.whisper_do_transcribe(
		m.ctx,
		(*C.float)(unsafe.Pointer(&samples[0])),
		C.int(len(samples)),
		clang,
		detectLang,
		&ret,
	)

	if int(ret) != 0 {
		return "", fmt.Errorf("whisper_full failed with code %d", int(ret))
	}

	if cresult == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(cresult))

	return strings.TrimSpace(C.GoString(cresult)), nil
}
