import importlib.util, unittest
from pathlib import Path
spec = importlib.util.spec_from_file_location('listener', Path(__file__).with_name('Listen-Nova-Unified.py'))
m = importlib.util.module_from_spec(spec); spec.loader.exec_module(m)
class ListenerTests(unittest.TestCase):
    def test_gate(self):
        self.assertEqual(m.get_gate('12 true\n'), (12, True))
        self.assertEqual(m.get_gate('13 false'), (13, False))
        with self.assertRaises(ValueError): m.get_gate('3 bad')
    def test_confidence(self):
        self.assertAlmostEqual(m.confidence({'result':[{'conf':.7},{'conf':.9}]}), .8)
        self.assertEqual(m.confidence({}), 0)

# Integration test with simulated PortAudio and Vosk, never a real microphone.
class WorkerProtocolTests(unittest.TestCase):
    def test_worker_gates(self):
        import tempfile, os, subprocess, sys, json, queue, threading
        with tempfile.TemporaryDirectory() as td:
            p=Path(td)
            (p/'sounddevice.py').write_text('''def query_devices(device, kind): return {'default_samplerate':16000}\ndef check_input_settings(**kw): pass\nclass RawInputStream:\n def __init__(self, **kw): self.cb=kw['callback']\n def start(self):
  import threading,time
  self.running=True
  def feed():
   while self.running:
    self.cb(b'pcm',1,None,None);time.sleep(.03)
  threading.Thread(target=feed,daemon=True).start()\n def abort(self): self.running=False\n def close(self): pass\n''')
            (p/'vosk.py').write_text('''def SetLogLevel(n): pass\nclass Model:\n def __init__(self,p): pass\nclass KaldiRecognizer:\n def __init__(self,*args): pass\n def SetWords(self,x): pass\n def AcceptWaveform(self,x): return True\n def Result(self): return '{"text":"hey nova","result":[{"conf":0.9}]}'\n def Reset(self): pass\n''')
            proc=subprocess.Popen([sys.executable,'-u',str(Path(__file__).with_name('Listen-Nova-Unified.py')),'--model',td,'--grammar','["hey nova"]','--free-form'], stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,env={**os.environ,'PYTHONPATH':td})
            q=queue.Queue()
            def read():
                for line in proc.stdout: q.put(json.loads(line))
            threading.Thread(target=read,daemon=True).start()
            def get(): return q.get(timeout=5)
            def send(s): proc.stdin.write(s+'\n');proc.stdin.flush()
            try:
                self.assertEqual(get()['type'],'ready')
                send('1 true'); self.assertEqual(get(),{'type':'active','epoch':1}); self.assertEqual(get()['epoch'],1)
                send('2 false'); send('3 true')
                while True:
                    ev=get()
                    if ev['type']=='active': break
                self.assertEqual(ev,{'type':'active','epoch':3});self.assertEqual(get()['epoch'],3)
                proc.stdin.close(); self.assertEqual(proc.wait(timeout=5),0)
            finally:
                if proc.poll() is None: proc.kill();proc.wait()
                for stream in (proc.stdin,proc.stdout,proc.stderr): stream.close()
if __name__=='__main__': unittest.main()
