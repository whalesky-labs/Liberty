"""Bounded, session-owned streaming ASR. stdin/stdout are versioned JSON Lines."""

from __future__ import annotations

import argparse
import base64
import contextlib
import json
import math
import os
import sys
import time
from pathlib import Path

PROTOCOL = "liberty-live-asr"
VERSION = 1
FRAME_BYTES = 3200
ASR_CHUNK_BYTES = 19200  # 600 ms, matching chunk_size=[0, 10, 5].
ASR_MIN_FINAL_BYTES = 1920  # Paraformer extracts a final block only at >=60 ms.
MAX_LINE = 8192
MAX_DURATION_MS = 24 * 60 * 60 * 1000


class ProtocolError(ValueError):
    pass


def object_pairs(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ProtocolError("duplicate_field")
        result[key] = value
    return result


class Protocol:
    def __init__(self, output):
        self.output = output
        self.sequence = 0
        self.input_sequence = 0
        self.end_ms = 0

    def emit(self, kind, **values):
        self.sequence += 1
        value = dict(protocol=PROTOCOL, version=VERSION, sequence=self.sequence, type=kind, **values)
        line = json.dumps(value, ensure_ascii=False, allow_nan=False, separators=(",", ":"))
        if len(line.encode()) > MAX_LINE:
            raise ProtocolError("event_too_large")
        self.output.write(line + "\n")
        self.output.flush()

    def parse(self, line):
        if len(line) > MAX_LINE or not line.endswith(b"\n"):
            raise ProtocolError("invalid_frame")
        value = json.loads(line, object_pairs_hook=object_pairs)
        if not isinstance(value, dict):
            raise ProtocolError("invalid_frame")
        if value.get("protocol") != PROTOCOL or type(value.get("version")) is not int or value.get("version") != VERSION:
            raise ProtocolError("invalid_version")
        sequence = value.get("sequence")
        if type(sequence) is not int or sequence != self.input_sequence + 1:
            raise ProtocolError("invalid_sequence")
        kind = value.get("type")
        if not isinstance(kind, str) or kind not in {"audio", "boundary", "stop"}:
            raise ProtocolError("invalid_type")
        expected = {"protocol", "version", "sequence", "type", "offsetMs"}
        if kind == "audio":
            expected.add("pcm")
        if set(value) != expected:
            raise ProtocolError("invalid_fields")
        offset = value.get("offsetMs")
        if type(offset) is not int or not self.end_ms <= offset <= MAX_DURATION_MS:
            raise ProtocolError("invalid_timeline")
        pcm = b""
        if kind == "audio":
            encoded = value.get("pcm")
            if not isinstance(encoded, str) or len(encoded) > 4268:
                raise ProtocolError("invalid_audio")
            pcm = base64.b64decode(encoded, validate=True)
            if not pcm or len(pcm) > FRAME_BYTES or len(pcm) % 32:
                raise ProtocolError("invalid_audio")
        self.input_sequence = sequence
        self.end_ms = offset + len(pcm) // 32
        if self.end_ms > MAX_DURATION_MS:
            raise ProtocolError("invalid_timeline")
        return kind, offset, pcm


class Decoder:
    """Keep recognition continuous; caption boundaries do not reset the model."""

    def __init__(self, asr, vad, emit):
        import numpy as np

        self.np, self.asr, self.vad, self.emit = np, asr, vad, emit
        self.segment = 0
        self.revision = 0
        self.end_ms = 0
        self.reset()

    def reset(self):
        self.asr_cache, self.vad_cache = {}, {}
        self.pending = bytearray()
        self.history = bytearray()
        self.vad_pending = bytearray()
        self.vad_base = self.end_ms
        self.cursor_ms = self.end_ms
        self.start_ms = self.end_ms
        self.active = False
        self.text = ""

    def samples(self, pcm):
        return self.np.frombuffer(pcm, dtype="<i2").astype(self.np.float32) / 32768.0

    def skip_generated_silence(self, duration_ms, offset):
        # Only the overlap router calls this for its artificial empty lane.
        # Preserve delayed speech/VAD tails before skipping redundant inference.
        if self.active or self.text or self.pending or any(self.history):
            return False
        if offset != self.end_ms:
            return False
        self.end_ms += duration_ms
        self.reset()
        return True

    def infer(self, final=False):
        if not self.pending and not self.asr_cache:
            return
        if final:
            pcm = bytes(self.pending)
            self.pending.clear()
            # The pinned Paraformer treats <960 final samples as a cache-only
            # flush. Pad a real short tail so its samples reach the frontend;
            # padding must never extend the captured-audio/caption timeline.
            if 0 < len(pcm) < ASR_MIN_FINAL_BYTES:
                pcm += bytes(ASR_MIN_FINAL_BYTES - len(pcm))
        else:
            # Keep the remainder here rather than in Paraformer's prev_samples,
            # so finish_phrase can see and protect even a sub-60 ms tail.
            pcm = bytes(self.pending[:ASR_CHUNK_BYTES])
            del self.pending[:ASR_CHUNK_BYTES]
        result = self.asr.generate(
            input=self.samples(pcm), cache=self.asr_cache,
            is_final=final, chunk_size=[0, 10, 5],
            encoder_chunk_look_back=4, decoder_chunk_look_back=1,
            disable_pbar=True, disable_log=True,
        )
        delta = "".join(str(item.get("text", "")) for item in result)
        # Paraformer returns incremental pieces, not a replacement transcript.
        if delta:
            if self.text and self.text[-1].isascii() and self.text[-1].isalnum() and delta[0].isascii() and delta[0].isalnum():
                self.text += " "
            self.text += delta
            if len(self.text.encode()) > 6000:
                raise ProtocolError("transcript_too_large")
            self.revision += 1
            if not final:
                self.emit("partial", segmentId=self.segment, revision=self.revision,
                          startMs=self.start_ms, endMs=self.cursor_ms, text=self.text)

    def publish(self, end_ms):
        if self.text.strip():
            self.revision += 1
            self.emit("final", segmentId=self.segment, revision=self.revision,
                      startMs=self.start_ms, endMs=max(self.start_ms, end_ms),
                      text=self.text.strip())
            self.text = ""
            self.segment += 1
            self.revision = 0
            self.start_ms = end_ms

    def append_audio(self, end_ms):
        end_ms = max(self.cursor_ms, min(self.end_ms, end_ms))
        # Publish only when more audio follows, leaving a nonempty interval for
        # the model's delayed tail if the user stops at this caption boundary.
        if end_ms > self.cursor_ms and self.text and self.cursor_ms - self.start_ms >= 6000:
            self.publish(self.cursor_ms)
        base = self.end_ms - len(self.history) // 32
        start = max(base, self.cursor_ms)
        self.pending.extend(self.history[(start - base) * 32:(end_ms - base) * 32])
        self.cursor_ms = end_ms
        while len(self.pending) >= ASR_CHUNK_BYTES:
            self.infer()

    def finish_phrase(self):
        if self.active:
            self.infer(final=True)
            self.publish(self.cursor_ms)
        self.active = False
        self.asr_cache = {}
        self.pending.clear()

    def detect(self, final=False):
        if not self.vad_pending and not final:
            return
        # Feed a small silence tail on explicit stop/pause so VAD can emit a
        # delayed start even when the last capture frame is shorter than 200 ms.
        # Padding never enters ASR or the captured-audio timeline.
        pcm = bytes(self.vad_pending) + (bytes(FRAME_BYTES) if final else b"")
        result = self.vad.generate(
            input=self.samples(pcm), cache=self.vad_cache,
            is_final=final, chunk_size=200, max_end_silence_time=600,
            # Upstream's dynamic schedule otherwise replaces our 600 ms pause
            # with up to 2 s, merging short turns and delaying cache finalization.
            dynamic_silence=False,
            disable_pbar=True, disable_log=True,
        )
        self.vad_pending.clear()
        for item in result:
            for start, end in item.get("value", []):
                end_ms = min(self.end_ms, self.vad_base + int(end))
                # Replayed VAD context may describe audio already consumed.
                if end >= 0 and end_ms <= self.cursor_ms and not self.active:
                    continue
                if start >= 0 and end != 0 and not self.active:
                    base = self.end_ms - len(self.history) // 32
                    self.start_ms = max(base, self.cursor_ms, self.vad_base + int(start))
                    if self.start_ms >= self.end_ms:
                        continue
                    self.active = True
                    self.segment += 1
                    self.revision = 0
                    self.cursor_ms = self.start_ms
                if end >= 0 and self.active:
                    self.append_audio(end_ms)
                    self.finish_phrase()
        if self.active:
            self.append_audio(self.end_ms)

    def finish(self):
        if self.history:
            self.detect(final=True)
        self.finish_phrase()
        self.reset()

    def feed(self, pcm, offset):
        if offset != self.end_ms:
            self.finish()
            self.end_ms = offset
            self.reset()
        self.end_ms = offset + len(pcm) // 32
        self.history.extend(pcm)
        self.vad_pending.extend(pcm)
        # Route audio after VAD has reported all boundaries in this block. This
        # retains a second phrase arriving in the same VAD response.
        if len(self.vad_pending) >= 6400:
            self.detect()
        del self.history[:-38400]  # Bounded 1.2 s history for delayed VAD starts.
        if self.end_ms - self.vad_base >= 12000:
            # Bound VAD history even for uninterrupted speech. Reprime only VAD
            # with recent audio; keep ASR state and its pending samples intact.
            self.vad_cache = {}
            self.vad_pending = self.history[-19200:]
            self.vad_base = self.end_ms - len(self.vad_pending) // 32


def serve(stream, protocol, decoder):
    protocol.emit("ready")
    while True:
        line = stream.readline(MAX_LINE + 1)
        if not line:
            raise ProtocolError("unexpected_eof")
        kind, offset, pcm = protocol.parse(line)
        started = time.monotonic()
        if kind == "audio":
            decoder.feed(pcm, offset)
            values = decoder.samples(pcm)
            level = min(1.0, math.sqrt(float((values * values).mean())))
            protocol.emit("meter", endMs=protocol.end_ms, level=level,
                          **({"enhancementPaused": decoder.enhancement_paused} if hasattr(decoder, "enhancement_paused") else {}),
                          processingMs=round((time.monotonic() - started) * 1000))
        else:
            decoder.finish()
            if kind == "stop":
                protocol.emit("stopped", endMs=protocol.end_ms)
                return
            protocol.emit("boundary", endMs=protocol.end_ms)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", type=Path, required=True)
    parser.add_argument("--vad", type=Path, required=True)
    parser.add_argument("--overlap-model", type=Path)
    parser.add_argument("--overlap-engine", type=Path)
    parser.add_argument("--threads", type=int, default=2, choices=range(1, 9))
    args = parser.parse_args()
    for model in [args.model, args.vad]:
        if not model.is_absolute() or not model.is_dir():
            parser.error("validated model directory required")
    if bool(args.overlap_model) != bool(args.overlap_engine):
        parser.error("both overlap directories required")
    for directory in (args.overlap_model, args.overlap_engine):
        if directory is not None and (not directory.is_absolute() or not directory.is_dir() or directory.is_symlink()):
            parser.error("validated overlap directory required")
    # Small depthwise separation kernels lose time to multithread scheduling.
    # One worker leaves headroom for capture and the independent translator.
    threads = 1 if args.overlap_model else args.threads
    for key in ["OMP_NUM_THREADS", "MKL_NUM_THREADS", "NUMEXPR_NUM_THREADS"]:
        os.environ[key] = str(threads)
    # Audio arrives every 100 ms: inference threads must sleep between chunks,
    # rather than spend the OpenMP block time spinning while awaiting audio.
    os.environ["OMP_WAIT_POLICY"] = "PASSIVE"
    os.environ["KMP_BLOCKTIME"] = "0"
    for key in ["MODELSCOPE_OFFLINE", "HF_HUB_OFFLINE", "TRANSFORMERS_OFFLINE"]:
        os.environ[key] = "1"
    protocol = Protocol(sys.stdout)
    try:
        with contextlib.redirect_stdout(sys.stderr):
            from funasr import AutoModel

            common = dict(device="cpu", disable_update=True, disable_pbar=True,
                          disable_log=True, ncpu=threads, trust_remote_code=False,
                          frontend_conf={"dither": 0.0})
            asr = AutoModel(model=str(args.model), **common)
            vad = AutoModel(model=str(args.vad), **common)
            import importlib.util
            spec = importlib.util.spec_from_file_location("liberty_live_overlap", Path(__file__).with_name("live_overlap.py"))
            overlap = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(overlap)
            overlap.optimize_separator(asr.model)
            decoder = Decoder(asr, vad, protocol.emit)
            # Prewarm before granting the application permission to start capture.
            warmup_cache = {}
            asr_seconds = 0.0
            for size, final in [(ASR_CHUNK_BYTES, False), (ASR_MIN_FINAL_BYTES, True)]:
                tick = time.monotonic()
                asr.generate(input=decoder.samples(bytes(size)), cache=warmup_cache,
                             is_final=final, chunk_size=[0, 10, 5], encoder_chunk_look_back=4,
                             decoder_chunk_look_back=1, disable_pbar=True, disable_log=True)
                asr_seconds = max(asr_seconds, time.monotonic() - tick)
            for offset in range(0, 600, 100):
                decoder.feed(bytes(FRAME_BYTES), offset)
            decoder.finish()
            decoder.end_ms = 0
            decoder.reset()
            if args.overlap_model:
                enhance = overlap.load_enhancer(args.overlap_model, args.overlap_engine)
                decoder = overlap.OverlapDecoder(lambda emit: Decoder(asr, vad, emit), enhance, protocol.emit)
                decoder.apply_preflight(asr_seconds)
            serve(sys.stdin.buffer, protocol, decoder)
    except (KeyboardInterrupt, BrokenPipeError):
        return 1
    except Exception:
        # Never print model paths, captured text, or an exception traceback.
        protocol.emit("error", code="live_asr_failed")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
