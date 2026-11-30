#!/usr/bin/env python3
"""NOVA Danish voice worker (local only, no network at run time).

Runs in VoiceLab/.venv-da with a CoRal-project Danish Chatterbox model:
  * roest-v3-chatterbox-350m (Chatterbox Turbo, fast)  -> models/coral-da-turbo
  * roest-v3-chatterbox-500m (multilingual, slower)     -> models/coral-da
The model type is detected from the files in --model. JSON lines on stdin:
  {"text": "..."}  ->  {"type":"audio","rate":R,"pcm16":"<base64 int16 LE mono>"}
                       {"type":"error","error":"..."}
The voice reference (Heart) is prepared once. The process exits after --idle
seconds without requests so the GPU memory is released; the parent restarts it.
"""
import argparse, base64, contextlib, json, os, sys, threading, time


def emit(**f):
    sys.__stdout__.write(json.dumps(f, ensure_ascii=True) + "\n"); sys.__stdout__.flush()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", required=True)
    ap.add_argument("--voice", default="")          # reference wav for the voice (Heart)
    ap.add_argument("--device", default="auto")     # auto | cuda | cpu
    ap.add_argument("--idle", type=float, default=900)
    a = ap.parse_args()
    os.environ.setdefault("HF_HUB_OFFLINE", "1")
    os.environ.setdefault("TRANSFORMERS_OFFLINE", "1")
    turbo = os.path.isfile(os.path.join(a.model, "t3_turbo_v1.safetensors"))
    try:
        with contextlib.redirect_stdout(sys.stderr):
            import warnings; warnings.filterwarnings("ignore")
            import numpy as np, torch
            dev = a.device
            if dev == "auto":
                dev = "cuda" if torch.cuda.is_available() else "cpu"
            if turbo:
                from chatterbox.tts_turbo import ChatterboxTurboTTS
                model = ChatterboxTurboTTS.from_local(a.model, dev)
            else:
                from chatterbox.mtl_tts import ChatterboxMultilingualTTS
                model = ChatterboxMultilingualTTS.from_local(a.model, device=dev)
            if a.voice and os.path.isfile(a.voice):
                model.prepare_conditionals(a.voice)   # once, reused for every sentence
    except Exception as e:
        emit(type="error", error="Danish voice startup: %s" % e); return 1
    emit(type="ready", device=dev, rate=model.sr, model="turbo" if turbo else "multilingual")
    last = [time.monotonic()]

    def watchdog():
        while True:
            time.sleep(5)
            if time.monotonic() - last[0] > a.idle:
                os._exit(0)
    threading.Thread(target=watchdog, daemon=True).start()
    for line in sys.stdin:
        last[0] = time.monotonic()
        try:
            req = json.loads(line.lstrip("﻿"))
            text = req["text"]
            if not isinstance(text, str) or not text.strip() or len(text) > 160:
                raise ValueError("Enter 1-160 characters.")
            kw = dict(temperature=0.7)
            if turbo:
                kw.update(top_p=0.95, top_k=600)
            else:
                kw.update(language_id="da", cfg_weight=0.5)
            with contextlib.redirect_stdout(sys.stderr), torch.inference_mode():
                wav = model.generate(text.strip(), **kw)
            x = np.clip(wav.detach().float().cpu().numpy().reshape(-1), -1.0, 1.0)
            pcm = (x * 32767.0).astype("<i2").tobytes()
            emit(type="audio", rate=int(model.sr), pcm16=base64.b64encode(pcm).decode("ascii"))
        except Exception as e:
            emit(type="error", error=str(e))
        last[0] = time.monotonic()
    return 0


if __name__ == "__main__":
    sys.exit(main())
