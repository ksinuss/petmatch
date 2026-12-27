"""Пять показов подряд с пересчётом ленты после каждого решения."""

import pandas as pd

from dataset import DATA, DAY, POOL, RESULTS, catalog
from evaluate import features, go_orders

HISTORY, ROUNDS = 20, 5
VERSIONS = {"39": "PetMatch 3.9", "40": "PetMatch 4.0"}


def replay():
    pets = catalog()
    users = pd.read_csv(DATA / "users.csv", index_col="user_id", keep_default_na=False)
    ratings = pd.read_csv(DATA / "interactions.csv")
    compute = features(pets, users, ratings)
    cases, labels = {}, {}
    for uid in users.index[users.cohort == "test"]:
        initial, _, truth, _, _ = compute(uid, HISTORY)
        # Симулятор хранит реакции отдельно. Go видит только оценки уже показанных карточек.
        labels[uid] = dict(zip(initial["candidates"], truth, strict=True))
        for version in VERSIONS:
            cases[uid, version] = dict(initial, case_id=f"{uid}-{version}", only_first=True,
                                       candidates=initial["candidates"].copy(),
                                       history=initial["history"].copy())

    for step in range(ROUNDS):
        replies = go_orders(list(cases.values()))
        for (uid, version), case in cases.items():
            assert len(case["history"]) == HISTORY + step
            assert len(case["candidates"]) == POOL - step
            pet = replies[case["case_id"]]["order" + version][0]
            case["candidates"].remove(pet)
            case["history"].append(dict(pet_id=pet, at=case["now"], like=bool(labels[uid][pet])))
            case["now"] += 3 * DAY  # тот же интервал, что у исходной истории

    rows = []
    for (uid, version), case in cases.items():
        shown = case["history"][HISTORY:]
        ids = [r["pet_id"] for r in shown]
        assert len(set(ids)) == ROUNDS
        likes = sum(r["like"] for r in shown)
        rows.append((VERSIONS[version], uid, likes > 0, likes, pets.loc[ids, "type"].nunique()))
    data = pd.DataFrame(rows, columns=["model", "uid", "hit", "likes", "types"])
    report = data.groupby("model", as_index=False).agg(
        users=("uid", "size"), users_with_like=("hit", "sum"), hit_rate=("hit", "mean"),
        mean_likes=("likes", "mean"), mean_distinct_types=("types", "mean"))
    report.insert(1, "initial_history", HISTORY)
    report.insert(2, "rounds", ROUNDS)
    RESULTS.mkdir(exist_ok=True)
    report.to_csv(RESULTS / "replay.csv", index=False, float_format="%.8f")
    return report


if __name__ == "__main__":
    print(replay().round(4).to_string(index=False))
