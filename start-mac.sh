#!/bin/bash
# Run from Finder's extracted folder with bash start-mac.sh [--ollama].
# A shell override lasts for this Compose invocation only. Never source .env.
set -euo pipefail
cd "$(dirname "$0")"
case "${1:-}" in
  ""|--local) export AI_PROVIDER=local OLLAMA_EMBED_URL="" ;;
  --ollama) export AI_PROVIDER=ollama ;;
  *) echo "Запуск: bash start-mac.sh [--ollama]" >&2; exit 2 ;;
esac
if ! docker compose version >/dev/null 2>&1 || ! docker info >/dev/null 2>&1; then
  echo "Сначала запустите Docker Desktop и дождитесь запуска движка." >&2
  exit 1
fi
if [ "$AI_PROVIDER" = ollama ]; then
  if ! command -v ollama >/dev/null || ! ollama list >/dev/null 2>&1; then
    echo "Установите и откройте приложение Ollama. Можно запустить и без него командой bash start-mac.sh" >&2
    exit 1
  fi
  export OLLAMA_MODEL=qwen3:14b OLLAMA_EMBED_MODEL=bge-m3
  export OLLAMA_BASE_URL=http://host.docker.internal:11434/v1
  export OLLAMA_EMBED_URL=http://host.docker.internal:11434/api/embed
  for model in "$OLLAMA_MODEL" "$OLLAMA_EMBED_MODEL"; do
    if ! ollama show "$model" >/dev/null 2>&1; then
      echo "Загрузка модели $model в Ollama на Mac"
      ollama pull "$model"
    fi
  done
fi
# Do not create a new project name or remove the data volume on updates.
docker compose up --build -d
port="$(docker compose port web 3000 | tail -1)"
url="http://localhost:${port##*:}"
for i in {1..60}; do
  if curl -fsS --max-time 2 "$url/api/health" >/dev/null 2>&1; then
    echo "PetMatch доступен по адресу $url"
    if [ "$AI_PROVIDER" = ollama ]; then
      if ! docker compose exec -T ml python -c "import urllib.request; urllib.request.urlopen('http://host.docker.internal:11434/api/tags',timeout=4).close()" >/dev/null 2>&1; then
        echo "Контейнер пока не видит Ollama. Доступен резервный подбор. См. раздел об Ollama в README.md." >&2
      else
        echo "Контейнер видит Ollama. Реальный вызов модели можно проверить в AI-подборе по отметке Ollama."
      fi
    fi
    if command -v open >/dev/null; then open "$url" || true; fi
    exit 0
  fi
  sleep 2
done
echo "Сервис пока не готов. Проверьте docker compose ps и docker compose logs --tail=80 api ml web" >&2
exit 1
