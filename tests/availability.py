"""Black-box checks against an isolated demonstration environment.

Use --stage ready before stopping ML and restarting API, then --stage degraded.
Only a newly created disposable user is modified. Its login is carried between
runs in an owner-readable temporary file outside the repository.
"""
import argparse
import json
from pathlib import Path
import secrets
from urllib.request import Request, urlopen


def require(condition, error):
    if not condition:
        raise RuntimeError(error)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--stage", choices=("ready", "degraded"), required=True)
    parser.add_argument("--base", default="http://127.0.0.1:3000/api")
    parser.add_argument("--state", required=True, type=Path)
    args = parser.parse_args()
    base = args.base.rstrip("/")
    token = ""

    def call(method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Content-Type": "application/json"}
        if token:
            headers["Authorization"] = "Bearer " + token
        req = Request(base + path, data=data, method=method, headers=headers)
        with urlopen(req, timeout=15) as result:
            return json.load(result)

    def ask(text, revision):
        return call("POST", "/ai/chat", {"revision": revision, "messages": [
            {"role": "user", "content": text}
        ]})

    health = call("GET", "/health")
    require(health.get("status") == "ok" and health.get("demo"), "Need an isolated demo")
    if args.stage == "ready":
        require(not args.state.exists(), "Use a new private state path")
        account = call("POST", "/auth/register", {
            "email": secrets.token_hex(10) + "@example.invalid",
            "display_name": "Проверка перезапуска", "password": secrets.token_urlsafe(18), "role": "user"
        })
        token = account["token"]
        result = ask("Ищу кошку в Москве", 0)
        require(result.get("intent_model") and result["revision"] == 1, "ML not connected")
        ids = [pet["id"] for pet in result["pets"]]
        require(len(ids) >= 2, "Fresh demo needed")
        call("PUT", f"/favorites/{ids[0]}")
        with args.state.open("x", encoding="utf-8") as file:
            args.state.chmod(0o600)
            json.dump({"token": token, "ids": ids}, file)
        print("PASS: classifier connected, saved search and favorite")
        return

    data = json.loads(args.state.read_text(encoding="utf-8"))
    token, ids = data["token"], data["ids"]
    session = call("GET", "/ai/session")
    require(session["revision"] == 1, "Session missing after restart")
    require([p["id"] for p in session["turns"][0]["result"]["pets"]] == ids, "Cards changed")
    require(ids[0] in session["saved_ids"], "Favorite missing after restart")
    r = ask("Покажи ещё", 1)
    require(not r.get("intent_model") and r["provider"] == "catalog", "ML must be offline")
    require(r["revision"] == 2 and r["pets"] and all(
        p["type"] == "cat" and p["details"]["location"] == "Москва" and p["id"] not in ids
        for p in r["pets"]), "Offline search lost state")
    require(not call("GET", "/adoption-requests"), "Unexpected adoption request")
    args.state.unlink()
    print("PASS: access, session and favorite survived restart, offline search works")


if __name__ == "__main__":
    main()
