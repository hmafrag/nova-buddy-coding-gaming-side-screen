#!/usr/bin/env python3
"""NOVA v0.4.3.2 Heart: generate on Windows, install source only on WSL."""
import argparse, hashlib, re, runpy, shutil, tempfile
from pathlib import Path
from datetime import datetime

ORIGINAL_SHA='352ec71985152b032a8d9c86d0c2d9752f212c58371b20f3f06cf8e93b85d20f'
PHRASES={
 'en_test':'Hello. I am Nova. My voice engine is ready.',
 'en_codex_success':'Codex has finished the task.',
 'en_codex_waiting':'Codex is waiting for your input.',
 'en_codex_error':'Codex reported an error.',
 'en_codex_warning':'Codex reported a warning.',
 'en_claude_success':'Claude has finished the task.',
 'en_claude_waiting':'Claude is waiting for your input.',
 'en_claude_error':'Claude reported an error.',
 'en_claude_warning':'Claude reported a warning.',
 'en_temp_both':'Your CPU and GPU temperatures are high.',
 'en_temp_cpu':'Your CPU temperature is high.',
 'en_temp_gpu':'Your GPU temperature is high.',
 'en_fps':'Your frame rate is unusually low.',
 'en_gaming_start':'Gaming mode activated. Enjoy your game.',
 'en_gaming_end':'Gaming mode ended.',
 'en_wake':'Welcome back.',
 'en_annoyed':"Just stop touching me! That's annoying!",
}
STEPS=(7,8,9,10,11,12,13,14,16,17,19,21,23,25,28,31,34,37,41,45,50,55,60,66,73,80,88,97,107,118,130,143,157,173,190,209,230,253,279,307,337,371,408,449,494,544,598,658,724,796,876,963,1060,1166,1282,1411,1552,1707,1878,2066,2272,2499,2749,3024,3327,3660,4026,4428,4871,5358,5894,6484,7132,7845,8630,9493,10442,11487,12635,13899,15289,16818,18500,20350,22385,24623,27086,29794,32767)
ADJ=(-1,-1,-1,-1,2,4,6,8)
ARRAY=re.compile(r'static const uint8_t nv_(\w+)\[\] = \{\n(.*?)\n\};',re.S)
ENTRY=re.compile(r'\{"(\w+)", nv_(\w+), (\d+)u\}')
def sha(b): return hashlib.sha256(b).hexdigest()
def parse(s):
    arr=dict(ARRAY.findall(s)); entries=ENTRY.findall(s)
    if len(arr)!=33 or len(entries)!=33 or len({a for a,_,_ in entries})!=33: raise ValueError('Expected 33 unique clips')
    sizes={}
    for name,sym,n in entries:
        if name!=sym or name not in arr: raise ValueError('Clip ID mismatch')
        n=int(n); data=re.findall(r'0x[0-9a-fA-F]{2}',arr[name]);
        if not 1000<n<=128000 or len(data)!=(n+1)//2: raise ValueError('Bad clip length: '+name)
        sizes[name]=n
    if set(PHRASES)!={k for k in sizes if k.startswith('en_')}: raise ValueError('English IDs mismatch')
    return arr,sizes

def encode(pcm):
    pred=idx=0; buf=bytearray()
    for i,x in enumerate(pcm):
        delta=int(x)-pred; c=8 if delta<0 else 0; d=abs(delta); step=STEPS[idx]; v=step>>3
        for bit,amount in ((4,step),(2,step>>1),(1,step>>2)):
            if d>=amount: c|=bit; d-=amount; v+=amount
        pred=max(-32768,min(32767,pred-v if c&8 else pred+v)); idx=max(0,min(88,idx+ADJ[c&7]))
        if i%2: buf[-1]|=c<<4
        else: buf.append(c)
    return bytes(buf)

def replace_clips(old, clips):
    arr,sizes=parse(old)
    if set(clips)!=set(PHRASES): raise ValueError('Missing English phrases')
    def rep(m):
        name=m.group(1)
        if name not in clips: return m.group(0)
        n,b=clips[name]
        if len(b)!=(n+1)//2: raise ValueError('Encoding size mismatch')
        lines=[''.join(f'0x{x:02x},' for x in b[i:i+24]) for i in range(0,len(b),24)]
        return f'static const uint8_t nv_{name}[] = {{\n'+'\n'.join(lines)+'\n};'
    new=ARRAY.sub(rep,old)
    new=ENTRY.sub(lambda m: '{"%s", nv_%s, %du}'%(m[1],m[2],clips[m[1]][0]) if m[1] in clips else m[0],new)
    new=new.replace('/* Original synthetic NOVA phrases; eSpeak; IMA ADPCM 16k mono. */','/* NOVA v0.4.3.2: English Kokoro Heart, Danish original; IMA ADPCM 16k mono. */',1)
    validate(old,new)
    return new

def validate(old,new):
    a,sz=parse(old); b,nz=parse(new)
    if set(a)!=set(b): raise ValueError('Clip IDs changed')
    for k in a:
        if k.startswith('da_') and (a[k]!=b[k] or sz[k]!=nz[k]): raise ValueError('Danish clip changed: '+k)
        if k.startswith('en_') and a[k]==b[k]: raise ValueError('English clip unchanged: '+k)
    return sum((n+1)//2 for n in sz.values()),sum((n+1)//2 for n in nz.values())

def atomic_write(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent,delete=False) as t:
        tmp=Path(t.name); t.write(data)
    try: tmp.replace(path)
    finally: tmp.unlink(missing_ok=True)

def generate(root, original):
    raw=original.read_bytes()
    if sha(raw)!=ORIGINAL_SHA: raise ValueError('Original header SHA mismatch; nothing changed')
    for p in (root/'voice_lab.py',root/'NOVA-VoiceLab-Fix.py',root/'models/kokoro-v1.0.onnx',root/'models/voices-v1.0.bin'):
        if not p.is_file(): raise FileNotFoundError(p)
    import sys
    sys.path.insert(0,str(root))
    import numpy as np
    import onnxruntime as ort
    import voice_lab as lab
    from kokoro_onnx import Kokoro
    fix=runpy.run_path(str(root/'NOVA-VoiceLab-Fix.py'))
    fix['install_speed_fix'](ort.InferenceSession)
    k=Kokoro(str(root/'models/kokoro-v1.0.onnx'),str(root/'models/voices-v1.0.bin'))
    out=root/'HeartFirmware'; out.mkdir(exist_ok=True)
    clips={}
    for name,text in PHRASES.items():
        print('Heart:',name,flush=True)
        audio,rate=k.create(text,voice='af_heart',speed=0.95,lang='en-us')
        pcm=lab.prepare(audio,rate)
        if not 1000<len(pcm)<=128000 or np.max(np.abs(pcm.astype(np.int32)))<100: raise ValueError('Invalid audio length or level: '+name)
        lab.write_wav(out/(name+'.wav'),pcm)
        clips[name]=(len(pcm),encode(pcm))
    old=raw.decode('ascii'); new=replace_clips(old,clips); oldsize,newsize=validate(old,new)
    atomic_write(out/'nova_voice_clips.h',new.encode('ascii'))
    print(f'17 English clips generated; 16 Danish unchanged. Compressed bytes: {oldsize} -> {newsize}')
    print('Header SHA256:',sha(new.encode('ascii')))
    print('Ready:',out/'nova_voice_clips.h')

def install(repo, source):
    dest=repo/'nuttxspace/apps/examples/nuvihome/nova_voice_clips.h'
    raw=dest.read_bytes(); new=source.read_bytes()
    if sha(raw)!=ORIGINAL_SHA: raise ValueError('Current firmware header does not match v0.4.3.1; no changes made')
    if not (dest.parent/'nova_native_voice.inc').is_file(): raise ValueError('Native voice source missing')
    if not new.startswith(b'/* NOVA v0.4.3.2: English Kokoro Heart, Danish original;'): raise ValueError('Not a Heart header')
    print('Compressed bytes:',validate(raw.decode('ascii'),new.decode('ascii')))
    backup=repo/'backup'/('heart_before_'+datetime.now().strftime('%Y%m%d_%H%M%S_%f')); backup.mkdir(parents=True)
    shutil.copy2(dest,backup/dest.name)
    atomic_write(dest,new)
    print('Source installed. Backup:',backup/dest.name)
    print('No build, USB upload or permanent flash performed.')

def main():
    p=argparse.ArgumentParser(); sub=p.add_subparsers(dest='mode',required=True)
    g=sub.add_parser('generate'); g.add_argument('--original',type=Path,required=True)
    i=sub.add_parser('install'); i.add_argument('--header',type=Path,required=True)
    args=p.parse_args()
    if args.mode=='generate': generate(Path(__file__).resolve().parent,args.original)
    else: install(Path.cwd(),args.header)
if __name__=='__main__': main()
