"""Воспроизводимая симуляция. Читает только статический снимок, не обращается к API."""

import json
from pathlib import Path

import numpy as np
import pandas as pd
from scipy.special import expit

ROOT = Path(__file__).resolve().parent
DATA = ROOT / "data"
RESULTS = ROOT / "results"
SEED = 42
STEPS = (0, 1, 3, 5, 10, 15, 20)
COHORTS = {"reference": 100, "train": 160, "test": 120}
POOL = 24
FIELDS = ("type", "size", "activity", "sex", "age", "city")
DAY = 86400


def catalog():
    """Возрастные группы одинаковы для всех методов сравнения."""
    records = json.loads((DATA / "catalog.json").read_text(encoding="utf-8"))
    rows = []
    for pet in records:
        if pet["status"] != "available":
            continue
        d = pet["details"]
        months = 12 * pet["age"] + d.get("age_months", 0)
        age = ("?" if not months else "До года" if months < 12 else
               "1–3 года" if months < 48 else "4–7 лет" if months < 96 else "8+")
        rows.append((pet["id"], pet["type"], d["size"], d["activity"],
                     d["sex"], age, d["location"], pet["breed"]))
    pets = pd.DataFrame(rows, columns=["pet_id", *FIELDS, "breed"]).set_index("pet_id")
    assert pets.index.is_unique and len(pets) >= POOL + max(STEPS)
    return pets


def generate(pets):
    """Скрытые предпочтения и привлекательность остаются внутри генератора."""
    rng = np.random.default_rng(SEED)
    values = pets[list(FIELDS)].to_numpy()
    appeal = rng.normal(0, .45, len(pets))
    users, events = [], []
    uid = 1_000_000  # вне диапазона владельцев демокаталога
    for era, (cohort, count) in enumerate(COHORTS.items()):
        for _ in range(count):
            uid += 1
            latent = values[rng.integers(len(pets))].copy()
            # Вид связан с прототипом. Город и желаемая активность могут отличаться.
            for j in (2, 5):
                if rng.random() < .5:
                    latent[j] = rng.choice(values[:, j])
            declared = np.where(rng.random(6) < [.72, .42, .62, .32, .4, .75], latent, "")
            declared[np.isin(declared, ["unknown", "?", "4–7 лет", "8+"])] = ""
            # Часть пользователей меняет интерес после восьмого показа.
            shift = rng.random() < .25
            new = values[rng.integers(len(pets))]
            users.append((uid, cohort, *declared))
            order = rng.choice(len(pets), size=POOL + max(STEPS), replace=False)
            for position, j in enumerate(order):
                if position == 8 and shift:
                    latent[[0, 2]] = new[[0, 2]]
                same = (values[j] == latent) & ~np.isin(latent, ["unknown", "?", ""])
                utility = -3.1 + same @ [2.4, .40, .85, .30, .60, .85] + appeal[j]
                # Стохастическая реакция не копирует ни один из двух Go-алгоритмов.
                like = int(rng.random() < expit(utility))
                at = 1735689600 + era * 160 * DAY + position * 3 * DAY
                events.append((uid, int(pets.index[j]), at, position + 1, like))
    people = pd.DataFrame(users, columns=["user_id", "cohort", *FIELDS]).set_index("user_id")
    ratings = pd.DataFrame(events, columns=["user_id", "pet_id", "at", "step", "like"])
    assert not ratings.duplicated(["user_id", "pet_id"]).any()
    windows = ratings.join(people["cohort"], on="user_id").groupby("cohort")["at"].agg(["min", "max"])
    assert windows.loc["reference", "max"] < windows.loc["train", "min"]
    assert windows.loc["train", "max"] < windows.loc["test", "min"]
    people.to_csv(DATA / "users.csv")
    ratings.to_csv(DATA / "interactions.csv", index=False)
    return people, ratings


if __name__ == "__main__":
    people, ratings = generate(catalog())
    print(f"{len(people)} профилей, {len(ratings)} оценок")
