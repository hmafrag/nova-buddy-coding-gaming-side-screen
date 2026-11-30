"""NOVA local voice audition. No firmware or Bridge modifications."""
from pathlib import Path
import argparse, html, math, wave
import numpy as np
from scipy.signal import butter, sosfilt, resample_poly

ROOT=Path(__file__).resolve().parent
VOICES={'af_heart':('Heart','en-us'),'af_bella':('Bella','en-us'),'af_nova':('Nova','en-us'),'af_sky':('Sky','en-us'),'am_puck':('Puck','en-us'),'bf_emma':('Emma','en-gb')}
PHRASES={'test':'Hello. I am Nova. My voice engine is ready.', 'annoyed':"Just stop touching me! That's annoying!", 'codex_success':'Codex has finished the task.', 'temp_cpu':'Your CPU temperature is high.'}

def prepare(samples, rate):
    x=np.asarray(samples,dtype=np.float64)
    if x.ndim!=1 or not x.size or not np.isfinite(x).all() or rate<8000: raise ValueError('Invalid audio')
    g=math.gcd(int(rate),16000)
    x=resample_poly(x,16000//g,int(rate)//g)
    # Small speaker: remove low rumble and extreme high frequencies.
    x=sosfilt(butter(2,[150,6500],btype='bandpass',fs=16000,output='sos'),x)
    peak=np.max(np.abs(x))
    if peak<1e-6: raise ValueError('Silent speech')
    x=x*(0.78/peak)
    # Gentle 5 ms fades and 80 ms silence before/after.
    n=min(80,len(x)//2)
    if n: x[:n]*=np.linspace(0,1,n); x[-n:]*=np.linspace(1,0,n)
    return np.rint(np.clip(np.pad(x,(1280,1280)),-1,1)*32767).astype('<i2')

def write_wav(path,pcm):
    with wave.open(str(path),'wb') as w:
        w.setparams((1,2,16000,0,'NONE','not compressed')); w.writeframes(pcm.tobytes())

def make_page(out,voices):
    cards=[]
    for key,label in [('original','Original — eSpeak')]+[(v,VOICES[v][0]) for v in voices]:
        rows=[]
        for p,t in PHRASES.items():
            src=f'{key}/{p}.wav' if key!='original' else f'../original/{p}.wav'
            rows.append(f'<div class="phrase"><p>{html.escape(t)}</p><audio controls preload="none" src="{src}"></audio></div>')
        cards.append(f'<article><h2>{html.escape(label)}</h2><small>{key}</small>{"".join(rows)}</article>')
    page='''<!doctype html><html lang="da"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>NOVA Voice Lab</title><style>body{background:#101820;color:#dce7e2;font:16px system-ui;margin:0}main{max-width:1120px;margin:40px auto;padding:0 20px}h1{font-size:36px;margin-bottom:8px;letter-spacing:-1px}h2{margin:0;color:#a6e4c4}small,.muted{color:#9baea8}section{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:16px;margin-top:24px}article{background:#19262d;border:1px solid #334740;border-radius:16px;padding:20px}.phrase{margin-top:20px}.phrase p{font-size:14px;min-height:36px;margin-bottom:6px}audio{width:100%;height:38px}footer{margin:24px 0;color:#9baea8}</style><main><small>NOVA / v0.4.3.2 PREVIEW</small><h1>Voice Lab</h1><p class="muted">Sammenlign samme replikker. Alle nye stemmer er genereret lokalt i 16 kHz mono. Originalen er dekodet fra den eksisterende firmware. Afspil kun en stemme ad gangen.</p><section>'''+''.join(cards)+'''</section><footer>Ingen cloud, ingen mikrofon, ingen ændring af Garmin.</footer></main><script>document.querySelectorAll('audio').forEach(a=>a.addEventListener('play',()=>document.querySelectorAll('audio').forEach(b=>{if(a!==b)b.pause()})))</script></html>'''
    (out/'Voice-Lab.html').write_text(page,encoding='utf-8')

def main():
    parser=argparse.ArgumentParser(); parser.add_argument('--voice',choices=list(VOICES)+['all'],default='all');parser.add_argument('--speed',type=float,default=0.95); args=parser.parse_args()
    if not 0.7<=args.speed<=1.3: parser.error('speed must be 0.7–1.3')
    from kokoro_onnx import Kokoro
    k=Kokoro(str(ROOT/'models'/'kokoro-v1.0.onnx'),str(ROOT/'models'/'voices-v1.0.bin'))
    voices=list(VOICES) if args.voice=='all' else [args.voice]
    out=ROOT/'samples'; out.mkdir(exist_ok=True)
    for voice in voices:
        folder=out/voice; folder.mkdir(exist_ok=True)
        for name,text in PHRASES.items():
            print(f'{voice}: {name}',flush=True)
            samples,rate=k.create(text,voice=voice,speed=args.speed,lang=VOICES[voice][1])
            write_wav(folder/(name+'.wav'),prepare(samples,rate))
    make_page(out,voices)
    print('Ready:',out/'Voice-Lab.html')
if __name__=='__main__':main()
