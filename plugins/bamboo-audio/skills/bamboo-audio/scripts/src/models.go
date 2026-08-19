package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	modelIndexTTS       = "index-tts"
	modelSuno           = "suno-v5.5"
	modelSFX            = "text-to-sound-v2"
	defaultAPIBaseURL   = "https://canvas-api.zhuziplay.com"
	defaultTimeout      = 1080
	defaultPollInterval = 2
	defaultVoice        = "jack_cheng"
	defaultSFXInfluence = 0.3
	defaultSFXFormat    = "mp3_44100_96"
	maxAudioUploadBytes = 20 << 20
)

type GenerateRequest struct {
	Model               string         `json:"model"`
	PromptOriginal      string         `json:"prompt_original"`
	AutoTranslate       *bool          `json:"auto_translate"`
	Params              map[string]any `json:"params"`
	OutputDir           string         `json:"output_dir,omitempty"`
	TimeoutSeconds      int            `json:"timeout_seconds,omitempty"`
	PollIntervalSeconds int            `json:"poll_interval_seconds,omitempty"`
}

type ModelInfo struct {
	ID         string `json:"id"`
	Capability string `json:"capability"`
}

var allowedParams = map[string]map[string]bool{
	modelIndexTTS: {
		"mode": true, "voice": true, "spk_audio_url": true, "emo_audio_url": true,
		"emo_control_method": true, "emo_alpha": true, "emo_text": true, "emo_vec": true,
		"sample_rate": true, "speed": true, "gain": true, "interval_silence": true, "use_random": true,
	},
	modelSuno: {
		"mode": true, "prompt": true, "gpt_description_prompt": true,
		"tags": true, "title": true, "make_instrumental": true,
	},
	modelSFX: {
		"duration_seconds": true, "loop": true, "prompt_influence": true, "output_format": true,
	},
}

var voiceOnlyTTSParams = map[string]bool{
	"mode":  true,
	"voice": true,
}

var audioExtensions = map[string]bool{
	".wav": true, ".mp3": true, ".mpeg": true, ".ogg": true, ".flac": true, ".m4a": true, ".aac": true,
}

var sfxOutputFormats = []string{
	"mp3_22050_32",
	"mp3_24000_48",
	"mp3_44100_32",
	"mp3_44100_96",
	"mp3_44100_128",
	"mp3_44100_192",
}

func modelCatalog() []ModelInfo {
	return []ModelInfo{
		{modelIndexTTS, "speech synthesis with built-in voices or a reference clip"},
		{modelSuno, "music and song generation; may return multiple tracks"},
		{modelSFX, "sound effects and ambient audio, 0.5-30 seconds"},
	}
}

func supportedModel(model string) bool {
	for _, item := range modelCatalog() {
		if item.ID == model {
			return true
		}
	}
	return false
}

func (request *GenerateRequest) setDefaultsAndValidate() error {
	request.Model = strings.TrimSpace(request.Model)
	request.PromptOriginal = strings.TrimSpace(request.PromptOriginal)
	if request.Params == nil {
		request.Params = map[string]any{}
	}
	trimStringParams(request.Params)
	if request.TimeoutSeconds == 0 {
		request.TimeoutSeconds = defaultTimeout
	}
	if request.PollIntervalSeconds == 0 {
		request.PollIntervalSeconds = defaultPollInterval
	}
	if request.Model == "" {
		return errors.New("model is required")
	}
	if !supportedModel(request.Model) {
		return fmt.Errorf("unsupported model %q; run models to list supported IDs", request.Model)
	}
	if request.AutoTranslate == nil {
		return errors.New("auto_translate is required")
	}
	if request.TimeoutSeconds < 30 || request.TimeoutSeconds > 7200 {
		return errors.New("timeout_seconds must be between 30 and 7200")
	}
	if request.PollIntervalSeconds < 1 || request.PollIntervalSeconds > 60 {
		return errors.New("poll_interval_seconds must be between 1 and 60")
	}
	if err := rejectUnknownParams(request.Model, request.Params); err != nil {
		return err
	}
	switch request.Model {
	case modelIndexTTS:
		return validateIndexTTS(request)
	case modelSuno:
		return validateSuno(request)
	case modelSFX:
		return validateSFX(request)
	default:
		return fmt.Errorf("unsupported model %q", request.Model)
	}
}

func validateIndexTTS(request *GenerateRequest) error {
	if request.PromptOriginal == "" {
		return errors.New("prompt_original is required for index-tts")
	}
	mode := paramString(request.Params, "mode")
	if mode == "" {
		if paramString(request.Params, "spk_audio_url") != "" {
			mode = "reference"
		} else {
			mode = "voice"
		}
		request.Params["mode"] = mode
	}
	switch mode {
	case "voice":
		for key := range request.Params {
			if !voiceOnlyTTSParams[key] {
				return fmt.Errorf("index-tts voice mode does not accept %s; use reference mode for those parameters", key)
			}
		}
		if paramString(request.Params, "voice") == "" {
			request.Params["voice"] = defaultVoice
		}
	case "reference":
		if _, exists := request.Params["voice"]; exists {
			return errors.New("index-tts reference mode does not accept voice")
		}
		if err := validateAudioRef(request.Params, "spk_audio_url", true); err != nil {
			return err
		}
		if err := validateAudioRef(request.Params, "emo_audio_url", false); err != nil {
			return err
		}
		if raw, exists := request.Params["emo_vec"]; exists {
			if err := validateEmoVec(raw); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unsupported index-tts mode %q", mode)
	}
	return nil
}

func validateSuno(request *GenerateRequest) error {
	mode := paramString(request.Params, "mode")
	if mode == "" {
		mode = "inspiration"
		request.Params["mode"] = mode
	}
	instrumental, hasInstrumental := boolParam(request.Params, "make_instrumental")
	if _, exists := request.Params["make_instrumental"]; exists && !hasInstrumental {
		return errors.New("params.make_instrumental must be a boolean")
	}
	lyrics := paramString(request.Params, "prompt")
	description := paramString(request.Params, "gpt_description_prompt")
	switch mode {
	case "inspiration":
		if _, exists := request.Params["prompt"]; exists {
			return errors.New("suno-v5.5 inspiration mode does not accept params.prompt; use prompt_original or gpt_description_prompt")
		}
		if request.PromptOriginal == "" && description == "" {
			return errors.New("prompt_original or params.gpt_description_prompt is required for suno-v5.5 inspiration mode")
		}
	case "custom":
		if request.PromptOriginal == "" && lyrics == "" && !instrumental {
			return errors.New("prompt_original or params.prompt is required for suno-v5.5 custom mode unless make_instrumental is true")
		}
	default:
		return fmt.Errorf("unsupported suno-v5.5 mode %q", mode)
	}
	return nil
}

func validateSFX(request *GenerateRequest) error {
	if request.PromptOriginal == "" {
		return errors.New("prompt_original is required for text-to-sound-v2")
	}
	duration, ok := floatParam(request.Params, "duration_seconds")
	if !ok {
		return errors.New("params.duration_seconds is required and must be a number between 0.5 and 30")
	}
	if duration < 0.5 || duration > 30 {
		return errors.New("params.duration_seconds must be between 0.5 and 30")
	}
	if _, exists := request.Params["loop"]; exists {
		if _, ok := boolParam(request.Params, "loop"); !ok {
			return errors.New("params.loop must be a boolean")
		}
	}
	if _, exists := request.Params["prompt_influence"]; exists {
		influence, ok := floatParam(request.Params, "prompt_influence")
		if !ok || influence < 0 || influence > 1 {
			return errors.New("params.prompt_influence must be a number between 0 and 1")
		}
	} else {
		request.Params["prompt_influence"] = defaultSFXInfluence
	}
	format := paramString(request.Params, "output_format")
	if format == "" {
		request.Params["output_format"] = defaultSFXFormat
	} else if !stringIn(format, sfxOutputFormats...) {
		return fmt.Errorf("unsupported params.output_format %q", format)
	}
	return nil
}

func rejectUnknownParams(model string, params map[string]any) error {
	allowed := allowedParams[model]
	for key := range params {
		if !allowed[key] {
			return fmt.Errorf("unsupported params.%s for model %s", key, model)
		}
	}
	return nil
}

func validateAudioRef(params map[string]any, key string, required bool) error {
	value := paramString(params, key)
	if value == "" {
		if required {
			return fmt.Errorf("params.%s is required", key)
		}
		return nil
	}
	if isRemoteReference(value) {
		return nil
	}
	info, err := os.Stat(value)
	if err != nil {
		return fmt.Errorf("params.%s %q: %w", key, value, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("params.%s %q is not a regular file", key, value)
	}
	if info.Size() > maxAudioUploadBytes {
		return fmt.Errorf("params.%s exceeds the 20MB upload limit", key)
	}
	ext := strings.ToLower(filepath.Ext(value))
	if !audioExtensions[ext] {
		return fmt.Errorf("params.%s has unsupported audio format %q", key, ext)
	}
	return nil
}

func validateEmoVec(raw any) error {
	values, ok := raw.([]any)
	if !ok {
		return errors.New("params.emo_vec must be an array of 8 numbers")
	}
	if len(values) != 8 {
		return errors.New("params.emo_vec must contain exactly 8 numbers")
	}
	for _, item := range values {
		if _, ok := floatFrom(item); !ok {
			return errors.New("params.emo_vec must contain exactly 8 numbers")
		}
	}
	return nil
}

func trimStringParams(params map[string]any) {
	for key, value := range params {
		if text, ok := value.(string); ok {
			params[key] = strings.TrimSpace(text)
		}
	}
}

func paramString(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	text, ok := params[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func boolParam(params map[string]any, key string) (bool, bool) {
	value, exists := params[key]
	if !exists {
		return false, false
	}
	flag, ok := value.(bool)
	return flag, ok
}

func floatParam(params map[string]any, key string) (float64, bool) {
	if params == nil {
		return 0, false
	}
	return floatFrom(params[key])
}

func floatFrom(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case jsonNumber:
		parsed, err := typed.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

// jsonNumber matches encoding/json.Number without forcing UseNumber in every decoder.
type jsonNumber interface {
	Float64() (float64, error)
}

func isRemoteReference(reference string) bool {
	parsed, err := url.Parse(reference)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func stringIn(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}

func resolveOutputRoot(requested string) (string, error) {
	if strings.TrimSpace(requested) == "" {
		workingDirectory, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("find working directory: %w", err)
		}
		requested = filepath.Join(workingDirectory, "generated-audio", "bamboo")
	}
	absolute, err := filepath.Abs(requested)
	if err != nil {
		return "", fmt.Errorf("resolve output_dir: %w", err)
	}
	return absolute, nil
}

func localAudioKeys() []string {
	return []string{"spk_audio_url", "emo_audio_url"}
}
