#!/usr/bin/env python3
"""Local microphone worker. JSON lines to parent, gate commands from stdin.
No network calls, recording files, serial access, or execution of speech text.
"""
import argparse
import json
import queue
import sys
import threading
import time
from pathlib import Path


def emit(kind, **fields):
    print(json.dumps({'type': kind, **fields}, ensure_ascii=True), flush=True)


def confidence(result):
    words = result.get('result', [])
    if not words:
        return 0.0
    return sum(float(w.get('conf', 0)) for w in words) / len(words)


def get_gate(line):
    epoch, flag = line.strip().split()
    if flag not in ('true', 'false'):
        raise ValueError('invalid gate')
    return int(epoch), flag == 'true'


def list_devices(sd):
    default = sd.default.device[0]
    for i, d in enumerate(sd.query_devices()):
        if d['max_input_channels'] > 0:
            print(f"{i}: {d['name']} ({d['default_samplerate']:.0f} Hz)" + (' [default]' if i == default else ''))


def resolve_device(sd, saved_id, name, api):
    if not name:
        return saved_id
    matches = []
    for i, d in enumerate(sd.query_devices()):
        if d['max_input_channels'] > 0 and d['name'] == name and sd.query_hostapis(d['hostapi'])['name'] == api:
            matches.append(i)
    if saved_id in matches:
        return saved_id
    if len(matches) == 1:
        return matches[0]
    if not matches:
        raise RuntimeError('Selected microphone is disconnected. No fallback microphone used.')
    raise RuntimeError('Multiple matching microphones. Select one again in NOVA Settings.')


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--devices', action='store_true')
    p.add_argument('--check', action='store_true')
    p.add_argument('--model')
    p.add_argument('--grammar')
    p.add_argument('--free-form', action='store_true')
    p.add_argument('--device', type=int)
    p.add_argument('--device-name')
    p.add_argument('--device-api')
    a = p.parse_args()
    import sounddevice as sd
    if a.devices:
        list_devices(sd)
        return
    from vosk import Model, KaldiRecognizer, SetLogLevel
    SetLogLevel(-1)
    if not a.model or not Path(a.model).is_dir():
        raise RuntimeError('Vosk model missing. Run Install-Microphone.ps1.')
    model = Model(a.model)
    if a.check:
        print('Vosk model loaded successfully; no microphone opened.')
        return
    grammar = json.loads(a.grammar)
    if not isinstance(grammar, list) or not grammar:
        raise ValueError('missing recognition grammar')
    controls = queue.Queue()
    def read_controls():
        try:
            for line in sys.stdin:
                controls.put(get_gate(line))
        finally:
            controls.put(None)
    threading.Thread(target=read_controls, daemon=True).start()
    emit('ready')
    # Keep the Bluetooth capture stream open while listener mode is enabled.
    # Closed gate discards PCM; no recognition or recording during NOVA speech.
    stream = None
    epoch = 0
    enabled = threading.Event()
    audio = queue.Queue(maxsize=24)
    recognizer = None
    last_partial_check = 0.0
    last_heartbeat = time.monotonic()
    last_audio = time.monotonic()
    def clear_audio():
        while True:
            try: audio.get_nowait()
            except queue.Empty: return
    def callback(indata, frames, timing, status):
        nonlocal last_audio
        if not status:
            last_audio = time.monotonic()
        if not enabled.is_set(): return
        try: audio.put_nowait(None if status else bytes(indata))
        except queue.Full:
            try: audio.get_nowait()
            except queue.Empty: pass
            try: audio.put_nowait(None)
            except queue.Full: pass
    try:
        while True:
            now = time.monotonic()
            if now - last_heartbeat >= 2:
                if stream is not None and enabled.is_set() and (not stream.active or now - last_audio > 8):
                    raise RuntimeError("Selected microphone stream stopped; reconnecting.")
                emit("heartbeat")
                last_heartbeat = now
            pending = False
            try:
                c = controls.get(timeout=0.05) if not enabled.is_set() else controls.get_nowait()
                pending = True
                while c is not None:
                    try: c = controls.get_nowait()
                    except queue.Empty: break
            except queue.Empty: pass
            if pending:
                enabled.clear()
                clear_audio()
                if c is None: return
                epoch, on = c
                if not on:
                    if recognizer is not None: recognizer.Reset()
                    continue
                if stream is None:
                    device = resolve_device(sd, a.device, a.device_name, a.device_api)
                    info = sd.query_devices(device, 'input')
                    rate = int(info['default_samplerate'])
                    sd.check_input_settings(device=device, channels=1, dtype='int16', samplerate=rate)
                    recognizer = KaldiRecognizer(model, rate) if a.free_form else KaldiRecognizer(model, rate, json.dumps(grammar))
                    recognizer.SetWords(True)
                    stream = sd.RawInputStream(samplerate=rate, blocksize=max(1, rate//20), device=device,
                                               dtype='int16', channels=1, callback=callback)
                    enabled.set()
                    stream.start()
                else:
                    recognizer.Reset()
                    enabled.set()
                last_audio = time.monotonic()
                emit('active', epoch=epoch)
            if not enabled.is_set(): continue
            try: pcm = audio.get(timeout=0.05)
            except queue.Empty: continue
            if pcm is None:
                recognizer.Reset()
                continue
            if recognizer.AcceptWaveform(pcm):
                result = json.loads(recognizer.Result())
                text = result.get('text', '')
                if text: emit('text', epoch=epoch, text=text, confidence=confidence(result))
            elif time.monotonic() - last_partial_check >= 0.25:
                # Local speech-activity hint; do not emit or log partial words.
                last_partial_check = time.monotonic()
                if json.loads(recognizer.PartialResult()).get('partial', '').strip():
                    emit('activity', epoch=epoch)
    finally:
        enabled.clear()
        if stream is not None:
            stream.abort()
            stream.close()


if __name__ == '__main__':
    try:
        main()
    except Exception as exc:
        if '--devices' in sys.argv or '--check' in sys.argv:
            print(str(exc), file=sys.stderr)
        else:
            emit('error', text=str(exc))
        sys.exit(1)
