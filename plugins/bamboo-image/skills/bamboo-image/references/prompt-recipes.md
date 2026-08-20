# Bamboo Image prompt recipes

Use these as starting points, not fixed schemas. Retain the user's requirements, remove irrelevant lines, and do not borrow details from an example unless the request supports them. Execution controls such as model, aspect ratio, resolution, and output directory belong in the request JSON.

## Generation

### Natural photograph

```text
Primary request: candid photograph of an elderly sailor adjusting a net on a small fishing boat
Scene/backdrop: coastal water with soft haze
Subject: weathered skin, practical clothing, natural working posture
Style/medium: photorealistic candid photography
Composition/framing: medium close-up at eye level
Lighting/mood: soft coastal daylight, shallow depth of field, subtle film grain
Color/materials: natural skin texture, worn fabric, salt-worn wood
Constraints: natural color balance; no heavy retouching; no staged look; no watermark
```

### Product image

```text
Primary request: premium product image of a matte black shampoo bottle with a minimal label
Asset type: ecommerce product image
Scene/backdrop: clean light-gray-to-white studio gradient
Subject: one bottle with a clean silhouette and subtle reflection
Style/medium: premium product photography
Composition/framing: centered, slight three-quarter view, generous padding
Lighting/mood: softbox lighting, controlled highlights and shadows
Color/materials: matte plastic and crisp label printing
Constraints: no unrelated props; no extra text; no watermark
```

### Website hero

```text
Primary request: minimal abstract background with a soft gradient and subtle texture
Asset type: landing-page hero background
Style/medium: soft-rendered matte illustration
Composition/framing: wide composition with usable negative space for page copy
Lighting/mood: gentle studio glow
Color/materials: restrained palette aligned with the supplied brand colors
Constraints: no text; no logos; no watermark
```

### Mobile UI mockup

```text
Primary request: mobile app home screen for a local farmers market, showing vendors and daily specials
Asset type: mobile app screen
Style/medium: realistic product UI, not concept art
Composition/framing: portrait mobile layout with clear hierarchy
Constraints: practical navigation and controls; readable typography; no unrelated features; no watermark
```

### Infographic

```text
Primary request: infographic explaining the flow through an automatic coffee machine
Asset type: vertical educational poster
Subject: bean hopper to grinder to brew group to boiler to water tank to drip tray
Style/medium: clean vector-like diagram with callouts and arrows
Composition/framing: clear top-to-bottom flow with generous whitespace
Text (verbatim): "Bean Hopper", "Grinder", "Brew Group", "Boiler", "Water Tank", "Drip Tray"
Constraints: render every label exactly once; strong contrast; no extra text; no watermark
```

### Logo concept

```text
Primary request: original logo concept for "Field & Flour", a local bakery
Asset type: logo exploration
Style/medium: minimal flat logo mark with a vector-friendly silhouette
Composition/framing: one centered mark with balanced negative space and generous padding
Text (verbatim): "Field & Flour"
Constraints: simple scalable form; restrained colors; no mockup scene; no 3D treatment; no watermark
```

### Game UI icon

```text
Primary request: round shield icon with a subtle rune pattern
Asset type: game UI icon
Style/medium: painted game icon
Composition/framing: centered with generous padding and a clear silhouette
Constraints: no text; no background scene; no unrelated objects; no watermark
```

### Seamless game texture

```text
Primary request: worn sandstone-block texture
Asset type: tileable game texture
Style/medium: realistic seamless material texture with subtle surface depth
Lighting/mood: neutral, even lighting
Constraints: seamless edges; no obvious focal feature; no objects; no text; no watermark
```

## Editing with references

### Replace one object

```text
Reference roles: Image 1: room photo and edit target
Primary request: replace only the white chairs with wooden chairs
Constraints: preserve the camera angle, room geometry, lighting, floor shadows, and every surrounding object; keep everything else unchanged
```

### Preserve a person's identity

```text
Reference roles: Image 1: person and edit target; Images 2-N: clothing references
Primary request: replace only the clothing in Image 1 with the supplied garments
Constraints: preserve face, body shape, pose, hair, expression, and identity; match the original lighting and shadows; keep the background unchanged; add no accessories or text
```

### Localize text

```text
Reference roles: Image 1: original infographic and edit target
Primary request: replace the specified source labels with the supplied translated labels
Text (verbatim): "<exact translated label 1>", "<exact translated label 2>"
Constraints: change only the specified text; preserve layout, typography, spacing, imagery, and hierarchy; add no words
```

### Change lighting or weather

```text
Reference roles: Image 1: original photo and edit target
Primary request: make the scene look like a winter evening with gentle snowfall
Constraints: change only lighting, atmosphere, and weather; preserve subject identity, geometry, camera angle, crop, and composition
```

### Apply a reference style

```text
Reference roles: Image 1: style reference
Primary request: create <requested subject or scene> in Image 1's visual style
Constraints: follow the reference palette, texture, and mark-making; do not copy unrelated subject matter; add no extra elements
```

### Composite two images

```text
Reference roles: Image 1: base scene and edit target; Image 2: subject to insert
Primary request: place the subject from Image 2 into the requested position in Image 1
Constraints: match lighting, perspective, scale, contact shadows, and color; keep the base framing and all unrelated elements unchanged
```

### Continue a character consistently

```text
Reference roles: Image 1: previous character anchor and style reference
Primary request: continue the story with the same character in <new scene and action>
Scene/backdrop: <new environment>
Style/medium: match Image 1's illustration style
Constraints: do not redesign the character; preserve facial features, proportions, outfit, palette, and personality; no text; no watermark
```
