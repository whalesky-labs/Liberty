from __future__ import annotations

import base64
import importlib.util
import io
import json
import sys
from pathlib import Path
from types import SimpleNamespace

import pytest


@pytest.fixture
def live():
    spec = importlib.util.spec_from_file_location("live_runner_test", Path(__file__).parents[1] / "live_runner.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def message(kind="audio", seq=1, offset=0):
    value = dict(protocol="liberty-live-asr", version=1, sequence=seq, type=kind, offsetMs=offset)
    if kind == "audio":
        value["pcm"] = base64.b64encode(bytes(3200)).decode()
    return value


def line(value):
    return (json.dumps(value) + "\n").encode()


def test_live_protocol_preserves_pause_gap_and_rejects_replay(live):
    protocol = live.Protocol(io.StringIO())
    assert protocol.parse(line(message())) == ("audio", 0, bytes(3200))
    assert protocol.parse(line(message("boundary", 2, 100))) == ("boundary", 100, b"")
    assert protocol.parse(line(message(seq=3, offset=2100)))[1] == 2100
    with pytest.raises(live.ProtocolError):
        protocol.parse(line(message(seq=3, offset=2100)))
    with pytest.raises(live.ProtocolError):
        protocol.parse(line(message(seq=4, offset=2199)))
    assert protocol.parse(line(message("stop", 4, 2200)))[0] == "stop"


@pytest.mark.parametrize("key,value", [("version", True), ("sequence", True), ("sequence", 2), ("offsetMs", -1), ("offsetMs", 0.5), ("pcm", "!"), ("pcm", ""), ("pcm", "A" * 5000), ("extra", "ignored")])
def test_live_protocol_rejects_malformed_or_unbounded_audio(live, key, value):
    data = message()
    data[key] = value
    with pytest.raises((live.ProtocolError, ValueError)):
        live.Protocol(io.StringIO()).parse(line(data))


def test_live_duplicate_keys_and_partial_lines_fail_closed(live):
    with pytest.raises(live.ProtocolError):
        live.Protocol(io.StringIO()).parse(line(message()).replace(b'"version": 1', b'"version": 1,"version": 1'))
    with pytest.raises(live.ProtocolError):
        live.Protocol(io.StringIO()).parse(line(message()).rstrip())


def test_live_stop_flushes_before_stopped_and_eof_is_not_success(live):
    output = io.StringIO()
    protocol = live.Protocol(output)

    class Decoder:
        def finish(self):
            protocol.emit("final", segmentId=1, revision=1, startMs=0, endMs=500, text="synthetic tail")

    live.serve(io.BytesIO(line(message("stop"))), protocol, Decoder())
    assert [json.loads(value)["type"] for value in output.getvalue().splitlines()] == ["ready", "final", "stopped"]
    with pytest.raises(live.ProtocolError):
        live.serve(io.BytesIO(), live.Protocol(io.StringIO()), Decoder())


def decoder_fixture(live, monkeypatch, boundaries):
    # Exercise routing with identifiable PCM bytes, without installing ML
    # dependencies in the lightweight development/test environment.
    monkeypatch.setitem(sys.modules, "numpy", SimpleNamespace())

    class ASR:
        def __init__(self):
            self.audio = bytearray()
            self.caches = []

        def generate(self, *, input, cache, is_final, **kwargs):
            self.audio.extend(input)
            self.caches.append(cache)
            cache["active"] = True
            return [{"text": "word" if input else ""}]

    class VAD:
        def __init__(self):
            self.calls = 0

        def generate(self, *, input, cache, is_final, **kwargs):
            self.calls += 1
            cache["active"] = True
            return [{"value": boundaries(self.calls, is_final)}]

    class Decoder(live.Decoder):
        def samples(self, pcm):
            return pcm

    asr, vad, events = ASR(), VAD(), []
    decoder = Decoder(asr, vad, lambda kind, **data: events.append(dict(type=kind, **data)))
    return decoder, asr, vad, events


def test_stop_recognizes_short_speech_waiting_for_vad(live, monkeypatch):
    decoder, asr, _, events = decoder_fixture(
        live, monkeypatch, lambda call, final: [[0, 100]] if final else [],
    )
    pcm = b"\x01\x00" * 1600
    decoder.feed(pcm, 0)
    decoder.finish()
    assert asr.audio == pcm
    assert [event["type"] for event in events] == ["final"]
    assert events[0]["startMs"] == 0 and events[0]["endMs"] == 100


def test_continuous_speech_publishes_early_without_resetting_asr(live, monkeypatch):
    decoder, asr, _, events = decoder_fixture(
        live, monkeypatch, lambda call, final: [[0, -1]] if call == 1 else [],
    )
    audio = bytearray()
    first_final = None
    for i in range(650):
        pcm = (i + 1).to_bytes(2, "little") * 1600
        audio.extend(pcm)
        decoder.feed(pcm, i * 100)
        if first_final is None and any(event["type"] == "final" for event in events):
            first_final = (i + 1) * 100
    decoder.finish()
    assert asr.audio == audio
    assert first_final is not None and first_final <= 6200
    assert all(cache is asr.caches[0] for cache in asr.caches)
    finals = [event for event in events if event["type"] == "final"]
    assert len(finals) >= 10
    assert all(a["segmentId"] < b["segmentId"] and a["endMs"] <= b["startMs"]
               for a, b in zip(finals, finals[1:]))
    assert finals[-1]["endMs"] == 65000


def test_two_vad_phrases_in_one_response_preserve_both(live, monkeypatch):
    decoder, asr, _, events = decoder_fixture(
        live, monkeypatch, lambda call, final: [[0, 100], [100, -1]] if call == 1 else [],
    )
    first, second = b"\x01\x00" * 1600, b"\x02\x00" * 1600
    decoder.feed(first, 0)
    decoder.feed(second, 100)
    decoder.finish()
    assert asr.audio == first + second
    finals = [event for event in events if event["type"] == "final"]
    assert [(event["startMs"], event["endMs"]) for event in finals] == [(0, 100), (100, 200)]


def test_silence_is_not_sent_to_asr_and_pause_preserves_gap(live, monkeypatch):
    decoder, asr, _, events = decoder_fixture(live, monkeypatch, lambda call, final: [])
    for offset in range(0, 30100, 100):
        decoder.feed(bytes(3200), offset)
    decoder.finish()
    assert not asr.audio and not events
    decoder.vad.generate = lambda **kwargs: [{"value": [[0, -1]]}]
    decoder.feed(b"\x01\x00" * 1600, 40000)
    decoder.finish()
    assert len(asr.audio) == 3200
    assert events[-1]["startMs"] == 40000 and events[-1]["endMs"] == 40100


def test_delayed_vad_end_finalizes_and_keeps_next_phrase(live, monkeypatch):
    boundaries = {1: [[0, -1]], 5: [[-1, 400]], 6: [[1000, -1]]}
    decoder, asr, _, events = decoder_fixture(
        live, monkeypatch, lambda call, final: boundaries.get(call, []),
    )
    for offset in range(0, 1400, 100):
        decoder.feed(b"\x01\x00" * 1600, offset)
    decoder.finish()
    finals = [event for event in events if event["type"] == "final"]
    assert len(finals) == 2
    assert finals[0]["endMs"] <= finals[1]["startMs"]
    assert finals[1]["endMs"] == 1400
    assert len(asr.audio) == 1200 * 32  # Only the known 800..1000 ms silence is omitted.


def test_vad_repriming_does_not_replay_audio(live, monkeypatch):
    decoder, asr, _, events = decoder_fixture(
        live, monkeypatch, lambda call, final: [[0, -1]] if call == 1 else [],
    )
    for offset in range(0, 12000, 100):
        decoder.feed(b"\x01\x00" * 1600, offset)
    # VAD's new cache sees the replayed 600 ms context, including an old end.
    decoder.vad.generate = lambda **kwargs: [{"value": [[0, 400], [600, -1]]}]
    decoder.feed(b"\x02\x00" * 1600, 12000)
    decoder.vad.generate = lambda **kwargs: [{"value": []}]
    decoder.finish()
    assert asr.audio == b"\x01\x00" * (16000 * 12) + b"\x02\x00" * 1600
    assert events[-1]["endMs"] == 12100


@pytest.mark.parametrize("duration_ms", [6000, 6200])
def test_stop_at_caption_boundary_preserves_cached_tail(live, monkeypatch, duration_ms):
    decoder, asr, _, events = decoder_fixture(
        live, monkeypatch, lambda call, final: [[0, -1]] if call == 1 else [],
    )
    generate = asr.generate

    def with_tail(**kwargs):
        result = generate(**kwargs)
        if kwargs["is_final"]:
            result[0]["text"] += " tail"
        return result

    asr.generate = with_tail
    for offset in range(0, duration_ms, 100):
        decoder.feed(b"\x01\x00" * 1600, offset)
    decoder.finish()
    finals = [event for event in events if event["type"] == "final"]
    assert finals[-1]["text"].endswith("tail")
    assert finals[-1]["endMs"] == duration_ms
    assert all(event["startMs"] < event["endMs"] for event in finals)
