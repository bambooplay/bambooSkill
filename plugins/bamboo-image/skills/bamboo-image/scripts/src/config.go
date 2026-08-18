package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type storedConfig struct {
	APIKey string `json:"api_key"`
}

func runAuthCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) != 1 {
		return errors.New("auth requires exactly one subcommand: set-key, status, or clear-key")
	}
	switch args[0] {
	case "set-key":
		fmt.Fprintln(stderr, "Paste the Bamboo Canvas API key, then press Enter:")
		raw, err := bufio.NewReader(io.LimitReader(stdin, 64<<10)).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("read API key: %w", err)
		}
		apiKey := strings.TrimSpace(raw)
		if err := validateAPIKey(apiKey); err != nil {
			return err
		}
		path, err := saveAPIKey(apiKey)
		if err != nil {
			return err
		}
		return writeJSON(stdout, map[string]any{
			"status":      "configured",
			"config_file": path,
		})
	case "status":
		apiKey, source, err := loadAPIKey()
		if err != nil {
			return err
		}
		return writeJSON(stdout, map[string]any{
			"configured": apiKey != "",
			"source":     source,
		})
	case "clear-key":
		path, err := clearAPIKey()
		if err != nil {
			return err
		}
		return writeJSON(stdout, map[string]any{
			"status":      "cleared",
			"config_file": path,
		})
	default:
		return fmt.Errorf("unknown auth subcommand %q", args[0])
	}
}

func loadAPIKey() (apiKey, source string, err error) {
	if envAPIKey := strings.TrimSpace(os.Getenv("BAMBOO_CANVAS_API_KEY")); envAPIKey != "" {
		if err := validateAPIKey(envAPIKey); err != nil {
			return "", "BAMBOO_CANVAS_API_KEY", fmt.Errorf("invalid BAMBOO_CANVAS_API_KEY: %w", err)
		}
		return envAPIKey, "BAMBOO_CANVAS_API_KEY", nil
	}

	path, err := configPath()
	if err != nil {
		return "", "none", err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", "none", nil
	}
	if err != nil {
		return "", "none", fmt.Errorf("read API key config: %w", err)
	}
	var config storedConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return "", "none", fmt.Errorf("decode API key config: %w", err)
	}
	apiKey = strings.TrimSpace(config.APIKey)
	if apiKey == "" {
		return "", "none", nil
	}
	if err := validateAPIKey(apiKey); err != nil {
		return "", path, fmt.Errorf("invalid API key in config: %w", err)
	}
	return apiKey, path, nil
}

func saveAPIKey(apiKey string) (string, error) {
	if err := validateAPIKey(apiKey); err != nil {
		return "", err
	}
	path, err := configPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create config directory: %w", err)
	}
	_ = os.Chmod(dir, 0o700)

	data, err := json.Marshal(storedConfig{APIKey: apiKey})
	if err != nil {
		return "", fmt.Errorf("encode API key config: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return "", fmt.Errorf("create temporary API key config: %w", err)
	}
	tempPath := temp.Name()
	committed := false
	defer func() {
		_ = temp.Close()
		if !committed {
			_ = os.Remove(tempPath)
		}
	}()
	if err := temp.Chmod(0o600); err != nil {
		return "", fmt.Errorf("secure temporary API key config: %w", err)
	}
	if _, err := temp.Write(append(data, '\n')); err != nil {
		return "", fmt.Errorf("write API key config: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return "", fmt.Errorf("sync API key config: %w", err)
	}
	if err := temp.Close(); err != nil {
		return "", fmt.Errorf("close API key config: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return "", fmt.Errorf("replace API key config: %w", err)
	}
	committed = true
	_ = os.Chmod(path, 0o600)
	return path, nil
}

func clearAPIKey() (string, error) {
	path, err := configPath()
	if err != nil {
		return "", err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("remove API key config: %w", err)
	}
	return path, nil
}

func validateAPIKey(apiKey string) error {
	const prefix = "sk-bamboo-"
	if apiKey == "" {
		return errors.New("API key cannot be empty")
	}
	if strings.ContainsAny(apiKey, "\r\n\t ") {
		return errors.New("API key cannot contain whitespace")
	}
	if !strings.HasPrefix(apiKey, prefix) {
		return errors.New("API key must start with sk-bamboo-")
	}
	secret, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(apiKey, prefix))
	if err != nil || len(secret) != 32 {
		return errors.New("API key has an invalid format")
	}
	return nil
}

func configPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("BAMBOO_CANVAS_CONFIG")); override != "" {
		absolute, err := filepath.Abs(override)
		if err != nil {
			return "", fmt.Errorf("resolve BAMBOO_CANVAS_CONFIG: %w", err)
		}
		return absolute, nil
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find user config directory: %w", err)
	}
	return filepath.Join(root, "BambooImage", "config.json"), nil
}
