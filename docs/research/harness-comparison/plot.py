"""Regenerate comparison.png from the published paired observations."""
from pathlib import Path
import json
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.patches import Rectangle

folder = Path(__file__).resolve().parent
rows = json.loads((folder / "results.json").read_text(encoding="utf8"))
agents = ["OpenCode", "BoltCode"]
tasks = ["first-read", "next-read", "json-edit"]
groups = [[r for r in rows if r["arm"] == name] for name in agents]
expected = {(b, t) for b in (1, 2, 3) for t in tasks}
for group in groups:
    assert len(group) == 9 and {(r["block"], r["task"]) for r in group} == expected
    for r in group:
        assert len(r["calls"]) == r["requests"]
        assert all(c["http"] == 200 for c in r["calls"])
        assert sum(c["input"] for c in r["calls"]) == r["inputTokens"]
        assert sum(c["output"] for c in r["calls"]) == r["outputTokens"]

ink, muted, rule = "#15253A", "#53657B", "#DAE2E8"
colors = ["#5B708E", "#087D72"]
fig, grid = plt.subplots(2, 3, figsize=(12, 6.3))
fig.patch.set_facecolor("white")
fig.subplots_adjust(left=.056, right=.968, bottom=.17, top=.70, wspace=.30, hspace=.65)
fig.text(.055,.91,"One model, two coding agents",fontsize=27,fontweight="bold",color=ink)
fig.text(.056,.847,"Qwen3-Coder-30B-A3B-Instruct  /  30.5B total parameters  /  3.3B active per token",
         fontsize=11.2,color=muted)
for i,(label,color) in enumerate(zip(["OpenCode 1.19.6","BoltCode 0.2.0-rc.4"],colors)):
    x=.057+i*.21
    fig.add_artist(Rectangle((x,.773), .014,.018, transform=fig.transFigure,color=color))
    fig.text(x+.022,.772,label,color=ink,fontsize=11)
metrics = [("Tasks passed","passed"),("Model requests","requests"),("Failed shell calls","failedShell"),
           ("Input tokens","inputTokens"),("Output tokens","outputTokens"),("Shell calls","shellCalls")]
for ax,(label,key) in zip(grid.flat,metrics):
    values = [sum(r[key] for r in g) for g in groups]
    limit = 9 if key=="passed" else max(max(values),1)
    ax.set_xlim(0,limit*1.32)
    ax.set_ylim(-.6,1.6)
    for y,v,color in zip((1,0),values,colors):
        ax.barh(y,v,height=.44,color=color,zorder=2)
        tag=f"{v}/9" if key=="passed" else f"{v:,}"
        ax.text(v+.035*limit,y,tag,va="center",fontsize=11,fontweight="bold",color=ink)
    ax.axvline(0,color=rule,linewidth=1)
    ax.set_title(label,loc="left",fontsize=13,fontweight="bold",color=ink,pad=3)
    ax.axis("off")
fig.add_artist(plt.Line2D([.055,.965],[.122,.122],transform=fig.transFigure,color=rule,linewidth=1))
fig.text(.055,.073,"Windows  /  3 projects per agent  /  3 fresh chats per project  /  totals across all 9 trials per agent",
         fontsize=10,color=muted)
fig.text(.055,.035,"Tasks: read two release markers via the requested shell, then edit a JSON setting. Token counts include repeated input.",
         fontsize=9,color=muted)
fig.savefig(folder/"comparison.png",dpi=160,facecolor="white")
