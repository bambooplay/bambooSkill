package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	const imageBody = "\x89PNG\r\n\x1a\nlocal-test-image"
	var queryCalls atomic.Int32
	var generateCalls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/result.png" && request.Header.Get("Authorization") != "Bearer "+apiKey {
			http.Error(writer, "missing bearer API key", http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/upload/image":
			if err := request.ParseMultipartForm(4 << 20); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			file, _, err := request.FormFile("File")
			if err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			defer file.Close()
			content, _ := io.ReadAll(file)
			if string(content) != "reference-body" {
				http.Error(writer, "unexpected upload body", http.StatusBadRequest)
				return
			}
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{"image_url": server.URL + "/uploaded.png"})
		case "/image/generate":
			generateCalls.Add(1)
			if err := request.ParseForm(); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			if request.Form.Get("model") != defaultModel || request.Form.Get("prompt") != "Use 图片1 as the subject" {
				http.Error(writer, "unexpected generation form", http.StatusBadRequest)
				return
			}
			var references []string
			if err := json.Unmarshal([]byte(request.Form.Get("imageUrls")), &references); err != nil || len(references) != 1 || references[0] != server.URL+"/uploaded.png" {
				http.Error(writer, "unexpected imageUrls", http.StatusBadRequest)
				return
			}
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{"task_id": "task-123"})
		case "/image/task/query":
			if err := request.ParseForm(); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			if request.Form.Get("task_id") != "task-123" || request.Form.Get("model") != defaultModel {
				http.Error(writer, "unexpected query form", http.StatusBadRequest)
				return
			}
			if queryCalls.Add(1) == 1 {
				writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{})
				return
			}
			writeAPIEnvelope(writer, http.StatusOK, 0, "", map[string]any{
				"task_id":       "task-123",
				"results":       []string{server.URL + "/result.png"},
				"response_time": 4321,
			})
		case "/result.png":
			writer.Header().Set("Content-Type", "image/png")
			_, _ = io.WriteString(writer, imageBody)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	temporaryDirectory := t.TempDir()
	referencePath := filepath.Join(temporaryDirectory, "reference.png")
	if err := os.WriteFile(referencePath, []byte("reference-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	request := GenerateRequest{
		Prompt:     "Use @图片1 as the subject",
		References: []string{referencePath},
		OutputDir:  filepath.Join(temporaryDirectory, "output"),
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
	if result.Status != "completed" || result.TaskID != "task-123" || result.ResponseTimeMS != 4321 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(result.RemoteURLs) != 1 || len(result.LocalFiles) != 1 || !filepath.IsAbs(result.LocalFiles[0]) {
		t.Fatalf("unexpected result paths: %+v", result)
	}
	downloaded, err := os.ReadFile(result.LocalFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(downloaded) != imageBody {
		t.Fatalf("unexpected downloaded content: %q", downloaded)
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
	client, err := newAPIClient(server.URL, testAPIKey(2), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.submitGeneration(context.Background(), url.Values{"model": {defaultModel}})
	if err == nil {
		t.Fatal("expected submit error")
	}
	if calls.Load() != 1 {
		t.Fatalf("submit called %d times, want exactly 1", calls.Load())
	}
}

func TestValidationAndMidjourneyDefaults(t *testing.T) {
	t.Parallel()
	request := GenerateRequest{Prompt: "portrait", Model: "midjourney-v82", MJParams: &MJParams{}}
	if err := request.setDefaultsAndValidate(); err != nil {
		t.Fatal(err)
	}
	form, err := buildGenerateForm(request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if form.Get("chaos") != "0" || form.Get("hd") != "false" {
		t.Fatalf("missing V8.2 defaults: %s", form.Encode())
	}

	invalid := GenerateRequest{Model: "RMBG-2.0"}
	if err := invalid.setDefaultsAndValidate(); err == nil || !strings.Contains(err.Error(), "requires at least one reference") {
		t.Fatalf("unexpected validation result: %v", err)
	}
}

func TestAPIKeyConfigNeverNeedsRuntimeDependency(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "nested", "config.json")
	t.Setenv("BAMBOO_CANVAS_CONFIG", configPath)
	t.Setenv("BAMBOO_CANVAS_API_KEY", "")
	apiKey := testAPIKey(3)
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
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("BAMBOO_CANVAS_API_KEY")) {
		t.Fatal("config unexpectedly contains environment variable metadata")
	}
	if bytes.Contains(data, []byte(`"token"`)) {
		t.Fatal("config unexpectedly contains the legacy token field")
	}
}

func TestAuthSetKeyUsesStdinWithoutPrintingSecret(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("BAMBOO_CANVAS_CONFIG", configPath)
	t.Setenv("BAMBOO_CANVAS_API_KEY", "")
	apiKey := testAPIKey(4)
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
	storedKey := testAPIKey(5)
	environmentKey := testAPIKey(6)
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
	if _, err := saveAPIKey(testAPIKey(7)); err != nil {
		t.Fatal(err)
	}
	if _, err := clearAPIKey(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(configPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config file still exists: %v", err)
	}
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

func ExampleGenerateRequest() {
	request := GenerateRequest{Prompt: "a bamboo forest"}
	_ = request.setDefaultsAndValidate()
	fmt.Println(request.Model, request.AspectRatio, request.Resolution)
	// Output: gemini-3.1-flash-image-preview 1:1 1K
}
