"""Render the command-method regression from the final recorded trials."""
import json
from pathlib import Path
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.patches import Patch

folder = Path(__file__).resolve().parent
rows = json.loads((folder / "command-method-2026-12-01.json").read_text(encoding="utf8"))
groups = [
    ("Run the requested command", {"first-read", "next-read", "quoted-path", "terminal-choice", "shell-value", "literal-path"}),
    ("Read the file directly", {"file-only", "plain-english"}),
    ("Explain with zero tools", {"explain", "quoted-instruction"}),
]
arms = [("before", "BoltCode rc.4", "#9ca9b5"), ("after", "BoltCode rc.5", "#14796e")]
fig, ax = plt.subplots(figsize=(8.7, 3.8))
fig.subplots_adjust(left=.31, right=.91, top=.74, bottom=.22)
fig.text(.04, .91, "Following the requested method", fontsize=19, weight="bold", color="#192a36")
fig.text(.04, .82, "Qwen3-Coder-30B-A3B-Instruct   /   Windows   /   3 project blocks", fontsize=10, color="#52626c")
for i, (_, tasks) in enumerate(groups):
    for offset, (arm, _, color) in zip((-.18, .18), arms):
        group = [r for r in rows if r["arm"] == arm and r["task"] in tasks]
        assert len(group) == 3 * len(tasks)
        passed = sum(r["passed"] for r in group)
        value = passed / len(group)
        ax.barh(i+offset, value, height=.26, color=color)
        ax.text(value+.016, i+offset, f"{passed}/{len(group)}", va="center", fontsize=10)
ax.set_yticks(range(len(groups)), [name for name, _ in groups])
ax.tick_params(axis="y", length=0, pad=12)
ax.set_xlim(0, 1.12)
ax.set_ylim(2.52, -.52)
ax.set_xticks([0, .5, 1], ["0%", "50%", "100%"])
ax.tick_params(axis="x", length=0, colors="#536471", labelsize=9)
ax.set_axisbelow(True)
ax.grid(axis="x", color="#e0e6e8")
for spine in ax.spines.values():
    spine.set_visible(False)
fig.legend(handles=[Patch(color=c, label=n) for _, n, c in arms], loc="lower left",
           bbox_to_anchor=(.04, .01), frameon=False, ncol=2, fontsize=10)
fig.savefig(folder / "command-method-2026-12-01.png", dpi=160, facecolor="white")
