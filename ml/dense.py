"""Optional local multilingual embeddings. A failed/missing Ollama
never prevents the offline ranker from operating.
"""
from collections import OrderedDict
import http.client
import json
from threading import Lock, Thread
from time import monotonic
from urllib.parse import urlsplit

import numpy as np


class LocalEncoder:
    """Bounded in-process cache containing public descriptions only."""
    def __init__(self, url: str, model: str):
        self.target, self.model = urlsplit(url), model
        if (self.target.scheme != "http" or self.target.hostname not in
                {"127.0.0.1", "localhost", "host.docker.internal", "::1"}
                or self.target.path != "/api/embed" or self.target.query or self.target.username):
            raise ValueError("Use a local Ollama /api/embed endpoint")
        self.vectors = OrderedDict()
        self.lock = Lock()
        self.busy = False
        self.retry_after = 0

    def _infer(self, texts, timeout):
        conn = http.client.HTTPConnection(self.target.hostname, self.target.port or 11434, timeout=timeout)
        try:
            raw = json.dumps({"model": self.model, "input": list(texts)}, ensure_ascii=False).encode()
            conn.request("POST", "/api/embed", raw, {"Content-Type": "application/json"})
            resp = conn.getresponse()
            if resp.status != 200:
                raise ValueError("Embeddings unavailable")
            vectors = np.array(json.loads(resp.read(8 << 20))["embeddings"], dtype=np.float32)
            if (vectors.ndim != 2 or vectors.shape[0] != len(texts) or vectors.shape[1] < 2
                    or not np.isfinite(vectors).all()):
                raise ValueError("Unexpected vector shape")
            norms = np.linalg.norm(vectors, axis=1, keepdims=True)
            if np.any(norms == 0):
                raise ValueError("Zero vector")
            return vectors / norms
        finally:
            conn.close()

    def _warm(self, missing):
        try:
            for start in range(0, len(missing), 16):
                batch = missing[start:start + 16]
                matrix = self._infer(batch, 40)
                with self.lock:
                    for text, vector in zip(batch, matrix):
                        self.vectors[text] = vector
                        self.vectors.move_to_end(text)
                    while len(self.vectors) > 1600:
                        self.vectors.popitem(last=False)
        except (OSError, ValueError, TypeError, KeyError, http.client.HTTPException):
            self.retry_after = monotonic() + 30
        finally:
            with self.lock:
                self.busy = False

    def similarity(self, query, texts):
        with self.lock:
            if self.retry_after > monotonic():
                return None
            missing = [doc for doc in texts if doc not in self.vectors]
            if missing:
                if not self.busy:
                    self.busy = True
                    Thread(target=self._warm, args=(missing,), daemon=True).start()
                return None
            vectors = [self.vectors[text] for text in texts]
        try:
            needle = self._infer([query], .55)[0]
            similarity = np.asarray(vectors) @ needle
            # Normalize similarity differences only within this candidate set.
            if np.ptp(similarity) < .02:
                return None
            return (similarity - similarity.min()) / np.ptp(similarity)
        except (OSError, ValueError, TypeError, KeyError, http.client.HTTPException):
            self.retry_after = monotonic() + 30
            return None
