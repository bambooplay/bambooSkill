package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxJSONResponseBytes = 8 << 20

type APIClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	progress   io.Writer
}

type apiEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type apiRequestError struct {
	HTTPStatus   int
	BusinessCode int
	Message      string
	Cause        error
}

func (err *apiRequestError) Error() string {
	switch {
	case err.Cause != nil:
		return err.Cause.Error()
	case err.BusinessCode != 0:
		return fmt.Sprintf("Bamboo Canvas API error %d: %s", err.BusinessCode, fallbackMessage(err.Message))
	default:
		return fmt.Sprintf("Bamboo Canvas HTTP error %d: %s", err.HTTPStatus, fallbackMessage(err.Message))
	}
}

func (err *apiRequestError) Unwrap() error {
	return err.Cause
}

type GenerateResult struct {
	Status         string   `json:"status"`
	TaskID         string   `json:"task_id,omitempty"`
	Model          string   `json:"model,omitempty"`
	Cost           float64  `json:"cost,omitempty"`
	DurationMs     int64    `json:"duration_ms,omitempty"`
	RemoteURLs     []string `json:"remote_urls,omitempty"`
	LocalFiles     []string `json:"local_files,omitempty"`
	DownloadErrors []string `json:"download_errors,omitempty"`
	Error          string   `json:"error,omitempty"`
}

type generatePayload struct {
	Model          string         `json:"model"`
	PromptOriginal string         `json:"prompt_original"`
	AutoTranslate  bool           `json:"auto_translate"`
	Params         map[string]any `json:"params"`
}

type generateData struct {
	TaskID string `json:"task_id"`
}

type uploadData struct {
	ID   uint64 `json:"id"`
	URL  string `json:"url"`
	Name string `json:"name"`
}

type taskData struct {
	TaskID       string   `json:"task_id"`
	Status       string   `json:"status"`
	Model        string   `json:"model"`
	Results      []string `json:"results"`
	Cost         float64  `json:"cost"`
	ErrorMessage string   `json:"error_message"`
	DurationMs   int64    `json:"duration_ms"`
}

func newAPIClient(baseURL, apiKey string, progress io.Writer) (*APIClient, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("invalid Bamboo Canvas API URL %q", baseURL)
	}
	return &APIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 2 * time.Minute,
		},
		progress: progress,
	}, nil
}

func executeGeneration(ctx context.Context, client *APIClient, request GenerateRequest, pollInterval time.Duration) (GenerateResult, error) {
	result := GenerateResult{
		Status: "uploading",
		Model:  request.Model,
	}
	if err := client.uploadLocalAudioParams(ctx, request.Params); err != nil {
		return result, err
	}

	fmt.Fprintf(client.progress, "Submitting one %s task (this request is not automatically retried)...\n", request.Model)
	taskID, err := client.submitGeneration(ctx, generatePayload{
		Model:          request.Model,
		PromptOriginal: request.PromptOriginal,
		AutoTranslate:  *request.AutoTranslate,
		Params:         request.Params,
	})
	if err != nil {
		return result, fmt.Errorf("submit generation: %w", err)
	}
	result.Status = "generating"
	result.TaskID = taskID
	fmt.Fprintf(client.progress, "Task accepted: %s\n", taskID)
	return waitAndDownload(ctx, client, result, request.OutputDir, pollInterval)
}

func executeQuery(ctx context.Context, client *APIClient, taskID, outputDir string, pollInterval time.Duration) (GenerateResult, error) {
	result := GenerateResult{
		Status: "generating",
		TaskID: taskID,
	}
	fmt.Fprintf(client.progress, "Querying task %s...\n", taskID)
	return waitAndDownload(ctx, client, result, outputDir, pollInterval)
}

func waitAndDownload(ctx context.Context, client *APIClient, result GenerateResult, outputDir string, pollInterval time.Duration) (GenerateResult, error) {
	task, err := client.pollTask(ctx, result.TaskID, pollInterval)
	if err != nil {
		return result, err
	}
	if task.Model != "" {
		result.Model = task.Model
	}
	result.Cost = task.Cost
	result.DurationMs = task.DurationMs
	result.RemoteURLs = append([]string{}, task.Results...)
	result.Status = "downloading"

	outputRoot, err := resolveOutputRoot(outputDir)
	if err != nil {
		return result, err
	}
	taskDirectory := filepath.Join(outputRoot, safePathSegment(result.TaskID))
	if err := os.MkdirAll(taskDirectory, 0o755); err != nil {
		return result, fmt.Errorf("create task output directory: %w", err)
	}

	for index, remoteURL := range result.RemoteURLs {
		fmt.Fprintf(client.progress, "Downloading result %d/%d...\n", index+1, len(result.RemoteURLs))
		localPath, err := client.downloadResult(ctx, remoteURL, taskDirectory, index+1)
		if err != nil {
			result.DownloadErrors = append(result.DownloadErrors, fmt.Sprintf("result %d: %v", index+1, err))
			continue
		}
		result.LocalFiles = append(result.LocalFiles, localPath)
	}
	if len(result.DownloadErrors) > 0 {
		return result, fmt.Errorf("generation completed, but %d of %d results could not be downloaded; use remote_urls as fallback", len(result.DownloadErrors), len(result.RemoteURLs))
	}
	result.Status = "completed"
	return result, nil
}

func (client *APIClient) uploadLocalAudioParams(ctx context.Context, params map[string]any) error {
	for _, key := range localAudioKeys() {
		value := paramString(params, key)
		if value == "" || isRemoteReference(value) {
			continue
		}
		fmt.Fprintf(client.progress, "Uploading %s: %s\n", key, filepath.Base(value))
		remoteURL, err := client.uploadAudio(ctx, value)
		if err != nil {
			return fmt.Errorf("upload %s: %w", key, err)
		}
		params[key] = remoteURL
	}
	return nil
}

func (client *APIClient) uploadAudio(ctx context.Context, path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	reader, writer := io.Pipe()
	multipartWriter := multipart.NewWriter(writer)
	writeDone := make(chan error, 1)
	go func() {
		part, partErr := multipartWriter.CreateFormFile("file", filepath.Base(path))
		if partErr == nil {
			_, partErr = io.Copy(part, file)
		}
		if partErr == nil {
			partErr = multipartWriter.WriteField("name", filepath.Base(path))
		}
		if closeErr := multipartWriter.Close(); partErr == nil {
			partErr = closeErr
		}
		_ = writer.CloseWithError(partErr)
		writeDone <- partErr
	}()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpoint("/audio/upload"), reader)
	if err != nil {
		_ = reader.Close()
		return "", err
	}
	request.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	client.authorize(request)
	response, err := client.httpClient.Do(request)
	if err != nil {
		_ = reader.CloseWithError(err)
		return "", &apiRequestError{Cause: fmt.Errorf("upload request failed: %w", err)}
	}
	defer response.Body.Close()
	if writeErr := <-writeDone; writeErr != nil {
		return "", fmt.Errorf("stream upload body: %w", writeErr)
	}

	envelope, err := decodeAPIResponse(response)
	if err != nil {
		return "", err
	}
	var data uploadData
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		return "", fmt.Errorf("decode upload response: %w", err)
	}
	if !isRemoteReference(data.URL) {
		return "", errors.New("upload response did not contain a valid url")
	}
	return data.URL, nil
}

func (client *APIClient) submitGeneration(ctx context.Context, payload generatePayload) (string, error) {
	data, err := client.postJSON(ctx, "/audio/generate", payload)
	if err != nil {
		return "", err
	}
	var generated generateData
	if err := json.Unmarshal(data, &generated); err != nil {
		return "", fmt.Errorf("decode generation response: %w", err)
	}
	generated.TaskID = strings.TrimSpace(generated.TaskID)
	if generated.TaskID == "" {
		return "", errors.New("generation response did not contain task_id")
	}
	return generated.TaskID, nil
}

func (client *APIClient) pollTask(ctx context.Context, taskID string, interval time.Duration) (taskData, error) {
	if interval <= 0 {
		interval = time.Second
	}
	consecutiveTransientErrors := 0
	first := true
	for {
		if !first {
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return taskData{}, fmt.Errorf("wait for task %s: %w", taskID, ctx.Err())
			case <-timer.C:
			}
		}
		first = false

		task, err := client.queryTask(ctx, taskID)
		if err != nil {
			if isTransient(err) && consecutiveTransientErrors < 3 {
				consecutiveTransientErrors++
				fmt.Fprintf(client.progress, "Transient polling error (%d/3): %v\n", consecutiveTransientErrors, err)
				continue
			}
			return taskData{}, fmt.Errorf("query task %s: %w", taskID, err)
		}
		consecutiveTransientErrors = 0
		switch strings.TrimSpace(task.Status) {
		case "Success":
			if len(task.Results) == 0 {
				return taskData{}, errors.New("task succeeded but returned no audio URLs")
			}
			return task, nil
		case "Failure":
			message := strings.TrimSpace(task.ErrorMessage)
			if message == "" {
				message = "audio generation failed"
			}
			return taskData{}, errors.New(message)
		default:
			fmt.Fprintf(client.progress, "Task %s is %s...\n", taskID, displayStatus(task.Status))
		}
	}
}

func (client *APIClient) queryTask(ctx context.Context, taskID string) (taskData, error) {
	data, err := client.postJSON(ctx, "/audio/task/query", map[string]string{"task_id": taskID})
	if err != nil {
		return taskData{}, err
	}
	var task taskData
	if len(data) == 0 || string(data) == "null" {
		return task, nil
	}
	if err := json.Unmarshal(data, &task); err != nil {
		return taskData{}, fmt.Errorf("decode task query response: %w", err)
	}
	return task, nil
}

func (client *APIClient) postJSON(ctx context.Context, endpoint string, payload any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request JSON: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpoint(endpoint), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	client.authorize(request)
	response, err := client.httpClient.Do(request)
	if err != nil {
		return nil, &apiRequestError{Cause: fmt.Errorf("request failed: %w", err)}
	}
	defer response.Body.Close()
	envelope, err := decodeAPIResponse(response)
	if err != nil {
		return nil, err
	}
	return envelope.Data, nil
}

func decodeAPIResponse(response *http.Response) (apiEnvelope, error) {
	body, err := io.ReadAll(io.LimitReader(response.Body, maxJSONResponseBytes+1))
	if err != nil {
		return apiEnvelope{}, &apiRequestError{HTTPStatus: response.StatusCode, Cause: fmt.Errorf("read API response: %w", err)}
	}
	if len(body) > maxJSONResponseBytes {
		return apiEnvelope{}, &apiRequestError{HTTPStatus: response.StatusCode, Message: "response was too large"}
	}
	var envelope apiEnvelope
	jsonErr := json.Unmarshal(body, &envelope)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := strings.TrimSpace(envelope.Message)
		if message == "" && jsonErr != nil {
			message = strings.TrimSpace(string(body))
		}
		return apiEnvelope{}, &apiRequestError{HTTPStatus: response.StatusCode, Message: message}
	}
	if jsonErr != nil {
		return apiEnvelope{}, &apiRequestError{HTTPStatus: response.StatusCode, Cause: fmt.Errorf("decode API response: %w", jsonErr)}
	}
	if envelope.Code != 0 {
		return apiEnvelope{}, &apiRequestError{HTTPStatus: response.StatusCode, BusinessCode: envelope.Code, Message: envelope.Message}
	}
	if len(envelope.Data) == 0 {
		envelope.Data = json.RawMessage(`{}`)
	}
	return envelope, nil
}

func (client *APIClient) downloadResult(ctx context.Context, remoteURL, directory string, index int) (string, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		localPath, err := client.downloadResultOnce(ctx, remoteURL, directory, index)
		if err == nil {
			return localPath, nil
		}
		lastErr = err
		if attempt == 3 || !isTransient(err) {
			break
		}
		fmt.Fprintf(client.progress, "Retrying download %d (%d/3): %v\n", index, attempt, err)
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	return "", lastErr
}

func (client *APIClient) downloadResultOnce(ctx context.Context, remoteURL, directory string, index int) (string, error) {
	parsed, err := url.Parse(remoteURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("invalid result URL %q", remoteURL)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, remoteURL, nil)
	if err != nil {
		return "", err
	}
	response, err := client.httpClient.Do(request)
	if err != nil {
		return "", &apiRequestError{Cause: fmt.Errorf("download request: %w", err)}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return "", &apiRequestError{HTTPStatus: response.StatusCode, Message: fmt.Sprintf("download HTTP status %d", response.StatusCode)}
	}

	extension := resultExtension(parsed.Path, response.Header.Get("Content-Type"))
	finalPath, err := availableResultPath(directory, fmt.Sprintf("result-%d", index), extension)
	if err != nil {
		return "", err
	}
	temp, err := os.CreateTemp(directory, ".download-*")
	if err != nil {
		return "", fmt.Errorf("create temporary result: %w", err)
	}
	tempPath := temp.Name()
	committed := false
	defer func() {
		_ = temp.Close()
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := io.Copy(temp, response.Body); err != nil {
		return "", fmt.Errorf("write downloaded result: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return "", fmt.Errorf("sync downloaded result: %w", err)
	}
	if err := temp.Close(); err != nil {
		return "", fmt.Errorf("close downloaded result: %w", err)
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		return "", fmt.Errorf("commit downloaded result: %w", err)
	}
	committed = true
	absolute, err := filepath.Abs(finalPath)
	if err != nil {
		return "", fmt.Errorf("resolve downloaded result path: %w", err)
	}
	return absolute, nil
}

func (client *APIClient) authorize(request *http.Request) {
	request.Header.Set("Authorization", "Bearer "+client.apiKey)
}

func (client *APIClient) endpoint(path string) string {
	return client.baseURL + "/" + strings.TrimLeft(path, "/")
}

func isTransient(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var networkError net.Error
	if errors.As(err, &networkError) {
		return true
	}
	var apiError *apiRequestError
	if errors.As(err, &apiError) {
		return apiError.HTTPStatus == http.StatusTooManyRequests || apiError.HTTPStatus >= 500 || apiError.Cause != nil
	}
	return false
}

func resultExtension(path, contentType string) string {
	extension := strings.ToLower(filepath.Ext(path))
	if audioExtensions[extension] {
		return extension
	}
	mediaType, _, _ := mime.ParseMediaType(contentType)
	switch mediaType {
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	case "audio/wav", "audio/x-wav", "audio/wave":
		return ".wav"
	case "audio/ogg", "application/ogg":
		return ".ogg"
	case "audio/flac", "audio/x-flac":
		return ".flac"
	case "audio/mp4", "audio/m4a", "audio/x-m4a":
		return ".m4a"
	case "audio/aac", "audio/x-aac":
		return ".aac"
	default:
		return ".mp3"
	}
}

func availableResultPath(directory, stem, extension string) (string, error) {
	for suffix := 0; ; suffix++ {
		name := stem + extension
		if suffix > 0 {
			name = stem + "-" + strconv.Itoa(suffix+1) + extension
		}
		candidate := filepath.Join(directory, name)
		_, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", fmt.Errorf("inspect result path: %w", err)
		}
	}
}

func safePathSegment(value string) string {
	value = strings.TrimSpace(value)
	var builder strings.Builder
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '-' || character == '_' {
			builder.WriteRune(character)
		} else {
			builder.WriteByte('_')
		}
	}
	if builder.Len() == 0 {
		return "task"
	}
	return builder.String()
}

func displayStatus(status string) string {
	status = strings.TrimSpace(status)
	if status == "" {
		return "running"
	}
	return strings.ToLower(status)
}

func fallbackMessage(message string) string {
	if strings.TrimSpace(message) == "" {
		return "request failed"
	}
	return strings.TrimSpace(message)
}
