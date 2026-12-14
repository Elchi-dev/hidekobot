# Design

The visual language of the HidekoBot site and panel. Everything a viewer,
Kazu or a moderator sees is German. This page is English like the rest of
the repository.

## The idea

An anime evening on a meadow, painted, not drawn with shapes. The reference
is a digital painting: a low sun glowing behind a tree line, lit clouds in
flat fragments, stars already out above, and the whole frame held by dark
silhouettes (a tree on the right, an overhang at the top, bushes and tall
grass with flowers at the bottom). A small fox sits in the grass and
watches. Colour lives in the sky and in the UI; the silhouettes stay calm.

The site is several pages, not one long page: Start, Befehle, Rangliste,
later Pokédex, and the panel. Every page shares the same world. It runs on
the wall clock (`Date.now()`), so the clouds are where they were when the
next page opens, and cross-document view transitions keep the frame and the
bar in place while only the content changes.

From samkra.org come two mechanics and nothing else:

- On the start page the opening screen folds into a frame on scroll (`--p`
  from 0 to 1, a fixed element whose `box-shadow` paints the frame, the bar
  fading in at the top). Sub pages start framed.
- The theme switch drops a colour: a drop falls from the button, lands and
  the other time of day spreads from where it landed.

## Light and dark

The theme is the time of day, not a colour swap:

- **Light** is the evening: sun low on the horizon, gold streaks, peach and
  magenta sky, clouds lit from below.
- **Dark** is the night: the moon up and to the right, Milky Way, more
  stars, clouds lit from above in cold cream, fireflies.

The choice is a cookie (`hideko-theme`), so the server renders the right
theme and nothing flashes.

## The world

`static/js/world.js`, WebGL2, three passes:

1. **Paint** at reduced resolution (only every third frame unless something
   moves): sky gradient by time of day, sun or moon glow, Milky Way at night,
   flat cloud fragments with soft lit undersides, gold horizon streaks, far
   hills in haze, the round crowns of the tree line, the earth.
2. **Kuwahara** filter (4 quadrants, radius 3) over the painted layer: noise
   and stair steps turn into brush strokes.
3. **Composite** at screen resolution: stars and bokeh, the sun or moon
   disc, the foreground with rim light and scatter taken from mipmaps, wind
   sway in the grass, grade, grain, vignette, and last the earth colour used
   by the camera dive.

The foreground is drawn once per size by `static/js/fg.js` on a 2D canvas:
the tree with leaf clusters, the overhang, bushes, grass clumps, long
blades, seed heads, dandelions, flowers and the fox (`fox.js`). Everything
shares one coordinate system anchored at the bottom, so nothing floats.
Portrait screens get their own placements.

The world never reacts to the pointer and never moves when scrolling.

**Quality levels** (`data-world` on `<html>`): `full`, `light` (smaller canvas, paint every sixth
frame) and `still` (one frame, repainted only on theme switch, resize or a camera move). Software
WebGL (no GPU, a blocked driver, hardware acceleration off, headless tests) starts in `still`: there
every animated frame blocked the page for hundreds of milliseconds and pushed the CPU to the limit.
On a GPU a watchdog judges the frames from 2 s on, in 3 s windows, and steps down when more than
half are slow: the paint itself over 30 ms, or 45 to 250 ms between frames. Longer gaps with a quick
paint are the browser throttling a hidden view and do not count.

Learned while building it:

- Thresholded noise makes rocks, not clouds. Flatten the fragments and light
  them with a few soft samples.
- Thin grass blades must not take rim light and scatter at full strength, or
  the meadow turns lilac.
- Nothing bright behind the tree crown: the moon sits clear of it.
- Inline styles are blocked by the CSP. Set styles through the CSSOM.

## Moments

- **Into the panel:** the camera sinks below the ground (`dive`, the world's
  `CAM` from 0 to 1.4) and the page becomes one calm solid colour. Leaving
  the panel rises out of the ground again.
- **Panel button daydream:** after five seconds under the pointer the button
  fills with a miniature of the evening (a snapshot of the world), spreading
  from the pointer. The label keeps a dark shadow so it stays readable.
- **Theme drop:** see above. `prefers-reduced-motion` switches at once.

## The system

`static/css/tokens.css` is the only place for raw values: colours per theme, the type scale
(`--fs-*`), spacing (`--s-*`), radii (`--r-*`), durations (`--t-*`), layers (`--z-*`).
`site.css` holds every shared component; page stylesheets only lay out. The rules are tests
(`internal/web/design_test.go`), so CI refuses a page that drifts:

- Text in an accent colour uses its `-ink` variant (readable in the light theme).
- One button. The colour comes in from the side the pointer entered and leaves where it goes.
  Variants: primary, small, big, icon.
- No coloured side bars on cards or rows; an inset shadow is only an even ring.
- Nothing rotates or skews on hover.
- No inline styles, no em or en dashes.

`/dev/stil` (dev mode) shows every component once.

## Colour

Calm ground, many bright accents:

| Token | Light | Dark |
| --- | --- | --- |
| bg | `#f4efe7` | `#0b0d1c` |
| panel | `#fffaf3` | `#14172f` |

Accents: sakura `#ff7eb6`, orange `#ff9f45`, lemon `#ffd84d`, mint
`#45e0a8`, sky `#46c4ff`, violet `#a48bff`, coral `#ff5d73`, cream
`#fff4e4`. Not Kazu's colours on purpose.

## Type

- **Mochiy Pop One** for titles: round and playful, an anime title card.
  Letters near the pointer lift a little and glow in their colour; a sheen crosses once.
- **Zen Maru Gothic** 500, 700, 900 for text.
- No Japanese text anywhere. The site is German; the anime look comes from the
  painting and the type, not from words nobody asked for.
- Self-hosted subsets under the OFL; German glyphs checked.

## Pieces

- **Logo:** the fox on its hill watching the low sun (evening) or the moon (night), in a rounded
  square. Drawn live by `mark.js` into the bar, so it breathes: the glow pulses,
  grass sways, a cloud drifts past, at night stars twinkle and a shooting star crosses.
  The favicon is the still SVG of the theme. Never animate it: every new frame is a new icon
  request in the dev tools, and eight a second made the site lag.
- **Start:** the world and the title, nothing else on the first screen.
  Below: lanterns on a rope, one per place; hovering one lights it up.
- **Befehle:** a game menu of commands with a moving cursor and a chat next
  to it that plays what HidekoBot answers, with the name of whoever typed
  the command.
- **Rangliste:** a podium for the top three and rows with colour bars that
  swap places live (server-sent events).
- **Panel:** navigation on the left, the work on the right. Übersicht, Befehle (list, editor and
  a live chat preview), Economy (every value, an estimate, a save bar that only shows when
  something changed, the StreamElements import), Nutzer (a searchable list, one page per person
  with role, Tokens, profile switches, badges), Verbindungen, Zugriff. Kazu gets a setup wizard
  on her first sign-in.
- **Profil:** `/p/@login`. The hero carries the person's Twitch look: picture ringed in their chat
  colour, their Twitch badges next to their name the way chat shows it. Then the numbers, the
  badges they have and the next ones with progress, Twitch facts, the history.
- **Components** live in `site.css` and nowhere else: btn, tab, chip, seg, choice (a card in a
  radio group), bchip (a badge to switch on and off), switch, input, field, copy, card, badge, av.
  A page's CSS never reuses a shared class name; the design test checks it.
- **Verbinden:** a public page to connect the bot account or the channel; only the matching
  Twitch account is accepted, so it needs no panel access.

## Never

Generated images, scroll parallax, pointer parallax, glass cards, emoji as
icons, Inter, status pills on the opening screen, any Japanese, one long
single page, copies of samkra's tiles or text bands.
