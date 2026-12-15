import tempfile
from pathlib import Path
import unittest
import build_calibration_handoff as bundle

class HandoffPrivacy(unittest.TestCase):
 def test_private_roots_history_and_unlisted_scripts_excluded(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp)
   for name in ['go.mod','go.sum','main.go','docs/secret-idea.md','.local/key','.git/config','.aws/credentials','scripts/unapproved.py','internal/core.go','web/public/index.html','testdata/vector.json','handoff/windows-calibration/PROMPT.md']:
    p=root/name;p.parent.mkdir(parents=True,exist_ok=True);p.write_text('synthetic')
   for name in bundle.SCRIPT_NAMES:
    p=root/'scripts'/name;p.parent.mkdir(exist_ok=True);p.write_text('synthetic')
   selected={str(x) for x,_ in bundle.selected_files(root)}
   self.assertIn('internal/core.go',selected)
   self.assertIn('handoff/windows-calibration/PROMPT.md',selected)
   for name in ['docs/secret-idea.md','.local/key','.git/config','.aws/credentials','scripts/unapproved.py']:self.assertNotIn(name,selected)
 def test_symlink_and_runtime_key_not_packaged(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);(root/'go.mod').write_text('synthetic');(root/'go.sum').write_text('synthetic');(root/'internal').mkdir();(root/'secret.pem').write_text('synthetic');(root/'internal/linked.go').symlink_to(root/'secret.pem');(root/'internal/runtime.key').write_text('synthetic')
   for name in bundle.SCRIPT_NAMES:
    p=root/'scripts'/name;p.parent.mkdir(exist_ok=True);p.write_text('synthetic')
   selected={str(x) for x,_ in bundle.selected_files(root)};self.assertNotIn('internal/linked.go',selected);self.assertNotIn('internal/runtime.key',selected)

if __name__=='__main__':unittest.main()
