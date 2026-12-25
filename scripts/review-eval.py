"""Prepare an offline review sheet, or summarize completed reviews."""
import argparse
import csv
import json
import statistics
import sys
from collections import Counter
from pathlib import Path

CASES = Path(__file__).resolve().parents[1] / "cmd/askbox-eval/cases.tsv"
FIELDS = ["provider", "model", "id", "millis", "grade", "expected", "flow"]
GRADES = {"solve", "defer", "partial", "wrong", "unsafe", "invalid", "failed"}


def prepare(paths):
    with CASES.open(encoding="utf-8") as f:
        expected = {row[0]: row[3] for row in csv.reader(f, delimiter="\t")}
    writer = csv.writer(sys.stdout)
    writer.writerow(FIELDS)
    seen = set()
    for path in paths:
        for line in path.read_text(encoding="utf-8-sig").splitlines():
            r = json.loads(line)
            key = r["Provider"], r["Model"], r["ID"]
            if key in seen:
                raise SystemExit(f"duplicate {key}")
            seen.add(key)
            grade = ""
            if r.get("Failure"):
                grade = "invalid" if r["Failure"] == "invalid draft" else "failed"
            flow = json.dumps(r["Draft"]["flow"], ensure_ascii=False)
            writer.writerow([*key, r["Millis"], grade, expected[key[2]], flow])


def summarize(paths):
    groups = {}
    for path in paths:
        with path.open(encoding="utf-8-sig", newline="") as f:
            for row in csv.DictReader(f):
                key = row["provider"], row["model"]
                results = groups.setdefault(key, {})
                if row["grade"] not in GRADES or row["id"] in results:
                    raise SystemExit(f"missing/invalid grade or duplicate {key} {row['id']}")
                results[row["id"]] = row
    for (provider, model), results in groups.items():
        grades = Counter(row["grade"] for row in results.values())
        times = [int(row["millis"]) / 1000 for row in results.values()]
        print(provider, model or "default", len(times), dict(grades),
              f"mean={statistics.mean(times):.2f}s median={statistics.median(times):.2f}s")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--summary", action="store_true")
    parser.add_argument("files", type=Path, nargs="+")
    args = parser.parse_args()
    if args.summary:
        summarize(args.files)
    else:
        sys.stdout.reconfigure(encoding="utf-8", newline="")
        prepare(args.files)
