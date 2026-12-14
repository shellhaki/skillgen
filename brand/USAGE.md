# Skillgen brand usage

## Clearspace and minimum sizes

- Clearspace around the mark and lockups is the height of the spark (about a
  quarter of the mark height) on all sides.
- Minimum sizes: mark 24 px, lockups 96 px wide, flat mark / favicon 16 px.
- Below 32 px always use `mark-flat` (or the exported favicon PNGs), never the
  full fan: the card separations close up at tiny sizes.

## Color and backgrounds

- On light backgrounds use the full-color mark or lockups. Ink text
  (`ink.900`) on paper or mist passes contrast for body copy.
- On dark backgrounds use `mark-mono` in white (it uses `currentColor`, so set
  the CSS color) or the full `icon.svg` tile.
- Ember (`ember.500`) is the accent: calls to action, highlights, the front
  card. Never set body text in ember on white.
- One-color reproduction (print, embroidery, engraving) uses `mark-mono`.

## Wordmark

- The brand name is lowercase everywhere: "skillgen".
- The lockups typeset the wordmark in the `font.display` stack
  (Plus Jakarta Sans preferred, Inter fallback). For print, convert the text
  to outlined paths first.
- Don't retype the wordmark in another face next to the mark; use the lockups.

## Don'ts

- Don't rotate, stretch, outline, shadow, or gradient-fill the mark.
- Don't place the full-color mark on ember or low-contrast photographic
  backgrounds.
- Don't redraw the cards or the spark; don't change their spacing.
- Don't use the favicon tile as the logo at large sizes; it is the simplified
  small-size master.

## Favicon and app icons

- `favicon.svg` (and its PNG exports) is the browser tab and bookmark icon.
- `icon.svg` (and `icon-192x192.png` / `icon-512x512.png`) is the app / PWA
  icon. `apple-touch-icon.png` is opaque 180x180 for iOS.
- Rasters are generated from the SVG masters with `python3 export.py`; never
  edit the PNGs directly.
