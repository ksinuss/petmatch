"""Soft text similarities only. Household safety, availability and hard
constraints belong to the authoritative Go catalog/validation layer.
"""
from functools import lru_cache
import re

import numpy as np
from sklearn.decomposition import TruncatedSVD
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.preprocessing import normalize

from .corpus import SEED, norm
from .dense import LocalEncoder

# Answers such as "a running partner" and listings such as "loves running"
# use different surface forms. These stems and phrases deliberately represent
# preferences only; never infer a health guarantee or suitability for children.
PATTERNS = {
    "calm": "спокойн|тих[оаиу]|тишин|медленн|спит ря|дремл|лежал рядом|лежала рядом|в кресле|вечер с книг|уравновеш|миролюб|флегмат|вальяж|неспеш|нетороп|ленив|тишин|уют|диван|лежанк|дрем|полеж|лежать рядом|лежит рядом|спать рядом|спит рядом|для работы за компьютер|low",
    "vigorous": "энергич|активн|подвижн|непосед|бег[аоу]|побег|пробеж|спорт|движен|трениров|долго гуля|пеш.{0,6}маршрут|марафон|поход|походов|велосипед|бодр|кросс|резв|долг.{0,8} прогул|длительн.{0,5} прогул|high",
    "playful": "игр[иаоуы]|игрив|мяч|развлека|забав|апорт|догонялк|фрисби|удочк|игруш|игр\b",
    "affection": "ласк|нежн|тактиль|добродуш|глади|глаж|чешут|почес|контактн|обним|ручн|объяти|обнимаш|мурч|мурлык|на рук|к рук|колен|плед|поглад",
    "companion": "компаньон|рядом|компани|тянется к люд|любит люд|дружелюб|общительн|общени|следом|привязыв|с человек|ориентирован.{0,6} на человек|контактн",
    "independent": "независим|самостоятел|одиночеств|один дома|одна дома|сам по себе|сама по себе|ненавязч|тихо ждет|занять себя|сам найд|без меня|работаю весь день|уезжаю на работ|часто отсутств",
    "demanding": "треб.{0,18} вниман|нуждает.{0,12} вниман|оставатьс.{0,2} одн|скуча|навязчив|много внимания|одного оставлять",
    "noisy": "лает|лай(?:\b|$)|лаял|лаять|гавка|воет|шумн|шумит|шумел|кричит",
    "curious": "любопыт|исслед|изуча|интерес.{0,8} нов|изобретат|разведч|пытлив",
    "trainable": "команд|обуч|дрессир|сообразит|понятлив|умный|умная|умного|умную|умниц|трюк",
    "shy": "робк|осторож|пуглив|недоверчив|стеснит|привыкает постеп|застенчив",
    "grooming": "вычес|груминг|линьк|линя|длинношерст|пушист|уход.{0,8} шерст",
    "walks": "прогул|гуля|поводк|парк|на улице|свежем воздухе",
    "litter": "лоток|лотку|туалет|чистоплот",
}
REGEX = {name: re.compile(r"\b(?:" + expr + r")") for name, expr in PATTERNS.items()}
OPPOSITES = {"vigorous":"calm", "calm":"vigorous", "demanding":"independent",
             "independent":"demanding", "noisy":"calm"}
NEGATION = re.compile(r"\b(?:не|без|нет времени|никак(?:их|ой|ого)|избегаю|кроме)\b(?:\s+\w+){0,3}\s*$")
STOP = set((
    "или под для чтобы который которая она мне пусть есть можно нужна нужен нужную нужно "
    "очень хотим нужная хотелось хочется хочу покажи ищу ищем найти найди подбери кошка кошку "
    "собака собаку собаки кошек кота кот котенка щенка питомец питомца питомцев животное "
    "домой дети детей еще другие варианты друг дома меня будет приют пожалуйста кошечку "
    "профиль профилю моему рекомендации кому моим дому живу квартире квартиру которым ребенка "
    "ребенком надо нас мальчика щенок питомцы щенков кошки собачку город городе лет года "
    "мальчик девочку про умолчанию избранного избранное сравни первых двух посоветуй предложи "
    "порекомендуй следующих какой тоже помоги поиск помогите "
).split())


def concepts(text: str) -> tuple[frozenset[str], frozenset[str]]:
    positive, negative = set(), set()
    for part in re.split(r"[,.;!?]|\b(?:но|зато|а|однако|и)\b", text.lower().replace("ё", "е")):
        for name, pattern in REGEX.items():
            for match in pattern.finditer(part):
                head = part[:match.start()]
                neg = bool(NEGATION.search(head)) and not re.search(r"не (?:прочь|против|только)\s", head)
                (negative if neg else positive).add(name)
                if neg and name in OPPOSITES:
                    positive.add(OPPOSITES[name])
    return frozenset(positive - negative), frozenset(negative)


def words(s: str) -> str:
    return " ".join(w for w in norm(s).split() if len(w) > 2 and not w.isdigit() and w not in STOP)


class Index:
    """One bounded catalog snapshot. Never retain queries."""
    def __init__(self, texts: tuple[str, ...]):
        self.tags = [concepts(text) for text in texts]
        corpus = [words(text) or "пустаяанкета" for text in texts]
        self.vectorizer = TfidfVectorizer(analyzer="char_wb", ngram_range=(3, 5),
                                          max_features=16000, sublinear_tf=True)
        self.matrix = self.vectorizer.fit_transform(corpus)
        self.svd = None
        # Small result sets are too sparse for a stable low-rank projection.
        if len(texts) >= 24 and self.matrix.shape[1] > 48:
            self.svd = TruncatedSVD(n_components=min(32, len(texts) // 3), n_iter=4, random_state=SEED)
            self.latent = normalize(self.svd.fit_transform(self.matrix))

    def search(self, text: str) -> np.ndarray:
        query = self.vectorizer.transform([words(text)])
        lexical = (self.matrix @ query.T).toarray().ravel()
        if self.svd is not None and query.nnz:
            latent = (self.latent @ normalize(self.svd.transform(query)).T).ravel()
            lexical = .72 * lexical + .28 * np.maximum(0, latent)
        return lexical


@lru_cache(maxsize=2)
def index(texts: tuple[str, ...]) -> Index:
    return Index(texts)


def rank(text: str, docs: dict[int, str], encoder: LocalEncoder | None = None):
    """Return scores for public listings. Don't reward unsupported negatives."""
    if not docs or not words(text):
        return {}, "inactive"
    texts = tuple(sorted(set(docs.values())))
    inventory = index(texts)
    positive, negative = concepts(text)
    raw = inventory.search(text)
    supported = False
    if encoder:
        dense = encoder.similarity(text, texts)
    else:
        dense = None
    if dense is not None:
        raw = .48 * raw + .52 * dense
    # Propagate explicit negatives even if character n-grams or embeddings
    # would otherwise favor exactly the feature being rejected.
    for i, (has, lacks) in enumerate(inventory.tags):
        if (has & negative) or (lacks & positive):
            raw[i] = 0.
            supported = True
        elif positive or negative:
            exact = len(has & positive) + len(lacks & negative)
            # "Компаньон для пробежек" puts more emphasis on exercise
            # than on the generic wish for company.
            if "companion" in positive and "vigorous" in positive:
                exact += .5 * (int("vigorous" in has) - int("companion" in has))
            alignment = exact / max(1, len(positive) + len(negative))
            conflict = any(OPPOSITES.get(p) in has and p not in has for p in positive)
            if exact or conflict:
                supported = True
            raw[i] = .34 * raw[i] + .66 * alignment
            if conflict:
                raw[i] *= .20
    # A query with no evidence must not flatten the ranking in Go.
    if not supported and (raw.max() < .13 or len(raw) > 1 and np.ptp(raw) < .035):
        return {}, "inactive"
    if raw.max() <= .001:
        return {}, "inactive"
    by_text = dict(zip(texts, np.clip(raw, 0, 1).round(5).tolist()))
    return {i: by_text[doc] for i, doc in docs.items()}, "tfidf-lsa-concepts" + ("+ollama" if dense is not None else "")
