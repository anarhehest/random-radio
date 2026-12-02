import asyncio
import json
import os
import random
import shutil
import struct
import signal
import sys
import tempfile
import time
from pathlib import Path

from dotenv import find_dotenv, load_dotenv
from mutagen import File
from yandex_music import ClientAsync

TEMP_DIR = os.getenv("TEMP_DIR", "/tmp")
TEMP_FILE_TTL_SEC = int(os.getenv("TEMP_FILE_TTL_SEC", "3600"))
TEMP_SWEEP_INTERVAL_SEC = int(os.getenv("TEMP_SWEEP_INTERVAL_SEC", "900"))
SOCKET_PATH = os.getenv("FETCHER_SOCKET", "/tmp/random-radio-fetcher.sock")
LIKES_TTL_SEC = int(os.getenv("LIKES_TTL_SEC", "600"))
HISTORY_LIMIT = 20


async def normalize_audio(path: str, bitrate_kbps: int) -> str:
    if not shutil.which("ffmpeg"):
        raise RuntimeError("ffmpeg binary not found in PATH")

    fd, out_path = tempfile.mkstemp(prefix="rr_norm_", suffix=".mp3", dir=TEMP_DIR)
    os.close(fd)

    cmd = [
        "ffmpeg",
        "-y",
        "-hide_banner",
        "-loglevel",
        "error",
        "-i",
        path,
        "-vn",
        "-map_metadata",
        "-1",
        "-af",
        "loudnorm=I=-14:TP=-1.5:LRA=11",
        "-ar",
        "44100",
        "-ac",
        "2",
        "-c:a",
        "libmp3lame",
        "-b:a",
        f"{bitrate_kbps}k",
        out_path,
    ]

    proc = await asyncio.create_subprocess_exec(
        *cmd,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
    )
    _, stderr = await proc.communicate()

    if proc.returncode != 0:
        Path(out_path).unlink(missing_ok=True)
        err_msg = stderr.decode("utf-8", errors="replace").strip()
        raise RuntimeError(f"ffmpeg failed (code {proc.returncode}): {err_msg}")

    return out_path


class Fetcher:
    def __init__(self, token: str, target_bitrate: int):
        self.token = token
        self.target_bitrate = target_bitrate
        self.client: ClientAsync | None = None
        self.likes: list = []
        self.likes_fetched_at: float = 0
        self.history: list[str] = []

    async def init(self):
        self.client = ClientAsync(token=self.token)
        await self.client.init()

    async def refresh_likes(self):
        assert self.client
        likes = await self.client.users_likes_tracks()
        if not likes:
            raise RuntimeError("no liked tracks")
        self.likes = likes  # type: ignore
        self.likes_fetched_at = time.time()

    async def ensure_likes(self):
        if time.time() - self.likes_fetched_at > LIKES_TTL_SEC or not self.likes:
            await self.refresh_likes()

    def _pick(self):
        recent = set(self.history)
        candidates = [t for t in self.likes if str(t.track_id) not in recent]
        if not candidates:
            candidates = self.likes
        return random.choice(candidates)

    async def get_random_track(self) -> dict:
        await self.ensure_likes()

        short = self._pick()
        track = await short.fetch_track_async()

        download_info = await track.get_download_info_async(get_direct_links=True)
        if not download_info:
            raise RuntimeError("couldn't obtain download info")

        chosen = max(download_info, key=lambda x: x.bitrate_in_kbps)

        fd, raw_path = tempfile.mkstemp(
            prefix="rr_raw_", suffix=f".{chosen.codec}", dir=TEMP_DIR
        )
        os.close(fd)

        try:
            await chosen.download_async(raw_path)
            norm_path = await normalize_audio(raw_path, self.target_bitrate)
        finally:
            Path(raw_path).unlink(missing_ok=True)

        ym_duration_ms = track.duration_ms
        try:
            audio = File(norm_path)
            if audio and audio.info.length > 0:
                duration_ms = int(audio.info.length * 1000)
            else:
                duration_ms = ym_duration_ms
        except Exception:
            duration_ms = ym_duration_ms

        self.history.append(str(track.id))
        if len(self.history) > HISTORY_LIMIT:
            self.history = self.history[-HISTORY_LIMIT:]

        return {
            "id": str(track.id),
            "title": track.title,
            "artists": [a.name for a in track.artists],
            "cover_uri": track.cover_uri,
            "file_path": norm_path,
            "bitrate_kbps": self.target_bitrate,
            "codec": "mp3",
            "duration_ms": duration_ms,
        }


async def read_message(reader: asyncio.StreamReader) -> dict | None:
    header = await reader.readexactly(4)
    (length,) = struct.unpack(">I", header)
    if length == 0 or length > 1024 * 1024:
        return None
    data = await reader.readexactly(length)
    return json.loads(data)


def write_message(writer: asyncio.StreamWriter, payload: dict):
    body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    writer.write(struct.pack(">I", len(body)) + body)


async def handle_client(
    reader: asyncio.StreamReader, writer: asyncio.StreamWriter, fetcher: Fetcher
):
    try:
        while True:
            try:
                msg = await read_message(reader)
            except (asyncio.IncompleteReadError, ConnectionResetError):
                return

            if msg is None:
                return

            action = msg.get("action")
            try:
                if action == "random_track":
                    result = await fetcher.get_random_track()
                    write_message(writer, {"ok": True, "data": result})
                elif action == "ping":
                    write_message(writer, {"ok": True, "data": {"pong": True}})
                else:
                    write_message(
                        writer, {"ok": False, "error": f"unknown action: {action}"}
                    )
                await writer.drain()
            except Exception as e:
                write_message(writer, {"ok": False, "error": str(e)})
                await writer.drain()
    finally:
        writer.close()
        try:
            await writer.wait_closed()
        except Exception:
            pass


def sweep_stale_temp_files(ttl_sec: int = TEMP_FILE_TTL_SEC) -> int:
    tmp = Path(TEMP_DIR)
    if not tmp.exists():
        return 0
    now = time.time()
    removed = 0
    for pattern in ("rr_raw_*", "rr_norm_*"):
        for path in tmp.glob(pattern):
            try:
                if now - path.stat().st_mtime <= ttl_sec:
                    continue
                path.unlink(missing_ok=True)
                removed += 1
            except FileNotFoundError:
                continue
            except OSError as e:
                print(f"temp sweep failed for {path}: {e}", file=sys.stderr)
    return removed


async def temp_sweeper_loop():
    while True:
        await asyncio.sleep(TEMP_SWEEP_INTERVAL_SEC)
        removed = await asyncio.to_thread(sweep_stale_temp_files)
        if removed:
            print(f"temp sweep: removed {removed} stale file(s)", file=sys.stderr)


def cleanup_temp_dir():
    tmp = Path(TEMP_DIR)
    if not tmp.exists():
        return
    for pattern in ("rr_raw_*", "rr_norm_*"):
        for stale in tmp.glob(pattern):
            stale.unlink(missing_ok=True)


async def _run(stop: asyncio.Future):
    cleanup_temp_dir()

    load_dotenv(find_dotenv())

    token = os.getenv("YM_TOKEN")
    if not token:
        print("YM_TOKEN not found", file=sys.stderr)
        sys.exit(1)

    target_bitrate = int(os.getenv("BITRATE_KBPS", "192"))

    fetcher = Fetcher(token, target_bitrate)
    await fetcher.init()
    await fetcher.refresh_likes()
    print(f"fetcher ready, {len(fetcher.likes)} likes cached", file=sys.stderr)

    sock_path = Path(SOCKET_PATH)
    if sock_path.exists():
        sock_path.unlink()

    server = await asyncio.start_unix_server(
        lambda r, w: handle_client(r, w, fetcher),
        path=str(sock_path),
    )
    os.chmod(sock_path, 0o660)

    sweeper = asyncio.create_task(temp_sweeper_loop())

    print(f"listening on {sock_path}", file=sys.stderr)

    try:
        async with server:
            await stop
    finally:
        sweeper.cancel()
        try:
            await sweeper
        except asyncio.CancelledError:
            pass
        sock_path.unlink(missing_ok=True)
        print("fetcher stopped", file=sys.stderr)


def main():
    loop = asyncio.new_event_loop()
    asyncio.set_event_loop(loop)

    stop = loop.create_future()

    def _stop():
        if not stop.done():
            stop.set_result(None)

    for sig in (signal.SIGINT, signal.SIGTERM):
        loop.add_signal_handler(sig, _stop)

    try:
        loop.run_until_complete(_run(stop))
    finally:
        try:
            pending = [t for t in asyncio.all_tasks(loop) if not t.done()]
            for task in pending:
                task.cancel()
            if pending:
                loop.run_until_complete(
                    asyncio.gather(*pending, return_exceptions=True)
                )
        finally:
            loop.close()


if __name__ == "__main__":
    main()
