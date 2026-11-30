"""Run the existing NOVA Voice Lab with model-aware speed dtype handling.
No network requests or changes to installed packages or firmware.
"""
from pathlib import Path
import runpy
import sys

import numpy as np
import onnxruntime as ort


def install_speed_fix(session_cls):
    original_run = session_cls.run
    announced = set()
    types = {
        'tensor(float)': np.float32,
        'tensor(double)': np.float64,
        'tensor(float16)': np.float16,
        'tensor(int32)': np.int32,
        'tensor(int64)': np.int64,
    }

    def run(self, output_names, input_feed, *args, **kwargs):
        if 'speed' in input_feed:
            info = next((i for i in self.get_inputs() if i.name == 'speed'), None)
            if info is not None and info.type in types:
                before = np.asarray(input_feed['speed'])
                dtype = np.dtype(types[info.type])
                if before.dtype != dtype:
                    input_feed = dict(input_feed)
                    input_feed['speed'] = before.astype(dtype)
                    # Old Kokoro versions may already have truncated 0.95 to 0.
                    # For a float graph, restore the requested speed, not 0.0.
                    if before.dtype.kind in 'iu' and dtype.kind == 'f':
                        input_feed['speed'] = np.full(before.shape, requested_speed(), dtype=dtype)
                    key = (str(before.dtype), str(dtype))
                    if key not in announced:
                        print(f'ONNX speed fix: {key[0]} -> {key[1]}; speed={input_feed["speed"].tolist()}', flush=True)
                        announced.add(key)
        return original_run(self, output_names, input_feed, *args, **kwargs)

    session_cls.run = run


def requested_speed():
    # Match the existing Voice Lab's argparse default and supported argument forms.
    import argparse
    p = argparse.ArgumentParser(add_help=False, allow_abbrev=False)
    p.add_argument('--speed', type=float, default=0.95)
    args, _ = p.parse_known_args(sys.argv[1:])
    return args.speed


def main():
    root = Path(__file__).resolve().parent
    script = root / 'voice_lab.py'
    for path in (script, root / 'models' / 'kokoro-v1.0.onnx', root / 'models' / 'voices-v1.0.bin'):
        if not path.is_file():
            raise SystemExit(f'Missing file: {path}. Put this fix in the existing VoiceLab folder.')
    install_speed_fix(ort.InferenceSession)
    print('NOVA Voice Lab: model-aware ONNX compatibility fix enabled.', flush=True)
    sys.argv[0] = str(script)
    runpy.run_path(str(script), run_name='__main__')


if __name__ == '__main__':
    main()
