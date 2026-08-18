package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	defaultModel        = "gemini-3.1-flash-image-preview"
	defaultAPIBaseURL   = "https://canvas-api.zhuziplay.com"
	defaultAspectRatio  = "1:1"
	defaultResolution   = "1K"
	defaultFluxSize     = "1024x1024"
	defaultTimeout      = 1200
	defaultPollInterval = 2
)

var promptImageMentionPattern = regexp.MustCompile(`@图片(\d+)`)

type GenerateRequest struct {
	Prompt              string    `json:"prompt,omitempty"`
	Model               string    `json:"model,omitempty"`
	References          []string  `json:"references,omitempty"`
	AspectRatio         string    `json:"aspect_ratio,omitempty"`
	Resolution          string    `json:"resolution,omitempty"`
	Size                string    `json:"size,omitempty"`
	ThinkingLevel       string    `json:"thinking_level,omitempty"`
	Layers              *int      `json:"layers,omitempty"`
	MJParams            *MJParams `json:"mj_params,omitempty"`
	OutputDir           string    `json:"output_dir,omitempty"`
	TimeoutSeconds      int       `json:"timeout_seconds,omitempty"`
	PollIntervalSeconds int       `json:"poll_interval_seconds,omitempty"`
}

type MJParams struct {
	NegativePrompt  string `json:"negative_prompt,omitempty"`
	Chaos           *int   `json:"chaos,omitempty"`
	Quality         string `json:"quality,omitempty"`
	Stylize         *int   `json:"stylize,omitempty"`
	Weird           *int   `json:"weird,omitempty"`
	Raw             *bool  `json:"raw,omitempty"`
	Tile            *bool  `json:"tile,omitempty"`
	HD              *bool  `json:"hd,omitempty"`
	ImageRefEnabled bool   `json:"image_ref_enabled,omitempty"`
	ImageIndex      *int   `json:"image_index,omitempty"`
	IW              *int   `json:"iw,omitempty"`
	SrefEnabled     bool   `json:"sref_enabled,omitempty"`
	SrefIndex       *int   `json:"sref_index,omitempty"`
	SW              *int   `json:"sw,omitempty"`
	SV              *int   `json:"sv,omitempty"`
	OrefEnabled     bool   `json:"oref_enabled,omitempty"`
	OrefIndex       *int   `json:"oref_index,omitempty"`
	OW              *int   `json:"ow,omitempty"`
}

type ModelInfo struct {
	ID         string `json:"id"`
	Capability string `json:"capability"`
}

func modelCatalog() []ModelInfo {
	return []ModelInfo{
		{defaultModel, "general generation and reference-image editing"},
		{"gemini-3.1-flash-lite-image", "fast general generation and editing"},
		{"gemini-3-pro-image-preview", "high-end general generation and editing"},
		{"gpt-image-fast", "fast generation and editing"},
		{"gpt-image-2", "general generation and editing"},
		{"seedream-v5-pro", "general generation and editing"},
		{"midjourney-v7", "Midjourney generation with advanced controls"},
		{"midjourney-v82", "Midjourney V8.2 generation"},
		{"FLUX.2-klein-9B", "fixed-size generation and single-reference editing"},
		{"RMBG-2.0", "background removal"},
		{"Qwen-Image-Layered", "image layer splitting"},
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
	request.Prompt = strings.TrimSpace(request.Prompt)
	request.Model = strings.TrimSpace(request.Model)
	if request.Model == "" {
		request.Model = defaultModel
	}
	if request.AspectRatio == "" {
		request.AspectRatio = defaultAspectRatio
	}
	if request.Resolution == "" {
		request.Resolution = defaultResolution
	}
	if request.Size == "" {
		request.Size = defaultFluxSize
	}
	if request.ThinkingLevel == "" {
		request.ThinkingLevel = "off"
	}
	if request.TimeoutSeconds == 0 {
		request.TimeoutSeconds = defaultTimeout
	}
	if request.PollIntervalSeconds == 0 {
		request.PollIntervalSeconds = defaultPollInterval
	}
	for index := range request.References {
		request.References[index] = strings.TrimSpace(request.References[index])
	}

	if !supportedModel(request.Model) {
		return fmt.Errorf("unsupported model %q; run models to list supported IDs", request.Model)
	}
	if !stringIn(request.AspectRatio, "Auto", "1:1", "1:4", "4:1", "1:8", "8:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "9:21", "16:9", "21:9") {
		return fmt.Errorf("unsupported aspect_ratio %q", request.AspectRatio)
	}
	if !stringIn(request.Resolution, "512px", "1K", "2K", "4K") {
		return fmt.Errorf("unsupported resolution %q", request.Resolution)
	}
	if !stringIn(request.Size, "1024x1024", "1024x768", "768x1024", "1024x576", "576x1024", "1024x640", "640x1024") {
		return fmt.Errorf("unsupported size %q", request.Size)
	}
	if !stringIn(request.ThinkingLevel, "off", "minimal", "high") {
		return fmt.Errorf("unsupported thinking_level %q", request.ThinkingLevel)
	}
	if request.TimeoutSeconds < 30 || request.TimeoutSeconds > 7200 {
		return errors.New("timeout_seconds must be between 30 and 7200")
	}
	if request.PollIntervalSeconds < 1 || request.PollIntervalSeconds > 60 {
		return errors.New("poll_interval_seconds must be between 1 and 60")
	}
	if request.Model == "RMBG-2.0" || request.Model == "Qwen-Image-Layered" {
		if len(request.References) == 0 {
			return fmt.Errorf("model %s requires at least one reference image", request.Model)
		}
	} else if request.Prompt == "" && len(request.References) == 0 {
		return errors.New("prompt or at least one reference image is required")
	}
	if request.Model == "midjourney-v82" && request.Prompt == "" {
		return errors.New("midjourney-v82 requires a non-empty prompt")
	}
	if request.Layers != nil && (*request.Layers < 1 || *request.Layers > 32) {
		return errors.New("layers must be between 1 and 32")
	}
	if err := validateReferences(request.References); err != nil {
		return err
	}
	if err := validateMJParams(request.Model, request.MJParams, len(request.References)); err != nil {
		return err
	}
	return nil
}

func validateReferences(references []string) error {
	for index, reference := range references {
		reference = strings.TrimSpace(reference)
		if reference == "" {
			return fmt.Errorf("references[%d] cannot be empty", index)
		}
		if isRemoteReference(reference) {
			continue
		}
		info, err := os.Stat(reference)
		if err != nil {
			return fmt.Errorf("reference %q: %w", reference, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("reference %q is not a regular file", reference)
		}
	}
	return nil
}

func validateMJParams(model string, params *MJParams, referenceCount int) error {
	if params == nil {
		return nil
	}
	if model != "midjourney-v7" && model != "midjourney-v82" {
		return fmt.Errorf("mj_params is only valid for Midjourney models, not %s", model)
	}
	if params.Chaos != nil && (*params.Chaos < 0 || *params.Chaos > 100) {
		return errors.New("mj_params.chaos must be between 0 and 100")
	}
	if params.Stylize != nil && (*params.Stylize < 0 || *params.Stylize > 1000) {
		return errors.New("mj_params.stylize must be between 0 and 1000")
	}
	if params.Weird != nil && (*params.Weird < 0 || *params.Weird > 3000) {
		return errors.New("mj_params.weird must be between 0 and 3000")
	}
	if params.Quality != "" && !stringIn(params.Quality, "1", "2", "4") {
		return errors.New("mj_params.quality must be 1, 2, or 4")
	}
	for _, reference := range []struct {
		name    string
		enabled bool
		index   *int
	}{
		{"image_index", params.ImageRefEnabled, params.ImageIndex},
		{"sref_index", params.SrefEnabled, params.SrefIndex},
		{"oref_index", params.OrefEnabled, params.OrefIndex},
	} {
		if !reference.enabled {
			continue
		}
		value := 0
		if reference.index != nil {
			value = *reference.index
		} else if reference.name != "image_index" {
			return fmt.Errorf("mj_params.%s is required when its reference is enabled", reference.name)
		}
		if value < 0 || value >= referenceCount {
			return fmt.Errorf("mj_params.%s %d is outside references (length %d)", reference.name, value, referenceCount)
		}
	}
	if model == "midjourney-v82" && (params.OrefEnabled || params.NegativePrompt != "" || params.Tile != nil) {
		return errors.New("midjourney-v82 does not support negative_prompt, tile, or object reference parameters")
	}
	return nil
}

func buildGenerateForm(request GenerateRequest, uploadedReferences []string) (url.Values, error) {
	payload := url.Values{"model": {request.Model}}
	prompt := strings.TrimSpace(promptImageMentionPattern.ReplaceAllString(request.Prompt, "图片$1"))
	setPrompt := func() {
		if prompt != "" {
			payload.Set("prompt", prompt)
		}
	}
	firstReference := func() string {
		if len(uploadedReferences) > 0 {
			return uploadedReferences[0]
		}
		return ""
	}

	switch request.Model {
	case "FLUX.2-klein-9B":
		setPrompt()
		payload.Set("size", request.Size)
		if first := firstReference(); first != "" {
			payload.Set("imageUrl", first)
		}
	case "gpt-image-fast":
		setPrompt()
		if err := setJSONReferences(payload, uploadedReferences); err != nil {
			return nil, err
		}
	case "midjourney-v7", "midjourney-v82":
		setPrompt()
		if request.AspectRatio != "Auto" {
			payload.Set("aspectRatio", request.AspectRatio)
		}
		setMJForm(payload, request.Model, request.MJParams, uploadedReferences)
	case "Qwen-Image-Layered":
		payload.Set("imageUrl", firstReference())
		if request.Layers != nil {
			payload.Set("layers", strconv.Itoa(*request.Layers))
		}
	case "RMBG-2.0":
		payload.Set("imageUrl", firstReference())
	default:
		setPrompt()
		resolution := request.Resolution
		if request.Model == "gemini-3.1-flash-lite-image" {
			resolution = "1K"
		}
		payload.Set("resolution", strings.ToLower(resolution))
		if request.AspectRatio != "Auto" {
			payload.Set("aspectRatio", request.AspectRatio)
		}
		if err := setJSONReferences(payload, uploadedReferences); err != nil {
			return nil, err
		}
		if request.Model == defaultModel && request.ThinkingLevel != "off" {
			payload.Set("thinkingLevel", request.ThinkingLevel)
		}
		if request.Layers != nil {
			payload.Set("layers", strconv.Itoa(*request.Layers))
		}
	}
	return payload, nil
}

func setJSONReferences(payload url.Values, references []string) error {
	if len(references) == 0 {
		return nil
	}
	encoded, err := json.Marshal(references)
	if err != nil {
		return fmt.Errorf("encode image URLs: %w", err)
	}
	payload.Set("imageUrls", string(encoded))
	return nil
}

func setMJForm(payload url.Values, model string, params *MJParams, references []string) {
	if params == nil {
		if model == "midjourney-v82" {
			payload.Set("chaos", "0")
			payload.Set("hd", "false")
		}
		return
	}
	if model == "midjourney-v7" && params.NegativePrompt != "" {
		payload.Set("negativePrompt", params.NegativePrompt)
	}
	setString(payload, "quality", params.Quality)
	setInt(payload, "stylize", params.Stylize)
	setInt(payload, "weird", params.Weird)
	setBool(payload, "raw", params.Raw)
	if model == "midjourney-v7" {
		setBool(payload, "tile", params.Tile)
	}
	if params.ImageRefEnabled {
		index := 0
		if params.ImageIndex != nil {
			index = *params.ImageIndex
		}
		payload.Set("imageUrl", references[index])
		weight := 1
		if params.IW != nil {
			weight = *params.IW
		}
		payload.Set("iw", strconv.Itoa(weight))
	}
	if params.SrefEnabled && params.SrefIndex != nil {
		payload.Set("sref", references[*params.SrefIndex])
		setInt(payload, "sw", params.SW)
		setInt(payload, "sv", params.SV)
	}
	if model == "midjourney-v7" && params.OrefEnabled && params.OrefIndex != nil {
		payload.Set("oref", references[*params.OrefIndex])
		setInt(payload, "ow", params.OW)
	}
	if model == "midjourney-v82" {
		chaos := 0
		if params.Chaos != nil {
			chaos = *params.Chaos
		}
		payload.Set("chaos", strconv.Itoa(chaos))
		hd := false
		if params.HD != nil {
			hd = *params.HD
		}
		payload.Set("hd", strconv.FormatBool(hd))
	}
}

func setString(payload url.Values, key, value string) {
	if value != "" {
		payload.Set(key, value)
	}
}

func setInt(payload url.Values, key string, value *int) {
	if value != nil {
		payload.Set(key, strconv.Itoa(*value))
	}
}

func setBool(payload url.Values, key string, value *bool) {
	if value != nil {
		payload.Set(key, strconv.FormatBool(*value))
	}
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
		requested = filepath.Join(workingDirectory, "generated-images", "bamboo")
	}
	absolute, err := filepath.Abs(requested)
	if err != nil {
		return "", fmt.Errorf("resolve output_dir: %w", err)
	}
	return absolute, nil
}
