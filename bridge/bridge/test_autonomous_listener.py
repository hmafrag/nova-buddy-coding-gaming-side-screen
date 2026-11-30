"""Simulated local Vosk activity messages; no microphone or model downloads."""
import json, os, queue, subprocess, sys, tempfile, threading, unittest
from pathlib import Path

class AutonomousListenerTest(unittest.TestCase):
    def test_partial_activity_and_epoch(self):
        with tempfile.TemporaryDirectory() as td:
            p=Path(td)
            (p/'sounddevice.py').write_text('''def query_devices(device, kind): return {'default_samplerate':16000}
def check_input_settings(**kw): pass
class RawInputStream:
 def __init__(self, **kw): self.cb=kw['callback']
 def start(self):
  import threading,time
  self.running=True
  def feed():
   while self.running:
    self.cb(b'pcm',1,None,None);time.sleep(.06)
  threading.Thread(target=feed,daemon=True).start()
 def abort(self): self.running=False
 def close(self): pass
''')
            (p/'vosk.py').write_text('''def SetLogLevel(n): pass
class Model:
 def __init__(self,p): pass
class KaldiRecognizer:
 def __init__(self,*args): self.n=0
 def SetWords(self,x): pass
 def AcceptWaveform(self,x): self.n+=1;return self.n%10==0
 def PartialResult(self): return '{"partial":"hey nova"}'
 def Result(self): return '{"text":"hey nova","result":[{"conf":0.9}]}'
 def Reset(self): self.n=0
''')
            proc=subprocess.Popen([sys.executable,'-u',str(Path(__file__).with_name('Listen-Nova-Autonomous.py')),'--model',td,'--grammar','["hey nova"]','--free-form'],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,env={**os.environ,'PYTHONPATH':td})
            q=queue.Queue()
            def read():
                for line in proc.stdout: q.put(json.loads(line))
            threading.Thread(target=read,daemon=True).start()
            def get():return q.get(timeout=5)
            def send(line):proc.stdin.write(line+'\n');proc.stdin.flush()
            def until(kind):
                while True:
                    ev=get()
                    if ev['type']==kind:return ev
            try:
                self.assertEqual(get(),{'type':'ready'})
                send('1 true'); self.assertEqual(get(),{'type':'active','epoch':1})
                self.assertEqual(until('activity'),{'type':'activity','epoch':1})
                self.assertEqual(until('text')['text'],'hey nova')
                send('2 false');send('3 true');self.assertEqual(until('active'),{'type':'active','epoch':3})
                self.assertEqual(until('activity'),{'type':'activity','epoch':3})
                proc.stdin.close();self.assertEqual(proc.wait(timeout=5),0)
            finally:
                if proc.poll() is None:proc.kill();proc.wait()
                for stream in (proc.stdin,proc.stdout,proc.stderr):stream.close()
if __name__=='__main__':unittest.main()
