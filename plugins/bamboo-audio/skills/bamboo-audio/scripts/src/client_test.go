package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestExecuteGenerationUploadsPollsAndDownloads(t *testing.T) {
	t.Parallel()

	apiKey := testAPIKey(1)
	const audioBody = "ID3fake-mp3-one"
	const audioBodyTwo = "ID3fake-mp3-two"
	var queryCalls atomic.Int32
	var generateCalls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasPrefix(request.URL.Path, "/result-") && request.Header.Get("Authorization") != "Bearer "+apiKey {
			http.Error(writer, "missing bearer API key", http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/audio/upload":
			if err := request.ParseMultipartForm(4 << 20); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			file, header, err := request.FormFile("file")
			if err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			defer file.Close()
			content, _ := io.ReadAll(file)
			if string(content) != "reference-body" || header.Filename != "voice.wav" {
				http.Error(writer, "unexpected upload body", http.StatusBadRequest)
				return
			}
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{
				"id":   9,
				"url":  server.URL + "/uploaded.wav",
				"name": header.Filename,
			})
		case "/audio/generate":
			generateCalls.Add(1)
			if request.Header.Get("Content-Type") != "application/json" {
				http.Error(writer, "expected json", http.StatusBadRequest)
				return
			}
			var payload map[string]any
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			if payload["model"] != modelIndexTTS || payload["prompt_original"] != "欢迎来到上海" {
				http.Error(writer, "unexpected generation payload", http.StatusBadRequest)
				return
			}
			if payload["auto_translate"] != false {
				http.Error(writer, "auto_translate must be false", http.StatusBadRequest)
				return
			}
			params, _ := payload["params"].(map[string]any)
			if params["mode"] != "reference" || params["spk_audio_url"] != server.URL+"/uploaded.wav" {
				http.Error(writer, "expected uploaded reference url", http.StatusBadRequest)
				return
			}
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{"task_id": "202608190001"})
		case "/audio/task/query":
			var payload map[string]any
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			if payload["task_id"] != "202608190001" {
				http.Error(writer, "unexpected task_id", http.StatusBadRequest)
				return
			}
			if queryCalls.Add(1) == 1 {
				writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{
					"task_id": "202608190001",
					"status":  "Pending",
					"model":   modelIndexTTS,
					"results": []string{},
				})
				return
			}
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{
				"task_id":     "202608190001",
				"status":      "Success",
				"model":       modelIndexTTS,
				"results":     []string{server.URL + "/result-1.mp3", server.URL + "/result-2.mp3"},
				"cost":        0.12,
				"duration_ms": 3210,
			})
		case "/result-1.mp3":
			writer.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(writer, audioBody)
		case "/result-2.mp3":
			writer.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(writer, audioBodyTwo)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	temporaryDirectory := t.TempDir()
	referencePath := filepath.Join(temporaryDirectory, "voice.wav")
	if err := os.WriteFile(referencePath, []byte("reference-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	request := GenerateRequest{
		Model:          modelIndexTTS,
		PromptOriginal: "欢迎来到上海",
		AutoTranslate:  boolPtr(false),
		Params: map[string]any{
			"mode":          "reference",
			"spk_audio_url": referencePath,
		},
		OutputDir: filepath.Join(temporaryDirectory, "output"),
	}
	if err := request.setDefaultsAndValidate(); err != nil {
		t.Fatal(err)
	}
	client, err := newAPIClient(server.URL, apiKey, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := executeGeneration(ctx, client, request, 2*time.Millisecond)
	if err != nil {
		t.Fatalf("executeGeneration returned error: %v", err)
	}
	if generateCalls.Load() != 1 {
		t.Fatalf("generate endpoint called %d times, want exactly 1", generateCalls.Load())
	}
	if queryCalls.Load() != 2 {
		t.Fatalf("query endpoint called %d times, want 2", queryCalls.Load())
	}
	if result.Status != "completed" || result.TaskID != "202608190001" || result.Cost != 0.12 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(result.RemoteURLs) != 2 || len(result.LocalFiles) != 2 || !filepath.IsAbs(result.LocalFiles[0]) {
		t.Fatalf("unexpected result paths: %+v", result)
	}
	downloaded, err := os.ReadFile(result.LocalFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(downloaded) != audioBody {
		t.Fatalf("unexpected downloaded content: %q", downloaded)
	}
}

func TestFailureStatusStopsPolling(t *testing.T) {
	t.Parallel()
	var queryCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/audio/generate":
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{"task_id": "task-fail"})
		case "/audio/task/query":
			queryCalls.Add(1)
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{
				"task_id":       "task-fail",
				"status":        "Failure",
				"model":         modelSFX,
				"results":       []string{},
				"error_message": "upstream rejected prompt",
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	falseValue := false
	request := GenerateRequest{
		Model:          modelSFX,
		PromptOriginal: "rain on a shanghai street",
		AutoTranslate:  &falseValue,
		Params:         map[string]any{"duration_seconds": 8},
		OutputDir:      t.TempDir(),
	}
	if err := request.setDefaultsAndValidate(); err != nil {
		t.Fatal(err)
	}
	client, err := newAPIClient(server.URL, testAPIKey(2), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result, err := executeGeneration(ctx, client, request, 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "upstream rejected prompt") {
		t.Fatalf("expected failure error, got result=%+v err=%v", result, err)
	}
	if queryCalls.Load() != 1 {
		t.Fatalf("query endpoint called %d times, want 1", queryCalls.Load())
	}
	if result.TaskID != "task-fail" {
		t.Fatalf("missing task id on failure: %+v", result)
	}
}

func TestSubmitGenerationIsNotRetried(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		writeAPIEnvelope(writer, http.StatusServiceUnavailable, 0, "temporarily unavailable", map[string]any{})
	}))
	defer server.Close()
	client, err := newAPIClient(server.URL, testAPIKey(3), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.submitGeneration(context.Background(), generatePayload{Model: modelSFX, PromptOriginal: "rain"})
	if err == nil {
		t.Fatal("expected submit error")
	}
	if calls.Load() != 1 {
		t.Fatalf("submit called %d times, want exactly 1", calls.Load())
	}
}

func TestQueryDownloadsCompletedTask(t *testing.T) {
	t.Parallel()
	const audioBody = "completed-audio"
	var generateCalls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/audio/generate":
			generateCalls.Add(1)
			http.Error(writer, "generate should not be called", http.StatusInternalServerError)
		case "/audio/task/query":
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{
				"task_id": "already-done",
				"status":  "Success",
				"model":   modelSuno,
				"results": []string{server.URL + "/song.mp3"},
				"cost":    1.5,
			})
		case "/song.mp3":
			writer.Header().Set("Content-Type", "audio/mpeg")
			_, _ = io.WriteString(writer, audioBody)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := newAPIClient(server.URL, testAPIKey(4), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	result, err := executeQuery(context.Background(), client, "already-done", t.TempDir(), time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if generateCalls.Load() != 0 {
		t.Fatal("query should not submit a new generation")
	}
	if result.Status != "completed" || result.Model != modelSuno || len(result.LocalFiles) != 1 {
		t.Fatalf("unexpected query result: %+v", result)
	}
}

func TestValidationRules(t *testing.T) {
	t.Parallel()

	missingTranslate := GenerateRequest{Model: modelIndexTTS, PromptOriginal: "hello", Params: map[string]any{"voice": "jack_cheng"}}
	if err := missingTranslate.setDefaultsAndValidate(); err == nil || !strings.Contains(err.Error(), "auto_translate") {
		t.Fatalf("expected auto_translate error, got %v", err)
	}

	voiceSpeed := GenerateRequest{
		Model:          modelIndexTTS,
		PromptOriginal: "hello",
		AutoTranslate:  boolPtr(false),
		Params:         map[string]any{"mode": "voice", "voice": "jack_cheng", "speed": 1},
	}
	if err := voiceSpeed.setDefaultsAndValidate(); err == nil || !strings.Contains(err.Error(), "speed") {
		t.Fatalf("expected voice mode speed error, got %v", err)
	}

	unknownParam := GenerateRequest{
		Model:          modelSFX,
		PromptOriginal: "rain",
		AutoTranslate:  boolPtr(true),
		Params:         map[string]any{"duration_seconds": 8, "foo": 1},
	}
	if err := unknownParam.setDefaultsAndValidate(); err == nil || !strings.Contains(err.Error(), "foo") {
		t.Fatalf("expected unknown param error, got %v", err)
	}

	missingDuration := GenerateRequest{
		Model:          modelSFX,
		PromptOriginal: "rain",
		AutoTranslate:  boolPtr(true),
		Params:         map[string]any{},
	}
	if err := missingDuration.setDefaultsAndValidate(); err == nil || !strings.Contains(err.Error(), "duration_seconds") {
		t.Fatalf("expected duration error, got %v", err)
	}

	badDuration := GenerateRequest{
		Model:          modelSFX,
		PromptOriginal: "rain",
		AutoTranslate:  boolPtr(true),
		Params:         map[string]any{"duration_seconds": 40},
	}
	if err := badDuration.setDefaultsAndValidate(); err == nil || !strings.Contains(err.Error(), "0.5 and 30") {
		t.Fatalf("expected duration range error, got %v", err)
	}

	unknownModel := GenerateRequest{
		Model:          "not-a-model",
		PromptOriginal: "hello",
		AutoTranslate:  boolPtr(false),
	}
	if err := unknownModel.setDefaultsAndValidate(); err == nil || !strings.Contains(err.Error(), "unsupported model") {
		t.Fatalf("expected unsupported model error, got %v", err)
	}

	unknownField := `{"model":"index-tts","prompt_original":"hi","auto_translate":false,"prompt_final":"nope"}`
	_, err := readGenerateRequest("-", strings.NewReader(unknownField))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field error, got %v", err)
	}

	sfx := GenerateRequest{
		Model:          modelSFX,
		PromptOriginal: "rain",
		AutoTranslate:  boolPtr(true),
		Params:         map[string]any{"duration_seconds": 8},
	}
	if err := sfx.setDefaultsAndValidate(); err != nil {
		t.Fatal(err)
	}
	if sfx.Params["output_format"] != defaultSFXFormat || sfx.Params["prompt_influence"] != defaultSFXInfluence {
		t.Fatalf("expected sfx defaults, got %+v", sfx.Params)
	}

	tts := GenerateRequest{
		Model:          modelIndexTTS,
		PromptOriginal: "hello",
		AutoTranslate:  boolPtr(false),
		Params:         map[string]any{"mode": "voice"},
	}
	if err := tts.setDefaultsAndValidate(); err != nil {
		t.Fatal(err)
	}
	if tts.Params["voice"] != defaultVoice {
		t.Fatalf("expected default voice, got %+v", tts.Params)
	}
}

func TestSharedConfigPathUsesBambooImage(t *testing.T) {
	t.Setenv("BAMBOO_CANVAS_CONFIG", "")
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filepath.ToSlash(path), "BambooImage/config.json") {
		t.Fatalf("config path = %q, want BambooImage/config.json", path)
	}
}

func TestAPIKeyConfigNeverNeedsRuntimeDependency(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "nested", "config.json")
	t.Setenv("BAMBOO_CANVAS_CONFIG", configPath)
	t.Setenv("BAMBOO_CANVAS_API_KEY", "")
	apiKey := testAPIKey(5)
	writtenPath, err := saveAPIKey(apiKey)
	if err != nil {
		t.Fatal(err)
	}
	if writtenPath != configPath {
		t.Fatalf("config path = %q, want %q", writtenPath, configPath)
	}
	loadedAPIKey, source, err := loadAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if loadedAPIKey != apiKey || source != configPath {
		t.Fatalf("unexpected API key configuration: key=%q source=%q", loadedAPIKey, source)
	}
}

func TestAuthSetKeyUsesStdinWithoutPrintingSecret(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("BAMBOO_CANVAS_CONFIG", configPath)
	t.Setenv("BAMBOO_CANVAS_API_KEY", "")
	apiKey := testAPIKey(6)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if err := runAuthCommand([]string{"set-key"}, strings.NewReader(apiKey+"\n"), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout.String(), apiKey) || strings.Contains(stderr.String(), apiKey) {
		t.Fatal("auth set-key printed the API key")
	}
	loadedAPIKey, _, err := loadAPIKey()
	if err != nil || loadedAPIKey != apiKey {
		t.Fatalf("API key was not persisted: key=%q err=%v", loadedAPIKey, err)
	}
}

func TestLegacyTokenConfigIsIgnored(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("BAMBOO_CANVAS_CONFIG", configPath)
	t.Setenv("BAMBOO_CANVAS_API_KEY", "")
	if err := os.WriteFile(configPath, []byte(`{"token":"legacy-jwt"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	apiKey, source, err := loadAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if apiKey != "" || source != "none" {
		t.Fatalf("legacy token should be ignored: key=%q source=%q", apiKey, source)
	}
}

func TestAPIKeyEnvironmentTakesPrecedence(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("BAMBOO_CANVAS_CONFIG", configPath)
	storedKey := testAPIKey(7)
	environmentKey := testAPIKey(8)
	if _, err := saveAPIKey(storedKey); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BAMBOO_CANVAS_API_KEY", environmentKey)
	loadedAPIKey, source, err := loadAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if loadedAPIKey != environmentKey || source != "BAMBOO_CANVAS_API_KEY" {
		t.Fatalf("unexpected precedence result: key=%q source=%q", loadedAPIKey, source)
	}
}

func TestClearAPIKey(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("BAMBOO_CANVAS_CONFIG", configPath)
	if _, err := saveAPIKey(testAPIKey(9)); err != nil {
		t.Fatal(err)
	}
	if _, err := clearAPIKey(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(configPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config file still exists: %v", err)
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func testAPIKey(seed byte) string {
	return "sk-bamboo-" + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{seed}, 32))
}

func writeAPIEnvelope(writer http.ResponseWriter, status, code int, message string, data any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"code":    code,
		"message": message,
		"data":    data,
	})
}
