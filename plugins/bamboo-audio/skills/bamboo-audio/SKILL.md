---
name: bamboo-audio
description: Generate speech, music, or sound effects through the Bamboo Canvas audio API. Use when the user explicitly asks for Bamboo Canvas audio, the company Canvas audio service, or $bamboo-audio, including requests with local reference audio. Do not use for generic audio generation when Bamboo Canvas was not requested.
---

# Bamboo Audio

Use the bundled native CLI to submit exactly one Bamboo Canvas audio task, upload any local reference audio, wait for completion, download every result, and show the downloaded audio in Codex.

This Skill is self-contained. Do not tell the user to install `$bamboo-image` first.

## Safety and authorization

- Treat an explicit request to generate audio as authorization for one potentially billed task.
- Never submit extra variants, retries, or exploratory generations without the user's approval.
- Do not retry an ambiguous `/audio/generate` failure: the server may already have accepted and billed the task. Report the error and any known task ID.
- Polling, `query`, and result downloads are safe to retry. Never repeat or expose the API key in shell arguments, logs, JSON request files, commentary, or final responses.
- Do not call the production service merely to test the Skill.

## Runtime selection

The user does not need Python, Go, Node.js, or a package manager. Use the launcher that matches the host:

- macOS: `scripts/run.sh`
- Linux: `scripts/run.sh`
- Windows PowerShell: `scripts/run.ps1`

The launchers select a bundled binary for macOS, Linux, or Windows on arm64/amd64. If the current OS or CPU is unsupported, report it instead of trying to install a runtime.

## Authentication

The CLI accepts only Bamboo Canvas API keys beginning with `sk-bamboo-`. It reads `BAMBOO_CANVAS_API_KEY` first, then the local Bamboo Canvas config. It does not accept login JWTs or `BAMBOO_CANVAS_TOKEN`. Never ask for or accept an LDAP password in chat.

When the user explicitly invokes `$bamboo-audio` and supplies an API key or asks to configure one:

1. Do not quote, summarize, or otherwise repeat the key.
2. Start `scripts/run.sh auth set-key` on macOS/Linux or `scripts/run.ps1 auth set-key` on Windows without putting the key in the command or environment. Use a non-TTY process and deliver the key plus a newline through standard input so it cannot appear in the process list or terminal echo.
3. Report only that configuration succeeded and where it was stored. Remind the user once that the original key remains in the chat history.
4. If the same message also requests an audio task, continue with that one authorized task after configuration.

Do not save a key merely because a matching string appears outside an explicit Bamboo Audio configuration or generation request.

If authentication is missing, tell the user to create an API key from the Bamboo Canvas **API Keys** page, then either explicitly provide it to `$bamboo-audio`, set `BAMBOO_CANVAS_API_KEY`, or run `auth set-key` locally and paste it into that terminal prompt. Use `auth status` to check configuration and `auth clear-key` to remove the stored key; neither command prints the key.

The key is stored in the local Bamboo Canvas config (`BambooImage/config.json`). Users who later install `$bamboo-image` can reuse the same key without configuring it again.

## Choose a model

Read [references/models.md](references/models.md) before filling model-specific parameters.

Map the user's request to exactly one model:

- Speech, narration, dubbing, character voice, or cloning a reference clip → `index-tts`
- Music, song, melody, lyrics, or background music → `suno-v5.5`
- Sound effects, rain, explosions, ambience, or sound design → `text-to-sound-v2`

If the user only says "generate audio" and does not specify speech, music, or sound effects, ask which model to use. Do not submit a billed task until the model is clear.

Always send `auto_translate` explicitly:

- `index-tts`: `false`
- `suno-v5.5`: `false`
- `text-to-sound-v2`: `true`

Do not send `prompt_final`. Leave that field out of the request JSON.

## Prepare the request

Reference audio can be absolute local paths or `http`/`https` URLs. For a Codex audio attachment, use the real local attachment path exposed in the conversation. If no usable local path is available, ask the user to save the attachment in the workspace or provide its absolute path; never invent a path. The CLI uploads local `spk_audio_url` and `emo_audio_url` files automatically and passes remote URLs through unchanged.

Create a UTF-8 JSON request file with a filesystem editing tool. Do not interpolate the user's prompt into a shell command.

Voice synthesis:

```json
{
  "model": "index-tts",
  "prompt_original": "欢迎来到上海",
  "auto_translate": false,
  "params": {
    "mode": "voice",
    "voice": "jack_cheng"
  },
  "output_dir": "/absolute/path/generated-audio/bamboo"
}
```

Reference-clip cloning:

```json
{
  "model": "index-tts",
  "prompt_original": "欢迎来到上海",
  "auto_translate": false,
  "params": {
    "mode": "reference",
    "spk_audio_url": "/absolute/path/voice.wav"
  },
  "output_dir": "/absolute/path/generated-audio/bamboo"
}
```

Music:

```json
{
  "model": "suno-v5.5",
  "prompt_original": "A sentimental song about leaving home",
  "auto_translate": false,
  "params": {
    "mode": "inspiration",
    "tags": "pop, ballad, emotional",
    "title": "离乡",
    "make_instrumental": false
  },
  "output_dir": "/absolute/path/generated-audio/bamboo"
}
```

Sound effects. If the user does not specify a duration, use `8`:

```json
{
  "model": "text-to-sound-v2",
  "prompt_original": "Rainy Shanghai street at night, distant cars and neon buzz",
  "auto_translate": true,
  "params": {
    "duration_seconds": 8,
    "loop": false,
    "prompt_influence": 0.3,
    "output_format": "mp3_44100_96"
  },
  "output_dir": "/absolute/path/generated-audio/bamboo"
}
```

The CLI rejects unknown JSON fields and unknown `params` keys so typos cannot silently change a billed request. Do not send `speed` or `gain` in `index-tts` voice mode.

## Generate and display results

Run one of:

```sh
./scripts/run.sh generate --request /absolute/path/request.json
```

```powershell
& .\scripts\run.ps1 generate --request C:\absolute\path\request.json
```

Progress is written to stderr. The final stdout value is JSON containing `task_id`, `remote_urls`, `local_files`, and `cost`.

After success:

1. Report the model, task ID, and cost.
2. Render every downloaded audio file using Markdown with its absolute path, for example `![Bamboo audio result](/absolute/path/result-1.mp3)`.
3. Include remote result links as a fallback.
4. Keep the request JSON until the user has reviewed the result; it is a reproducibility record and contains no credentials.

If the task fails, report the API message without automatically submitting another task. If downloading fails after generation succeeds, preserve and return the remote URLs.

If generation times out after a task ID is known, resume with `query` instead of submitting again:

```sh
./scripts/run.sh query --task-id TASK_ID --output-dir /absolute/path/generated-audio/bamboo
```

## Maintenance

Source code is in `scripts/src`. Rebuild all six binaries after changing it, then run the Go tests and validate this Skill. End-user execution must continue to work without a locally installed runtime.
