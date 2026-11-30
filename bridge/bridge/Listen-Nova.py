#!/usr/bin/env python3
"""Local microphone worker. JSON lines to parent, gate commands from stdin.
No network calls, recording files, serial access, or execution of speech text.
"""
import argparse
import json
import queue
import sys
import threading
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


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--devices', action='store_true')
    p.add_argument('--check', action='store_true')
    p.add_argument('--model')
    p.add_argument('--grammar')
    p.add_argument('--device', type=int)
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
    stream = None
    recognizer = None
    audio = None
    epoch = 0
    try:
        while True:
            # Always prioritize the most recent control; discard stale PCM on every gate change.
            pending = False
            try:
                c = controls.get(timeout=0.1) if stream is None else controls.get_nowait()
                pending = True
                while c is not None:
                    try:
                        c = controls.get_nowait()
                    except queue.Empty:
                        break
            except queue.Empty:
                pass
            if pending:
                if stream is not None:
                    stream.abort()
                    stream.close()
                    stream = None
                    recognizer = audio = None
                if c is None:
                    return
                epoch, enabled = c
                if not enabled:
                    continue
                info = sd.query_devices(a.device, 'input')
                rate = int(info['default_samplerate'])
                sd.check_input_settings(device=a.device, channels=1, dtype='int16', samplerate=rate)
                audio = queue.Queue(maxsize=12)
                recognizer = KaldiRecognizer(model, rate, json.dumps(grammar))
                recognizer.SetWords(True)
                # Bind each callback to its own queue so old PCM cannot reach a new session.
                def callback(indata, frames, timing, status, target=audio):
                    if status:
                        # Discard partial utterance on input overflow.
                        try: target.put_nowait(None)
                        except queue.Full: pass
                    try:
                        target.put_nowait(bytes(indata))
                    except queue.Full:
                        # Never block the audio callback.
                        try: target.get_nowait()
                        except queue.Empty: pass
                        try: target.put_nowait(None)
                        except queue.Full: pass
                stream = sd.RawInputStream(samplerate=rate, blocksize=max(1, rate//10), device=a.device,
                                           dtype='int16', channels=1, callback=callback)
                stream.start()
                emit('active', epoch=epoch)
            if stream is None:
                continue
            try:
                pcm = audio.get(timeout=0.1)
            except queue.Empty:
                continue
            if pcm is None:
                recognizer.Reset()
                continue
            if recognizer.AcceptWaveform(pcm):
                result = json.loads(recognizer.Result())
                text = result.get('text', '')
                if text:
                    emit('text', epoch=epoch, text=text, confidence=confidence(result))
    finally:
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
