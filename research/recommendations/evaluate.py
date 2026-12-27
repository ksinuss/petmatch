"""Офлайн-сравнение на общих кандидатах. Запуск из research/recommendations/ или из корня проекта."""

import json
import subprocess
from time import perf_counter_ns

import numpy as np
import pandas as pd
from catboost import CatBoostClassifier
from sklearn.linear_model import LogisticRegression
from sklearn.pipeline import make_pipeline
from sklearn.preprocessing import StandardScaler

from dataset import ROOT, RESULTS, STEPS, POOL, FIELDS, SEED, catalog, generate

METHODS = ("Случайный", "Популярность", "Профиль", "Контент", "Соседи",
           "PetMatch 3.9", "PetMatch 4.0", "LogisticRegression", "CatBoost")
METRICS = ("Hit@1", "P@5", "R@10", "NDCG@10", "Hit@5", "MRR", "Diversity@5")
DISCOUNT = 1 / np.log2(np.arange(2, 12))
PAIR = np.triu_indices(5, k=1)


def metrics(y, types, order):
    """При нуле релевантных карточек Recall и NDCG не определены. MRR равен нулю."""
    ordered = y[order]
    hits = np.flatnonzero(ordered)
    n = len(hits)
    top = ordered[:10]
    labels = types[order[:5]]
    return (ordered[0], ordered[:5].mean(), top.sum() / n if n else np.nan,
            top @ DISCOUNT / DISCOUNT[:min(n, 10)].sum() if n else np.nan,
            ordered[:5].max(), 1 / (hits[0] + 1) if n else 0,
            np.mean(labels[PAIR[0]] != labels[PAIR[1]]))


def features(pets, people, ratings):
    """Замороженные признаки каталога и ранней когорты. Целевые пользователи исключены."""
    ref = ratings[ratings.user_id.isin(people.index[people.cohort == "reference"])]
    likes = ref[ref.like == 1][["user_id", "pet_id"]]
    community = [dict(user_id=int(u), pet_id=int(p), like=True) for u, p in likes.to_numpy()]
    matrix = pd.crosstab(likes.user_id, likes.pet_id).reindex(columns=pets.index, fill_value=0)
    matrix = matrix.to_numpy(dtype=float)
    norms = np.linalg.norm(matrix, axis=1)
    counts = ref.groupby("pet_id").like.agg(["sum", "count"]).reindex(pets.index, fill_value=0)
    popularity = ((counts["sum"] + 1) / (counts["count"] + 2)).to_numpy()
    values = pets.to_numpy()
    same = values[:, None, :] == values[None, :, :]
    same &= ~np.isin(values[:, None, :], ["", "unknown", "?"])
    sim = (same @ [.45, .10, .10, .10, .10, 0, .15]) * same[:, :, 0]
    byuser = {uid: g.sort_values("step") for uid, g in ratings.groupby("user_id")}

    def compute(uid, n):
        group = byuser[uid]
        past, target = group.iloc[:n], group.iloc[-POOL:]
        assert set(past.pet_id).isdisjoint(target.pet_id)
        assert not n or past['at'].max() < target['at'].min()
        idx = pets.index.get_indexer(target.pet_id)
        pos = pets.index.get_indexer(past.pet_id[past.like == 1])
        neg = pets.index.get_indexer(past.pet_id[past.like == 0])
        row = people.loc[uid, list(FIELDS)].to_numpy()
        declared = dict(zip(("preferred_type", "preferred_size", "activity", "preferred_sex",
                             "preferred_age"), row[:5]))
        history = [dict(pet_id=int(x.pet_id), like=bool(x.like), at=int(x.at))
                   for x in past.itertuples()]
        request = dict(case_id=f"{uid}-{n}", user_id=int(uid), profile=declared, location=row[5],
                       candidates=target.pet_id.tolist(), history=history, community=community,
                       now=int(group["at"].iloc[n]))
        attrs = values[idx, :len(FIELDS)]
        alignment = (attrs == row) * (row != "")
        def affinity(items):
            return sim[np.ix_(idx, items)].sum(axis=1) / (len(items) + 2)

        match = alignment @ [4, 1, 1, 1, 1.5, 1]
        positive, negative = affinity(pos), affinity(neg)
        content = positive - .4 * negative
        influence = matrix[:, pos].sum(axis=1) / (norms * np.sqrt(max(len(pos), 1)))
        neighbors = influence @ matrix[:, idx] / max(1, influence.sum())
        recent = past.tail(5)
        last = pets.index.get_indexer(recent.pet_id)
        short = sim[np.ix_(idx, last)] @ (2 * recent.like.to_numpy() - 1) / (len(last) + 2)
        X = np.column_stack((alignment, positive, negative, short, popularity[idx], neighbors,
                             np.full(POOL, n), np.full(POOL, len(pos))))
        scores = [np.random.default_rng(SEED + uid).random(POOL), popularity[idx], match,
                  content, neighbors]
        return request, X, target.like.to_numpy(), attrs[:, 0], scores
    return compute


def go_orders(cases):
    """Загружаем идентификаторы и историю в CLI. Оценки тестовых кандидатов не передаём."""
    command = ["go", "run", "./backend/research/benchmark", "-catalog", "research/recommendations/data/catalog.json"]
    # Передача строками через stdin, без файлов с копиями истории сообщества.
    community = json.dumps(cases[0]["community"], separators=(",", ":"))
    def encode(case):
        data = {k: v for k, v in case.items() if k != "community"}
        return json.dumps(data, ensure_ascii=False)[:-1] + ',"community":' + community + '}'
    payload = "\n".join(map(encode, cases)) + "\n"
    process = subprocess.run(command, input=payload, text=True, encoding="utf-8",
                             stdout=subprocess.PIPE, cwd=ROOT.parent.parent, check=True)
    parsed = [json.loads(line) for line in process.stdout.splitlines() if line.strip()]
    index = {x["case_id"]: x for x in parsed}
    assert len(parsed) == len(index) == len(cases)
    return index


def evaluate(pets, people, ratings):
    compute = features(pets, people, ratings)
    rng = np.random.default_rng(SEED + 1)
    train = [compute(u, int(rng.choice(STEPS))) for u in people.index[people.cohort == "train"]]
    X, y = np.vstack([r[1] for r in train]), np.concatenate([r[2] for r in train])
    clf = make_pipeline(StandardScaler(), LogisticRegression(max_iter=500, random_state=SEED))
    trees = CatBoostClassifier(iterations=100, depth=4, learning_rate=.08, random_seed=SEED,
                               verbose=False, thread_count=1, allow_writing_files=False)
    for model in (clf, trees):
        model.fit(X, y)

    tasks = [compute(u, n) for u in people.index[people.cohort == "test"] for n in STEPS]
    backend = go_orders([task[0] for task in tasks])
    rows = []
    for case, x, truth, types, scores in tasks:
        uid, n = case["user_id"], len(case["history"])
        candidates = np.asarray(case["candidates"])
        positions = dict(zip(candidates, range(POOL)))
        reply = backend[case["case_id"]]
        orders = []
        # Время Python включает оценку по готовым признакам и сортировку.
        # Длительность вычислений Go передаёт CLI отдельно в микросекундах.
        for score in scores + [clf, trees]:
            start = perf_counter_ns()
            prediction = score if isinstance(score, np.ndarray) else score.predict_proba(x)[:, 1]
            order = np.argsort(-prediction, kind="stable")
            orders.append((order, (perf_counter_ns() - start) / 1e3))
        for j, version in enumerate(("39", "40")):
            ids = reply["order" + version]
            assert len(ids) == POOL and set(ids) == set(candidates), (case["case_id"], version, ids)
            orders.insert(5 + j, (np.array([positions[p] for p in ids]), reply["us" + version]))
        for method, (order, microseconds) in zip(METHODS, orders, strict=True):
            rows.append((uid, n, method, *metrics(truth, types, order), microseconds,
                         *list(candidates[order[:5]])))
    data = pd.DataFrame(rows, columns=["uid", "history", "model", *METRICS,
                                       "us", *[f"pet{i}" for i in range(1, 6)]])
    result = []
    for (n, method), group in data.groupby(["history", "model"]):
        scores = group[list(METRICS)].mean()
        coverage = len(np.unique(group.filter(regex=r"^pet\d").to_numpy())) / len(pets)
        result.append((n, method, len(group), group["NDCG@10"].count(), *scores,
                       coverage, np.median(group.us) if method.startswith("PetMatch") else np.nan))
    report = pd.DataFrame(result, columns=["history", "model", "users", "users_with_like",
                                          *METRICS, "Coverage@5", "Go_median_us"])
    RESULTS.mkdir(exist_ok=True)
    report.to_csv(RESULTS / "metrics.csv", index=False, float_format="%.8f")
    # Единица бутстрэпа — пользователь при заранее выбранной длине истории.
    paired = data[data.history == 20].pivot(index="uid", columns="model", values="NDCG@10")
    diff = (paired["PetMatch 4.0"] - paired["PetMatch 3.9"]).dropna().to_numpy()
    resampled = np.random.default_rng(SEED).choice(diff, (3000, len(diff)), replace=True)
    interval = np.quantile(resampled.mean(axis=1), [.025, .975])
    bootstrap = dict(n=len(diff), delta=diff.mean(), lower=interval[0], upper=interval[1])
    (RESULTS / "paired.json").write_text(json.dumps(bootstrap, indent=2), encoding="utf-8")
    return report, bootstrap


if __name__ == "__main__":
    pets = catalog()
    users, events = generate(pets)
    table, difference = evaluate(pets, users, events)
    print(table[table.history == 20].round(4).to_string(index=False))
    print(difference)
