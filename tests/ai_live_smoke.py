"""Opt-in smoke test of running PetMatch; uses demo login, never writes adoption requests.
Run with standard-library Python. --require-agent fails when live tool calling is not available.
"""
import argparse
import json
import sys
import time
from urllib.request import Request, urlopen

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--base", default="http://localhost:3000/api", help="API root, or http://localhost:18080")
parser.add_argument("--require-agent", action="store_true", help="require verified native tools, not fallback")
args = parser.parse_args()
base = args.base.rstrip("/")
token = ""

def req(method, path, body=None):
    data = json.dumps(body, ensure_ascii=False).encode() if body is not None else None
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    with urlopen(Request(base + path, data=data, headers=headers, method=method), timeout=48) as r:
        return json.load(r)

health = req("GET", "/health")
assert health.get("version") == "5.1", health
token = req("POST", "/auth/demo", {"role": "user"})["token"]
before = req("GET", "/adoption-requests")
cases = [
    ("Хочу котёнка-мальчика до 6 месяцев", "cat", "male", 6),
    ("Хочу кролика", "rabbit", None, None),
    ("Хочу кошку, живу в квартире, работаю 6 часов, нет опыта", "cat", None, None),
]
passed = 0
for query, category, sex, max_months in cases:
    start = time.monotonic()
    result = req("POST", "/ai/chat", {"messages": [{"role": "user", "content": query}]})
    print(f"{query}: {result.get('provider')} / {result.get('mode')} / {time.monotonic()-start:.2f}s")
    tools = result.get("tools", [])
    print("  tools:", ", ".join(t["name"] + ":" + t["status"] for t in tools) or "local")
    if args.require_agent:
        assert result["provider"] in ("openrouter", "ollama") and any(t["name"] == "search_pets" and t["status"] == "ok" for t in tools), result
    cards = result.get("pets", [])
    # Demo catalog includes these categories, but a modified database may be empty.
    assert cards and len(cards) <= 4, result
    assert len({p["id"] for p in cards}) == len(cards)
    compat = {c["pet_id"]: c for c in result.get("compatibility", [])}
    for p in cards:
        live = req("GET", "/pets/" + str(p["id"]))
        age = live["age"] * 12 + live.get("details", {}).get("age_months", 0)
        assert live["status"] == "available" and live["type"] == category, live
        if sex:
            assert live["details"]["sex"] == sex, live
        if max_months is not None:
            assert 0 < age <= max_months, live
        assert p["id"] in compat, p
        c = compat[p["id"]]
        assert c["score"] is None or 0 <= c["score"] <= 100, c
        assert 0 <= c["coverage"] <= 100, c
        print("  ", p["name"], "score:", c["score"], "coverage:", c["coverage"])
    passed += 1
after = req("GET", "/adoption-requests")
assert before == after, "agent unexpectedly changed requests"
print(f"PASS: {passed}/{len(cases)} scenarios; no adoption request created")
