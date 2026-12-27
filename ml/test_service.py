"""Contract, consistency, soft retrieval, privacy and optional encoder tests."""
import json
import os
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest.mock import patch

from fastapi.testclient import TestClient

from .api import app
from .corpus import examples, norm, TEMPLATES
from .dense import LocalEncoder
from .semantics import rank


class ServiceTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with patch.dict(os.environ, {"OLLAMA_EMBED_URL": ""}):
            cls.client = TestClient(app).__enter__()

    @classmethod
    def tearDownClass(cls):
        cls.client.__exit__(None, None, None)

    def test_examples(self):
        rows = examples()
        self.assertEqual(len(TEMPLATES), 13)
        self.assertEqual(sum(r.split == "train" for r in rows), 3120)
        self.assertEqual(len(set(norm(r.text) for r in rows)), len(rows))
        self.assertEqual(rows, examples())

    def test_known(self):
        self.assertEqual(self.client.get("/health").json()["status"], "ok")
        for text, intent in [
            ("Покажи ещё", "show_more"), ("Сравни первую и третью", "compare_pets"),
            ("Открой избранное", "favorites"), ("Ищу щенка от 2 до 5 лет", "find_pet"),
            ("Расскажи о владельце", "get_shelter"), ("Подготовь заявку", "prepare_request"),
            ("Подбери по моему профилю", "recommend_pet")
        ]:
            with self.subTest(text=text):
                ans = self.client.post("/analyze", json={"text": text}).json()
                self.assertEqual(ans["intent"], intent)
                self.assertGreater(ans["confidence"], .5)
                self.assertFalse(ans["semantic"])

    def test_bad_request_does_not_echo_user_text(self):
        for body in [
            {"text":" "}, {"text":"abc", "private_notes":"secret"},
            {"text":"secret"*900}, {"text":"secret", "documents":[{"id":-1, "text":"x"}]},
            {"text":"secret", "documents":[{"id":1, "text":"x"}] * 2}
        ]:
            response = self.client.post("/analyze", json=body)
            self.assertEqual(response.status_code, 422)
            self.assertNotIn("secret", response.text)

    def test_preserve_semantic_query(self):
        docs = [{"id": 5, "text":"Обожает бегать в парке"},
                {"id": 6, "text":"Предпочитает тишину и неспешные прогулки"}]
        ans = self.client.post("/analyze", json={"text": "Покажи ещё", "documents": docs,
                                                  "semantic_query": "Напарник для пробежек"}).json()
        self.assertEqual(ans["intent"], "show_more")
        self.assertTrue(ans["semantic"])
        self.assertGreater(ans["scores"]["5"], ans["scores"]["6"])
        self.assertEqual(set(ans["scores"]), {"5", "6"})
        ans = self.client.post("/analyze", json={"text":"Хочу кошку", "documents":docs}).json()
        self.assertFalse(ans["semantic"])

    def test_soft_preferences(self):
        for q, relevant, opposite in [
            ("Ищу компаньона для пробежек", "Энергичный и активный", "Спокойный компаньон"),
            ("Не хочу шумного", "Спокойный", "Шумный"),
            ("Не хочу активного", "Любит тишину", "Шустрый и активный"),
            ("Хочу чтобы не требовал внимания", "Самостоятельный", "Требует много внимания"),
            ("Чтобы лежал на диване", "Ценит тишину", "Энергичная и подвижная"),
            ("Котик на руках", "Любит обниматься", "Не любит сидеть на руках"),
            ("Напарник для бега", "Любит движение", "Не бегает"),
        ]:
            with self.subTest(q=q):
                scores, _ = rank(q, {1:relevant, 2:opposite, 3:"Неизвестно"})
                self.assertGreater(scores[1], scores[2])
                self.assertGreater(scores[1], scores[3])

    def test_lsa_and_fresh_descriptions(self):
        docs = {i:f"Питомец номер {i} с мягкой шерстью" for i in range(1, 50)}
        docs[38] = "Энергичная собака"
        scores, _ = rank("Для пробежек", docs)
        self.assertEqual(max(scores, key=scores.get), 38)
        docs[38], docs[15] = docs[15], docs[38]
        scores, _ = rank("Для пробежек", docs)
        self.assertEqual(max(scores, key=scores.get), 15)

    def test_local_encoder(self):
        with self.assertRaises(ValueError):
            LocalEncoder("https://example.org/api/embed", "model")
        calls = []

        class Fake(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_POST(self):
                req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                calls.append(req["input"])
                values = [[0., 1.] if q == "Игры" else [1., 0.] for q in req["input"]]
                self.send_response(200)
                self.end_headers()
                self.wfile.write(json.dumps({"embeddings": values}).encode())

        with ThreadingHTTPServer(("127.0.0.1", 0), Fake) as httpd:
            threading.Thread(target=httpd.serve_forever, daemon=True).start()
            local = LocalEncoder(f"http://127.0.0.1:{httpd.server_port}/api/embed", "test")
            texts = ("Плед", "Игры")
            self.assertIsNone(local.similarity("Тишина", texts))
            for _ in range(150):
                if not local.busy:
                    break
                time.sleep(.01)
            self.assertEqual(local.similarity("Тишина", texts).tolist(), [1., 0.])
            self.assertEqual(calls, [["Плед", "Игры"], ["Тишина"]])
            self.assertNotIn("Тишина", local.vectors)
            httpd.shutdown()


if __name__ == "__main__":
    unittest.main()
