"""Exercise the actual recovery worker with mock PortAudio/Vosk modules."""
import importlib.util
import os
import queue
import subprocess
import sys
import tempfile
import threading
import time
import unittest
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location('recovery_listener', HERE/'Listen-Nova-Recovery.py')
listener = importlib.util.module_from_spec(spec)
spec.loader.exec_module(listener)

class Devices:
    def query_devices(self):
        return [{'name':'Other mic','max_input_channels':1,'hostapi':0}, {'name':'Buds','max_input_channels':1,'hostapi':0}]
    def query_hostapis(self, i): return {'name':'WDM-KS'}

class RecoveryListenerTest(unittest.TestCase):
    def test_device_remap_no_fallback(self):
        self.assertEqual(listener.resolve_device(Devices(),0,'Buds','WDM-KS'),1)
        with self.assertRaisesRegex(RuntimeError,'No fallback'):
            listener.resolve_device(Devices(),0,'Missing','WDM-KS')
        with self.assertRaisesRegex(RuntimeError,'No fallback'):
            listener.resolve_device(Devices(),0,'Buds','WASAPI')
    def test_heartbeat_and_stream_loss(self):
        with tempfile.TemporaryDirectory() as d:
            root=Path(d)
            (root/'sounddevice.py').write_text('''import time,threading
class RawInputStream:
    def __init__(self, callback, **kw): self.callback=callback; self.running=False; self.at=0
    @property
    def active(self): return self.running and time.monotonic()-self.at<3
    def start(self):
        self.running=True;self.at=time.monotonic()
        def pump():
            while self.active:
                self.callback(b'\\x00'*160,80,None,False);time.sleep(.03)
        threading.Thread(target=pump,daemon=True).start()
    def abort(self):self.running=False
    def close(self):self.running=False
def query_devices(device=None,kind=None):
    return {'default_samplerate':16000} if kind else [{'name':'Buds','max_input_channels':1,'hostapi':0}]
def query_hostapis(i):return {'name':'WDM-KS'}
def check_input_settings(**kw):pass
''')
            (root/'vosk.py').write_text('''def SetLogLevel(v):pass
class Model:
    def __init__(self,*args):pass
class KaldiRecognizer:
    def __init__(self,*args):pass
    def SetWords(self,*args):pass
    def Reset(self):pass
    def AcceptWaveform(self,*args):return False
    def PartialResult(self):return '{"partial":""}'
''')
            model=root/'model';model.mkdir()
            env=dict(os.environ);env['PYTHONPATH']=str(root)
            proc=subprocess.Popen([sys.executable,'-u',str(HERE/'Listen-Nova-Recovery.py'),'--model',str(model),'--grammar','["hello"]','--free-form','--device','0','--device-name','Buds','--device-api','WDM-KS'],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE,env=env,text=True)
            q=queue.Queue()
            def read():
                for line in proc.stdout:q.put(json.loads(line))
            threading.Thread(target=read,daemon=True).start()
            try:
                self.assertEqual(q.get(timeout=5)['type'],'ready')
                proc.stdin.write('1 true\n');proc.stdin.flush()
                self.assertEqual(q.get(timeout=5)['type'],'active')
                self.assertEqual(q.get(timeout=5)['type'],'heartbeat')
                e=q.get(timeout=7);self.assertEqual(e['type'],'error');self.assertIn('stream stopped',e['text'])
                self.assertEqual(proc.wait(timeout=5),1)
            finally:
                if proc.poll() is None:proc.kill();proc.wait()
                proc.stdin.close();proc.stdout.close();proc.stderr.close()
if __name__=='__main__':unittest.main()
