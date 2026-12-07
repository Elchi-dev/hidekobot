# Design

The visual language of the HidekoBot site and panel. Everything a viewer,
Kazu or a moderator sees is German. This page is English like the rest of
the repository.

## The idea

A festival night you walk through. A painted anime sky that never stops
moving, a landscape below it with a fox watching the moon, and colour only
where there is light: paper lanterns, Tanabata wish strips, glowing ranks.
The ground is calm and dark; everything that lights up is colourful.

The site is several pages, not one long page: Start, Befehle, Rangliste,
later Pokédex and the panel. Every page shares the same sky and scene. The
sky runs on the wall clock, so the clouds are where they were when the next
page opens, and browsers with cross-document view transitions keep the frame
and scene in place while only the page content changes.

From samkra.org comes one mechanic: on the start page the opening screen
folds into a frame on scroll (`--p` from 0 to 1, a fixed element whose
`box-shadow` paints the frame, the bar fading in at the top). Sub pages
start framed. Nothing else is copied from samkra.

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
where someone clicks the sky) and soft fireflies over the hills.

Below the sky, the scene is **one SVG drawn by a script**
(`tools/scene/gen.py`): far ridge in haze, a village hill with houses whose
windows glow, a near crest with grass, pines built from drooping tiers, and
the fox. Hills, trees, houses and fox share one coordinate system and the
SVG is cropped, never stretched (`object-fit: cover`, anchored at the
bottom), so nothing can float or distort. Rim light comes from the moon
(the silhouette copied, nudged toward the moon, drawn behind). The script is
the source; change the script, run it, look at the result, repeat.

The sky and the scene are fixed: **they never move when scrolling.** Content
scrolls over them; when the frame closes, a dim layer settles over the
scene so text stays readable.

Learned while building it:

- Thresholded fbm makes rocks with camouflage, not clouds. Shape clouds from
  puffs and shade them by distance to their top.
- The moon halo must not be added on top of the disc.
- Clouds behind text get a scrim, never less contrast.
- On a portrait screen the clouds scale down with the aspect ratio, or they
  turn into stripes.

## Colour

A calm dark ground and many bright colours, used like light:

| Token | Value |
| --- | --- |
| night (ground, frame) | `#0b0d1c` |
| moon (titles, text accents) | `#fff3dc` |
| sakura | `#ff7eb6` |
| orange | `#ff9f45` |
| lemon | `#ffd84d` |
| mint | `#45e0a8` |
| sky | `#46c4ff` |
| violet | `#a48bff` |
| coral | `#ff5d73` |

Colour sits on lanterns, wish strips, ranks, title shadows, link underlines,
the button wipe and its sparkles. Panels stay dark. Not Kazu's colours on
purpose: the site is a night festival, not her branding.

## Type

- **Dela Gothic One** for titles and numbers: a heavy Japanese gothic that
  reads like an anime title card. Checked for German (umlauts, eszett,
  quotes).
- **Zen Maru Gothic** 500, 700 and 900 for text: rounded and soft, from the
  same world.
- Japanese only where it is correct and decorative (the vertical 狐の夜空 in
  the hero). Never fake Japanese.
- Both fonts are served by the binary in production, not by Google.

## Pieces

- **Logo:** a vermilion hanko seal with 狐, ink-rough edges, next to the
  wordmark. No icon in a circle.
- **Start:** only the scene and the title (letters drop in, flash their
  colour, keep it as a shadow), one line, one button. No pills, no badges,
  no scroll hint. Below: paper lanterns hanging from a rope, one per page,
  each with a correct Japanese word (呪文, 番付, 図鑑, 配信, 管理), swaying.
- **Befehle:** every command is a Tanabata wish strip on a string, swaying;
  a click opens what the bot answers. Filters by kind.
- **Rangliste:** a podium for the top three, then rows with colour bars that
  grow and swap places live.
- **Buttons:** a colour wipe slides in from the side with a slanted edge and
  four small sparkles burst out. Nav links draw a coloured line in.

## Motion

Animations on everything, each with a reason:

- Entrances overshoot and settle: title letters drop in one by one, tiles
  rise and straighten in a stagger as they come into view.
- Numbers count up; leaderboard rows swap places with a spring (FLIP); every
  gain shows a rising `+N`.
- Chat lines slide in; lines from another channel in a Shared Chat are shown
  grey and marked as ignored.
- Buttons squash when pressed and tip when hovered.
- Lanterns and wish strips sway on their own rhythm and swing when touched.
- Nothing moves because of scrolling except the frame closing.
- `prefers-reduced-motion`: one still frame of the sky, no loops, no
  entrances.

## Never

Purple to blue gradients on UI, glass cards, emoji as icons, Inter, three
identical feature cards with stock icons, generated images, fake Japanese, a
theme switch (the site is night, always), status pills on the opening
screen, scroll parallax, copies of samkra's tiles or word band, one long
single page. Copy is specific and sounds like
Kazu and Elchi, not like a product page.
