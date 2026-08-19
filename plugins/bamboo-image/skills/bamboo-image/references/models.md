# Bamboo Canvas models

The frontend and backend currently recognize the following exact model IDs. Prefer the default unless the user asks for a capability that requires another model.

## User-facing aliases

Users may directly specify these frontend model names. Match aliases case-insensitively and accept either `Nano Banana` or `Nanobanana` spelling, then write the exact model ID into the request JSON.

| User-facing alias | Exact model ID |
| --- | --- |
| `Nanobanana 2` (also `Nano Banana 2`) | `gemini-3.1-flash-image-preview` |
| `Nano Banana 2 Lite` (also `Nanobanana 2 Lite`) | `gemini-3.1-flash-lite-image` |
| `Nanobanana Pro` (also `Nano Banana Pro`) | `gemini-3-pro-image-preview` |

If the requested name is not an exact model ID or one of these aliases, report that it is unsupported instead of guessing.

## Exact model IDs

| Model | Primary use | Request notes |
| --- | --- | --- |
| `gemini-3.1-flash-image-preview` | General generation and reference-image editing | Default. Supports `aspect_ratio`, `resolution`, and `thinking_level` (`off`, `minimal`, `high`). |
| `gemini-3.1-flash-lite-image` | Faster general generation | Resolution is always submitted as `1k`; supports aspect ratio and references. |
| `gemini-3-pro-image-preview` | Higher-end general generation/editing | Supports aspect ratio, resolution, and references. |
| `gpt-image-fast` | Fast generation/editing | The Canvas frontend submits prompt and references only. |
| `gpt-image-2` | General generation/editing | Supports aspect ratio, resolution, and references. |
| `seedream-v5-pro` | General generation/editing | Supports aspect ratio, resolution, and references. |
| `midjourney-v7` | Stylized generation with Midjourney controls | Supports `mj_params`, including negative prompt, quality, stylize, weird, raw, tile, image reference, style reference, and object reference. |
| `midjourney-v82` | Midjourney V8.2 generation | Requires a non-empty prompt. Supports quality, stylize, weird, raw, image/style references, plus `chaos` and `hd`; `chaos=0` and `hd=false` are sent by default. |
| `FLUX.2-klein-9B` | Fixed-pixel-size generation or single-reference editing | Uses `size` such as `1024x1024`; only the first reference is used. |
| `RMBG-2.0` | Background removal | Requires a reference; only the first reference is used. Prompt is ignored. |
| `Qwen-Image-Layered` | Split an image into layers | Requires a reference; only the first reference is used. Set `layers` when the user specifies a count. Prompt is ignored. |

## Full request schema

```json
{
  "prompt": "string",
  "model": "exact model ID",
  "references": ["absolute local path or http(s) URL"],
  "aspect_ratio": "Auto | 1:1 | 16:9 | ...",
  "resolution": "1K | 2K | 4K",
  "size": "1024x1024",
  "thinking_level": "off | minimal | high",
  "layers": 4,
  "mj_params": {
    "negative_prompt": "string",
    "chaos": 0,
    "quality": "1 | 2 | 4",
    "stylize": 100,
    "weird": 0,
    "raw": false,
    "tile": false,
    "hd": false,
    "image_ref_enabled": true,
    "image_index": 0,
    "iw": 1,
    "sref_enabled": true,
    "sref_index": 1,
    "sw": 100,
    "sv": 6,
    "oref_enabled": true,
    "oref_index": 2,
    "ow": 100
  },
  "output_dir": "/absolute/output/root",
  "timeout_seconds": 1200,
  "poll_interval_seconds": 2
}
```

Fields not needed for the chosen model should be omitted. Reference indexes are zero-based positions in `references`. Local references are uploaded in array order.

The CLI normalizes prompt mentions such as `@图片1` to `图片1`, matching the Canvas frontend before submission.
