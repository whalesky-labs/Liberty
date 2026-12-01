"""Opt-in, isolated two-speaker separation screening; never installs into Liberty."""

from __future__ import annotations

import argparse
import contextlib
import hashlib
import importlib.util
import io
import itertools
import json
import math
import os
import pickletools
import platform
import re
import struct
import sys
import tarfile
import tempfile
import time
import types
import unicodedata
import urllib.request
import wave
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
PINS = ROOT / "benchmarks/asr/live-overlap-inputs.json"
ID = re.compile(r"[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}\Z")


def sha256(path):
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            value.update(block)
    return value.hexdigest()


def scoped_file(root, relative):
    path = Path(relative)
    if path.is_absolute() or not path.parts or any(p in {".", ".."} for p in path.parts):
        raise ValueError("invalid relative asset path")
    result = root / path
    for part in (result, *result.parents):
        if part.is_symlink():
            raise ValueError("symbolic links are not experiment inputs")
        if part == root:
            break
    if not result.resolve().is_relative_to(root.resolve()):
        raise ValueError("input escaped its scope")
    return result


def verify_file(path, pin):
    if path.is_symlink() or not path.is_file() or path.stat().st_size != pin["size"]:
        raise ValueError("input size or identity mismatch")
    if sha256(path) != pin["sha256"]:
        raise ValueError("input checksum mismatch")


def candidate_files(pins, name):
    if name == "baseline":
        return []
    candidate = pins["candidates"][name]
    return [candidate["checkpoint"], *candidate["sources"], *candidate["dependencies"]]


def prepare(assets, pins, name):
    assets.mkdir(parents=True, exist_ok=True)
    for filename in candidate_files(pins, name):
        pin = pins["files"][filename]
        dest = scoped_file(assets, filename)
        if dest.exists():
            verify_file(dest, pin)
            continue
        dest.parent.mkdir(parents=True, exist_ok=True)
        temporary = dest.with_name(dest.name + ".partial")
        created = False
        try:
            with temporary.open("xb") as out:
                created = True
                with urllib.request.urlopen(pin["url"], timeout=60) as source:
                    count = 0
                    while block := source.read(1024 * 1024):
                        count += len(block)
                        if count > pin["size"]:
                            raise ValueError("asset exceeded pinned size")
                        out.write(block)
            verify_file(temporary, pin)
            temporary.replace(dest)
        finally:
            if created and temporary.exists() and not temporary.is_symlink():
                temporary.unlink()


def prepare_overlap_gate(assets, pins):
    gate = pins["overlapDetector"]
    archive_name = "overlap-segmentation.tar.bz2"
    wheel = gate["runtime"]["file"]
    prepare(assets, dict(files={archive_name: gate["archive"], wheel: gate["runtime"]},
                         candidates={"gate": dict(checkpoint=archive_name, sources=[wheel], dependencies=[])}), "gate")
    with tarfile.open(assets / archive_name) as archive:
        for key, filename in (("model", "overlap-segmentation.onnx"), ("license", "overlap-segmentation-LICENSE")):
            path = scoped_file(assets, filename)
            if path.exists():
                verify_file(path, gate[key])
                continue
            member = archive.getmember(gate["archive"][key + "Member"])
            if not member.isfile() or member.size != gate[key]["size"]:
                raise ValueError("invalid detector archive member")
            data = archive.extractfile(member).read()
            if hashlib.sha256(data).hexdigest() != gate[key]["sha256"]:
                raise ValueError("detector checksum mismatch")
            with path.open("xb") as output:
                output.write(data)


def overlap_decision(logits, minimum_ms=150, frame_shift=270, sample_rate=16000):
    """Require sustained two-speaker powerset classes; never infer from energy."""
    longest = current = 0
    if not 1 <= len(logits) <= 1000:
        raise ValueError("invalid detector frame count")
    for row in logits:
        if len(row) != 7 or not all(math.isfinite(float(v)) for v in row):
            raise ValueError("invalid detector scores")
        selected = max(range(7), key=lambda i: row[i])
        current = current + 1 if selected >= 4 else 0
        longest = max(longest, current)
    duration_ms = longest * frame_shift * 1000 / sample_rate
    return duration_ms >= minimum_ms, duration_ms


class OverlapGate:
    def __init__(self, assets, pins):
        gate = pins["overlapDetector"]
        runtime = gate["runtime"]
        if sys.platform != runtime["platform"] or platform.machine() != runtime["architecture"]:
            raise ValueError("detector runtime is only validated for the experimental target")
        model = scoped_file(assets, "overlap-segmentation.onnx")
        verify_file(model, gate["model"])
        verify_file(scoped_file(assets, "overlap-segmentation-LICENSE"), gate["license"])
        wheel = scoped_file(assets, runtime["file"])
        verify_file(wheel, runtime)
        self.directory = tempfile.TemporaryDirectory(prefix="liberty-overlap-runtime-")
        target = Path(self.directory.name)
        with zipfile.ZipFile(wheel) as archive:
            for member in archive.infolist():
                if not member.filename.startswith("onnxruntime/") or member.is_dir():
                    continue
                path = scoped_file(target, member.filename)
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_bytes(archive.read(member))
        sys.path.insert(0, str(target))
        import onnxruntime as ort
        if not Path(ort.__file__).resolve().is_relative_to(target.resolve()) or ort.__version__ != runtime["version"]:
            raise ValueError("unverified detector runtime already imported")
        options = ort.SessionOptions()
        options.intra_op_num_threads = options.inter_op_num_threads = 1
        self.session = ort.InferenceSession(str(model), options, providers=["CPUExecutionProvider"])
        metadata = self.session.get_modelmeta().custom_metadata_map
        if metadata.get("num_classes") != "7" or metadata.get("receptive_field_shift") != "270" or metadata.get("window_size") != "160000":
            raise ValueError("unexpected overlap detector contract")
        self.minimum_ms = gate["minimumOverlapMS"]

    def decide(self, signal):
        import numpy as np
        # This remains a short-clip experiment, not a streaming detector.
        # Right padding is model context; the decision never uses reference text.
        if len(signal) > 144000:
            raise ValueError("overlap screen clips must be at most 9 seconds")
        padded = np.pad(signal, (16000, 144000 - len(signal)))
        logits = self.session.run(None, {"x": padded[None, None, :]})[0][0]
        return overlap_decision(logits, self.minimum_ms)


def normalize(text):
    return "".join(c for c in text if unicodedata.category(c)[0] in "LN").lower()


def edit_counts(reference, hypothesis):
    """(total, deletions, substitutions, insertions), with deterministic tie breaks."""
    a, b = normalize(reference), normalize(hypothesis)
    if max(len(a), len(b)) > 2000:
        raise ValueError("transcript exceeds experiment bound")
    rows = [(j, 0, 0, j) for j in range(len(b) + 1)]
    for i, x in enumerate(a):
        row = [(i + 1, i + 1, 0, 0)]
        for j, y in enumerate(b):
            if x == y:
                row.append(rows[j])
                continue
            deletion, insertion, substitution = rows[j + 1], row[-1], rows[j]
            row.append(min(
                (deletion[0] + 1, deletion[1] + 1, deletion[2], deletion[3]),
                (insertion[0] + 1, insertion[1], insertion[2], insertion[3] + 1),
                (substitution[0] + 1, substitution[1], substitution[2] + 1, substitution[3]),
            ))
        rows = row
    return rows[-1]


def score_outputs(reference, hypotheses):
    if not 1 <= len(hypotheses) <= 2:
        raise ValueError("expected one baseline or two separated outputs")
    # Oracle ordering is an evaluation upper bound, NOT a runtime speaker
    # assignment. Keep both outputs so duplicated or invented words count.
    return min(edit_counts(reference, "".join(order)) for order in itertools.permutations(hypotheses))


def plain_version_metadata(data):
    """Replace the pinned checkpoint's TorchVersion metadata with a plain string.

    Inspect bytecode only; never unpickle it here. Torch 2.2's weights_only
    loader cannot construct TorchVersion. No tensor payload is changed.
    """
    ops = list(pickletools.genops(data))
    matches = [i for i, (op, arg, _) in enumerate(ops)
               if op.name == "GLOBAL" and arg == "torch.torch_version TorchVersion"]
    if len(matches) != 1:
        raise ValueError("unexpected checkpoint metadata")
    i = matches[0]
    expected = ["GLOBAL", "LONG_BINPUT", "BINUNICODE", "LONG_BINPUT", "TUPLE1", "LONG_BINPUT", "NEWOBJ", "LONG_BINPUT"]
    if [op.name for op, _, _ in ops[i:i + 8]] != expected:
        raise ValueError("unexpected checkpoint metadata encoding")
    removed_memos = {ops[i + j][1] for j in (1, 3, 5)}
    if any(op.name in {"BINGET", "LONG_BINGET"} and arg in removed_memos for op, arg, _ in ops):
        raise ValueError("checkpoint metadata is referenced elsewhere")
    version = ops[i + 2][1].encode("utf-8")
    if version != b"1.11.0+cu102":
        raise ValueError("unexpected training version")
    return data[:ops[i][2]] + b"X" + struct.pack("<I", len(version)) + version + data[ops[i + 7][2]:]


def load_module(name, filename):
    spec = importlib.util.spec_from_file_location(name, filename)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


def separator(assets, pins, name, torch):
    if name == "baseline":
        return None
    candidate = pins["candidates"][name]
    for filename in candidate_files(pins, name):
        verify_file(scoped_file(assets, filename), pins["files"][filename])
    # Pure Python wheels are hash-verified and zip-imported without pip, .pth
    # execution or any mutation of the managed interpreter/production locks.
    for filename in candidate["dependencies"]:
        sys.path.insert(0, str(assets / filename))
    checkpoint = assets / candidate["checkpoint"]
    if candidate["family"] == "tdanet":
        with zipfile.ZipFile(checkpoint) as source:
            metadata = next(n for n in source.namelist() if n.endswith("data.pkl"))
            plain = plain_version_metadata(source.read(metadata))
            buffer = io.BytesIO()
            with zipfile.ZipFile(buffer, "w") as output:
                for item in source.infolist():
                    output.writestr(item, plain if item.filename == metadata else source.read(item))
        buffer.seek(0)
        state = torch.load(buffer, map_location="cpu", weights_only=True)
        package = types.ModuleType("liberty_experiment_tda")
        package.__path__ = [str(assets)]
        sys.modules[package.__name__] = package
        base = types.ModuleType(package.__name__ + ".base_model")

        class BaseModel(torch.nn.Module):
            def __init__(self, sample_rate, in_chan=1):
                super().__init__()
                self._sample_rate, self._in_chan = sample_rate, in_chan

        base.BaseModel = BaseModel
        sys.modules[base.__name__] = base
        module = load_module(package.__name__ + ".network", assets / "tdanet_best.py")
        model = module.TDANetBest(**state["model_args"])
        model.load_state_dict(state["state_dict"], strict=True)
    else:
        package = types.ModuleType("liberty_experiment_moss")
        package.__path__ = [str(assets / "moss")]
        sys.modules[package.__name__] = package
        module = load_module(package.__name__ + ".network", assets / "moss/mossformer2.py")
        state = torch.load(checkpoint, map_location="cpu", weights_only=True)
        model = module.MossFormer()
        model.load_state_dict(state["model"], strict=True)
    return model.eval()


def read_fixtures(manifest):
    if manifest.stat().st_size > 128 * 1024:
        raise ValueError("fixture manifest too large")
    data = json.loads(manifest.read_text())
    if data.get("schemaVersion") != 1 or data.get("synthetic") is not True:
        raise ValueError("this screen requires an explicit synthetic fixture manifest")
    utterances, cases = data["utterances"], data["cases"]
    if not 1 <= len(utterances) <= 64 or not 1 <= len(cases) <= 128:
        raise ValueError("fixture count out of bounds")
    for key, value in utterances.items():
        if not ID.fullmatch(key) or not 1 <= len(normalize(value["text"])) <= 200:
            raise ValueError("invalid utterance")
        path = scoped_file(manifest.parent, value["file"])
        verify_file(path, value)
        with wave.open(str(path)) as audio:
            if (audio.getframerate(), audio.getnchannels(), audio.getsampwidth()) != (16000, 1, 2) or not 160 <= audio.getnframes() <= 160000:
                raise ValueError("expected 0.01..10 s of mono PCM16 at 16 kHz")
    ids = set()
    for case in cases:
        if not ID.fullmatch(case["id"]) or case["id"] in ids:
            raise ValueError("invalid or duplicate case ID")
        ids.add(case["id"])
        speakers = case["speakers"]
        if not 1 <= len(speakers) <= 2 or any(s not in utterances for s in speakers):
            raise ValueError("invalid speaker fixture")
        gap = case["gapMs"]
        if gap != "full" and (type(gap) is not int or not -1000 <= gap <= 1000):
            raise ValueError("invalid fixture gap")
    return data


def peak_rss_mib():
    if sys.platform == "win32":
        return None  # No claim of Windows resource measurement.
    import resource
    scale = 1024 ** 2 if sys.platform == "darwin" else 1024
    return round(resource.getrusage(resource.RUSAGE_SELF).ru_maxrss / scale, 2)


def model_digest(directory):
    """Bind local ASR/VAD inference inputs, excluding hub cache bookkeeping."""
    if not directory.is_dir() or directory.is_symlink():
        raise ValueError("model directory required")
    files = {}
    for path in sorted(directory.rglob("*")):
        if path.is_symlink():
            raise ValueError("model links are not allowed")
        if path.is_file() and (path.suffix in {".pt", ".bin", ".yaml", ".json", ".mvn"} or path.name == "seg_dict"):
            files[path.relative_to(directory).as_posix()] = sha256(path)
    if not files or not any(n.endswith((".pt", ".bin")) for n in files):
        raise ValueError("model weights missing")
    return hashlib.sha256(json.dumps(files, sort_keys=True).encode()).hexdigest()


def run(args, pins):
    fixtures = read_fixtures(args.fixtures)
    input_digests = dict(fixtureSHA256=sha256(args.fixtures), pinsSHA256=sha256(PINS),
                         evaluatorSHA256=sha256(Path(__file__)),
                         runnerSHA256=sha256(ROOT / "python/funasr-runner/live_runner.py"))
    model_identity = dict(asr=model_digest(args.asr_model), vad=model_digest(args.vad_model))
    for key in ("OMP_NUM_THREADS", "MKL_NUM_THREADS", "NUMEXPR_NUM_THREADS"):
        os.environ[key] = str(args.threads)
    for key in ("MODELSCOPE_OFFLINE", "HF_HUB_OFFLINE", "TRANSFORMERS_OFFLINE"):
        os.environ[key] = "1"
    os.environ["OMP_WAIT_POLICY"], os.environ["KMP_BLOCKTIME"] = "PASSIVE", "0"
    import numpy as np
    import torch
    from funasr import AutoModel

    torch.set_num_threads(args.threads)
    started = time.monotonic()
    runtime_mode = getattr(args, "runtime_enhancement", False)
    model = separator(args.assets, pins, args.candidate, torch) if not runtime_mode else None
    gate = OverlapGate(args.assets, pins) if args.overlap_gate and not runtime_mode else None
    live = load_module("liberty_experiment_live", ROOT / "python/funasr-runner/live_runner.py")
    common = dict(device="cpu", disable_update=True, disable_pbar=True, disable_log=True,
                  ncpu=args.threads, trust_remote_code=False)
    enhance = None
    if runtime_mode:
        runtime_manifest = ROOT / "packages/desktop-resources/runtime/runtime-manifest.json"
        runtime = json.loads(runtime_manifest.read_text())["liveOverlap"]
        overlap = load_module("liberty_evaluation_overlap", ROOT / "python/funasr-runner/live_overlap.py")
        input_digests.update(overlapRunnerSHA256=sha256(ROOT / "python/funasr-runner/live_overlap.py"), runtimeManifestSHA256=sha256(runtime_manifest))
        common["frontend_conf"] = {"dither": 0.0}
        if args.candidate != "baseline":
            for pin in runtime["files"]:
                verify_file(scoped_file(args.runtime_model, pin["path"]), pin)
            platform_id = {("Darwin", "arm64"): "darwin-aarch64", ("Darwin", "x86_64"): "darwin-x64", ("Windows", "AMD64"): "windows-x64"}[(platform.system(), platform.machine())]
            engine = next(e for e in runtime["engines"] if e["platformId"] == platform_id)
            for pin in engine["files"]:
                verify_file(scoped_file(args.runtime_engine, pin["path"]), pin)
            enhance = overlap.load_enhancer(args.runtime_model, args.runtime_engine)
    asr, vad = AutoModel(model=str(args.asr_model), **common), AutoModel(model=str(args.vad_model), **common)
    if runtime_mode:
        overlap.optimize_separator(asr.model)
    load_seconds = time.monotonic() - started
    warmup_cache = {}
    asr_seconds = 0.0
    for size, final in ((9600, False), (960, True)):
        tick = time.monotonic()
        asr.generate(input=np.zeros(size, dtype=np.float32), cache=warmup_cache, is_final=final,
                     chunk_size=[0, 10, 5], encoder_chunk_look_back=4, decoder_chunk_look_back=1,
                     disable_pbar=True, disable_log=True)
        asr_seconds = max(asr_seconds, time.monotonic() - tick)
    if model is not None:
        with torch.inference_mode():
            model(torch.zeros(1, 32000))
    audio = {}
    for key, value in fixtures["utterances"].items():
        with wave.open(str(scoped_file(args.fixtures.parent, value["file"]))) as stream:
            audio[key] = np.frombuffer(stream.readframes(stream.getnframes()), dtype="<i2").astype(np.float32) / 32768

    paused_audio_ms = 0
    def transcribe(signal):
        nonlocal paused_audio_ms
        pcm = (np.clip(signal, -1, 1) * 32767).astype("<i2").tobytes() + bytes(32000)
        pcm = pcm[:len(pcm) // 32 * 32]
        events = []
        def emit(kind, **values):
            events.append(dict(type=kind, **values))
        decoder = live.Decoder(asr, vad, emit) if enhance is None else overlap.OverlapDecoder(lambda emit: live.Decoder(asr, vad, emit), enhance, emit)
        if enhance is not None:
            decoder.apply_preflight(asr_seconds)
        for offset in range(0, len(pcm), 3200):
            decoder.feed(pcm[offset:offset + 3200], offset // 32)
            if getattr(decoder, "enhancement_paused", False):
                paused_audio_ms += len(pcm[offset:offset + 3200]) // 32
        decoder.finish()
        return "".join(e["text"] for e in events if e["type"] == "final")

    records = []
    for case in fixtures["cases"]:
        paused_audio_ms = 0
        speakers, gap = case["speakers"], case["gapMs"]
        signal = audio[speakers[0]] * .5
        if len(speakers) == 2:
            second = audio[speakers[1]] * .5
            offset = 0 if gap == "full" else len(signal) + gap * 16
            if offset < 0:
                raise ValueError("overlap exceeds first utterance")
            mixture = np.zeros(max(len(signal), offset + len(second)), dtype=np.float32)
            mixture[:len(signal)] += signal
            mixture[offset:offset + len(second)] += second
            signal = mixture
        category = "single" if len(speakers) == 1 else ("overlap" if gap == "full" or gap < 0 else "turn")
        reference = "".join(fixtures["utterances"][s]["text"] for s in speakers)
        tick, cpu = time.monotonic(), time.process_time()
        separated = 0
        detected, overlap_ms = gate.decide(signal) if gate else (True, None)
        if model is None or not detected:
            outputs = [signal]
        else:
            with torch.inference_mode():
                output = model(torch.from_numpy(signal.copy()).unsqueeze(0))
                outputs = [s[0].numpy() for s in output] if isinstance(output, list) else [s.numpy() for s in output[0]]
            separated = time.monotonic() - tick
            if len(outputs) != 2 or any(s.shape != signal.shape or not np.isfinite(s).all() for s in outputs):
                raise ValueError("invalid separator output")
        hypotheses = [transcribe(s) for s in outputs]
        counts = (min(edit_counts("".join(order), "".join(hypotheses)) for order in itertools.permutations([fixtures["utterances"][s]["text"] for s in speakers]))
                  if runtime_mode and category == "overlap" else score_outputs(reference, hypotheses))
        records.append(dict(id=case["id"], category=category, referenceChars=len(normalize(reference)),
                            enhancementPausedAudioMS=paused_audio_ms,
                            detectedOverlap=detected if gate else None, overlapMS=overlap_ms,
                            errors=counts[0], deletions=counts[1], substitutions=counts[2], insertions=counts[3],
                            audioSeconds=len(signal) / 16000, separationSeconds=separated,
                            pipelineSeconds=time.monotonic() - tick, cpuSeconds=time.process_time() - cpu,
                            peakRSSMiB=peak_rss_mib()))
    if sha256(Path(__file__)) != input_digests["evaluatorSHA256"] or sha256(ROOT / "python/funasr-runner/live_runner.py") != input_digests["runnerSHA256"]:
        raise ValueError("evaluation source changed during execution")
    return dict(schemaVersion=1, candidate=args.candidate, syntheticOnly=True, **input_digests, models=model_identity,
                overlapGate=args.overlap_gate, runtimeEnhancement=runtime_mode,
                scope="production bounded decoder; overlap reference permutation invariant" if runtime_mode else "short batch screen with oracle output ordering; translation and GUI excluded",
                platform=platform.system(), architecture=platform.machine(), threads=args.threads,
                torch=torch.__version__, loadSeconds=load_seconds, records=records)


def summarize(baseline, candidate):
    for key in ("runtimeEnhancement", "overlapRunnerSHA256", "runtimeManifestSHA256"):
        if baseline.get(key) != candidate.get(key):
            raise ValueError("runtime enhancement comparison inputs differ")
    for key in ("fixtureSHA256", "runnerSHA256", "evaluatorSHA256", "models", "torch", "pinsSHA256", "platform", "architecture", "threads"):
        if baseline[key] != candidate[key]:
            raise ValueError("reports do not share the same comparison inputs")
    if baseline["candidate"] != "baseline" or candidate["candidate"] == "baseline":
        raise ValueError("expected baseline and candidate reports")
    a = {r["id"]: r for r in baseline["records"]}
    b = {r["id"]: r for r in candidate["records"]}
    if set(a) != set(b) or len(a) != len(baseline["records"]) or len(b) != len(candidate["records"]):
        raise ValueError("missing or duplicate comparison cases")
    for key in a:
        for field in ("category", "referenceChars", "audioSeconds"):
            if a[key][field] != b[key][field]:
                raise ValueError("case evidence differs")
        for row in (a[key], b[key]):
            if row["category"] not in {"single", "turn", "overlap"}:
                raise ValueError("invalid case category")
            for field in ("errors", "deletions", "substitutions", "insertions", "referenceChars"):
                if type(row[field]) is not int or row[field] < 0:
                    raise ValueError("invalid error counts")
            if row["errors"] != row["deletions"] + row["substitutions"] + row["insertions"]:
                raise ValueError("inconsistent error counts")
            for field in ("referenceChars", "audioSeconds", "pipelineSeconds"):
                if not math.isfinite(row[field]) or row[field] <= 0:
                    raise ValueError("invalid measurement")
    categories = {}
    for category in ("single", "turn", "overlap"):
        measures = {}
        for role, rows in (("baseline", a.values()), ("candidate", b.values())):
            rows = [r for r in rows if r["category"] == category]
            if not rows:
                raise ValueError("single, turn and overlap controls are required")
            chars = sum(r["referenceChars"] for r in rows)
            measures[role] = dict(cases=len(rows), CER=sum(r["errors"] for r in rows) / chars,
                                  deletionRate=sum(r["deletions"] for r in rows) / chars,
                                  RTF=sum(r["pipelineSeconds"] for r in rows) / sum(r["audioSeconds"] for r in rows))
        categories[category] = measures
    blockers = []
    if categories["overlap"]["candidate"]["CER"] >= categories["overlap"]["baseline"]["CER"]:
        blockers.append("no_overlap_error_reduction")
    for category in ("single", "turn"):
        if categories[category]["candidate"]["CER"] > categories[category]["baseline"]["CER"]:
            blockers.append(category + "_regression")
    if any(v["candidate"]["RTF"] >= 1 for v in categories.values()):
        blockers.append("slower_than_realtime")
    # Even a successful synthetic screen does not clear product integration.
    return dict(candidate=candidate["candidate"], categories=categories, screenBlockers=blockers,
                integrationReady=False, remaining=["validated_overlap_detector", "real_microphone_corpus",
                "continuous_channel_alignment", "full_process_tree_budget", "target_devices_and_licenses"],
                baselineReportSHA256=hashlib.sha256(json.dumps(baseline, sort_keys=True).encode()).hexdigest(),
                candidateReportSHA256=hashlib.sha256(json.dumps(candidate, sort_keys=True).encode()).hexdigest())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("prepare", "run", "summarize"))
    parser.add_argument("--candidate", choices=("baseline", "tdanet-2ms", "tdanet-4ms", "mossformer2"), default="baseline")
    for name in ("assets", "fixtures", "asr-model", "vad-model", "baseline-report", "candidate-report", "output", "runtime-model", "runtime-engine"):
        parser.add_argument("--" + name, type=Path)
    parser.add_argument("--threads", type=int, choices=range(1, 5), default=1)
    parser.add_argument("--overlap-gate", action="store_true", help="experimental detector gate; requires pinned assets")
    parser.add_argument("--runtime-enhancement", action="store_true", help="exercise the product decoder and its managed assets")
    args = parser.parse_args()
    required = {"prepare": ("assets",), "run": ("assets", "fixtures", "asr_model", "vad_model", "output"),
                "summarize": ("baseline_report", "candidate_report", "output")}[args.mode]
    for name in required:
        value = getattr(args, name)
        if value is None or not value.is_absolute() or any(p.is_symlink() for p in (value, *value.parents)):
            parser.error("explicit absolute paths without symbolic links required")
    if args.runtime_enhancement:
        if args.candidate not in {"baseline", "tdanet-4ms"} or args.overlap_gate or args.mode != "run":
            parser.error("runtime enhancement requires run baseline/tdanet-4ms without experimental gate")
        if args.candidate != "baseline":
            for value in (args.runtime_model, args.runtime_engine):
                if value is None or not value.is_absolute() or not value.is_dir() or any(p.is_symlink() for p in (value, *value.parents)):
                    parser.error("validated absolute runtime asset directories required")
    if args.output is not None and args.output.exists():
        parser.error("output must not exist")
    if args.overlap_gate and args.candidate == "baseline":
        parser.error("overlap gate applies only to separation candidates")
    pins = json.loads(PINS.read_text())
    try:
        if args.mode == "prepare":
            prepare(args.assets, pins, args.candidate)
            if args.overlap_gate:
                prepare_overlap_gate(args.assets, pins)
        else:
            # Neither model diagnostics nor recognized text/media paths belong
            # in experiment logs. Reports contain counts and digests only.
            with open(os.devnull, "w") as sink, contextlib.redirect_stdout(sink), contextlib.redirect_stderr(sink):
                report = run(args, pins) if args.mode == "run" else summarize(
                    json.loads(args.baseline_report.read_text()), json.loads(args.candidate_report.read_text()))
            with args.output.open("x", encoding="utf-8") as output:
                output.write(json.dumps(report, ensure_ascii=False, allow_nan=False, indent=2) + "\n")
    except Exception:
        print("Overlap experiment failed; verify pinned inputs and isolated runtime.", file=sys.stderr)
        return 1
    print("Overlap experiment completed; this is not product acceptance.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
