FROM python:3.13-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ffmpeg \
    && rm -rf /var/lib/apt/lists/*

COPY --from=ghcr.io/astral-sh/uv:latest /uv /uvx /bin/

WORKDIR /app

COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-install-project

COPY src ./src
RUN uv sync --frozen

RUN mkdir -p /sockets && chmod 777 /sockets
RUN mkdir -p /shared/tmp && chmod 777 /shared/tmp

ENV TEMP_DIR=/shared/tmp
ENV FETCHER_SOCKET=/sockets/fetcher.sock
ENV PYTHONUNBUFFERED=1

CMD ["uv", "run", "server"]
