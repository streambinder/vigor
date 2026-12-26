# Exercise stills

Each exercise is a folder here: `en.json` is the canonical
record, `<lang>.json` files are language overlays, `still/` holds
the still images and `motion/` the animation recipe where one
exists. This readme covers the stills.
The app shows the still by default, in the row thumbnail and in the
exercise detail. Where an animated 3D variant exists, the detail
offers a toggle to the 3D viewer. Both variants are required for
every exercise: the app shows the variant for the user's profile
gender, male by default, falling back to the other variant when one
is missing.

## What is tracked

- The stills, in each exercise folder under `still/`: WebP q80
  with alpha, 256 px, transparent background. One file per
  variant, named `female.webp` and `male.webp`.
- `still-master-male.png`, `still-master-female.png` — the
  template masters, PNG 1024 with transparency. See "The
  figure" below.
- This readme.

`samples/`, `samples-render/`, `templates/` and `worklist/` are local
working directories and are not tracked.

The knowledge bootstrap loads each exercise folder's still
WebP files into the `exercise_stills` table (blob ID
`<exercise-id>-female` / `<exercise-id>-male`). The exercise ID
loads both variants. Adding a still to the exercise folder is
enough: no other step is needed.

## Adding a still

1. Read the exercise `instructions` in its `en.json`. The pose is
   the peak moment from the instructions: the bar touching the
   chest in the bench press, the handles at the torso in the seated
   row, the chest at the bar in the pull-up.
2. Make the female variant first and approve it. Then make the male
   variant from the female still: copy the pose, framing, equipment
   and peak moment exactly, changing only the figure. Never
   generate the second variant from the text prompt alone.
3. Framing: three-quarter view, camera slightly above the subject.
   The barbell bench press still in the catalog is the framing
   reference. Exception: hanging work (pull-up and similar) is seen
   from behind, not from the side and not in 3/4: from the side the
   grip hand comes out reversed, and in 3/4 the bar crosses the
   face. From behind, the backs of the hands, the knuckles over the
   bar and the thumbs on the inner sides read unambiguously.
   Chest-supported machine work is seen from the front-side: the
   inclined pad sits in front of the torso, under the chest, and
   the handles are pulled back toward the lower chest. A pad
   behind the back is the reversed pose and never ships.
   A standing hinge machine is drawn standing on its platform,
   hinged at the hips and gripping the side handles beside the
   legs, with the plates on the lever arms: a seat or a back pad
   is the wrong machine and never ships. A pullover machine is
   drawn with its one long bar pulled down to the lower chest and
   both elbows resting on the elbow pads: small chest-height
   handles are the wrong machine and never ship. An assisted
   pull-up machine is drawn with the knees or the feet supported
   on its platform at the peak: a free hang with no platform is
   the wrong machine and never ships. A seated machine exercise
   is drawn seated on its seat with its pads in their real
   places: a standing, lying, or hanging pose for a seated
   machine, and a seated pose for a standing or lying machine,
   are the wrong machine and never ship. A crunch machine pad
   sits in front of the chest and the torso curls forward over
   it: leaning back against a pad is a back extension, never a
   crunch.
4. Equipment: dark charcoal, with a persimmon `#E65D38` accent on
   the barbell shaft. The equipment must be the one in the catalog
   `equipment` field, and the grip and the body position must match
   the instructions. Draw the environment only where the
   instructions need it: a bench for lying work, a cable column for
   cable work, a seat and footrests for the seated row, a bar for
   hanging work. Nothing else.
5. Convert the raw render to a transparent still. The raw is
   generated on a pure black background. Turn black into
   transparency with a luminance ramp: alpha is
   clip((max(R,G,B) − 15) / 90, 0, 1), never a hard threshold, which
   cuts the halo off. Tighten the halo with gamma, not with a
   steeper ramp: outside the core, alpha is ramp^2.0. Never raise
   the ramp floor above 15: the figure mask derives from the ramp,
   and a higher floor cuts holes into the figure. The dark charcoal
   clothing has a low max channel, so the ramp alone makes it
   semi-transparent: force the solid interior opaque with a filled
   figure mask, eroded so the halo keeps its edge, and set alpha to
   1.0 inside the core. Then scale all alpha ×0.78. Crop to the
   figure bounding box with 50 px padding, pad to square on
   transparency, resize to 256 px, save WebP q80 in this folder.
6. Verify before it ships: composite at 72 px on washi `#F2F0EB`
   and on dark `#1A1A1E`. The body must read on both, and the
   clothing must stay dark charcoal on both. Check hands and feet
   at zoom: they are the generator's weak point. Check the alpha
   channel: its minimum must be 0 and at least half of the pixels
   must be fully transparent, otherwise the mask step failed.

## The figure

- Two templates, male and female, same style, distinguished by
  proportions only. Male: broader shoulders, straight torso,
  narrower hips. Female: narrower shoulders, natural chest,
  slimmer waist, wider hips, longer legs relative to the torso,
  slightly smaller frame.
- Realistic adult human body, standard anatomical proportions:
  anatomically correct hands with five fingers, feet with toes,
  natural muscle definition. The head is a smooth featureless oval
  (no face, no hair, no ears). Only the head and the groin stay
  neutral.
- Minimal sportswear, dark charcoal `#30343A`: male, fitted shorts
  from waist to mid-thigh; female, sports top and fitted shorts.
  No other clothing, no sexualised emphasis anywhere.
- Body: muted terracotta. The figure glows: a soft luminous halo
  around the whole body, tight, not a wide haze. The body is
  semi-transparent (alpha ×0.78), so it reads on dark and on
  washi; on washi the halo becomes a soft grey fringe instead of
  light. The masters are PNG 1024 with transparency.

## Hard rules

- Never derive a still from the 3D animation, from the parametric
  renders, or from the Quaternius model, in any form (silhouette,
  shaded render, reference image). The pose comes from the written
  instructions, not from any animation.
- Never bake a background into a still. The file is transparent;
  the app supplies the surface.
- Never change the palette per exercise. The template colors are
  the Vigor tokens in `app/lib/design/tokens.dart`.
- A generation blocked by the image tool's safety check is final
  for that request: do not retry it, do not reword it, do not
  produce the same image through another tool or by editing the
  other variant. Report it and wait for Davide.
