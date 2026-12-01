from __future__ import annotations

import copy
import hashlib
import importlib.util
import json
import struct
import wave
from pathlib import Path

import pytest


@pytest.fixture
def evaluator():
    path = Path(__file__).parents[1] / "tools/evaluate_live_overlap.py"
    spec = importlib.util.spec_from_file_location("overlap_evaluation_test", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_channel_order_is_only_an_oracle_and_duplicate_words_count(evaluator):
    assert evaluator.score_outputs("甲乙丙丁", ["丙丁", "甲乙"]) == (0, 0, 0, 0)
    assert evaluator.score_outputs("甲乙", ["甲乙", "甲乙"]) == (2, 0, 0, 2)
    assert evaluator.score_outputs("甲乙丙丁", ["甲乙", ""]) == (2, 2, 0, 0)
    assert evaluator.edit_counts("好，Hello！", "好 hello") == (0, 0, 0, 0)
    with pytest.raises(ValueError):
        evaluator.score_outputs("甲", ["甲"] * 3)


def test_overlap_gate_protects_single_speaker_and_requires_sustained_overlap(evaluator):
    def scores(classes):
        return [[0 if index == value else -20 for index in range(7)] for value in classes]

    assert evaluator.overlap_decision(scores([0, 1, 2, 3] * 20)) == (False, 0)
    # Intermittent uncertain frames must not accumulate into an overlap trigger.
    assert evaluator.overlap_decision(scores([4, 1] * 20))[0] is False
    assert evaluator.overlap_decision(scores([4] * 8))[0] is False
    assert evaluator.overlap_decision(scores([4] * 9))[0] is True
    assert evaluator.overlap_decision(scores([1] * 10 + [5] * 9 + [2] * 10))[0] is True
    for invalid in ([], [[0] * 6], [[float("nan")] * 7]):
        with pytest.raises(ValueError):
            evaluator.overlap_decision(invalid)


def test_known_version_metadata_is_removed_without_executing_pickle(evaluator):
    def memo(n):
        return b"r" + struct.pack("<I", n)

    version = b"1.11.0+cu102"
    encoded = b"X" + struct.pack("<I", len(version)) + version
    data = (b"\x80\x02ctorch.torch_version\nTorchVersion\n" + memo(1) + encoded + memo(2)
            + b"\x85" + memo(3) + b"\x81" + memo(4) + b".")
    assert evaluator.plain_version_metadata(data) == b"\x80\x02" + encoded + memo(4) + b"."
    for invalid in (data.replace(version, b"9.99.9+cu99"), data[:-1] + b"j\x01\x00\x00\x00.", b"cos\nsystem\n."):
        with pytest.raises(ValueError):
            evaluator.plain_version_metadata(invalid)


def reports():
    rows = [dict(id=category, category=category, referenceChars=10, errors=2, deletions=2,
                 substitutions=0, insertions=0, audioSeconds=2, pipelineSeconds=1)
            for category in ("single", "turn", "overlap")]
    baseline = dict(candidate="baseline", records=rows, fixtureSHA256="fixture", runnerSHA256="runner",
                    evaluatorSHA256="evaluator", models={"asr": "asr", "vad": "vad"}, torch="pinned",
                    pinsSHA256="pins", platform="test", architecture="test", threads=1)
    candidate = copy.deepcopy(baseline)
    candidate["candidate"] = "tdanet-4ms"
    return baseline, candidate


def test_screen_rejects_regression_and_slowdown_even_when_overlap_improves(evaluator):
    baseline, candidate = reports()
    candidate["records"][0].update(errors=3, deletions=3, pipelineSeconds=3)
    candidate["records"][2].update(errors=1, deletions=1)
    result = evaluator.summarize(baseline, candidate)
    assert result["screenBlockers"] == ["single_regression", "slower_than_realtime"]
    assert result["integrationReady"] is False
    assert "validated_overlap_detector" in result["remaining"]
    candidate["records"][0].update(errors=2, deletions=2, pipelineSeconds=1)
    assert evaluator.summarize(baseline, candidate)["screenBlockers"] == []
    assert evaluator.summarize(baseline, candidate)["integrationReady"] is False


@pytest.mark.parametrize("problem", ["missing", "duplicate", "nan", "negative", "counts", "model", "runner"])
def test_incomparable_or_invalid_reports_cannot_pass(evaluator, problem):
    baseline, candidate = reports()
    if problem == "missing":
        candidate["records"].pop()
    elif problem == "duplicate":
        candidate["records"].append(candidate["records"][0])
    elif problem == "nan":
        candidate["records"][0]["pipelineSeconds"] = float("nan")
    elif problem == "negative":
        candidate["records"][0]["deletions"] = -1
    elif problem == "counts":
        candidate["records"][0]["errors"] = 0
    elif problem == "model":
        candidate["models"]["asr"] = "different"
    else:
        candidate["runnerSHA256"] = "different"
    with pytest.raises(ValueError):
        evaluator.summarize(baseline, candidate)


def test_fixtures_are_scoped_hashed_bounded_and_explicitly_synthetic(evaluator, tmp_path):
    audio = tmp_path / "sample.wav"
    with wave.open(str(audio), "wb") as out:
        out.setparams((1, 2, 16000, 0, "NONE", "not compressed"))
        out.writeframes(bytes(3200))
    value = dict(file="sample.wav", text="合成", size=audio.stat().st_size,
                 sha256=hashlib.sha256(audio.read_bytes()).hexdigest())
    fixture = dict(schemaVersion=1, synthetic=True, utterances={"a": value},
                   cases=[dict(id="single", speakers=["a"], gapMs=0)])
    path = tmp_path / "fixtures.json"
    path.write_text(json.dumps(fixture))
    assert evaluator.read_fixtures(path) == fixture
    for relative in ("../sample.wav", "/sample.wav"):
        with pytest.raises(ValueError):
            evaluator.scoped_file(tmp_path, relative)
    audio.write_bytes(b"changed")
    with pytest.raises(ValueError):
        evaluator.read_fixtures(path)
    fixture["synthetic"] = False
    path.write_text(json.dumps(fixture))
    with pytest.raises(ValueError):
        evaluator.read_fixtures(path)


def test_tampered_candidate_rejected_before_import(evaluator, tmp_path):
    payload = tmp_path / "network.py"
    payload.write_text("raise AssertionError('must never execute')")
    pins = dict(files={"network.py": dict(size=payload.stat().st_size, sha256="0" * 64)},
                candidates={"candidate": dict(checkpoint="network.py", sources=[], dependencies=[], family="tdanet")})
    with pytest.raises(ValueError, match="checksum"):
        evaluator.separator(tmp_path, pins, "candidate", None)


def test_prepare_preserves_existing_partial_and_cleans_its_own_failure(evaluator, tmp_path, monkeypatch):
    pins = dict(files={"model.bin": dict(url="https://example.invalid/model", size=1, sha256="0" * 64)},
                candidates={"candidate": dict(checkpoint="model.bin", sources=[], dependencies=[])})

    def fail(*args, **kwargs):
        raise OSError("synthetic network failure")

    monkeypatch.setattr(evaluator.urllib.request, "urlopen", fail)
    partial = tmp_path / "model.bin.partial"
    partial.write_bytes(b"pre-existing")
    with pytest.raises(FileExistsError):
        evaluator.prepare(tmp_path, pins, "candidate")
    assert partial.read_bytes() == b"pre-existing"
    partial.unlink()
    with pytest.raises(OSError):
        evaluator.prepare(tmp_path, pins, "candidate")
    assert not partial.exists()


def test_runtime_comparison_rejects_different_detector_or_runner(evaluator):
    with pytest.raises(ValueError, match="runtime enhancement comparison inputs differ"):
        evaluator.summarize({"runtimeEnhancement": True, "overlapRunnerSHA256": "a"},
                            {"runtimeEnhancement": True, "overlapRunnerSHA256": "b"})
