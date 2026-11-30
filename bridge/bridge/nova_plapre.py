#!/usr/bin/env python3
"""NOVA Danish voice: Plapre (syv.ai, CC BY 4.0) on CPU with onnxruntime.

Python port of the plapre-in-a-browser pipeline (elgehelge/plapre-onnx-web):
  text -> BPE prompt [<text>] + ids + [<audio>]
  LM (speaker hidden vector prepended as first embedding, KV cache) -> audio tokens
  Kanade decoder (tokens + raw 128-d speaker embedding) -> mel
  HiFT vocoder -> 24 kHz waveform
Voice cloning: clone_encoder(waveform 24 kHz) -> raw 128-d, speaker_proj -> hidden.
No GPU and no network are used at run time.
"""
import json, re
from pathlib import Path
import numpy as np

SAMPLE_RATE = 24000
_NUM = re.compile(r"\d+(?:[,.]\d+)?")


def _danish_numbers(text):
    from num2words import num2words
    def word(m):
        s = m.group(0)
        try:
            if "," in s or "." in s:
                a, b = re.split(r"[,.]", s, 1)
                return num2words(int(a), lang="da") + " komma " + " ".join(num2words(int(c), lang="da") for c in b)
            return num2words(int(s), lang="da")
        except Exception:
            return s
    return _NUM.sub(word, text)


def split_sentences(text):
    """Upstream rule: split after two word characters + .!? followed by space."""
    parts = re.split(r"(?<=\w\w[.!?])\s+", text.strip())
    return [re.sub(r"^[-–—]\s+", "", p).strip() for p in parts if p.strip()]


def time_stretch(x, speed):
    """Pitch-preserving WSOLA time-stretch (port of plapre-in-a-browser).
    speed < 1 makes speech slower/longer, speed > 1 faster."""
    FRAME, HOP, SEARCH = 1024, 512, 256
    x = np.asarray(x, np.float32)
    if abs(speed - 1) < 1e-3 or len(x) < FRAME * 2:
        return x.copy()
    win = (0.5 - 0.5 * np.cos(2 * np.pi * np.arange(FRAME) / (FRAME - 1))).astype(np.float32)
    out_len = int(np.ceil(len(x) / speed)) + FRAME
    out = np.zeros(out_len, np.float32)
    norm = np.zeros(out_len, np.float32)
    expected = x[:FRAME]
    apos, opos = 0.0, 0
    while apos + FRAME + SEARCH < len(x) and opos + FRAME < out_len:
        c = int(round(apos))
        if opos == 0:
            start = c
        else:
            lo, hi = max(0, c - SEARCH), min(len(x) - FRAME, c + SEARCH)
            seg = x[lo:hi + FRAME]
            # All candidate offsets (step 2) scored in one matrix product (stride-4 dot).
            cand = np.lib.stride_tricks.sliding_window_view(seg, FRAME)[::2, ::4]
            start = lo + 2 * int(np.argmax(cand @ expected[::4]))
        start = max(0, min(start, len(x) - FRAME))
        out[opos:opos + FRAME] += x[start:start + FRAME] * win
        norm[opos:opos + FRAME] += win
        cont = start + HOP
        expected = x[cont:cont + FRAME] if cont + FRAME <= len(x) else x[-FRAME:]
        opos += HOP
        apos += HOP * speed
    end = opos + FRAME
    res = np.where(norm[:end] > 1e-6, out[:end] / np.maximum(norm[:end], 1e-6), 0)
    return res.astype(np.float32)


def normalize(text):
    out = re.sub(r"\s*-{2,}[\s\S]*$", "", text.strip())
    out = re.sub(r"\s+", " ", out)
    out = _danish_numbers(out).strip()
    if out and out[-1] not in ".!?":
        out += "."  # the stop signal is strongest on sentence-final text
    return out


class Plapre:
    def __init__(self, root, variant="v3-nano", threads=4):
        import onnxruntime as ort
        from tokenizers import Tokenizer
        self.root = Path(root)
        v = self.root / variant
        self.tok = Tokenizer.from_file(str(v / "tokenizer.json"))
        tid = self.tok.token_to_id
        self.text_tag, self.audio_tag = tid("<text>"), tid("<audio>")
        self.a0, self.a1 = tid("<audio_0>"), tid("<audio_12799>")
        self.stops = {t for t in (tid("<eos>"), tid("</audio>")) if t is not None}
        meta = json.loads((v / "lm" / "meta.json").read_text())
        self.layers, self.kvh, self.hd, self.hidden = meta["numLayers"], meta["kvHeads"], meta["headDim"], meta["hidden"]
        so = ort.SessionOptions()
        so.intra_op_num_threads = threads
        so.inter_op_num_threads = 1
        so.graph_optimization_level = ort.GraphOptimizationLevel.ORT_ENABLE_ALL
        prov = ["CPUExecutionProvider"]
        # An int8 (dynamic quantized) LM, when present, runs ~2x faster on CPU.
        lm = v / "lm" / "model.int8.onnx"
        if not lm.is_file():
            lm = v / "lm" / "model.onnx"
        self.lm = ort.InferenceSession(str(lm), so, providers=prov)
        self.dec = ort.InferenceSession(str(self.root / "kanade_decoder.onnx"), so, providers=prov)
        self.voc = ort.InferenceSession(str(self.root / "hift_vocoder.onnx"), so, providers=prov)
        self.lm_out = [o.name for o in self.lm.get_outputs()]
        self.speakers = json.loads((v / "speakers.json").read_text())
        self._proj = None
        self._clone = None
        self.variant = v

    # -- speakers -----------------------------------------------------------
    def speaker(self, name):
        s = self.speakers[name]
        return np.asarray(s["raw"], np.float32), np.asarray(s["hidden"], np.float32)

    def clone(self, wav, sr):
        """Speaker (raw, hidden) from a reference clip (3-30 s of clean speech)."""
        import onnxruntime as ort
        if self._clone is None:
            self._clone = ort.InferenceSession(str(self.root / "clone_encoder.onnx"), providers=["CPUExecutionProvider"])
            p = json.loads((self.variant / "speaker_proj.json").read_text())
            self._proj = (np.asarray(p["weight"], np.float32), np.asarray(p["bias"], np.float32))
        wav = np.asarray(wav, np.float32)
        if sr != SAMPLE_RATE:
            n = int(round(len(wav) * SAMPLE_RATE / sr))
            wav = np.interp(np.linspace(0, len(wav) - 1, n), np.arange(len(wav)), wav).astype(np.float32)
        out = self._clone.run(None, {"waveform": wav[None, :]})[0].reshape(-1).astype(np.float32)
        w, b = self._proj
        return out, (w @ out + b).astype(np.float32)

    # -- generation ---------------------------------------------------------
    def _sample(self, logits, rng, temperature, top_k, top_p):
        if temperature <= 0:
            return int(np.argmax(logits))
        x = logits.astype(np.float64) / temperature
        k = min(top_k, x.size) if top_k > 0 else x.size
        idx = np.argpartition(-x, k - 1)[:k]
        idx = idx[np.argsort(-x[idx])]
        p = np.exp(x[idx] - x[idx[0]])
        p /= p.sum()
        if top_p < 1:
            cut = int(np.searchsorted(np.cumsum(p), top_p) + 1)
            idx, p = idx[:cut], p[:cut] / p[:cut].sum()
        return int(rng.choice(idx, p=p))

    def tokens(self, text, hidden, temperature=0.7, top_k=50, top_p=0.95, max_tokens=230, seed=None):
        ids = [self.text_tag] + self.tok.encode(text, add_special_tokens=False).ids + [self.audio_tag]
        rng = np.random.default_rng(seed)
        past = {}
        for i in range(self.layers):
            empty = np.zeros((1, self.kvh, 0, self.hd), np.float32)
            past[f"past_key_values.{i}.key"] = empty
            past[f"past_key_values.{i}.value"] = empty
        feeds = {"input_ids": np.asarray(ids, np.int64), "prefix_embeds": hidden.reshape(1, -1).astype(np.float32), **past}
        noprefix = np.zeros((0, self.hidden), np.float32)
        out_ids = []
        for _ in range(max_tokens):
            res = dict(zip(self.lm_out, self.lm.run(self.lm_out, feeds)))
            logits = res["logits"][0, -1]
            t = self._sample(logits, rng, temperature, top_k, top_p)
            if t in self.stops:
                break
            out_ids.append(t)
            feeds = {"input_ids": np.asarray([t], np.int64), "prefix_embeds": noprefix}
            for i in range(self.layers):
                feeds[f"past_key_values.{i}.key"] = res[f"present.{i}.key"]
                feeds[f"past_key_values.{i}.value"] = res[f"present.{i}.value"]
        return [t - self.a0 for t in out_ids if self.a0 <= t <= self.a1]

    def sentence(self, text, raw, hidden, **kw):
        codes = self.tokens(normalize(text), hidden, **kw)
        if not codes:
            raise ValueError("Danish voice produced no audio")
        mel = self.dec.run(None, {"content_token_indices": np.asarray(codes, np.int64), "global_embedding": raw.astype(np.float32)})[0]
        if mel.ndim == 2:
            mel = mel[None]
        return self.voc.run(None, {"mel": mel.astype(np.float32)})[0].reshape(-1).astype(np.float32)

    def synthesize(self, text, raw, hidden, speed=1.0, pause=0.25, temperature=0.8, **kw):
        """Each sentence is generated separately and joined with a short pause
        (upstream recommendation); `speed` < 1 slows delivery, pitch unchanged."""
        gap = np.zeros(int(SAMPLE_RATE * pause), np.float32)
        parts = []
        for s in split_sentences(text) or [text]:
            if parts:
                parts.append(gap)
            parts.append(self.sentence(s, raw, hidden, temperature=temperature, **kw))
        wav = np.concatenate(parts)
        if abs(speed - 1) > 1e-3:
            wav = time_stretch(wav, speed)
        return np.clip(wav, -1, 1).astype(np.float32), SAMPLE_RATE
