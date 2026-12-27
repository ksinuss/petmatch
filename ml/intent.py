"""Small intent models. Only training data enters the fitted vocabulary."""
from __future__ import annotations

import re

import numpy as np
from sklearn.calibration import CalibratedClassifierCV
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.linear_model import LogisticRegression
from sklearn.model_selection import GroupKFold
from sklearn.pipeline import FeatureUnion, Pipeline
from sklearn.svm import LinearSVC
from sklearn.preprocessing import Normalizer

from .corpus import SEED, examples, norm

DEPLOYED = "lr"
RULES = {
    "reset_search": r"сначала|заново|новый поиск|сброс|обну|очист|забуд",
    "negative_feedback": r"не нрав|не понрав|не подход|не хочу|отклон|пропус|дизлайк|не мой",
    "compare_pets": r"сравн|сопостав|отлич|различ|из (них|двух)|между ними",
    "show_more": r"еще|дальше|другие вариант|следующ|продолж|других",
    "care_advice": r"уход|ухаж|подготови|что купить|адаптац|кормить|что спросить|обустро",
    "favorites": r"избран|сохранен|заклад|отложен",
    "explain_recommendation": r"почему|объясн|совместим|рейтинг|оценк|процент|обосну",
    "prepare_request": r"заявк|познаком|встреч|забрать|усынов|написать|отклик",
    "get_shelter": r"приют|хозяи|владел|куратор|отдает|адрес",
    "recommend_pet": r"рекоменд|посовет|профил|предпочт|мне подход|для меня|по истории",
    "get_details": r"подробн|фото|анкет|описа|расскажи|сколько лет|какой характер",
    "refine_search": r"только|оставь|помладше|ближе|лучше|постарше|не важ|теперь",
}


def baseline(text: str) -> str:
    q = norm(text)
    return next((intent for intent, expr in RULES.items() if re.search(expr, q)), "find_pet")


def fit_model(name: str = DEPLOYED):
    train = [row for row in examples() if row.split == "train"]
    x, y = [row.text for row in train], [row.intent for row in train]
    vectorizer = FeatureUnion([
        ("letters", TfidfVectorizer(analyzer="char_wb", ngram_range=(3, 5), preprocessor=norm, min_df=2)),
        ("words", TfidfVectorizer(ngram_range=(1, 2), preprocessor=norm, min_df=2)),
    ], transformer_weights={"letters": 1.6, "words": 1.0})
    estimator = {"svm": LinearSVC(C=1.5, random_state=SEED),
                 "lr": LogisticRegression(C=8, random_state=SEED, max_iter=500)}[name]
    model = Pipeline([("vectors", vectorizer), ("norm", Normalizer()), ("clf", estimator)])
    if name == "svm":
        # Separate templates and all their expansions during calibration.
        cv = list(GroupKFold(n_splits=3).split(x, y, groups=[row.template for row in train]))
        model = CalibratedClassifierCV(model, cv=cv, method="sigmoid", ensemble=False)
    return model.fit(x, y)


def classify(model, text: str) -> tuple[str, float]:
    scores = model.predict_proba([text])[0]
    idx = np.argmax(scores)
    return str(model.classes_[idx]), round(float(scores[idx]), 5)
