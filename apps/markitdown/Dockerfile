# syntax=docker/dockerfile:1

# MarkItDown (https://github.com/microsoft/markitdown) behind a small HTTP
# server: the API sends it uploaded CVs and stores the Markdown.
#   docker build -t markitdown apps/markitdown
#   docker run --rm -p 8000:8000 markitdown
#   docker run --rm markitdown python -m unittest -v    # the tests
FROM python:3.13-slim-trixie

# The file type detection's runtime (onnxruntime) sends no telemetry.
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1 ORT_DISABLE_TELEMETRY=1
WORKDIR /app

COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt

COPY server.py test_server.py ./
# A build whose converter does not work is never pushed.
RUN python -m unittest

USER nobody:nogroup
EXPOSE 8000
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 \
    CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8000/health', timeout=3)"]
CMD ["python", "server.py"]
