"""Internal, stateless NLP service. No database or external AI key."""
import logging
import os
from contextlib import asynccontextmanager

from fastapi import FastAPI, Request, HTTPException
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from pydantic import BaseModel, ConfigDict, Field

from .dense import LocalEncoder
from .intent import DEPLOYED, fit_model, classify
from .semantics import rank

MODEL = f"tfidf-{DEPLOYED}-ru-v1"


@asynccontextmanager
async def lifespan(app):
    app.state.model = fit_model()
    app.state.encoder = None
    if url := os.environ.get("OLLAMA_EMBED_URL", ""):
        try:
            app.state.encoder = LocalEncoder(url, os.environ.get("OLLAMA_EMBED_MODEL", "bge-m3"))
        except ValueError:
            logging.warning("Invalid local embed URL. Continuing with the offline model.")
    yield


app = FastAPI(title="PetMatch NLP", version="5.1", lifespan=lifespan)


class PublicDocument(BaseModel):
    model_config = ConfigDict(extra="forbid")
    id: int = Field(gt=0, strict=True)
    text: str = Field(max_length=4096)


class Query(BaseModel):
    model_config = ConfigDict(extra="forbid")
    text: str = Field(min_length=1, max_length=4096)
    semantic_query: str | None = Field(default=None, max_length=4096)
    documents: list[PublicDocument] | None = Field(default=None, max_length=1000)


@app.exception_handler(RequestValidationError)
async def validation_error(_request, _error):
    return JSONResponse(status_code=422, content={"error": "invalid_input"})


@app.get("/health")
def health():
    return {"status": "ok", "model": MODEL, "version": "5.1"}


@app.post("/analyze")
def analyze(data: Query, request: Request):
    docs = {x.id: x.text for x in data.documents or []}
    if not data.text.strip() or len(docs) != len(data.documents or []):
        raise HTTPException(422, "invalid_input")
    intent, confidence = classify(request.app.state.model, data.text)
    search_text = data.text if data.semantic_query is None else data.semantic_query
    scores, method = rank(search_text, docs, request.app.state.encoder)
    return {"intent": intent, "confidence": confidence, "model": MODEL,
            "scores": scores, "semantic": bool(scores), "semantic_model": method}
