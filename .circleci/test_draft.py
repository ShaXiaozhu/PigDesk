import hashlib
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import draft

class Upload(unittest.TestCase):
    def setUp(self):
        env = patch.dict(os.environ, CIRCLE_BRANCH='main', CIRCLE_TAG='')
        env.start()
        self.addCleanup(env.stop)
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.root = Path(d.name)
        for name in draft.FILES:
            data = name.encode()
            (self.root / name).write_bytes(data)
            (self.root / (name+'.sha256')).write_text(hashlib.sha256(data).hexdigest()+'  '+name+'\r\n')
        self.repo = dict(private=True, full_name=draft.REPO)
        self.rows = []
        self.uploads = []

    def call(self, path, payload=None):
        if not path:
            return self.repo
        if path.startswith('/releases?'):
            return self.rows
        if path == '/releases':
            self.assertIs(payload['draft'], True)
            row = dict(payload,id=77,assets=[],html_url='test',
                       upload_url=draft.UPLOAD+'/releases/77/assets{?name,label}')
            self.rows.append(row)
            return row
        if path == '/releases/77':
            if payload:
                self.assertEqual(payload,dict(draft=False,prerelease=True,make_latest='false'))
                self.rows[0].update(payload)
            return self.rows[0]
        self.assertTrue(path.startswith('/releases/77/assets?name='))
        name = path.split('=')[1]
        self.uploads.append(name)
        item = dict(name=name,state='uploaded',size=len(payload),
                    digest='sha256:'+hashlib.sha256(payload).hexdigest())
        self.rows[0]['assets'].append(item)
        return item

    def deliver(self):
        draft.deliver(self.root,'a'*40,'0.1.18+1',self.call,lambda *_:'test-proof')

    def test_reuse(self):
        self.deliver()
        self.assertFalse(self.rows[0]['draft'])
        self.rows[0]['draft']=True
        self.deliver()
        self.rows[0]['draft']=True
        self.assertEqual(self.uploads,list(draft.FILES))
        self.rows[0]['assets'].pop()
        self.deliver()
        self.assertEqual(len(self.uploads),3)
        self.assertEqual(len(self.rows),1)

    def test_guardrails(self):
        self.deliver()
        row=self.rows[0]
        row["draft"]=True
        for obj,key,value in [(self.repo,'private',False),(row,'draft',False),
                              (row,'target_commitish','b'*40),(row,'upload_url','https://invalid'),
                              (row['assets'][0],'digest','bad'),(os.environ,'CIRCLE_BRANCH','other'),
                              (os.environ,'CIRCLE_TAG','other')]:
            with patch.dict(obj,{key:value}), self.assertRaises(RuntimeError):
                self.deliver()
        self.assertEqual(len(self.uploads),2)

    def test_corruption(self):
        (self.root / draft.FILES[1]).write_bytes(b'bad')
        with self.assertRaises(RuntimeError):
            self.deliver()
        self.assertFalse(self.rows)
