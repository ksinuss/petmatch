"""Reproduce the offline intent comparison. Run from any directory."""
from pathlib import Path
import os
import sys
import csv
from collections import Counter

ROOT = Path(__file__).resolve().parents[2]
BASE = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
for key in ("OPENBLAS_NUM_THREADS", "OMP_NUM_THREADS", "MKL_NUM_THREADS"):
    os.environ[key] = "1"

import numpy as np
from sklearn.metrics import accuracy_score, confusion_matrix, precision_recall_fscore_support

from ml.intent import DEPLOYED, baseline, fit_model, classify
from ml.corpus import TEMPLATES, norm, examples

INTENTS = list(TEMPLATES)
TITLES = {"rules":"Правила", "lr":"TF-IDF + логистическая регрессия", "svm":"TF-IDF + линейный SVM"}


def read_data():
    rows = examples()
    train = [r for r in rows if r.split == "train"]
    dev = [(r.text, r.intent) for r in rows if r.split == "dev"]
    with (BASE / "holdout.csv").open(encoding="utf-8") as f:
        test = [(r["text"], r["intent"]) for r in csv.DictReader(f)]
    assert len({norm(r.text) for r in train} | {norm(x) for x, _ in dev + test}) == len(rows) + len(test)
    assert Counter(y for _, y in test) == Counter({i:10 for i in INTENTS})
    return train, dev, test


def results():
    train, dev, test = read_data()
    models = {"rules":None, "lr":fit_model("lr"), "svm":fit_model("svm")}
    metrics, detail = [], []
    for split, pairs in (("dev", dev), ("test", test)):
        x, y = zip(*pairs)
        for tag, model in models.items():
            prediction = model.predict(x) if model else list(map(baseline, x))
            p, r, f, _ = precision_recall_fscore_support(y, prediction, labels=INTENTS,
                                                         average="macro", zero_division=0)
            metrics.append({"split":split, "model":tag, "n":len(pairs), "accuracy":accuracy_score(y, prediction),
                            "macro_p":p, "macro_r":r, "macro_f1":f})
            if split == "dev" or tag != DEPLOYED:
                continue
            for phrase, target in pairs:
                intent, confidence = classify(model, phrase)
                detail.append({"text":phrase, "expected":target, "predicted":intent, "confidence":confidence})
        if split == "dev":
            assert max(metrics, key=lambda x:x["macro_f1"])["model"] == DEPLOYED
    for name, rows in (("metrics.csv", metrics), ("predictions.csv", detail)):
        with (BASE / name).open("w", encoding="utf-8", newline="") as file:
            csv_writer = csv.DictWriter(file, fieldnames=list(rows[0]))
            csv_writer.writeheader()
            csv_writer.writerows(rows)
    return metrics, detail


def plot_results(metrics, detail):
    import matplotlib.pyplot as plt
    from matplotlib.colors import LinearSegmentedColormap

    palette = ["#6e7877", "#096c5b", "#376d9b"]
    fig, (left, right) = plt.subplots(1, 2, figsize=(14.6, 6), width_ratios=(.75, 1.15), layout="constrained")
    fig.patch.set_facecolor("white")
    x = np.arange(2)
    for idx, (tag, name) in enumerate(TITLES.items()):
        h = [row["macro_f1"] for row in metrics if row["model"] == tag]
        bars = left.bar(x + (idx - 1)*.26, h, color=palette[idx], width=.22, label=name)
        left.bar_label(bars, fmt="%.3f", padding=4, fontsize=9)
    left.set_xticks(x, ["Новые шаблоны\n832 сообщения","Авторские фразы\n130 сообщений"])
    left.set_ylim(0, 1.08)
    left.set_axisbelow(True)
    left.grid(axis="y", alpha=.20)
    left.spines[:].set_visible(False)
    left.legend(loc="upper center", bbox_to_anchor=(.5, -.11), fontsize=9, frameon=False)
    left.set_title("Macro F1 по 13 намерениям", fontsize=13, pad=14, fontweight="bold")
    confusion = confusion_matrix([r["expected"] for r in detail],[r["predicted"] for r in detail], labels=INTENTS)
    cmap = LinearSegmentedColormap.from_list("green", ["#f3f6f5", "#9acdbd", "#075c4f"])
    right.imshow(confusion, vmin=0, vmax=10, cmap=cmap)
    names = ["Поиск","По профилю","Детали","Сравнить","Уточнить","Ещё","Отказ","Избранное",
             "Владелец","Заявка","Объяснить","Сброс","Уход"]
    right.set_yticks(range(13),names, fontsize=9)
    right.set_xticks(range(13),names, rotation=42, ha="right", fontsize=9)
    right.set_ylabel("Эталон")
    right.set_xlabel("Прогноз")
    right.set_title("Ошибки классификатора на 130 фразах", fontsize=13, pad=14, fontweight="bold")
    right.spines[:].set_visible(False)
    for (i,j), v in np.ndenumerate(confusion):
        if v:
            right.text(j,i,str(v),ha="center",va="center",fontsize=9,
                       color="white" if v>7 else "#0a4239",fontweight="bold" if i==j else "normal")
    return fig


if __name__ == "__main__":
    scores, predictions = results()
    for row in scores:
        print(row["split"],row["model"],"Macro F1",round(row["macro_f1"],4))
