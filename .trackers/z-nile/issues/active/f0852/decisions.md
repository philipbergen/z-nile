# decisions

## D1 | implementation | 2026-12-31 | Render approved f0789 z-nile logo as inline vector SVG
- Trigger: choice
- Choice: Encode the approved f0789 logo composition (dark brown rounded badge, glowing gold light bulb with rays, cream Z-shaped river, growing isometric gold cubes, golden three-tower castle) as a ~2.8 KB inline vector SVG data URI using only gold-e hex tokens from z-nile/app/index.html.
- Alternatives: Base64-embed the 180 KB JPEG from f0789/z-nile-logo-final.jpg inside an SVG <image> tag, or draw a generic monogram/glyph unrelated to f0789.
- Pros: Stays crisp at 16px/32px/256px, avoids bloating index.html by ~240 KB, excludes the wordmark that is unreadable at tab size, strictly matches gold-e tokens with zero purple, and remains faithful to the owner-approved f0789 mark.
- Cons: Stylized vector simplification rather than the exact shaded raster JPEG pixels (which f0789 tracks separately for README/branding assets).
- Ref: none
