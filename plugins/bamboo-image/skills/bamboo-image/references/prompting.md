# Prompting Bamboo Image

Use this guide for prompt-driven generation and edits. The goal is to turn the user's request into a concise production brief while preserving their choices. Do not use it for `RMBG-2.0` or `Qwen-Image-Layered`, whose prompts are ignored.

## Preserve the request

- If the user already supplied a detailed prompt, clean up its structure without adding creative requirements.
- If the request is broad, add only details that materially improve the result: framing, intended use, practical layout, or scene specificity implied by the request.
- Do not invent characters, props, brand colors, slogans, story beats, or arbitrary left/right placement.
- Keep exact text in the user's language unless they ask for translation.

## Build the prompt

For simple tasks, a direct sentence plus constraints is enough. For complex tasks, use only the relevant lines from this scaffold:

```text
Primary request: <the requested outcome>
Asset type: <where or how the image will be used>
Reference roles: <Image 1: edit target; Image 2: style reference; ...>
Scene/backdrop: <environment>
Subject: <main subject and important details>
Style/medium: <photo, illustration, 3D render, UI mockup, etc.>
Composition/framing: <viewpoint, crop, placement, usable negative space>
Lighting/mood: <lighting and atmosphere>
Color/materials: <only requested or strongly implied details>
Text (verbatim): "<exact text>"
Constraints: <must preserve or must include>
Avoid: <specific unwanted outcomes>
```

Prefer short labeled lines over one dense paragraph. Order scene, subject, important details, constraints, and output intent consistently.

## References and edit intent

Reference positions are the order of the request JSON `references` array. Label them in the prompt as `Image 1`, `Image 2`, and so on.

- A supplied image is an edit target only when the user wants that image changed.
- Images supplied for style, composition, identity, clothing, or mood remain references; name each role explicitly.
- For compositing, state the relationship directly, such as `place the subject from Image 2 into the scene from Image 1`.
- For edits, state `change only X; keep Y unchanged`, then list the invariants that matter: identity, pose, geometry, crop, background, typography, lighting, or surrounding objects.
- Repeat invariants in each user-authorized iteration to reduce drift.

## Composition and text

- Specify wide, close-up, full-body, top-down, eye-level, or another viewpoint only when it helps.
- Request negative space when the asset needs room for interface elements or copy. Do not choose a side unless the user or surrounding layout establishes one.
- For people, mention body framing, gaze, and object interaction when these affect correctness.
- Put literal in-image text in quotes and require verbatim rendering with no additional text. Add typography, size, color, and placement only when known.
- For an uncommon spelling, spell it character-by-character if accuracy is critical.

## Useful constraints by task

- Photorealistic scene: request natural texture, plausible lighting, and the desired degree of polish. Include `photorealistic` explicitly when realism is essential.
- Product image: describe materials, silhouette, label visibility, viewpoint, and shadow behavior.
- UI or wireframe: state fidelity first, then hierarchy, device format, sections, and practical controls. Avoid concept-art language.
- Infographic or educational diagram: define audience, reading flow, exact labels, arrows, accuracy constraints, and whitespace.
- Logo exploration: ask for a simple silhouette, balanced negative space, restrained color, and scalability. Do not imply that a raster result is production-ready vector artwork.
- Website asset: identify hero, section illustration, or header usage and request copy space only if the layout needs it.
- Game asset: identify the exact asset type. For icons, prioritize silhouette and padding; for textures, request seamless edges and no focal object.

## Bamboo request boundaries

- Keep `model`, `aspect_ratio`, `resolution`, `size`, `thinking_level`, `layers`, and `mj_params` in the request JSON rather than presenting them as prompt syntax.
- A visual direction such as `wide website hero` can still appear in the prompt, while the matching `aspect_ratio` belongs in JSON.
- Use `mj_params.negative_prompt` only for a Midjourney model. For other models, put essential exclusions in `Constraints` or `Avoid`.
- `RMBG-2.0` removes a background from its first reference and ignores the prompt. Do not promise transparent output from a general generation model unless that behavior has been established.
- `Qwen-Image-Layered` splits its first reference into layers and ignores the prompt.
- Do not submit an exploratory variant or automatic retry. Each new generation or edit is a separate potentially billed task and needs user authorization under the main skill's safety rules.

## Iterate deliberately

Start with a clean prompt. After the user reviews the result, change one clearly identified aspect at a time and preserve the rest of the prompt's invariants. Do not resubmit on the user's behalf merely because the first result could be improved.
