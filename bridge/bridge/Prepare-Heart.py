#!/usr/bin/env python3
"""Local synthesis only. Writes a bounded binary clip; never opens USB or plays PC audio."""
import argparse, sys, runpy, struct
from pathlib import Path

def main():
    p=argparse.ArgumentParser(); p.add_argument('--lab',required=True); p.add_argument('--text',required=True); p.add_argument('--output',required=True); a=p.parse_args()
    text=a.text.strip(); lab_path=Path(a.lab).resolve()
    if not text or len(text)>160: p.error('Enter 1–160 characters.')
    sys.path.insert(0,str(lab_path))
    for path in ('voice_lab.py','NOVA-VoiceLab-Fix.py','NOVA-Heart-Upgrade.py','models/kokoro-v1.0.onnx','models/voices-v1.0.bin'):
        if not (lab_path/path).is_file(): raise SystemExit('Missing '+str(lab_path/path))
    import onnxruntime as ort
    import voice_lab as lab
    from kokoro_onnx import Kokoro
    fix=runpy.run_path(str(lab_path/'NOVA-VoiceLab-Fix.py')); fix['install_speed_fix'](ort.InferenceSession)
    encoder=runpy.run_path(str(lab_path/'NOVA-Heart-Upgrade.py'))['encode']
    k=Kokoro(str(lab_path/'models/kokoro-v1.0.onnx'),str(lab_path/'models/voices-v1.0.bin'))
    samples,rate=k.create(text,voice='af_heart',speed=0.95,lang='en-us')
    pcm=lab.prepare(samples,rate)
    if not 1<=len(pcm)<=128000: raise SystemExit('Speech exceeds 8 seconds; use a shorter phrase.')
    data=encoder(pcm)
    if len(data)!=(len(pcm)+1)//2: raise SystemExit('Invalid encoded audio.')
    Path(a.output).write_bytes(struct.pack('<I',len(pcm))+data)
    print(f'Heart: {len(pcm)/16000:.2f} seconds, {len(data)} bytes',flush=True)
if __name__=='__main__': main()
