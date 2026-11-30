#!/usr/bin/env python3
"""Build firmware/nuvihome/nova_voice_clips.h, NOVA's built-in offline voice clips.

The firmware plays these 33 short phrases on its own (without the PC Bridge), e.g. when
Claude/Codex finish a task. The clips are not in this repository: generate them with a
text-to-speech voice you are allowed to redistribute (for example Kokoro / af_heart,
Apache-2.0), or build silent placeholders so the firmware compiles.

  make_voice_clips.py --list                       print clip names and suggested phrases
  make_voice_clips.py --wav-dir clips/ -o nova_voice_clips.h
  make_voice_clips.py --silent -o nova_voice_clips.h

WAV files: <name>.wav, 16-bit PCM, mono, 16 kHz (other rates are resampled linearly),
max 8 s. A missing WAV becomes a 0.1 s silent clip (a warning is printed).
Encoding: IMA ADPCM, low nibble first, predictor/index start at 0 (nova_voice_codec.h).
"""
import argparse, sys, wave
from array import array
from pathlib import Path

PHRASES = {
    'en_test': 'Hello. I am Nova. My voice engine is ready.',
    'da_test': 'Hej. Jeg er Nova. Min stemme er klar.',
    'en_codex_success': 'Codex has finished the task.',
    'da_codex_success': 'Codex er færdig med opgaven.',
    'en_codex_waiting': 'Codex is waiting for your input.',
    'da_codex_waiting': 'Codex venter på dit svar.',
    'en_codex_error': 'Codex reported an error.',
    'da_codex_error': 'Codex meldte en fejl.',
    'en_codex_warning': 'Codex reported a warning.',
    'da_codex_warning': 'Codex meldte en advarsel.',
    'en_claude_success': 'Claude has finished the task.',
    'da_claude_success': 'Claude er færdig med opgaven.',
    'en_claude_waiting': 'Claude is waiting for your input.',
    'da_claude_waiting': 'Claude venter på dit svar.',
    'en_claude_error': 'Claude reported an error.',
    'da_claude_error': 'Claude meldte en fejl.',
    'en_claude_warning': 'Claude reported a warning.',
    'da_claude_warning': 'Claude meldte en advarsel.',
    'en_temp_both': 'Your CPU and GPU temperatures are high.',
    'da_temp_both': 'Din CPU og GPU er meget varme.',
    'en_temp_cpu': 'Your CPU temperature is high.',
    'da_temp_cpu': 'Din CPU er meget varm.',
    'en_temp_gpu': 'Your GPU temperature is high.',
    'da_temp_gpu': 'Din GPU er meget varm.',
    'en_fps': 'Your frame rate is unusually low.',
    'da_fps': 'Din billedhastighed er usædvanligt lav.',
    'en_gaming_start': 'Gaming mode activated. Enjoy your game.',
    'da_gaming_start': 'Spiltilstand er slået til. God fornøjelse.',
    'en_gaming_end': 'Gaming mode ended.',
    'da_gaming_end': 'Spiltilstand er slut.',
    'en_wake': 'Welcome back.',
    'da_wake': 'Velkommen tilbage.',
    'en_annoyed': "Just stop touching me! That's annoying!",
}
RATE, MAX_SAMPLES = 16000, 128000
STEPS = (7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80,
         88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598,
         658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327,
         3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899, 15289,
         16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767)
ADJ = (-1, -1, -1, -1, 2, 4, 6, 8)


def encode(pcm):
    """IMA ADPCM, identical state machine to nova_decode() in nova_voice_codec.h."""
    pred = idx = 0
    buf = bytearray()
    for i, x in enumerate(pcm):
        delta = int(x) - pred
        c = 8 if delta < 0 else 0
        d, step = abs(delta), STEPS[idx]
        v = step >> 3
        for bit, amount in ((4, step), (2, step >> 1), (1, step >> 2)):
            if d >= amount:
                c |= bit; d -= amount; v += amount
        pred = max(-32768, min(32767, pred - v if c & 8 else pred + v))
        idx = max(0, min(88, idx + ADJ[c & 7]))
        if i % 2:
            buf[-1] |= c << 4
        else:
            buf.append(c)
    return bytes(buf)


def read_wav(path):
    with wave.open(str(path), 'rb') as w:
        if w.getsampwidth() != 2:
            sys.exit(f'{path}: need 16-bit PCM')
        ch, rate, raw = w.getnchannels(), w.getframerate(), w.readframes(w.getnframes())
    s = array('h', raw)
    if sys.byteorder == 'big':
        s.byteswap()
    if ch > 1:
        s = array('h', (sum(s[i:i + ch]) // ch for i in range(0, len(s), ch)))
    if rate != RATE:
        n = int(len(s) * RATE / rate)
        s = array('h', (s[min(len(s) - 1, int(i * rate / RATE))] for i in range(n)))
    if len(s) > MAX_SAMPLES:
        sys.exit(f'{path}: longer than 8 s')
    return s


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--wav-dir', type=Path)
    ap.add_argument('--silent', action='store_true')
    ap.add_argument('--list', action='store_true')
    ap.add_argument('-o', '--output', type=Path, default=Path('nova_voice_clips.h'))
    a = ap.parse_args()
    if a.list:
        for k, v in PHRASES.items():
            print(f'{k:20} {v}')
        return
    if not a.silent and not a.wav_dir:
        ap.error('give --wav-dir DIR or --silent')
    out = ['/* NOVA built-in voice clips: IMA ADPCM 16 kHz mono (generated by tools/make_voice_clips.py). */',
           '#ifndef NOVA_VOICE_CLIPS_H', '#define NOVA_VOICE_CLIPS_H', '#include <stdint.h>', '#include <stddef.h>']
    table = []
    for name in PHRASES:
        wav = a.wav_dir / f'{name}.wav' if a.wav_dir else None
        if wav and wav.exists():
            pcm = read_wav(wav)
        else:
            if wav:
                print(f'warning: {wav} missing, using silence', file=sys.stderr)
            pcm = array('h', [0] * 1600)
        data = encode(pcm)
        out.append(f'static const uint8_t nv_{name}[] = {{')
        out += [','.join(f'0x{b:02x}' for b in data[i:i + 24]) + ',' for i in range(0, len(data), 24)]
        out.append('};')
        table.append(f'  {{"{name}", nv_{name}, {len(pcm)}u}},')
    out += ['struct nova_clip { const char *name; const uint8_t *data; unsigned samples; };',
            'static const struct nova_clip nova_clips[] = {', *table, '};',
            '#define NOVA_CLIP_COUNT (sizeof(nova_clips)/sizeof(nova_clips[0]))', '#endif', '']
    a.output.write_text('\n'.join(out), encoding='ascii')
    print(f'wrote {a.output} ({len(table)} clips)')


if __name__ == '__main__':
    main()
