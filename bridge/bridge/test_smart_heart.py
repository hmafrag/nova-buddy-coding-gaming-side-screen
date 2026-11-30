import importlib.util, unittest, io, contextlib, json, base64
from pathlib import Path
spec=importlib.util.spec_from_file_location('smartheart',Path(__file__).with_name('Prepare-Heart-Smart.py')); m=importlib.util.module_from_spec(spec); spec.loader.exec_module(m)
class HeartProtocol(unittest.TestCase):
 def test_multiple_and_recovery(self):
  calls=[]
  def synth(s):
   calls.append(s)
   if s=='bad': raise ValueError('bad clip')
   print('noise')
   return b'12345'
  out=io.StringIO()
  with contextlib.redirect_stdout(out),contextlib.redirect_stderr(io.StringIO()): m.serve(synth,['{"text":"first"}','{"text":"bad"}','{"text":"second"}'])
  data=[json.loads(x) for x in out.getvalue().splitlines()]
  self.assertEqual([x['type'] for x in data],['ready','clip','error','clip'])
  self.assertEqual(base64.b64decode(data[3]['data']),b'12345');self.assertEqual(calls,['first','bad','second'])
if __name__=='__main__':unittest.main()
