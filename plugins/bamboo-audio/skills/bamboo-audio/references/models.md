# Bamboo Canvas audio models

Use exactly one of these model IDs. There is no default: if the user does not make speech, music, or sound effects obvious, ask before submitting.

Always send `auto_translate` explicitly. Do not send `prompt_final`.

## Models

| Model | Use | `auto_translate` | Notes |
| --- | --- | --- | --- |
| `index-tts` | Speech, narration, dubbing, voice cloning | `false` | Built-in voice or a local/remote reference clip |
| `suno-v5.5` | Songs, background music, lyrics | `false` | May return multiple tracks; download all of them |
| `text-to-sound-v2` | Sound effects and ambience | `true` | Duration 0.5-30 seconds; billed for at least 2 seconds |

## `index-tts`

Modes: `voice` or `reference`. If `spk_audio_url` is present and `mode` is omitted, the CLI uses `reference`. Otherwise it uses `voice`.

Built-in voices: `jack_cheng`, `sales_voice`, `crystla_liu`, `stephen_chow`, `xiaoyueyue`, `mkas`, `entertain`, `novel`, `movie`. The default voice is `jack_cheng`. Custom IDs such as `uspeech:xxx` are also accepted.

Voice mode params: `mode`, `voice` only. Do not send `speed`, `gain`, or other reference-only fields.

Reference mode required: `spk_audio_url`. Optional: `emo_audio_url`, `emo_control_method`, `emo_alpha`, `emo_text`, `emo_vec` (8 numbers), `sample_rate`, `speed`, `gain`, `interval_silence`, `use_random`.

Local `spk_audio_url` / `emo_audio_url` files are uploaded through `/audio/upload`. Supported extensions: `wav`, `mp3`, `mpeg`, `ogg`, `flac`, `m4a`, `aac`. Maximum size: 20MB. Uploads are stored in the user's audio asset library.

## `suno-v5.5`

Inspiration mode (`mode: inspiration`, default): put the description in `prompt_original`. Optional: `gpt_description_prompt`, `tags`, `title`, `make_instrumental`. Do not send `params.prompt`.

Custom lyrics (`mode: custom`): put lyrics in `params.prompt` and also copy them to `prompt_original`. Lyrics may be empty when `make_instrumental` is `true`.

## `text-to-sound-v2`

Required: `params.duration_seconds` between `0.5` and `30`. If the user does not specify a duration, write `8`.

Optional defaults filled by the CLI when omitted: `prompt_influence=0.3`, `output_format=mp3_44100_96`. `loop` defaults to false when omitted.

Allowed `output_format` values: `mp3_22050_32`, `mp3_24000_48`, `mp3_44100_32`, `mp3_44100_96`, `mp3_44100_128`, `mp3_44100_192`.

## Request schema

```json
{
  "model": "index-tts | suno-v5.5 | text-to-sound-v2",
  "prompt_original": "string",
  "auto_translate": false,
  "params": {},
  "output_dir": "/absolute/generated-audio/bamboo",
  "timeout_seconds": 1080,
  "poll_interval_seconds": 2
}
```

Omit unused optional fields. The CLI rejects unknown top-level fields and unknown `params` keys.
