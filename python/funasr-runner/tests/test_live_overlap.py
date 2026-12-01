"""Numerical tests also run with the pinned managed interpreter (unittest)."""
import importlib.util
import unittest
from pathlib import Path

try:
    import numpy as np
except ImportError:
    np = None

spec = importlib.util.spec_from_file_location('live_overlap_tests_module', Path(__file__).parents[1] / 'live_overlap.py')
overlap = importlib.util.module_from_spec(spec)
spec.loader.exec_module(overlap)


@unittest.skipIf(np is None, 'run numerical checks with managed runtime')
class OverlapTests(unittest.TestCase):
    def test_stop_does_not_restart_paused_separation_on_short_tail(self):
        decoder, lanes, _ = self.decoder(lambda *args: self.fail('stop restarted separation'))
        decoder.enhancement_paused = True
        decoder.retry_ms = 0
        decoder.pending.extend(np.full(800, 1000, dtype='<i2').tobytes())
        decoder.end_ms = 50
        decoder.finish()
        self.assertEqual(decoder.committed_ms, 50)
        self.assertEqual(sum(len(p) for _, p in lanes[0].frames), 1600)

    def test_paused_enhancement_does_not_buffer_future_context(self):
        decoder, lanes, _ = self.decoder(lambda *args: self.fail('enhancement ran during cooldown'))
        decoder.enhancement_paused = True
        decoder.retry_ms = 15000
        pcm = np.full(1600, 1000, dtype='<i2').tobytes()
        for offset in range(0, 14000, 100):
            decoder.feed(pcm, offset)
            self.assertEqual(decoder.committed_ms, offset + 100)
            self.assertEqual(len(decoder.pending), 0)
        self.assertEqual(b''.join(p for _, p in lanes[0].frames), pcm * 140)

    def test_short_bypass_blocks_keep_matching_alignment_context(self):
        decoder, lanes, _ = self.decoder(lambda *args: None)
        decoder.retry_ms = 15000
        signal = np.random.default_rng(7).integers(-12000, 12000, 16000, dtype=np.int16).astype('<i2').tobytes()
        for offset in range(0, len(signal), 3200):
            decoder.feed(signal[offset:offset + 3200], offset // 32)
            expected = decoder.samples(decoder.left)
            np.testing.assert_array_equal(decoder.previous[0, :len(expected)], expected)
        self.assertEqual(b''.join(p for _, p in lanes[0].frames), signal)
        self.assertEqual(b''.join(p for _, p in lanes[1].frames), bytes(len(signal)))

    def test_slow_optional_enhancement_bypasses_then_recovers_without_dropping_pcm(self):
        from unittest.mock import patch
        calls = []
        def enhance(*args):
            calls.append(1)
            return None
        decoder, lanes, _ = self.decoder(enhance)
        pcm = np.full(32000,1000,dtype='<i2').tobytes()
        def block(start, end):
            decoder.pending.extend(pcm)
            with patch.object(overlap.time,'monotonic',side_effect=[start,end]):
                decoder.process(len(pcm))
        block(0,2)
        self.assertTrue(decoder.enhancement_paused)
        for n in range(30):
            decoder.pending.extend(pcm)
            with patch.object(overlap.time,'monotonic',return_value=n):
                decoder.process(len(pcm))
        self.assertEqual(len(calls),1)
        block(20,20.1)
        self.assertFalse(decoder.enhancement_paused)
        self.assertEqual(len(calls),2)
        self.assertEqual(b''.join(p for _,p in lanes[0].frames),pcm*32)

    def test_preflight_reserves_two_asr_lanes_and_exposes_fallback(self):
        def enhance(*args):
            return None
        enhance.preflight_seconds = 1.0
        decoder, _, _ = self.decoder(enhance)
        decoder.apply_preflight(.1)
        self.assertTrue(decoder.enhancement_paused)
        self.assertEqual(decoder.retry_ms, 60000)
        ready, _, _ = self.decoder(enhance)
        ready.apply_preflight(.01)
        self.assertFalse(ready.enhancement_paused)

    def test_uncorroborated_detector_decision_keeps_original_audio(self):
        class Detector:
            def __init__(self, decisions):
                self.decisions, self.calls = decisions, 0
            def run(self, _, inputs):
                self.calls += 1
                self_shape = inputs['x'].shape
                assert self_shape == (1, 1, 160000)
                scores = np.full((590, 7), -20.0)
                scores[:, 4 if self.decisions[self.calls - 1] else 1] = 0
                return [scores[None, :, :]]
        signal = np.zeros(32000, dtype=np.float32)
        for decisions in ([False], [True, False]):
            detector = Detector(decisions)
            self.assertIsNone(overlap.confirmed_overlap(detector, signal, 0, len(signal)))
            self.assertEqual(detector.calls, len(decisions))
        self.assertIsNotNone(overlap.confirmed_overlap(Detector([True, True]), signal, 0, len(signal)))
        with self.assertRaises(ValueError):
            overlap.confirmed_overlap(Detector([]), signal, 200, 100)

    def test_short_overlap_and_padding_scope(self):
        scores = np.full((30, 7), -20.0)
        scores[:, 1] = 0
        scores[10:16, 1] = np.log(.1)
        scores[10:16, 4:] = np.log(.3)
        self.assertTrue(overlap.overlapping(scores))
        self.assertFalse(overlap.overlapping(scores, end_sample=2500))
        scores[12, 4:] = -20
        self.assertFalse(overlap.overlapping(scores))
        scores[0, 0] = np.nan
        with self.assertRaises(ValueError):
            overlap.overlapping(scores)

    def test_probable_overlap_requires_duration_to_reject_brief_echo(self):
        scores = np.log(np.tile([.01,.37,.01,.01,.2,.2,.2],(40,1)))
        self.assertTrue(overlap.overlapping(scores))
        self.assertFalse(overlap.overlapping(scores[:14]))

    def test_clean_regions_keep_raw_samples_and_silence_residual(self):
        raw = np.sin(np.arange(32000, dtype=np.float32) / 30)
        separated = np.stack([raw * .9, raw * .1])
        scores = np.full((590, 7), -20.0)
        scores[:, 1] = 0
        result = overlap.preserve_clean_speech(raw, separated, scores)
        np.testing.assert_array_equal(result[0], raw)
        np.testing.assert_array_equal(result[1], np.zeros_like(raw))

    def decoder(self, enhance):
        lanes = []
        class Lane:
            active = False
            cursor_ms = start_ms = end_ms = 0
            def __init__(self, emit):
                self.frames = []
                self.emit = emit
                lanes.append(self)
            def samples(self, pcm):
                return np.frombuffer(pcm, dtype='<i2').astype(np.float32) / 32768
            def feed(self, pcm, offset):
                self.frames.append((offset, pcm))
                self.cursor_ms = offset + len(pcm) // 32
                self.end_ms = self.cursor_ms
            def finish(self):
                pass
        events = []
        return overlap.OverlapDecoder(Lane, enhance, lambda k, **v: events.append((k,v))), lanes, events

    def test_bypass_exact_audio_bounded_memory_pause_and_tail(self):
        decoder, lanes, _ = self.decoder(lambda *args: None)
        pcm = np.full(16000 * 25 + 800, 1000, dtype='<i2').tobytes()
        for i in range(0, len(pcm), 3200):
            decoder.feed(pcm[i:i + 3200], i // 32)
            self.assertLessEqual(len(decoder.pending), 160000)
        decoder.finish()
        self.assertEqual(b''.join(v for _,v in lanes[0].frames), pcm)
        self.assertEqual(b''.join(v for _,v in lanes[1].frames), bytes(len(pcm)))
        self.assertEqual(decoder.committed_ms, 25050)
        decoder.feed(bytes(1600), 27000)
        decoder.finish()
        self.assertEqual(lanes[0].frames[-1], (27000, bytes(1600)))

    def test_swapping_channels_are_aligned_without_repeating_context(self):
        calls = 0
        def enhance(x, start, end):
            nonlocal calls
            calls += 1
            outputs = np.stack([x, x * -.3])
            return outputs if calls % 2 else outputs[::-1]
        decoder, lanes, _ = self.decoder(enhance)
        pcm = (np.sin(np.arange(192000) / 20) * 12000).astype('<i2').tobytes()
        for i in range(0, len(pcm), 3200):
            decoder.feed(pcm[i:i + 3200], i // 32)
        decoder.finish()
        self.assertEqual(b''.join(v for _,v in lanes[0].frames), pcm)
        self.assertEqual(len(b''.join(v for _,v in lanes[1].frames)), len(pcm))

    def test_final_merge_preserves_identical_simultaneous_words(self):
        decoder, lanes, events = self.decoder(lambda *a: None)
        decoder.collect(1, 'final', dict(startMs=100,endMs=500,text='same',segmentId=9,revision=4))
        decoder.collect(0, 'final', dict(startMs=100,endMs=450,text='same',segmentId=8,revision=3))
        decoder.publish(final=True)
        self.assertEqual([v['segmentId'] for _,v in events], [1,2])
        self.assertEqual([v['text'] for _,v in events], ['same','same'])

    def test_silent_lane_does_not_hold_captions_until_stop(self):
        decoder, lanes, events = self.decoder(lambda *a: None)
        decoder.collect(0, 'final', dict(startMs=100,endMs=500,text='done',segmentId=1,revision=2))
        for lane in lanes:
            lane.end_ms = 2000
        decoder.publish()
        self.assertEqual(len(events),1)


@unittest.skipIf(np is None, 'run numerical checks with managed runtime')
class KernelTests(unittest.TestCase):
    def test_depthwise_kernels_match_original_for_stream_and_separator_shapes(self):
        import torch
        torch.set_num_threads(1)
        torch.manual_seed(7)
        for kernel, stride, length in [(1,1,300),(5,2,191),(11,1,30),(5,1,3000)]:
            layer = torch.nn.Conv1d(16,16,kernel,stride=stride,padding=kernel//2,groups=16)
            samples = torch.randn(1,16,length)
            with torch.inference_mode():
                expected = layer(samples)
                overlap.optimize_separator(layer)
                actual = layer(samples)
            torch.testing.assert_close(actual,expected,rtol=1e-5,atol=1e-6)


if __name__ == '__main__':
    unittest.main()
