# Design

The visual language of the HidekoBot site and panel. Everything a viewer,
Kazu or a moderator sees is German. This page is English like the rest of
the repository.

## The idea

The title screen of an anime film: a painted night sky that never stops
moving, with the interface cut into it like manga panels. The structure
follows samkra.org (huge display type, solid colour tiles with large radii,
a scrolling word band, playful copy, motion on everything). The anime layer
comes from how the sky is painted, the screentone, and the type.

## The sky

Drawn live in WebGL2, never a picture. A picture cannot move, cannot react
to the pointer and is the fastest way to look generated.

Three passes:

1. **Paint**, at reduced resolution (longest side about 1100 px):
   - Sky gradient with hue shift, never black: warm peach at the horizon, a
     short magenta band, ultramarine, then deep navy turning slightly violet
     at the top. Higher is darker.
   - Milky Way as a diagonal band of lightened noise with darker dust lanes.
   - Clouds as **cumulus banks**: a flat base and a top built from round
     puffs at three sizes, so the outline reads as billows and not as noise.
     Gaps between clouds come from the puffs, not from thresholded noise.
   - Cel shading by **distance from the top edge**: a cream rim (only on the
     side facing the moon, stronger near it), a light band, a mid band, a
     shadow body. Three to four flat tones with hard steps. The base fades
     into haze and picks up warm light from the valley.
   - A far bank higher up, smaller and closer to the sky colour, and thin
     cirrus near the top.
2. **Kuwahara** filter over the painted layer (4 quadrants, radius 3): turns
   noise and stair steps into brush strokes. Stars and the moon are not
   filtered, so they stay sharp.
3. **Composite** at screen resolution: stars on three scales (few, in
   clusters, the bright ones with a four point glint, twinkling), hidden
   behind clouds and fading towards the horizon; the moon with craters and a
   halo that never washes out its disc; a light saturation lift, static paper
   grain, a soft vignette.

On top, in a 2D canvas: shooting stars every few seconds (and a small shower
where someone clicks the sky) and fireflies over the hills. Below the sky:
three hill layers in SVG with atmospheric perspective (the farther, the
closer to the sky colour), pines, warm village lamps, and a fox on the
nearest hill watching the moon, tail swishing, an ear twitching now and
then. Everything moves with the pointer at different depths.

Learned while building it:

- Thresholded fbm makes rocks with camouflage, not clouds. Shape clouds from
  puffs and shade them by distance to their top.
- The moon halo must not be added on top of the disc.
- Clouds behind text get a scrim, never less contrast.
- On a portrait screen the clouds scale down with the aspect ratio, or they
  turn into stripes.

## Colour

| Token | Value | Use |
| --- | --- | --- |
| night | `#0a0e24` | page ground |
| panel | `#0f1433` | framed sections |
| panel 2 | `#161c44` | rows, inputs |
| moon | `#fff1d6` | title, rim light, highlights |
| fox | `#ff6b3d` | primary action, bot name |
| amber | `#f6b43f` | secondary action, tokens |
| teal | `#1fb0bd` | tiles |
| sakura | `#ef6597` | tiles, accents |
| blue | `#3c56d8` | tiles, the bot badge |
| moss | `#18a077` | tiles, moderation |

Tiles are solid colour. The only gradients are in the sky.

## Type

- **Dela Gothic One** for titles and numbers: a heavy Japanese gothic that
  reads like an anime title card. Checked for German (umlauts, eszett,
  quotes).
- **Zen Maru Gothic** 500, 700 and 900 for text: rounded and soft, from the
  same world.
- Japanese only where it is correct and decorative (the vertical 狐の夜空 in
  the hero). Never fake Japanese.
- Both fonts are served by the binary in production, not by Google.

## Screentone and panels

- Every tile has a dot screentone that fades across it (the samkra dot grid
  read as manga screentone) and shifts on hover.
- Every tile carries its own picture: its command or value set huge in the
  background (`!dc`, `20:00`), moving on hover.
- Hover adds speed lines from the corner and a slight 3D tilt toward the
  pointer.

## Motion

Animations on everything, each with a reason:

- Entrances overshoot and settle: title letters drop in one by one, tiles
  rise and straighten in a stagger as they come into view.
- Numbers count up; leaderboard rows swap places with a spring (FLIP); every
  gain shows a rising `+N`.
- Chat lines slide in; lines from another channel in a Shared Chat are shown
  grey and marked as ignored.
- Buttons squash when pressed and tip when hovered.
- The word band runs in two rows in opposite directions.
- `prefers-reduced-motion`: one still frame of the sky, no loops, no
  entrances.

## Never

Purple to blue gradients on UI, glass cards, emoji as icons, Inter, three
identical feature cards with stock icons, generated images, fake Japanese, a
theme switch (the site is night, always). Copy is specific and sounds like
Kazu and Elchi, not like a product page.
