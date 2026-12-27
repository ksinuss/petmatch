"""Evaluate the conversation API on a fresh demo DB. Creates one test account per API.
Python standard library only. Pass --baseline for a second instance running version 4.0.
"""
import argparse
import json
import secrets
from collections import Counter
from pathlib import Path
from statistics import median
from time import perf_counter
from urllib.request import Request, urlopen

SPECIES = {"cat": "кошку", "dog": "собаку", "rabbit": "кролика", "bird": "птицу"}
OPENERS = ["Ищу ", "Покажи ", "Хочу найти ", "Подбери "]
FLOWS = {
    "next": ("Покажи ещё", "Покажи ещё"),
    "compare": ("Сравни первых двух", "Подробнее о втором"),
    "explain": ("Почему первый?", "Покажи владельца"),
    "correct": ("Нужна девочка", "Нет, лучше мальчик"),
    "prepare": ("Подробнее о третьем", "Подготовь заявку на первого"),
}


class Driver:
    def __init__(self, base, expected):
        self.base = base.rstrip("/")
        self.token = ""
        self.timings = []
        self.models = Counter()
        self.version = self.call("GET", "/health")["version"]
        if self.version != expected:
            raise RuntimeError(f"Expected {expected}, found {self.version}")
        name = secrets.token_hex(8)
        self.token = self.call("POST", "/auth/register", {
            "email": f"test-{name}@example.invalid", "display_name": "Аналитик",
            "role": "user", "password": secrets.token_hex(14)
        })["token"]
        self.revision = 0

    def call(self, method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Content-Type": "application/json"}
        if self.token:
            headers["Authorization"] = "Bearer " + self.token
        req = Request(self.base + path, data=data, headers=headers, method=method)
        with urlopen(req, timeout=48) as res:
            return json.load(res)

    def start(self):
        self.history = []
        if self.version != "4.0" and self.revision:
            self.revision = self.call("DELETE", f"/ai/session?revision={self.revision}")["revision"]

    def ask(self, query):
        msg = {"role": "user", "content": query}
        self.history.append(msg)
        data = {"messages": self.history}
        if self.version != "4.0":
            data = {"messages": [msg], "revision": self.revision}
        t = perf_counter()
        r = self.call("POST", "/ai/chat", data)
        self.timings.append((perf_counter() - t) * 1000)
        if r["provider"] != "catalog":
            raise ValueError("This benchmark requires local mode without cloud services or LLM")
        self.models[r.get("intent_model", "rules")] += 1
        self.revision = r.get("revision", 0)
        cards = r.get("pets") or []
        ids = [p["id"] for p in cards]
        self.history.append({"role": "assistant", "content": r["answer"], "pet_ids": ids[:4]})
        assert len(set(ids)) == len(ids) and all(p["status"] == "available" for p in cards)
        return r, ids

    def check(self, species, start, flow):
        self.start()
        first, ids = self.ask(start + SPECIES[species])
        second, a = self.ask(FLOWS[flow][0])
        third, b = self.ask(FLOWS[flow][1])
        for r in (first, second, third):
            if not r.get("pets") or any(p["type"] != species for p in r["pets"]):
                return False
        if len(ids) < 3:
            return False
        if flow == "next":
            return len(set(ids + a + b)) == len(ids + a + b)
        if flow == "compare":
            return bool(second.get("comparison")) and a == ids[:2] and b == ids[1:2]
        if flow == "correct":
            return all(p["details"]["sex"] == sex for r, sex in
                       [(second, "female"), (third, "male")] for p in r["pets"])
        if flow == "prepare":
            return a == ids[2:3] and a == b and third.get("confirmation_pet_id") == a[0]
        if flow == "explain":
            owner = first["pets"][0]["owner_id"]
            return (a == b == ids[:1] and any(c["pet_id"] == a[0] for c in second.get("compatibility", []))
                    and any(x["id"] == owner for x in third.get("shelters", [])))

    def evaluate(self):
        results = {}
        for flow in FLOWS:
            successes = [self.check(species, opener, flow) for species in SPECIES for opener in OPENERS]
            results[flow] = {"passed": sum(successes), "cases": len(successes)}
            print(self.version, flow, results[flow], flush=True)
        assert not self.call("GET", "/adoption-requests")
        return {"cases": sum(x["cases"] for x in results.values()),
                "passed": sum(x["passed"] for x in results.values()),
                "flows": results, "turns": len(self.timings), "routers": dict(self.models),
                "median_ms": round(median(self.timings), 1),
                "p95_ms": round(sorted(self.timings)[(95 * len(self.timings) - 1) // 100], 1),
                "adoption_requests": 0}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", default="http://localhost:3000/api")
    parser.add_argument("--baseline")
    parser.add_argument("--write", action="store_true")
    args = parser.parse_args()
    pairs = ([("4.0", args.baseline)] if args.baseline else []) + [("5.1", args.base)]
    results = {version: Driver(addr, version).evaluate() for version, addr in pairs}
    raw = json.dumps(results, indent=2, ensure_ascii=False) + "\n"
    print(raw)
    if args.write:
        Path(__file__).with_name("results_5_1.json").write_text(raw, encoding="utf-8")
