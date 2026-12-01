"""Bounded CPU overlap enhancement. No audio or recognized text is written here."""

from __future__ import annotations

import time
import types


def load_enhancer(directory, engine):
    """Load only assets verified by the managed installer's exact inventory."""
    import importlib.util
    import io
    import pickletools
    import struct
    import sys
    import zipfile

    import numpy as np
    import torch

    sys.path.insert(0, str(engine))
    from pathlib import Path

    import onnxruntime as ort
    if not Path(ort.__file__).resolve().is_relative_to(engine.resolve()) or ort.__version__ != "1.18.1":
        raise ValueError("unexpected overlap engine")
    options = ort.SessionOptions()
    options.intra_op_num_threads = options.inter_op_num_threads = 1
    detector = ort.InferenceSession(str(directory / "segmentation.onnx"), options, providers=["CPUExecutionProvider"])
    metadata = detector.get_modelmeta().custom_metadata_map
    if any(metadata.get(k) != v for k, v in {"num_classes": "7", "receptive_field_shift": "270", "window_size": "160000"}.items()):
        raise ValueError("unexpected overlap model")
    # The pinned old checkpoint contains one TorchVersion metadata constructor.
    # Replace that known bytecode with a string, never arbitrary unpickling.
    with zipfile.ZipFile(directory / "TDANetBest-4ms-LRS2-pytorch_model.bin") as archive:
        name = next(n for n in archive.namelist() if n.endswith("data.pkl"))
        data = archive.read(name)
        ops = list(pickletools.genops(data))
        matches = [i for i, (op, arg, _) in enumerate(ops) if op.name == "GLOBAL" and arg == "torch.torch_version TorchVersion"]
        if len(matches) != 1:
            raise ValueError("unexpected checkpoint metadata")
        i = matches[0]
        expected = ["GLOBAL", "LONG_BINPUT", "BINUNICODE", "LONG_BINPUT", "TUPLE1", "LONG_BINPUT", "NEWOBJ", "LONG_BINPUT"]
        if [op.name for op, _, _ in ops[i:i + 8]] != expected or ops[i + 2][1] != "1.11.0+cu102":
            raise ValueError("unexpected checkpoint version")
        removed = {ops[i + j][1] for j in (1, 3, 5)}
        if any(op.name in {"BINGET", "LONG_BINGET"} and arg in removed for op, arg, _ in ops):
            raise ValueError("checkpoint metadata reused")
        version = ops[i + 2][1].encode()
        plain = data[:ops[i][2]] + b"X" + struct.pack("<I", len(version)) + version + data[ops[i + 7][2]:]
        buffer = io.BytesIO()
        with zipfile.ZipFile(buffer, "w") as out:
            for item in archive.infolist():
                out.writestr(item, plain if item.filename == name else archive.read(item))
    buffer.seek(0)
    state = torch.load(buffer, map_location="cpu", weights_only=True)
    package = types.ModuleType("liberty_tdanet")
    package.__path__ = [str(directory)]
    sys.modules[package.__name__] = package
    base = types.ModuleType("liberty_tdanet.base_model")

    class BaseModel(torch.nn.Module):
        def __init__(self, sample_rate):
            super().__init__()

    base.BaseModel = BaseModel
    sys.modules[base.__name__] = base
    spec = importlib.util.spec_from_file_location("liberty_tdanet.network", directory / "tdanet_best.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    model = module.TDANetBest(**state["model_args"])
    model.load_state_dict(state["state_dict"], strict=True)
    model = optimize_separator(model.eval())

    def enhance(signal, start, end):
        logits = confirmed_overlap(detector, signal, start, end)
        if logits is None:
            return None
        with torch.inference_mode():
            separated = model(torch.from_numpy(signal).unsqueeze(0))[0].numpy()
        return preserve_clean_speech(signal, separated, logits)

    with torch.inference_mode():
        model(torch.zeros(1, 51200))
        tick = time.monotonic()
        model(torch.zeros(1, 51200))
        enhance.preflight_seconds = time.monotonic() - tick
    enhance(np.zeros(16000, dtype=np.float32), 0, 16000)
    return enhance


def confirmed_overlap(detector, signal, start, end):
    """Require agreement across context alignments before changing microphone PCM."""
    import numpy as np
    if not 0 <= start < end <= len(signal) <= 144000:
        raise ValueError("invalid overlap interval")
    first = None
    for padding in (16000, 8000):
        padded = np.pad(signal, (padding, 160000 - padding - len(signal)))
        logits = detector.run(None, {"x": padded[None, None, :]})[0][0]
        if not overlapping(logits, padding + start, padding + end):
            return None
        if first is None:
            first = logits
    return first


def preserve_clean_speech(signal, separated, logits):
    """Only replace overlapping speech; remove separation residuals elsewhere.

    Detector uncertainty and 100 ms shoulders remain separated. In confidently
    clean regions, route the unmodified microphone samples to the more energetic
    estimated lane. This prevents hallucinations from a separator's quiet lane.
    """
    import numpy as np
    confidence = np.exp(logits[:, 4:]).sum(axis=-1)
    centers = np.arange(len(confidence)) * 270 + 495 - 16000
    mask = np.interp(np.arange(len(signal)), centers, confidence, left=0, right=0) >= .25
    # Expand uncertain regions by 100 ms without a large convolution.
    changes = np.flatnonzero(np.diff(np.r_[False, mask, False]))
    for start, end in zip(changes[::2], changes[1::2]):
        mask[max(0, start - 1600):min(len(mask), end + 1600)] = True
    output = separated.copy()
    for start in range(0, len(signal), 1600):
        end = min(len(signal), start + 1600)
        clean = ~mask[start:end]
        if not clean.any():
            continue
        energy = (separated[:, start:end] ** 2).sum(axis=-1)
        lane = int(energy.argmax())
        output[lane, start:end][clean] = signal[start:end][clean]
        output[1 - lane, start:end][clean] = 0
    silence = np.interp(np.arange(len(signal)), centers, np.exp(logits[:, 0]), left=0, right=0) >= .9
    output[:, silence] = 0
    return output


def optimize_separator(model):
    """Equivalent CPU kernels for the pinned TDANet; keep weights and iterations."""
    import torch
    import torch.nn.functional as functional

    def depthwise(self, value):
        padding, stride, kernel = self.padding[0], self.stride[0], self.kernel_size[0]
        if padding:
            value = functional.pad(value, (padding, padding))
        length = value.shape[-1] - kernel + 1
        result = value[:, :, :length:stride] * self.weight[:, 0, 0][None, :, None]
        for index in range(1, kernel):
            result = result + value[:, :, index:length + index:stride] * self.weight[:, 0, index][None, :, None]
        if self.bias is not None:
            result = result + self.bias[None, :, None]
        return result

    def global_norm(self, value):
        return functional.group_norm(value, 1, self.gamma, self.beta, 1e-8)

    for layer in model.modules():
        if isinstance(layer, torch.nn.Conv1d) and layer.groups == layer.in_channels == layer.out_channels and layer.dilation == (1,):
            layer.forward = types.MethodType(depthwise, layer)
        elif type(layer).__name__ == "GlobLN":
            layer.forward = types.MethodType(global_norm, layer)
    return model


def overlapping(logits, start_sample=0, end_sample=160000):
    """Require 100 ms confident or 300 ms sustained probable overlap.

    Argmax alone discards overlap evidence spread across speaker pairs. Frame
    centers outside the actual decision interval (including padding) are ignored.
    """
    import numpy as np
    values = np.asarray(logits)
    if values.ndim != 2 or values.shape[1] != 7 or not np.isfinite(values).all():
        raise ValueError("invalid overlap scores")
    probability = np.exp(values[:, 4:]).sum(axis=-1)
    strong = probable = 0
    for index, confidence in enumerate(probability):
        center = index * 270 + 495
        valid = start_sample <= center < end_sample
        strong = strong + 1 if valid and confidence >= .8 else 0
        probable = probable + 1 if valid and confidence >= .5 else 0
        if strong >= 6 or probable >= 18:
            return True
    return False


class OverlapDecoder:
    """Commit each sample once with 600 ms context on both window edges.

    Two ASR caches continue across windows. Waveform correlation aligns output
    permutations; it does not claim persistent speaker identities. Original PCM
    bypasses separation when the detector finds no overlap. Finals are merged
    by timestamp only after both lanes have advanced beyond their start time.
    """
    BLOCK_MS = 2000
    CONTEXT_MS = 600

    def __init__(self, decoder_factory, enhance, emit):
        import numpy as np
        self.np, self.enhance, self.emit = np, enhance, emit
        self.lanes = [decoder_factory(lambda kind, lane=i, **v: self.collect(lane, kind, v)) for i in range(2)]
        self.end_ms = self.committed_ms = self.segment = 0
        self.pending, self.left = bytearray(), b""
        self.previous = None
        self.finals = []
        self.quiet_ms = 0
        self.enhancement_paused = False
        self.retry_ms = 0

    def apply_preflight(self, asr_seconds):
        # Use the complete 3.2 s separation window and both ASR lanes to
        # estimate the budget before capture starts. Underpowered/busy hosts
        # begin with explicit raw-ASR fallback instead of stalling a live queue.
        estimate = getattr(self.enhance, 'preflight_seconds', 0) + asr_seconds * 2 * 4
        if estimate > self.BLOCK_MS / 1000 * .75:
            self.enhancement_paused = True
            self.retry_ms = 60000

    def samples(self, pcm):
        return self.lanes[0].samples(pcm)

    def collect(self, lane, kind, value):
        if kind == "final":
            self.finals.append((value["startMs"], lane, value))
            if len(self.finals) > 128:
                raise ValueError("overlap caption backlog")

    def publish(self, final=False):
        watermark = min(min(d.start_ms, d.end_ms - 1200) if d.active else d.end_ms - 1200 for d in self.lanes)
        self.finals.sort(key=lambda item: (item[0], item[1], item[2]["endMs"]))
        while self.finals and (final or self.finals[0][0] < watermark):
            _, _, value = self.finals.pop(0)
            self.segment += 1
            self.emit("final", **{**value, "segmentId": self.segment, "revision": 1})

    def align(self, outputs, left_samples):
        np = self.np
        if self.previous is None or not left_samples:
            # Deterministic ordering for the first window only.
            if float(np.dot(outputs[1], outputs[1])) > float(np.dot(outputs[0], outputs[0])):
                outputs = outputs[::-1]
            return outputs
        shared = min(self.previous.shape[1], outputs.shape[1])
        a, b = self.previous[:, :shared], outputs[:, :shared]
        def similarity(x, y):
            nx, ny = float(np.linalg.norm(x)), float(np.linalg.norm(y))
            norm = nx * ny
            # Energy agreement distinguishes a dominant voice from its faint
            # correlated residual in the other channel.
            return abs(float(np.dot(x, y))) / norm * min(nx, ny) / max(nx, ny) if norm > 1e-9 else 0.0
        direct = similarity(a[0], b[0]) + similarity(a[1], b[1])
        swapped = similarity(a[0], b[1]) + similarity(a[1], b[0])
        return outputs[::-1] if swapped > direct else outputs

    def process(self, count):
        started = time.monotonic()
        np = self.np
        context = self.CONTEXT_MS * 32
        raw = self.left + bytes(self.pending[:count + context])
        left_samples = len(self.left) // 2
        signal = self.samples(raw)
        attempted = self.committed_ms >= self.retry_ms
        outputs = self.enhance(signal, left_samples, left_samples + count // 2) if attempted else None
        if outputs is None:
            # Preserve the raw bytes, including their exact quantization.
            outputs = self.align(np.stack([signal, np.zeros_like(signal)]), left_samples)
            lane = 0 if np.array_equal(outputs[0], signal) else 1
            output_pcm = [bytes(count), bytes(count)]
            output_pcm[lane] = bytes(self.pending[:count])
            stop = left_samples + count // 2
            self.previous = outputs[:, max(0, stop - context // 2):].copy()
        else:
            outputs = np.asarray(outputs, dtype=np.float32)
            if outputs.shape != (2, len(signal)) or not np.isfinite(outputs).all():
                raise ValueError("invalid separated audio")
            outputs = self.align(outputs, left_samples)
            stop = left_samples + count // 2
            self.previous = outputs[:, max(0, stop - context // 2):].copy()
            output_pcm = [(np.clip(v[left_samples:stop], -1, 32767 / 32768) * 32768).astype("<i2").tobytes() for v in outputs]
        for offset in range(0, count, 3200):
            for lane, pcm in zip(self.lanes, output_pcm):
                chunk = pcm[offset:offset + 3200]
                position = self.committed_ms + offset // 32
                skip = getattr(lane, 'skip_generated_silence', None)
                if outputs is not None and not any(chunk) and skip is not None and skip(len(chunk) // 32, position):
                    continue
                lane.feed(chunk, position)
            self.publish()
        self.left = (self.left + bytes(self.pending[:count]))[-context:]
        del self.pending[:count]
        self.committed_ms += count // 32
        if attempted:
            # Reserve headroom for capture, translation and UI. Pause optional
            # enhancement instead of repeatedly consuming the audio queue's
            # entire budget. The raw microphone samples continue through ASR.
            self.enhancement_paused = time.monotonic() - started > max(.25, count / 32000 * .75)
            if self.enhancement_paused:
                self.retry_ms = self.committed_ms + 60000

    def feed(self, pcm, offset):
        if offset != self.end_ms:
            self.finish()
            self.end_ms = self.committed_ms = offset
        self.pending.extend(pcm)
        self.end_ms = offset + len(pcm) // 32
        values = self.samples(pcm)
        # Silence only chooses an earlier safe processing boundary. It never
        # decides overlap, removes samples, or replaces the ASR's own VAD.
        self.quiet_ms = self.quiet_ms + len(pcm) // 32 if float((values * values).mean()) < 0.000009 else 0
        block = self.BLOCK_MS * 32
        while self.pending:
            if self.committed_ms < self.retry_ms:
                # Bypass needs no future separation context. Feed accepted raw
                # PCM immediately while cooling down instead of retaining the
                # 2.6 s enhancement window and adding latency to normal ASR.
                self.process(min(len(self.pending), 3200, (self.retry_ms - self.committed_ms) * 32))
            elif len(self.pending) >= block + self.CONTEXT_MS * 32:
                self.process(block)
            else:
                break
        if self.quiet_ms >= 600 and len(self.pending) >= 600 * 32:
            self.process(len(self.pending))

    def finish(self):
        if self.enhancement_paused:
            # Stopping is a drain operation, not an opportunity to restart an
            # expensive optional worker on the final short audio fragment.
            self.retry_ms = max(self.retry_ms, self.end_ms + 1)
        while self.pending:
            self.process(min(len(self.pending), self.BLOCK_MS * 32))
        for lane in self.lanes:
            lane.finish()
        self.publish(final=True)
        self.left, self.previous = b"", None
        self.quiet_ms = 0
