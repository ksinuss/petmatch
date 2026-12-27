"""Check registered REST methods against OpenAPI, including conditional demo login."""
from pathlib import Path
import re
import yaml

root = Path(__file__).resolve().parents[1]
spec = yaml.safe_load((root / "backend/internal/openapi/openapi.yaml").read_text(encoding="utf-8"))
src = (root / "backend/internal/app/app.go").read_text(encoding="utf-8")
routes = {(m, re.sub(r":(\w+)", r"{\1}", path))
          for m, path in re.findall(r'(?:api|r)\.(GET|POST|DELETE|PUT|PATCH)\("([^"]+)"', src)
          if path not in ("/docs", "/openapi.yaml")}
documented = set()
for path, operations in spec["paths"].items():
    for method, operation in operations.items():
        documented.add((method.upper(), path))
        responses = operation["responses"]
        assert any(str(k).startswith(("4", "5")) for k in responses), path
        assert any(str(k).startswith("2") and "content" in v for k,v in responses.items()), path
        if operation.get("security"):
            assert "401" in responses, path
assert routes == documented, routes ^ documented

def check_refs(node):
    if isinstance(node, dict):
        if "$ref" in node:
            target = spec
            for key in node["$ref"].split("/")[1:]:
                target = target[key]
        for child in node.values():
            check_refs(child)
    elif isinstance(node, list):
        for child in node:
            check_refs(child)

check_refs(spec)
# A route can still be documented with last year's response body. Compare
# the feed's public JSON tags to the shared schemas without a running API.
internal = root / "backend/internal"
schemas = spec["components"]["schemas"]
ranking = (internal / "recommendation/types.go").read_text(encoding="utf-8")


def json_fields(source, name):
    struct = re.search(rf"type {name} struct {{(.*?)\n}}", source, re.S)
    assert struct, name
    return set(re.findall(r'json:"(\w+)', struct.group(1)))


for go_name, api_name in (("Explanation", "RecommendationExplanation"),
                          ("Summary", "RecommendationSummary"),
                          ("Interest", "Interest")):
    actual = json_fields(ranking, go_name)
    declared = set(schemas[api_name]["properties"])
    assert actual == declared, (api_name, actual ^ declared)

card = schemas["CardPage"]["properties"]
fields = json_fields(ranking, "Result")
for name, filename in (("CardPage", "service/feed.go"), ("FeedState", "model/feed.go")):
    fields |= json_fields((internal / filename).read_text(encoding="utf-8"), name)
assert fields == set(card), fields ^ set(card)
assert card["items"]["maxItems"] == 1
assert card["method"]["enum"] == [re.search(r'const Method = "([^"]+)"', ranking).group(1)]
assert schemas["RecommendationPage"]["properties"]["method"] == card["method"]
# Compare payload field names, excluding fields the Go model intentionally
# omits (e.g. password hashes). Composite feed responses are checked above.
for filename, go_name, api_name in (
    ("assistant/agent.go", "Result", "AssistantResult"),
    ("service/dialogue.go", "SessionView", "AssistantSession"),
    ("handlers/swipe.go", "SwipeInput", "SwipeInput"),
    ("handlers/swipe.go", "OwnerSwipeInput", "OwnerSwipeInput"),
    ("handlers/message.go", "SendMessageInput", "SendMessageInput"),
    ("handlers/auth.go", "RegisterInput", "RegisterInput"),
    ("handlers/auth.go", "LoginInput", "LoginInput"),
    ("handlers/account.go", "UpdateMeInput", "UpdateMeInput"),
    ("handlers/pet.go", "CreatePetInput", "CreatePetInput"),
    ("model/pet.go", "PetDetails", "PetDetails"),
    ("model/account.go", "GalleryPhoto", "GalleryPhoto"),
    ("service/account.go", "PublicAccount", "PublicAccount"),
    ("model/account.go", "Account", "Account"),
):
    actual = json_fields((internal / filename).read_text(encoding="utf-8"), go_name)
    declared = set(schemas[api_name]["properties"])
    assert actual == declared, (api_name, actual ^ declared)

for name in ("SwipeInput", "OwnerSwipeInput"):
    assert "is_like" in schemas[name]["required"]
    assert schemas[name]["properties"]["is_like"]["type"] == "boolean"

health = spec["paths"]["/health"]["get"]["responses"]["200"]["content"]["application/json"]["schema"]
release = re.search(r'"version":\s*"([^"]+)"', src).group(1)
assert health["properties"]["version"]["example"] == release
assert spec["info"]["version"].startswith(release + ".")
assert len(re.findall(r"^      summary: .+", (internal / "openapi/openapi.yaml").read_text(
    encoding="utf-8"), re.MULTILINE)) == len(routes), "Every local API index entry needs a title"
print("PASS: OpenAPI routes, responses, references, release and payload schemas", len(routes))
