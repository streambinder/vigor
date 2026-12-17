#!/usr/bin/env python3
"""Cycle 020 catalog mapping: crosswalk + rules + LLM classification.

Reads the Vigor catalog (knowledge/features/exercises.json) and the two
pinned source datasets (Free Exercise DB, MoveKit), and emits the
enriched catalog with provenance plus an accuracy report.

Phases (run in order):
  crosswalk  exact match against both sources -> ground-truth set
  rules      keyword rules as proposals (never assignments)
  llm        Limen classification of every exercise (batches)
  emit       resolve final values, write enriched JSON + provenance + report

The datasets are pinned by commit SHA (see PINNED below). The script
verifies the SHAs before it runs; a rerun with different SHAs is a new
run with a new report, not a silent update.

Usage:
  map_catalog.py crosswalk [--datasets-dir DIR] [--out-dir DIR]
  map_catalog.py rules [--datasets-dir DIR] [--out-dir DIR]
  map_catalog.py llm [--datasets-dir DIR] [--out-dir DIR] [--limit N]
  map_catalog.py emit [--datasets-dir DIR] [--out-dir DIR]
  map_catalog.py review-template [--out-dir DIR]

No images are used from either source. Free Exercise DB image copyright
is unclear; MoveKit media are paid and excluded from the CC licence.
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
import unicodedata
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parent.parent.parent
CATALOG_PATH = REPO_ROOT / "knowledge" / "features" / "exercises.json"
DEFAULT_DATASETS_DIR = Path.home() / "workspace" / "vigor-research" / "runs-020" / "datasets"
DEFAULT_OUT_DIR = Path.home() / "workspace" / "vigor-research" / "runs-020"

# Pinned dataset commits (recorded in .github/specs/020-catalog/plan.md).
PINNED = {
    "free-exercise-db": {
        "url": "https://github.com/yuhonas/free-exercise-db.git",
        "sha": "1970b4a8326c2e2f65d289aca7f9b7420fddf48e",
    },
    "movekit": {
        "url": "https://github.com/movekit-dev/exercise-database.git",
        "sha": "b660cc8b417aad4c6406befc321575ca680223e6",
    },
}

# MoveKit's 14 pattern labels, verbatim. Only the 9 marked true count
# as movement patterns in the coverage metric (Q-002 ratified).
PATTERNS_14 = [
    "Cardio",
    "Carry",
    "Core",
    "Hinge",
    "Hip Abduction",
    "Isolation",
    "Lunge",
    "Mobility",
    "Plyometric",
    "Pull",
    "Push",
    "Rotation",
    "Squat",
    "Stretch",
]
TRUE_PATTERNS_9 = {
    "Squat",
    "Hinge",
    "Push",
    "Pull",
    "Lunge",
    "Carry",
    "Rotation",
    "Hip Abduction",
    "Plyometric",
}

MECHANICS = ["compound", "isolation"]
FORCES = ["push", "pull", "static"]
MUSCLE_GROUPS_7 = ["chest", "back", "shoulders", "arms", "core", "glutes", "legs"]

# Source muscle name -> Vigor group (plan.md muscle mapping table).
MUSCLE_MAP = {
    "quadriceps": "legs",
    "hamstrings": "legs",
    "calves": "legs",
    "adductors": "legs",
    "abductors": "legs",
    "glutes": "glutes",
    "chest": "chest",
    "pectorals": "chest",
    "back": "back",
    "lats": "back",
    "trapezius": "back",
    "lower back": "back",
    "middle back": "back",
    "traps": "back",
    "biceps": "arms",
    "triceps": "arms",
    "forearms": "arms",
    "shoulders": "shoulders",
    "deltoids": "shoulders",
    "abdominals": "core",
    "core": "core",
    "tibialis": "legs",
    # Neck has no Vigor group: dropped, recorded in the report.
    "neck": None,
}


def normalize(text: str) -> str:
    """Lowercase, strip accents, punctuation to spaces, collapse."""
    text = unicodedata.normalize("NFKD", text or "")
    text = "".join(c for c in text if not unicodedata.combining(c))
    text = text.lower()
    text = re.sub(r"[^a-z0-9]+", " ", text)
    return re.sub(r"\s+", " ", text).strip()


def verify_datasets(datasets_dir: Path) -> dict:
    """Clone the pinned datasets if absent, verify SHAs, return paths."""
    datasets_dir.mkdir(parents=True, exist_ok=True)
    paths = {}
    for name, pin in PINNED.items():
        dest = datasets_dir / name
        if not (dest / ".git").exists():
            print(f"cloning {name} ...")
            subprocess.run(
                ["git", "clone", "--quiet", pin["url"], str(dest)],
                check=True,
            )
        sha = subprocess.run(
            ["git", "-C", str(dest), "rev-parse", "HEAD"],
            capture_output=True,
            text=True,
            check=True,
        ).stdout.strip()
        if sha != pin["sha"]:
            raise SystemExit(
                f"{name}: HEAD is {sha}, want pinned {pin['sha']}. Check out the pinned commit (full clone) and rerun."
            )
        paths[name] = dest
        print(f"{name}: {sha} (pinned, ok)")
    return paths


def load_sources(datasets_dir: Path):
    paths = verify_datasets(datasets_dir)
    fdb = json.loads((paths["free-exercise-db"] / "dist" / "exercises.json").read_text())
    movekit_doc = json.loads((paths["movekit"] / "data" / "exercises.json").read_text())
    movekit = movekit_doc["exercises"]
    return fdb, movekit


def load_catalog():
    return json.loads(CATALOG_PATH.read_text())


# ---------------------------------------------------------------- crosswalk


def build_indexes(fdb, movekit):
    """Normalized-name indexes for both sources."""
    fdb_by_name = {}
    for row in fdb:
        for key in [normalize(row["name"]), normalize(row["id"])]:
            # reference-folder route: FDB id ("3_4_Sit-Up") is the
            # image folder name; it matches Vigor names too.
            fdb_by_name.setdefault(key, row)
    mk_by_name = {}
    for row in movekit:
        keys = {normalize(row["name"]), normalize(row["slug"])}
        keys.update(normalize(a) for a in row.get("aliases") or [])
        for key in keys:
            mk_by_name.setdefault(key, row)
    return fdb_by_name, mk_by_name


def map_muscles(primary, secondary):
    """Map source muscle names to Vigor groups. Returns
    (primary_groups, secondary_groups, dropped_names)."""

    def mapped(names):
        groups, dropped = [], []
        for name in names or []:
            group = MUSCLE_MAP.get(name.lower())
            if group is None:
                dropped.append(name)
            elif group not in groups:
                groups.append(group)
        return groups, dropped

    prim, drop1 = mapped(primary)
    sec, drop2 = mapped(secondary)
    # A group listed as both primary and secondary stays primary only.
    sec = [g for g in sec if g not in prim]
    if not prim and sec:
        # Source gave no split (all secondary): first listed is primary.
        prim, sec = sec[:1], sec[1:]
    return prim, sec, drop1 + drop2


def crosswalk(catalog, fdb, movekit):
    """Exact match (name, alias, reference folder). Returns the
    ground-truth dict keyed by Vigor exercise id."""
    fdb_by_name, mk_by_name = build_indexes(fdb, movekit)
    truth = {}
    for ex in catalog:
        keys = [normalize(ex["name"])]
        keys += [normalize(a) for a in ex.get("aliases") or []]
        entry = {"vigor_id": ex["id"], "vigor_name": ex["name"], "fields": {}, "sources": {}}
        fdb_row, mk_row = None, None
        fdb_route, mk_route = None, None
        for i, key in enumerate(keys):
            route = "name" if i == 0 else "alias"
            if fdb_row is None and key in fdb_by_name:
                fdb_row, fdb_route = fdb_by_name[key], route
            if mk_row is None and key in mk_by_name:
                mk_row, mk_route = mk_by_name[key], route
        # Reference-folder route: FDB id normalized matches a Vigor
        # name/alias the name index missed (ids carry underscores).
        if fdb_row is None:
            for key in keys:
                if key in fdb_by_name:
                    fdb_row, fdb_route = fdb_by_name[key], "reference-folder"
                    break
        if fdb_row is not None:
            entry["fdb"] = {"name": fdb_row["name"], "id": fdb_row["id"], "route": fdb_route}
            entry["fields"]["mechanic"] = fdb_row.get("mechanic")
            entry["sources"]["mechanic"] = "free-exercise-db"
            entry["fields"]["force"] = fdb_row.get("force")
            entry["sources"]["force"] = "free-exercise-db"
            prim, sec, dropped = map_muscles(fdb_row.get("primaryMuscles"), fdb_row.get("secondaryMuscles"))
            entry["fields"]["primaryMuscles"] = prim
            entry["fields"]["secondaryMuscles"] = sec
            entry["sources"]["primaryMuscles"] = "free-exercise-db"
            entry["sources"]["secondaryMuscles"] = "free-exercise-db"
            if dropped:
                entry["fields"]["muscles_dropped"] = dropped
        if mk_row is not None:
            entry["movekit"] = {"name": mk_row["name"], "slug": mk_row["slug"], "route": mk_route}
            entry["fields"]["movementPattern"] = list(mk_row.get("movementPattern") or [])
            entry["sources"]["movementPattern"] = "movekit"
            if mk_row.get("mechanic") and "mechanic" not in entry["fields"]:
                entry["fields"]["mechanic"] = mk_row["mechanic"]
                entry["sources"]["mechanic"] = "movekit"
            force_type = mk_row.get("forceType")
            if force_type in FORCES:
                if "force" not in entry["fields"]:
                    entry["fields"]["force"] = force_type
                    entry["sources"]["force"] = "movekit"
            elif force_type in ("hinge", "other"):
                # Q-004: never auto-mapped; goes to the review queue.
                entry["fields"]["force_unmapped"] = force_type
            if "primaryMuscles" not in entry["fields"]:
                prim, sec, dropped = map_muscles(mk_row.get("primaryMuscles"), mk_row.get("secondaryMuscles"))
                entry["fields"]["primaryMuscles"] = prim
                entry["fields"]["secondaryMuscles"] = sec
                entry["sources"]["primaryMuscles"] = "movekit"
                entry["sources"]["secondaryMuscles"] = "movekit"
                if dropped:
                    entry["fields"]["muscles_dropped"] = dropped
        if "fdb" in entry or "movekit" in entry:
            truth[ex["id"]] = entry
    return truth


# ---------------------------------------------------------------- rules
# Keyword rules on exercise names. Proposals ONLY: no field is ever
# assigned by a rule alone, and fuzzy matching never assigns either
# (it may only propose candidates for review). Ordered: the first
# matching family wins for the pattern; mechanic and force derive
# from the pattern family.


def _has(name, *words):
    return any(w in name for w in words)


def rule_propose(ex):
    """Return {movementPattern, mechanic, force} proposals, or {} when
    no rule fires. Pattern is a single-label list."""
    name = normalize(ex["name"])
    pattern = None
    if _has(name, "squat") and not _has(name, "split squat", "bulgarian"):
        pattern = "Squat"
    elif _has(
        name,
        "deadlift",
        "good morning",
        "romanian",
        "hip thrust",
        "hip hinge",
        "kettlebell swing",
        "pull through",
        "pull-through",
        "hip extension",
        "back extension",
        "reverse hyper",
    ):
        pattern = "Hinge"
    elif _has(name, "lunge", "split squat", "bulgarian", "step up", "step-up"):
        pattern = "Lunge"
    elif _has(name, "carry", "farmer", "suitcase carry", "waiter"):
        pattern = "Carry"
    elif _has(name, "jump", "hop", "bound", "burpee", "box jump", "plyo", "clap push", "a skip", "skipping"):
        pattern = "Plyometric"
    elif _has(name, "rotation", "rotat", "twist", "woodchop", "wood chop", "russian twist", "pallof"):
        pattern = "Rotation"
    elif _has(name, "abduction", "abductor", "clam", "fire hydrant", "side lying leg lift", "side-lying leg lift"):
        pattern = "Hip Abduction"
    elif _has(name, "press", "push up", "pushup", "push-up", "dip", "bench", "chest fly", "pec fly", "overhead"):
        pattern = "Push"
    elif _has(
        name,
        "pull up",
        "pullup",
        "pull-up",
        "chin up",
        "chinup",
        "chin-up",
        "row",
        "pulldown",
        "pull down",
        "pull-down",
        "pullover",
        "pull over",
        "lat pull",
    ):
        pattern = "Pull"
    elif _has(
        name, "crunch", "sit up", "situp", "sit-up", "plank", "leg raise", "hollow", "ab wheel", "abdominal", "core"
    ):
        pattern = "Core"
    elif _has(
        name,
        "treadmill",
        "stationary bike",
        "elliptical",
        "rowing machine",
        "rower",
        "stepmill",
        "stairmaster",
        "stair",
        "running",
        "jogging",
        "jump rope",
        "skipping rope",
        "air bike",
        "assault bike",
        "indoor cycl",
        "spin bike",
        "walk",
    ):
        pattern = "Cardio"
    elif _has(name, "stretch"):
        pattern = "Stretch"
    elif _has(name, "mobility", "hip switch", "90 90", "cat cow", "world greatest", "thoracic", "ankle mobility"):
        pattern = "Mobility"
    elif _has(
        name,
        "curl",
        "extension",
        "kickback",
        "raise",
        "fly",
        "shrug",
        "calf",
        "wrist",
        "neck",
        "lateral",
        "front raise",
        "rear delt",
        "triceps",
        "biceps",
    ):
        pattern = "Isolation"
    if pattern is None:
        return {}
    # Mechanic: single-joint families are isolation; the rest compound.
    # The Isolation pattern is a mechanic, so it maps to isolation too.
    if pattern in ("Isolation", "Core", "Stretch", "Mobility", "Rotation"):
        mechanic = "isolation"
    else:
        mechanic = "compound"
    # Force: push family pushes, pull family pulls, hinge pulls
    # (deadlift is a pull in Free Exercise DB); the rest are static.
    if pattern in ("Push", "Squat", "Lunge", "Plyometric"):
        force = "push"
    elif pattern in ("Pull", "Hinge"):
        force = "pull"
    else:
        force = "static"
    return {"movementPattern": [pattern], "mechanic": mechanic, "force": force}


# ---------------------------------------------------------------- llm
# Limen classification (OpenAI-compatible endpoint). Batches of 25
# exercises: name, muscles, equipment, type, mode and the first two
# instructions. Temperature 0. The LLM classifies EVERY exercise,
# including ground-truth ones, so its agreement with the ground truth
# is a real measurement (Q-007), not a self-fulfilling one. The final
# value still comes from the crosswalk where it exists.

LIMEN_ENDPOINT = "https://ai.davidepucci.it"
LIMEN_MODEL = "tiro/vigor"
LLM_BATCH = 25

LLM_SYSTEM = (
    "You classify gym exercises into a fixed vocabulary. Reply with JSON only: an object with one key per "
    "exercise id, each value an object with exactly these keys:\n"
    "- movementPattern: list of 1-2 labels from [Squat, Hinge, Push, Pull, Lunge, Carry, Rotation, Hip "
    "Abduction, Plyometric, Isolation, Cardio, Core, Mobility, Stretch]. Use the 9 true movement patterns "
    "when the exercise is one; use Isolation for single-joint work (curls, raises, extensions, external "
    "rotations, flys), Cardio for machine cardio, Core for ab work, Mobility for joint-mobility drills, "
    "Stretch for static stretches. A hybrid may carry 2 labels.\n"
    '- mechanic: "compound" (multi-joint) or "isolation" (single-joint). Core work that moves hips and '
    "spine together (sit-ups, crunches) is compound. Single-joint work (curls, raises, extensions, flys) "
    "is isolation.\n"
    '- force: "push", "pull" or "static". Follow these conventions, which are the sources\' own: squats, '
    "lunges and presses are push; rows, pull-ups, pulldowns and pullovers are pull; core flexion work "
    "(sit-ups, crunches, leg raises) is pull; hinges are pull when the load is lifted from the floor "
    "(deadlifts, cleans, swings) and push when the load sits on the shoulders (good mornings, back "
    "extensions); machine cardio is push except rowing machines, which are pull; stretches, mobility "
    "drills and carries are static.\n"
    "- primaryMuscles: list of muscle groups from [chest, back, shoulders, arms, core, glutes, legs] that "
    "do the main work. Use the given muscles list as the evidence; the first listed group is usually "
    "primary.\n"
    "- secondaryMuscles: list of the same groups that assist. Never repeat a primary group.\n"
    "- uncertain: true when the name is ambiguous or the classification is a guess.\n"
    "No other keys, no prose, no markdown fences."
)


def limen_token():
    sys.path.insert(0, "/opt/muse/skills/custom-connector-setup/bin")
    from dynamic_credentials import dynamic_credential_entry

    entry = dynamic_credential_entry("custom.limen")
    token = str(entry["surrogate"]).strip()
    if not token.startswith("hsurr:"):
        raise SystemExit("Limen credential surrogate unavailable")
    return token


def limen_chat(token, messages, max_tokens=4000):
    import urllib.request

    body = json.dumps(
        {
            "model": LIMEN_MODEL,
            "messages": messages,
            "temperature": 0,
            "max_tokens": max_tokens,
            "response_format": {"type": "json_object"},
        }
    ).encode()
    req = urllib.request.Request(
        LIMEN_ENDPOINT + "/v1/chat/completions",
        data=body,
        headers={"Content-Type": "application/json", "Authorization": "Bearer " + token},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=600) as resp:
            return json.loads(resp.read())
    except (OSError, ValueError) as exc:
        raise SystemExit(f"Limen request failed: {exc}") from exc


def llm_classify_batch(token, batch):
    lines = []
    for ex in batch:
        instr = (ex.get("instructions") or [])[:2]
        lines.append(
            json.dumps(
                {
                    "id": ex["id"],
                    "name": ex["name"],
                    "muscles": ex.get("muscles") or [],
                    "equipment": ex.get("equipment") or [],
                    "type": ex.get("type"),
                    "mode": ex.get("mode"),
                    "instructions": instr,
                },
                ensure_ascii=False,
            )
        )
    user = "Classify these exercises:\n" + "\n".join(lines)
    resp = limen_chat(
        token,
        [
            {"role": "system", "content": LLM_SYSTEM},
            {"role": "user", "content": user},
        ],
    )
    content = resp["choices"][0]["message"]["content"]
    try:
        return json.loads(content)
    except json.JSONDecodeError:
        # Fall back to the largest {...} span in the reply.
        start, end = content.find("{"), content.rfind("}")
        return json.loads(content[start : end + 1])


def run_llm(catalog, out_dir: Path, limit=None):
    token = limen_token()
    out_path = out_dir / "llm-classification.json"
    done = {}
    if out_path.exists():
        done = json.loads(out_path.read_text())
        print(f"resuming: {len(done)} already classified")
    todo = [ex for ex in catalog if ex["id"] not in done]
    if limit:
        todo = todo[:limit]
    for i in range(0, len(todo), LLM_BATCH):
        batch = todo[i : i + LLM_BATCH]
        result = llm_classify_batch(token, batch)
        for ex in batch:
            if ex["id"] not in result:
                raise SystemExit(f"LLM reply missing exercise {ex['id']}")
            done[ex["id"]] = result[ex["id"]]
        out_path.write_text(json.dumps(done, indent=1, ensure_ascii=False))
        print(f"llm: {len(done)}/{len(catalog)} classified")
    return done


# ---------------------------------------------------------------- resolve

FIELDS = ["movementPattern", "mechanic", "force", "primaryMuscles", "secondaryMuscles"]


def field_agrees(method_value, truth_value, field):
    """Agreement of one method value with one ground-truth value."""
    if method_value is None or truth_value is None:
        return None
    if field == "movementPattern":
        if isinstance(method_value, str):
            method_value = [method_value]
        return any(v in truth_value for v in method_value)
    if field in ("primaryMuscles", "secondaryMuscles"):
        return set(method_value or []) == set(truth_value or [])
    return method_value == truth_value


def accuracy_report(truth, proposals, llm):
    """Per-field, per-method agreement with the ground truth.

    proposals: {id: rule proposal}; llm: {id: LLM classification}.
    Returns (report, sets) where report[method][field] is the joint
    (agree, total) and report[method][set][field] is the per-set
    split Q-007 is judged on (MoveKit set, Free Exercise DB set).
    A pair in both sets counts in both splits."""
    report = {
        "rule": defaultdict(lambda: [0, 0]),
        "llm": defaultdict(lambda: [0, 0]),
        "rule:movekit": defaultdict(lambda: [0, 0]),
        "rule:fdb": defaultdict(lambda: [0, 0]),
        "llm:movekit": defaultdict(lambda: [0, 0]),
        "llm:fdb": defaultdict(lambda: [0, 0]),
    }
    sets = {"movekit": set(), "fdb": set()}
    for vid, entry in truth.items():
        member = []
        if "movekit" in entry:
            sets["movekit"].add(vid)
            member.append("movekit")
        if "fdb" in entry:
            sets["fdb"].add(vid)
            member.append("fdb")
        for field, tval in entry["fields"].items():
            if field not in FIELDS:
                continue
            for method, source in (("rule", proposals), ("llm", llm)):
                mval = (source.get(vid) or {}).get(field)
                agree = field_agrees(mval, tval, field)
                if agree is None:
                    continue
                report[method][field][1] += 1
                if agree:
                    report[method][field][0] += 1
                for set_name in member:
                    key = f"{method}:{set_name}"
                    report[key][field][1] += 1
                    if agree:
                        report[key][field][0] += 1
    return report, sets


def build_review_queue(catalog, truth, proposals, llm, out_dir: Path):
    """Stratified sample of 100 + every disagreement between methods.

    Disagreements: rule-vs-LLM on movementPattern (no ground truth),
    crosswalk-vs-LLM on movementPattern, LLM uncertain, MoveKit
    forceType hinge/other. Mechanic/force disagreements are grouped
    in the report, not queued one by one: the pattern decides the
    review; the other fields ride with it.
    """
    by_id = {ex["id"]: ex for ex in catalog}
    queue: dict[str, dict[str, Any]] = {}
    reasons = defaultdict(list)

    def add(vid, reason):
        queue.setdefault(vid, {"vigor_id": vid, "name": by_id[vid]["name"]})
        reasons[vid].append(reason)

    for vid, entry in truth.items():
        lval = (llm.get(vid) or {}).get("movementPattern")
        tval = entry["fields"].get("movementPattern")
        if lval and tval and not field_agrees(lval, tval, "movementPattern"):
            add(vid, "crosswalk-vs-llm pattern")
        if "force_unmapped" in entry["fields"]:
            add(vid, f"movekit forceType {entry['fields']['force_unmapped']} unmapped")
    for vid, prop in proposals.items():
        if vid in truth:
            continue
        lval = (llm.get(vid) or {}).get("movementPattern")
        pval = prop.get("movementPattern")
        if lval and pval and not field_agrees(lval, pval, "movementPattern"):
            add(vid, "rule-vs-llm pattern")
        if (llm.get(vid) or {}).get("uncertain"):
            add(vid, "llm uncertain")
    # Stratified sample of 100 non-GT exercises, proportional to the
    # final pattern label, deterministic order.
    non_gt = [vid for vid in by_id if vid not in truth]
    by_pattern = defaultdict(list)
    for vid in non_gt:
        labels = (llm.get(vid) or {}).get("movementPattern") or ["?"]
        by_pattern[labels[0]].append(vid)
    sample = []
    for label in sorted(by_pattern):
        members = sorted(by_pattern[label])
        take = max(1, round(100 * len(members) / len(non_gt)))
        sample += members[:take]
    sample = sorted(set(sample))[:100]
    for vid in sample:
        add(vid, "stratified sample")
    items = []
    for vid in sorted(queue):
        item = queue[vid]
        item["reasons"] = reasons[vid]
        item["rule"] = proposals.get(vid)
        item["llm"] = llm.get(vid)
        item["ground_truth"] = truth.get(vid, {}).get("fields")
        items.append(item)
    path = out_dir / "review-queue.json"
    path.write_text(json.dumps(items, indent=1, ensure_ascii=False))
    print(f"review queue: {len(items)} exercises -> {path}")
    return items


def resolve(catalog, truth, llm, overrides):
    """Final values: review override > crosswalk > LLM. Provenance per
    field: (method, source). Returns (enriched, provenance, stats)."""
    enriched, provenance, stats = [], {}, Counter()
    for ex in catalog:
        vid = ex["id"]
        out = dict(ex)
        prov = {}
        tfields = (truth.get(vid) or {}).get("fields", {})
        lval = llm.get(vid) or {}
        for field in FIELDS:
            override = (overrides.get(vid) or {}).get(field)
            if override is not None:
                out[field] = override
                prov[field] = {"method": "human", "source": "review"}
                stats[f"{field}:human"] += 1
            elif field in tfields:
                out[field] = tfields[field]
                prov[field] = {"method": "crosswalk", "source": (truth[vid].get("sources") or {}).get(field, "unknown")}
                stats[f"{field}:crosswalk"] += 1
            elif (
                field in lval
                and lval[field] is not None
                and lval[field] != ""
                and (lval[field] != [] or field == "secondaryMuscles")
            ):
                # An empty secondaryMuscles list is a real value (no
                # assisting group); an empty movementPattern or
                # primaryMuscles is not.
                value = lval[field]
                if field in ("movementPattern", "primaryMuscles", "secondaryMuscles") and isinstance(value, str):
                    value = [value]
                out[field] = value
                prov[field] = {"method": "llm", "source": "limen/tiro-vigor"}
                stats[f"{field}:llm"] += 1
            else:
                raise SystemExit(f"no value for {field} on {vid}: mapping incomplete")
        # The LLM value is validated, not trusted: an out-of-vocabulary
        # label fails the run instead of landing in the catalog. Fix
        # it with a review override, not by widening the vocabulary.
        for label in out["movementPattern"]:
            if label not in PATTERNS_14:
                raise SystemExit(f"LLM gave unknown pattern {label!r} on {vid}")
        if out["mechanic"] not in MECHANICS:
            raise SystemExit(f"LLM gave unknown mechanic {out['mechanic']!r} on {vid}")
        if out["force"] not in FORCES:
            raise SystemExit(f"LLM gave unknown force {out['force']!r} on {vid}")
        for muscle in out["primaryMuscles"] + out["secondaryMuscles"]:
            if muscle not in MUSCLE_GROUPS_7:
                raise SystemExit(f"LLM gave unknown muscle {muscle!r} on {vid}")
        if set(out["primaryMuscles"]) & set(out["secondaryMuscles"]):
            raise SystemExit(f"LLM gave overlapping muscle split on {vid}")
        enriched.append(out)
        provenance[vid] = prov
    return enriched, provenance, stats


def q007_check(llm_report):
    """Q-007 bar: LLM agreement with ground truth >= 95% per field,
    on EACH GT set (MoveKit, Free Exercise DB). Returns
    (passed, {field: (pct, agree, total)}, {set: {field: pct}})."""
    pcts, per_set, passed = {}, {}, True
    for field in FIELDS:
        agree, total = llm_report["llm"].get(field, [0, 0])
        pct = 100.0 * agree / total if total else 0.0
        pcts[field] = (pct, agree, total)
        if pct < 95.0:
            passed = False
    for set_name in ("movekit", "fdb"):
        per_set[set_name] = {}
        for field in FIELDS:
            agree, total = llm_report[f"llm:{set_name}"].get(field, [0, 0])
            pct = 100.0 * agree / total if total else None
            per_set[set_name][field] = pct
            if pct is not None and pct < 95.0:
                passed = False
    return passed, pcts, per_set


# ---------------------------------------------------------------- commands


def write_enriched_catalog(enriched):
    """Write the five new fields into exercises.json by text surgery:
    the new lines go after each record's `muscles` line (every record
    carries exactly one, inline, at 4-space indent). Every other byte
    of the file survives: a whole-file json.dumps would reformat the
    46,810-line file (indent 2 with inline short arrays and raw
    UTF-8) into 53,904 lines of noise. The rewrite is verified by a
    round-trip parse against the resolved data."""
    raw = CATALOG_PATH.read_text(encoding="utf-8")
    decoder = json.JSONDecoder()
    idx = raw.find("[") + 1
    spans = []
    while True:
        while idx < len(raw) and raw[idx] in " \t\r\n,":
            idx += 1
        if idx >= len(raw) or raw[idx] == "]":
            break
        obj, end = decoder.raw_decode(raw, idx)
        spans.append((idx, end, obj["id"]))
        idx = end
    if len(spans) != len(enriched):
        raise SystemExit(f"catalog spans {len(spans)} != enriched {len(enriched)}")
    by_id = {ex["id"]: ex for ex in enriched}
    parts, cursor = [], 0
    for start, end, vid in spans:
        ex = by_id[vid]
        span = raw[start:end]
        m = re.search(r'\n    "muscles": \[[^\]]*\],', span)
        if not m:
            raise SystemExit(f"no inline muscles line in record {vid}")
        insert_at = start + m.end()

        def js(value):
            return json.dumps(value, ensure_ascii=False)

        lines = [
            f'\n    "movementPattern": {js(ex["movementPattern"])},',
            f'\n    "mechanic": {js(ex["mechanic"])},',
            f'\n    "force": {js(ex["force"])},',
            f'\n    "primaryMuscles": {js(ex["primaryMuscles"])},',
            f'\n    "secondaryMuscles": {js(ex["secondaryMuscles"])},',
        ]
        parts.append(raw[cursor:insert_at])
        parts.append("".join(lines))
        cursor = insert_at
    parts.append(raw[cursor:])
    new_raw = "".join(parts)
    reparsed = json.loads(new_raw)
    if reparsed != enriched:
        raise SystemExit("enriched catalog round-trip mismatch")
    CATALOG_PATH.write_text(new_raw, encoding="utf-8")


def cmd_crosswalk(args):
    fdb, movekit = load_sources(args.datasets_dir)
    catalog = load_catalog()
    truth = crosswalk(catalog, fdb, movekit)
    out = args.out_dir / "ground-truth.json"
    out.write_text(json.dumps(truth, indent=1, ensure_ascii=False))
    counts = Counter()
    for entry in truth.values():
        for field in entry["fields"]:
            if field in FIELDS:
                counts[field] += 1
    print(f"ground truth: {len(truth)} exercises with >= 1 field")
    for field in FIELDS:
        print(f"  {field}: {counts[field]}/{len(catalog)}")
    print(f"  movekit pairs: {sum(1 for e in truth.values() if 'movekit' in e)}")
    print(f"  fdb pairs: {sum(1 for e in truth.values() if 'fdb' in e)}")
    print(f"wrote {out}")


def cmd_rules(args):
    catalog = load_catalog()
    truth = json.loads((args.out_dir / "ground-truth.json").read_text())
    proposals = {}
    for ex in catalog:
        prop = rule_propose(ex)
        if prop:
            proposals[ex["id"]] = prop
    out = args.out_dir / "rule-proposals.json"
    out.write_text(json.dumps(proposals, indent=1, ensure_ascii=False))
    print(f"rule proposals: {len(proposals)}/{len(catalog)} exercises")
    acc, _ = accuracy_report(truth, proposals, {})
    for field in FIELDS[:3]:
        agree, total = acc["rule"].get(field, [0, 0])
        pct = 100.0 * agree / total if total else 0
        print(f"  rule vs ground truth {field}: {agree}/{total} = {pct:.1f}%")


def cmd_llm(args):
    catalog = load_catalog()
    run_llm(catalog, args.out_dir, limit=args.limit)


def cmd_review_queue(args):
    catalog = load_catalog()
    truth = json.loads((args.out_dir / "ground-truth.json").read_text())
    proposals = json.loads((args.out_dir / "rule-proposals.json").read_text())
    llm = json.loads((args.out_dir / "llm-classification.json").read_text())
    build_review_queue(catalog, truth, proposals, llm, args.out_dir)


def cmd_emit(args):
    catalog = load_catalog()
    truth = json.loads((args.out_dir / "ground-truth.json").read_text())
    proposals = json.loads((args.out_dir / "rule-proposals.json").read_text())
    llm = json.loads((args.out_dir / "llm-classification.json").read_text())
    overrides_path = args.out_dir / "review-overrides.json"
    overrides = json.loads(overrides_path.read_text()) if overrides_path.exists() else {}
    acc, sets = accuracy_report(truth, proposals, llm)
    passed, pcts, per_set = q007_check(acc)
    print("Q-007 (LLM agreement with ground truth, per field):")
    for field in FIELDS:
        pct, agree, total = pcts[field]
        print(f"  {field}: {agree}/{total} = {pct:.1f}%")
    for set_name in ("movekit", "fdb"):
        line = ", ".join(
            f"{f}={per_set[set_name][f]:.1f}%" if per_set[set_name][f] is not None else f"{f}=n/a" for f in FIELDS
        )
        print(f"  {set_name} set ({len(sets[set_name])} pairs): {line}")
    if not passed and not args.force:
        raise SystemExit("Q-007 bar NOT met: enriched catalog not written.")
    enriched, provenance, stats = resolve(catalog, truth, llm, overrides)
    # Coverage: every exercise carries all five fields.
    missing = [
        ex["id"] for ex in enriched if any(ex.get(f) in (None, "", []) and f != "secondaryMuscles" for f in FIELDS)
    ]
    if missing:
        raise SystemExit(f"coverage incomplete: {len(missing)} missing: {missing[:5]}")
    write_enriched_catalog(enriched)
    prov_path = REPO_ROOT / "knowledge" / "features" / "exercises-provenance.json"
    prov_path.write_text(json.dumps(provenance, indent=1, ensure_ascii=False) + "\n")
    print(f"wrote {CATALOG_PATH} ({len(enriched)} exercises)")
    print(f"wrote {prov_path}")
    for field in FIELDS:
        mix = {m: stats.get(f"{field}:{m}", 0) for m in ("crosswalk", "llm", "human")}
        print(f"  {field}: {mix}")
    # Accuracy report (markdown, next to the spec).
    report = args.out_dir / "mapping-report.md"
    lines = [
        "# Cycle 020 mapping report",
        "",
        (f"Datasets: free-exercise-db {PINNED['free-exercise-db']['sha']}, movekit {PINNED['movekit']['sha']}."),
        "",
        "## Q-007 (LLM vs ground truth, per field)",
        "",
    ]
    for field in FIELDS:
        pct, agree, total = pcts[field]
        lines.append(f"- {field}: {agree}/{total} = {pct:.1f}%")
    for set_name in ("movekit", "fdb"):
        lines.append(
            f"- {set_name} set ({len(sets[set_name])} pairs): "
            + ", ".join(
                f"{f}={per_set[set_name][f]:.1f}%" if per_set[set_name][f] is not None else f"{f}=n/a" for f in FIELDS
            )
        )
    lines += ["", "## Rule accuracy vs ground truth", ""]
    for field in FIELDS[:3]:
        agree, total = acc["rule"].get(field, [0, 0])
        pct = 100.0 * agree / total if total else 0
        lines.append(f"- {field}: {agree}/{total} = {pct:.1f}%")
    lines += ["", "## Method mix (final values)", ""]
    for field in FIELDS:
        mix = {m: stats.get(f"{field}:{m}", 0) for m in ("crosswalk", "llm", "human")}
        lines.append(f"- {field}: {mix}")
    lines += [
        "",
        f"## Coverage: {len(enriched)}/{len(enriched)} exercises carry all five fields.",
        (f"Work pool (non-mobility): {sum(1 for e in enriched if not e.get('is_mobility'))} exercises."),
        f"Review overrides applied: {sum(len(v) for v in overrides.values())} fields.",
    ]
    report.write_text("\n".join(lines) + "\n")
    print(f"wrote {report}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("phase", choices=["crosswalk", "rules", "llm", "review-queue", "emit"])
    parser.add_argument("--datasets-dir", type=Path, default=DEFAULT_DATASETS_DIR)
    parser.add_argument("--out-dir", type=Path, default=DEFAULT_OUT_DIR)
    parser.add_argument("--limit", type=int, default=None)
    parser.add_argument("--force", action="store_true", help="emit even when the Q-007 bar fails")
    args = parser.parse_args()
    args.out_dir.mkdir(parents=True, exist_ok=True)
    {
        "crosswalk": cmd_crosswalk,
        "rules": cmd_rules,
        "llm": cmd_llm,
        "review-queue": cmd_review_queue,
        "emit": cmd_emit,
    }[args.phase](args)


if __name__ == "__main__":
    main()
