import importlib.util, unittest
from pathlib import Path
spec=importlib.util.spec_from_file_location('listener',Path(__file__).with_name('Listen-Nova-Unified.py'))
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
class SD:
    def query_devices(self):
        return [{'name':'Other','max_input_channels':1,'hostapi':0},{'name':'Buds','max_input_channels':1,'hostapi':0},{'name':'Buds','max_input_channels':0,'hostapi':0},{'name':'Buds','max_input_channels':1,'hostapi':1}]
    def query_hostapis(self,i): return {'name':['WASAPI','WDM-KS'][i]}
class Tests(unittest.TestCase):
    def test_reindexed(self): self.assertEqual(m.resolve_device(SD(),42,'Buds','WDM-KS'),3)
    def test_no_fallback(self):
        with self.assertRaises(RuntimeError):m.resolve_device(SD(),0,'Unknown','WASAPI')
    def test_correct_api(self): self.assertEqual(m.resolve_device(SD(),0,'Buds','WASAPI'),1)
    def test_default_and_legacy(self):
        self.assertIsNone(m.resolve_device(SD(),None,None,None));self.assertEqual(m.resolve_device(SD(),42,None,None),42)
if __name__=='__main__':unittest.main()
