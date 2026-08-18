package main

import (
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
	TaskID         string   `json:"task_id"`
	Model          string   `json:"model"`
	ResponseTimeMS int      `json:"response_time_ms,omitempty"`
	RemoteURLs     []string `json:"remote_urls,omitempty"`
	LocalFiles     []string `json:"local_files,omitempty"`
	DownloadErrors []string `json:"download_errors,omitempty"`
	Error          string   `json:"error,omitempty"`
}

type generateData struct {
	TaskID string `json:"task_id"`
}

type uploadData struct {
	ImageURL string `json:"image_url"`
}

type taskData struct {
	TaskID       string   `json:"task_id"`
	Results      []string `json:"results"`
	ResponseTime int      `json:"response_time"`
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

	uploaded := make([]string, 0, len(request.References))
	for index, reference := range request.References {
		if isRemoteReference(reference) {
			uploaded = append(uploaded, reference)
			continue
		}
		fmt.Fprintf(client.progress, "Uploading reference %d/%d: %s\n", index+1, len(request.References), filepath.Base(reference))
		remoteURL, err := client.uploadImage(ctx, reference)
		if err != nil {
			return result, fmt.Errorf("upload reference %d: %w", index+1, err)
		}
		uploaded = append(uploaded, remoteURL)
	}

	payload, err := buildGenerateForm(request, uploaded)
	if err != nil {
		return result, err
	}
	fmt.Fprintf(client.progress, "Submitting one %s task (this request is not automatically retried)...\n", request.Model)
	taskID, err := client.submitGeneration(ctx, payload)
	if err != nil {
		return result, fmt.Errorf("submit generation: %w", err)
	}
	result.Status = "generating"
	result.TaskID = taskID
	fmt.Fprintf(client.progress, "Task accepted: %s\n", taskID)

	remoteURLs, responseTime, err := client.pollTask(ctx, request.Model, taskID, pollInterval)
	if err != nil {
		return result, err
	}
	result.RemoteURLs = remoteURLs
	result.ResponseTimeMS = responseTime
	result.Status = "downloading"

	outputRoot, err := resolveOutputRoot(request.OutputDir)
	if err != nil {
		return result, err
	}
	taskDirectory := filepath.Join(outputRoot, safePathSegment(taskID))
	if err := os.MkdirAll(taskDirectory, 0o755); err != nil {
		return result, fmt.Errorf("create task output directory: %w", err)
	}

	for index, remoteURL := range remoteURLs {
		fmt.Fprintf(client.progress, "Downloading result %d/%d...\n", index+1, len(remoteURLs))
		localPath, err := client.downloadResult(ctx, remoteURL, taskDirectory, index+1)
		if err != nil {
			result.DownloadErrors = append(result.DownloadErrors, fmt.Sprintf("result %d: %v", index+1, err))
			continue
		}
		result.LocalFiles = append(result.LocalFiles, localPath)
	}
	if len(result.DownloadErrors) > 0 {
		return result, fmt.Errorf("generation completed, but %d of %d results could not be downloaded; use remote_urls as fallback", len(result.DownloadErrors), len(remoteURLs))
	}
	result.Status = "completed"
	return result, nil
}

func (client *APIClient) uploadImage(ctx context.Context, path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	reader, writer := io.Pipe()
	multipartWriter := multipart.NewWriter(writer)
	writeDone := make(chan error, 1)
	go func() {
		part, partErr := multipartWriter.CreateFormFile("File", filepath.Base(path))
		if partErr == nil {
			_, partErr = io.Copy(part, file)
		}
		if closeErr := multipartWriter.Close(); partErr == nil {
			partErr = closeErr
		}
		_ = writer.CloseWithError(partErr)
		writeDone <- partErr
	}()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpoint("/upload/image"), reader)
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
	if !isRemoteReference(data.ImageURL) {
		return "", errors.New("upload response did not contain a valid image_url")
	}
	return data.ImageURL, nil
}

func (client *APIClient) submitGeneration(ctx context.Context, payload url.Values) (string, error) {
	data, err := client.postForm(ctx, "/image/generate", payload)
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

func (client *APIClient) pollTask(ctx context.Context, model, taskID string, interval time.Duration) ([]string, int, error) {
	if interval <= 0 {
		interval = time.Second
	}
	consecutiveTransientErrors := 0
	for {
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, 0, fmt.Errorf("wait for task %s: %w", taskID, ctx.Err())
		case <-timer.C:
		}

		data, err := client.postForm(ctx, "/image/task/query", url.Values{
			"model":   {model},
			"task_id": {taskID},
		})
		if err != nil {
			if isTransient(err) && consecutiveTransientErrors < 3 {
				consecutiveTransientErrors++
				fmt.Fprintf(client.progress, "Transient polling error (%d/3): %v\n", consecutiveTransientErrors, err)
				continue
			}
			return nil, 0, fmt.Errorf("query task %s: %w", taskID, err)
		}
		consecutiveTransientErrors = 0
		var task taskData
		if len(data) > 0 && string(data) != "null" {
			if err := json.Unmarshal(data, &task); err != nil {
				return nil, 0, fmt.Errorf("decode task query response: %w", err)
			}
		}
		if len(task.Results) == 0 {
			fmt.Fprintf(client.progress, "Task %s is still running...\n", taskID)
			continue
		}
		return task.Results, task.ResponseTime, nil
	}
}

func (client *APIClient) postForm(ctx context.Context, endpoint string, payload url.Values) (json.RawMessage, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.endpoint(endpoint), strings.NewReader(payload.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
		return "", fmt.Errorf("download request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return "", fmt.Errorf("download HTTP status %d", response.StatusCode)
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
		return apiError.HTTPStatus == http.StatusTooManyRequests || apiError.HTTPStatus >= 500
	}
	return false
}

func resultExtension(path, contentType string) string {
	extension := strings.ToLower(filepath.Ext(path))
	if validExtension(extension) {
		return extension
	}
	mediaType, _, _ := mime.ParseMediaType(contentType)
	switch mediaType {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/avif":
		return ".avif"
	case "application/zip":
		return ".zip"
	default:
		return ".bin"
	}
}

func validExtension(extension string) bool {
	if len(extension) < 2 || len(extension) > 9 || extension[0] != '.' {
		return false
	}
	for _, character := range extension[1:] {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') {
			return false
		}
	}
	return true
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

func fallbackMessage(message string) string {
	if strings.TrimSpace(message) == "" {
		return "request failed"
	}
	return strings.TrimSpace(message)
}
