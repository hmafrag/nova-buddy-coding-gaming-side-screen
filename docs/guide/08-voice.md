# 8. Voice

NOVA's speech is made **on the PC**, compressed, streamed over USB and played on the nüvi's speaker. No
cloud service is involved.

## 8.1 The pipeline

```
text ─► split into sentences (~8 s each) ─► language per sentence (en/da)
     ─► local TTS (Kokoro "Heart" or Danish Chatterbox/Plapre) ─► 16 kHz mono
     ─► small-speaker band-pass (150–6500 Hz) + normalise ─► IMA ADPCM (4 bit)
     ─► "home voice begin <samples> <crc32>" / "data <offset> <hex>" × n / "commit"
     ─► firmware queue: 4 slots × 64 KB, gapless hand-over between sentences
```

The next sentence is synthesised while the current one plays, so long answers sound continuous. The
firmware refuses audio and says so (`NOVA ERROR: … muted or volume 0`) instead of silently dropping it.
That rule came from a real "no sound" bug where the device had simply been muted.

## 8.2 English: Kokoro "Heart"

`voicelab/Install-Voice-Lab.ps1` creates `VoiceLab\.venv` (Python 3.12, `kokoro-onnx 0.4.9`, `scipy`). It
downloads `kokoro-v1.0.onnx` and `voices-v1.0.bin` from the kokoro-onnx releases, about 340 MB, Apache-2.0.
It then renders an audition page so you can compare voices. We chose `af_heart`. The Bridge starts
`Prepare-Heart-Smart.py` once and keeps it warm. It speaks JSON lines on stdin/stdout.

## 8.3 Danish

Kokoro has no Danish voice, so we tested four local options. The user picked by ear:

| Engine (`VoiceLab\danish-engine.txt`) | Model | Verdict |
|---|---|---|
| `human` (our choice) | CoRal **roest-v3-chatterbox-350m** (Chatterbox Turbo), cloning a short Heart reference clip | Most natural. About 0.8× real time on an RTX 4060 |
| `plapre-v3` | Plapre v3 by syv.ai, int8 ONNX on CPU | Good, CPU only. Used automatically while a game runs, so the GPU is left alone |
| `piper` | rhasspy da_DK-talesyntese-medium | Fast, but sounded robotic. Rejected |
| `heart` | Kokoro with Danish text | Wrong accent. Rejected |

Chatterbox runs in its own venv `VoiceLab\.venv-da`. We used Python 3.12 with `torch 2.6 (cu124)`,
`chatterbox-tts 0.1.7` and `numpy 1.26`. It runs via `nova_danish_worker.py`, with the model in
`VoiceLab\models\coral-da-turbo` and the reference clip in `VoiceLab\models\coral-da-voice.wav`.
**Check model files against the SHA-256 on Hugging Face** after downloading. Chatterbox outputs carry
Resemble's Perth watermark.

When `voice.json` has `"language": "da"`, NOVA's **own** phrases follow it: jokes, "Claude has finished the
task", the test voice, and the usage warnings. Text from the agents is spoken in its own language. English
answers stay English and Danish answers Danish, because the language is detected per sentence. NOVA's own
short phrases carry an explicit language tag, because detection guesses wrong on two-word sentences.

## 8.4 Tap to stop

Tap the screen while NOVA is speaking. Then:

1. The firmware clears its audio queue immediately and shows the "stop" hand plus a nod.
2. For 2.5 s it refuses new `begin` commands, so the rest of the message cannot sneak in.
3. It posts touch event 5 (`NT_STOP`). On the next poll, the Bridge drops every queued and pending
   sentence and cancels any synthesis in progress.

## 8.5 Built-in clips

33 short phrases live in the firmware itself (chapter 4.1). They are used when the PC voice is unavailable,
and by touch-only features such as the "annoyed" reaction after five quick taps.

## 8.6 Microphone ("Hey Nova", optional)

The Bridge can run an **English-only** offline recogniser: the Vosk model `vosk-model-small-en-us-0.15` in
`models\`, plus a `.micvenv` Python environment next to the Bridge. Neither is included. Without them the
microphone feature reports itself unavailable and everything else works. Danish voice commands are not
implemented yet.

Next: [9. Faces and motion](09-faces-and-motion.md)
