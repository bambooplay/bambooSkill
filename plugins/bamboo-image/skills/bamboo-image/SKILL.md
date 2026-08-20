---
name: bamboo-image
description: Generate, edit, remove backgrounds from, or split image layers through the Bamboo Canvas image API. Use when the user explicitly asks for Bamboo Canvas, the company Canvas/NanoBanana image service, or $bamboo-image, including requests with local reference images or image URLs. Do not use for generic image generation when Bamboo Canvas was not requested.
---

# Bamboo Image

Use the bundled native CLI to submit exactly one Bamboo Canvas image task, upload any local references, wait for completion, download every result, and show the downloaded images in Codex.

## Safety and authorization

- Treat an explicit request to generate or edit an image as authorization for one potentially billed task.
- Never submit extra variants, retries, or exploratory generations without the user's approval.
- Do not retry an ambiguous `/image/generate` failure: the server may already have accepted and billed the task. Report the error and any known task ID.
- Polling and result downloads are safe to retry. Never repeat or expose the API key in shell arguments, logs, JSON request files, commentary, or final responses.
- Do not call the production service merely to test the Skill.

## Runtime selection

The user does not need Python, Go, Node.js, or a package manager. Use the launcher that matches the host:

- macOS: `scripts/run.sh`
- Linux: `scripts/run.sh`
- Windows PowerShell: `scripts/run.ps1`

The launchers select a bundled binary for macOS, Linux, or Windows on arm64/amd64. If the current OS or CPU is unsupported, report it instead of trying to install a runtime.

## Authentication

The CLI accepts only Bamboo Canvas API keys beginning with `sk-bamboo-`. It reads `BAMBOO_CANVAS_API_KEY` first, then its private user config. It does not accept login JWTs or `BAMBOO_CANVAS_TOKEN`. Never ask for or accept an LDAP password in chat.

When the user explicitly invokes `$bamboo-image` and supplies an API key or asks to configure one:

1. Do not quote, summarize, or otherwise repeat the key.
2. Start `scripts/run.sh auth set-key` on macOS/Linux or `scripts/run.ps1 auth set-key` on Windows without putting the key in the command or environment. Use a non-TTY process and deliver the key plus a newline through standard input so it cannot appear in the process list or terminal echo.
3. Report only that configuration succeeded and where it was stored. Remind the user once that the original key remains in the chat history.
4. If the same message also requests an image task, continue with that one authorized task after configuration.

Do not save a key merely because a matching string appears outside an explicit Bamboo Image configuration or generation request.

If authentication is missing, tell the user to create an API key from the Bamboo Canvas **API Keys** page, then either explicitly provide it to `$bamboo-image`, set `BAMBOO_CANVAS_API_KEY`, or run `auth set-key` locally and paste it into that terminal prompt. Use `auth status` to check configuration and `auth clear-key` to remove the stored key; neither command prints the key.

## Prepare the request

Read [references/models.md](references/models.md) when choosing a non-default model or model-specific parameters. When the user directly specifies `Nanobanana 2`, `Nano Banana 2 Lite`, `Nanobanana Pro`, or a documented spacing/capitalization variant, normalize it using the alias table before creating the request. Write only the exact API model ID into the JSON. Do not ask the user to provide the ID, and do not guess unrecognized model names.

For image generation and prompt-driven edits, read [references/prompting.md](references/prompting.md) before writing the request JSON. It explains how to preserve the user's intent, structure a useful prompt, label reference-image roles, and state edit invariants. When a concrete starting point would help for a common asset or edit type, also read [references/prompt-recipes.md](references/prompt-recipes.md). Treat those recipes as examples, not permission to invent content the user did not request. Skip both prompt references for models whose prompt is ignored, such as `RMBG-2.0` and `Qwen-Image-Layered`.

Defaults:

- `model`: `gemini-3.1-flash-image-preview`
- `aspect_ratio`: `1:1`
- `resolution`: `1K`
- `size`: `1024x1024`
- `thinking_level`: `off`
- polling timeout: 1200 seconds

Reference images can be absolute local paths or `http`/`https` URLs. For a Codex image attachment, use the real local attachment path exposed in the conversation. If no usable local path is available, ask the user to save the attachment in the workspace or provide its absolute path; never invent a path. The CLI uploads local files automatically and passes remote URLs through unchanged.

Keep execution controls out of the prompt when the request schema has a dedicated field for them. Put the model, aspect ratio, resolution, fixed pixel size, thinking level, layer count, and Midjourney controls in JSON. Within the prompt, describe only their visual consequence when that adds information, such as `wide website hero with room for copy`.

Create a UTF-8 JSON request file with a filesystem editing tool. Do not interpolate the user's prompt into a shell command. Use this shape:

```json
{
  "prompt": "Turn the subject into a watercolor illustration",
  "model": "gemini-3.1-flash-image-preview",
  "references": ["/absolute/path/reference.png"],
  "aspect_ratio": "1:1",
  "resolution": "1K",
  "thinking_level": "off",
  "output_dir": "/absolute/path/generated-images/bamboo"
}
```

The CLI rejects unknown JSON fields so parameter typos cannot silently change a billed request.

## Generate and display results

Run one of:

```sh
./scripts/run.sh generate --request /absolute/path/request.json
```

```powershell
& .\scripts\run.ps1 generate --request C:\absolute\path\request.json
```

Progress is written to stderr. The final stdout value is JSON containing `task_id`, `remote_urls`, and absolute `local_files`.

After success:

1. Report the model and task ID.
2. Render every downloaded image using Markdown with its absolute path, for example `![Bamboo image result](/absolute/path/result-1.png)`. Link non-image artifacts such as ZIP files normally.
3. Include remote result links as a fallback.
4. Keep the request JSON until the user has reviewed the result; it is a reproducibility record and contains no credentials.

If the task fails, report the API message without automatically submitting another task. If downloading fails after generation succeeds, preserve and return the remote URLs.

## Maintenance

Source code is in `scripts/src`. Rebuild all six binaries after changing it, then run the Go tests and validate this Skill. End-user execution must continue to work without a locally installed runtime.
