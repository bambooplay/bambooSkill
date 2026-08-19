package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

var version = "1.0.0"

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}

	var err error
	switch args[0] {
	case "generate":
		err = runGenerateCommand(args[1:], stdin, stdout, stderr)
	case "query":
		err = runQueryCommand(args[1:], stdout, stderr)
	case "auth":
		err = runAuthCommand(args[1:], stdin, stdout, stderr)
	case "models":
		err = writeJSON(stdout, map[string]any{"models": modelCatalog()})
	case "version", "--version", "-version":
		_, err = fmt.Fprintln(stdout, version)
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}

	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	var structured *structuredError
	if errors.As(err, &structured) {
		_ = writeJSON(stdout, structured.Output)
		return 1
	}
	_ = writeJSON(stdout, map[string]any{
		"status": "error",
		"error":  err.Error(),
	})
	return 1
}

func runGenerateCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("generate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	requestPath := flags.String("request", "", "path to a UTF-8 JSON request file, or - for stdin")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), " "))
	}
	if strings.TrimSpace(*requestPath) == "" {
		return errors.New("--request is required")
	}

	request, err := readGenerateRequest(*requestPath, stdin)
	if err != nil {
		return err
	}
	if err := request.setDefaultsAndValidate(); err != nil {
		return err
	}

	client, err := authenticatedClient(stderr)
	if err != nil {
		return err
	}

	timeout := time.Duration(request.TimeoutSeconds) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	result, err := executeGeneration(ctx, client, request, time.Duration(request.PollIntervalSeconds)*time.Second)
	if err != nil {
		if result.TaskID != "" {
			result.Status = "error"
			result.Error = err.Error()
			return &structuredError{Output: result, Err: err}
		}
		return err
	}
	return writeJSON(stdout, result)
}

func runQueryCommand(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("query", flag.ContinueOnError)
	flags.SetOutput(stderr)
	taskID := flags.String("task-id", "", "audio task ID to query")
	outputDir := flags.String("output-dir", "", "directory for downloaded results")
	timeoutSeconds := flags.Int("timeout-seconds", defaultTimeout, "maximum seconds to wait")
	pollIntervalSeconds := flags.Int("poll-interval-seconds", defaultPollInterval, "polling interval in seconds")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), " "))
	}
	if strings.TrimSpace(*taskID) == "" {
		return errors.New("--task-id is required")
	}
	if *timeoutSeconds < 30 || *timeoutSeconds > 7200 {
		return errors.New("timeout_seconds must be between 30 and 7200")
	}
	if *pollIntervalSeconds < 1 || *pollIntervalSeconds > 60 {
		return errors.New("poll_interval_seconds must be between 1 and 60")
	}

	client, err := authenticatedClient(stderr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*timeoutSeconds)*time.Second)
	defer cancel()
	result, err := executeQuery(ctx, client, strings.TrimSpace(*taskID), *outputDir, time.Duration(*pollIntervalSeconds)*time.Second)
	if err != nil {
		if result.TaskID != "" {
			result.Status = "error"
			result.Error = err.Error()
			return &structuredError{Output: result, Err: err}
		}
		return err
	}
	return writeJSON(stdout, result)
}

func authenticatedClient(stderr io.Writer) (*APIClient, error) {
	apiKey, source, err := loadAPIKey()
	if err != nil {
		return nil, err
	}
	if apiKey == "" {
		return nil, errors.New("Bamboo Canvas API key is not configured; set BAMBOO_CANVAS_API_KEY or run auth set-key")
	}
	fmt.Fprintf(stderr, "Authentication: %s\n", source)

	baseURL := strings.TrimSpace(os.Getenv("BAMBOO_CANVAS_API_URL"))
	if baseURL == "" {
		baseURL = defaultAPIBaseURL
	}
	return newAPIClient(baseURL, apiKey, stderr)
}

type structuredError struct {
	Output any
	Err    error
}

func (err *structuredError) Error() string {
	return err.Err.Error()
}

func (err *structuredError) Unwrap() error {
	return err.Err
}

func readGenerateRequest(path string, stdin io.Reader) (GenerateRequest, error) {
	var reader io.Reader
	var file *os.File
	if path == "-" {
		reader = stdin
	} else {
		opened, err := os.Open(path)
		if err != nil {
			return GenerateRequest{}, fmt.Errorf("open request file: %w", err)
		}
		file = opened
		defer file.Close()
		reader = file
	}

	decoder := json.NewDecoder(io.LimitReader(reader, 2<<20))
	decoder.DisallowUnknownFields()
	var request GenerateRequest
	if err := decoder.Decode(&request); err != nil {
		return GenerateRequest{}, fmt.Errorf("decode request JSON: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return GenerateRequest{}, errors.New("request JSON must contain exactly one object")
		}
		return GenerateRequest{}, fmt.Errorf("decode request JSON: %w", err)
	}
	return request, nil
}

func writeJSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func printUsage(writer io.Writer) {
	fmt.Fprintln(writer, "Bamboo Canvas audio generation CLI")
	fmt.Fprintln(writer, "Usage:")
	fmt.Fprintln(writer, "  bamboo-audio generate --request <request.json>")
	fmt.Fprintln(writer, "  bamboo-audio query --task-id <task_id>")
	fmt.Fprintln(writer, "  bamboo-audio auth set-key")
	fmt.Fprintln(writer, "  bamboo-audio auth status")
	fmt.Fprintln(writer, "  bamboo-audio auth clear-key")
	fmt.Fprintln(writer, "  bamboo-audio models")
	fmt.Fprintln(writer, "  bamboo-audio version")
}
