#!/usr/bin/env python3
"""Resident, local-only Heart synthesizer. JSON-lines stdin/stdout; no USB or PC playback."""
import argparse, base64, contextlib, json, runpy, struct, sys
from pathlib import Path

def emit(**fields):
    print(json.dumps(fields, ensure_ascii=True), flush=True)

def load_engine(lab_path):
    sys.path.insert(0,str(lab_path))
    for path in ('voice_lab.py','NOVA-VoiceLab-Fix.py','NOVA-Heart-Upgrade.py','models/kokoro-v1.0.onnx','models/voices-v1.0.bin'):
        if not (lab_path/path).is_file(): raise RuntimeError('Missing '+str(lab_path/path))
    import onnxruntime as ort
    import voice_lab as lab
    from kokoro_onnx import Kokoro
    fix=runpy.run_path(str(lab_path/'NOVA-VoiceLab-Fix.py'))
    fix['install_speed_fix'](ort.InferenceSession)
    encoder=runpy.run_path(str(lab_path/'NOVA-Heart-Upgrade.py'))['encode']
    k=Kokoro(str(lab_path/'models/kokoro-v1.0.onnx'),str(lab_path/'models/voices-v1.0.bin'))
    # v0.9.6: Danish through a local Piper voice (CC0, rhasspy da_DK-talesyntese-medium).
    # Kokoro/Heart has no Danish model. Loaded on first Danish request only.
    danish={}
    def piper_da(text):
        if 'voice' not in danish:
            model=lab_path/'models/piper/da_DK-talesyntese-medium.onnx'
            if not model.is_file(): raise RuntimeError('Danish voice not installed: '+str(model))
            from piper import PiperVoice
            danish['voice']=PiperVoice.load(str(model))
        import numpy as np
        chunks=list(danish['voice'].synthesize(text))
        if not chunks: raise ValueError('Danish synthesis produced no audio.')
        return np.concatenate([c.audio_float_array for c in chunks]),chunks[0].sample_rate
    # Preferred Danish voice: CoRal Danish Chatterbox (natural human speech), run by
    # nova_danish_worker.py in its own venv (.venv-da). Piper stays as the fallback.
    import subprocess, threading, queue
    human={}; human_lock=threading.Lock()
    def big(p,n): return p.is_file() and p.stat().st_size>=n
    def human_model(engine):
        """Turbo (350M, fast) once its download is complete, else the 500M model."""
        turbo=lab_path/'models'/'coral-da-turbo'; large=lab_path/'models'/'coral-da'
        turbo_ok=big(turbo/'t3_turbo_v1.safetensors',1_900_000_000) and big(turbo/'s3gen_meanflow.safetensors',1_000_000_000) and big(turbo/'s3gen.safetensors',1_000_000_000) and (turbo/'ve.safetensors').is_file()
        large_ok=big(large/'s3gen.pt',1_000_000_000)
        if engine=='human-large': return large if large_ok else None
        if engine=='human-turbo': return turbo if turbo_ok else None
        return turbo if turbo_ok else (large if large_ok else None)
    def human_stop():
        p=human.pop('p',None); human.pop('model',None)
        if p:
            try: p.kill()
            except Exception: pass
    def human_reply(t):
        try: l=human['q'].get(timeout=t)
        except queue.Empty: return None
        return json.loads(l) if l else None
    def human_start(model):
        py=lab_path/'.venv-da'/'Scripts'/'python.exe'
        worker=Path(__file__).with_name('nova_danish_worker.py')
        if not (py.is_file() and worker.is_file()): raise RuntimeError('Danish Chatterbox not installed')
        voice=lab_path/'models'/'coral-da-voice.wav'
        args=[str(py),'-u',str(worker),'--model',str(model),'--idle','900']
        if voice.is_file(): args+=['--voice',str(voice)]
        err=open(lab_path/'.cache'/'danish-worker.log','a',encoding='utf-8') if (lab_path/'.cache').is_dir() else subprocess.DEVNULL
        p=subprocess.Popen(args,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=err,text=True,encoding='utf-8',creationflags=0x08000000)
        q=queue.Queue()
        def pump():
            for l in p.stdout: q.put(l)
            q.put(None)
        threading.Thread(target=pump,daemon=True).start()
        human.update(p=p,q=q,model=model)
        r=human_reply(240)
        if not r or r.get('type')!='ready': human_stop(); raise RuntimeError('Danish voice did not start: '+str(r and r.get('error')))
    def human_ensure(engine):
        model=human_model(engine)
        if model is None: return False
        if 'p' not in human or human['p'].poll() is not None or human.get('model')!=model:
            human_stop(); human_start(model)
        return True
    def human_da(text,engine='human'):
        import numpy as np
        with human_lock:
            for attempt in (1,2):  # the worker exits when idle; restart once on demand
                if not human_ensure(engine): return None
                try:
                    human['p'].stdin.write(json.dumps({'text':text})+'\n'); human['p'].stdin.flush()
                except OSError:
                    human_stop(); continue
                r=human_reply(90)
                if r is None: human_stop(); continue
                if r.get('type')!='audio': raise RuntimeError('Danish voice: '+str(r.get('error')))
                pcm=np.frombuffer(base64.b64decode(r['pcm16']),dtype='<i2').astype(np.float32)/32768.0
                return pcm,int(r['rate'])
        raise RuntimeError('Danish voice worker unavailable')
    def human_release():
        with human_lock: human_stop()
    # Plapre (syv.ai, CC BY 4.0): natural Danish on CPU via onnxruntime, voice cloned
    # from Heart. Engine names: "plapre" (pico) or "plapre-v3" (v3-nano); optional
    # VoiceLab/danish-voice.txt = heart (default) | tor | ida | liv | ask | kaj.
    import threading
    pl={}; pl_lock=threading.Lock()
    def plapre_model(engine):
        variant='v3-nano' if engine=='plapre-v3' else 'pico'
        with pl_lock:
            if pl.get('variant')!=variant:
                sys.path.insert(0,str(Path(__file__).parent))
                from nova_plapre import Plapre
                pl.clear(); pl['m']=Plapre(lab_path/'models'/'plapre',variant,threads=8); pl['variant']=variant
            return pl['m'],variant
    def plapre_da(text,engine):
        m,variant=plapre_model(engine)
        vf=lab_path/'danish-voice.txt'
        voice=vf.read_text(encoding='utf-8').strip().lower() if vf.is_file() else 'heart'
        if voice=='heart':
            import numpy as np
            sp=lab_path/'models'/'plapre'/variant/'heart-speaker.json'
            if not sp.is_file():
                import wave
                w=wave.open(str(lab_path/'models'/'coral-da-voice.wav'))
                ref=np.frombuffer(w.readframes(w.getnframes()),'<i2').astype(np.float32)/32768
                raw,hid=m.clone(ref,w.getframerate())
                sp.write_text(json.dumps({'raw':raw.tolist(),'hidden':hid.tolist()}))
            d=json.loads(sp.read_text()); raw,hid=np.asarray(d['raw'],np.float32),np.asarray(d['hidden'],np.float32)
        else:
            raw,hid=m.speaker(voice)
        # VoiceLab/danish-speed.txt: delivery speed, default 0.9 (10 % slower), 0.7-1.2.
        spf=lab_path/'danish-speed.txt'
        try: speed=min(1.2,max(0.7,float(spf.read_text(encoding='utf-8').strip()))) if spf.is_file() else 0.9
        except ValueError: speed=0.9
        return m.synthesize(text,raw,hid,speed=speed)
    # Preload the selected Plapre model in the background so the first Danish
    # sentence does not wait for model loading; English is never delayed.
    sel0=lab_path/'danish-engine.txt'
    eng0=sel0.read_text(encoding='utf-8').strip().lower() if sel0.is_file() else 'heart'
    def warm():
        try:
            if eng0.startswith('plapre'): plapre_model(eng0)
            elif eng0.startswith('human'):
                with human_lock: human_ensure(eng0)
        except Exception as exc: print('Danish voice preload failed:',exc,file=sys.stderr)
    if eng0.startswith('plapre') or eng0.startswith('human'):
        threading.Thread(target=warm,daemon=True).start()
    def synthesize(text,lang='en',fast=False):
        if not isinstance(text,str) or not text.strip() or len(text)>160: raise ValueError('Enter 1-160 characters.')
        if lang=='da':
            # Danish engine: VoiceLab/danish-engine.txt = human (Chatterbox, GPU),
            # plapre-v3 / plapre (CPU), piper or heart. Read per request: switchable live.
            sel=lab_path/'danish-engine.txt'
            engine=sel.read_text(encoding='utf-8').strip().lower() if sel.is_file() else 'heart'
            got=None
            if engine.startswith('human') and fast:
                # A game is running: keep the GPU free, speak with Plapre on the CPU.
                human_release(); engine='plapre-v3'
            if engine.startswith('plapre'):
                try: got=plapre_da(text.strip(),engine)
                except Exception as exc: print('Plapre failed, using Heart:',exc,file=sys.stderr)
            elif engine.startswith('human'):
                try: got=human_da(text.strip(),engine)
                except Exception as exc: print('Danish human voice failed, using Plapre:',exc,file=sys.stderr)
                if not got:
                    try: got=plapre_da(text.strip(),'plapre-v3')
                    except Exception as exc: print('Plapre failed, using Heart:',exc,file=sys.stderr)
            elif engine=='piper':
                got=piper_da(text.strip())
            samples,rate=got if got else k.create(text.strip(),voice='af_heart',speed=0.95,lang='da')
        else:
            samples,rate=k.create(text.strip(),voice='af_heart',speed=0.95,lang='en-us')
        pcm=lab.prepare(samples,rate)
        if not 1<=len(pcm)<=128000: raise ValueError('Speech exceeds 8 seconds; use a shorter phrase.')
        data=encoder(pcm)
        if len(data)!=(len(pcm)+1)//2: raise ValueError('Invalid encoded audio.')
        return struct.pack('<I',len(pcm))+data
    return synthesize

def serve(synthesize, lines):
    emit(type='ready')
    for line in lines:
        if not line.strip(): continue
        try:
            request=json.loads(line.lstrip('﻿'))
            lang=request.get('lang','en')
            if lang not in ('en','da'): raise ValueError('Unsupported language')
            with contextlib.redirect_stdout(sys.stderr): clip=synthesize(request['text'],lang,bool(request.get('fast')))
            emit(type='clip',data=base64.b64encode(clip).decode('ascii'))
        except Exception as exc:
            emit(type='error',error=str(exc))

def main():
    p=argparse.ArgumentParser(); p.add_argument('--lab',required=True); a=p.parse_args()
    try:
        with contextlib.redirect_stdout(sys.stderr): synthesize=load_engine(Path(a.lab).resolve())
    except Exception as exc:
        emit(type='error',error=str(exc)); return 1
    serve(synthesize,sys.stdin); return 0
if __name__=='__main__': sys.exit(main())
