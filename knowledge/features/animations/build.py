"""Build animations for every catalog exercise that has a recipe.

Discovery, not a registry: each exercise is a folder under
../exercises, its canonical record is en.json, and a recipe at
a recipe module
under motion/ inside the folder means the exercise has an
animation. A missing recipe means no animation is built for it
and the consumer falls back to the exercise's reference media.
An import error inside an existing recipe is a real failure and
propagates, never a silent skip. The shared machinery (engine,
generics, emit_frames) lives in the recipes/ subdirectory and
the model library (rig) beside this file; both stay importable
through the script directory, so a recipe imports them by name
wherever the recipe itself lives.

Usage: build.py <mannequin.json> <outdir> [exercise-id ...]
"""

import importlib.util
import json
import sys
from pathlib import Path

import numpy as np

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE / "recipes"))

EXERCISES = HERE.parent / "exercises"


def catalog():
    """The catalog as (exercise id, display name, folder) rows."""
    rows = []
    for folder in sorted(EXERCISES.iterdir()):
        record = folder / "en.json"
        if not folder.is_dir() or not record.is_file():
            continue
        row = json.loads(record.read_text(encoding="utf-8"))
        rows.append((row["id"], row["name"], folder))
    return rows


def load_recipe(exercise_id, folder):
    """Import the motion recipe module from its exercise folder."""
    path = folder / "motion" / (exercise_id.replace("-", "_") + ".py")
    if not path.is_file():
        return None
    module_name = "recipe_" + exercise_id.replace("-", "_")
    spec = importlib.util.spec_from_file_location(module_name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[module_name] = module
    spec.loader.exec_module(module)
    return module


def main():
    # engine lives in recipes/, so it is imported lazily here,
    # after the path insertion above (pylint allows lazy imports)
    import engine as E

    # sys.argv[1] is the mannequin path, consumed by engine at import time
    outdir = sys.argv[2]
    wanted = set(sys.argv[3:])
    out = Path(outdir)
    out.mkdir(parents=True, exist_ok=True)
    ph = np.linspace(0, 1, E.NPHASE, endpoint=False)
    built, skipped = [], []
    for ex_id, name, folder in catalog():
        if wanted and ex_id not in wanted:
            continue
        module = load_recipe(ex_id, folder)
        if module is None:
            skipped.append(ex_id)
            continue
        points, hip_frac, prop = module.build(ph)
        anim = E.finish(
            points,
            hip_frac,
            str(out / f"{ex_id}.json"),
            ex_id,
            prop,
            f"recipe pool v1: {ex_id}",
        )
        anim["displayName"] = name
        (out / f"{ex_id}.json").write_text(json.dumps(anim, indent=1), encoding="utf-8")
        built.append(ex_id)
    print(f"built {len(built)} animations, {len(skipped)} exercises without a recipe")
    return 0


if __name__ == "__main__":
    sys.exit(main())
