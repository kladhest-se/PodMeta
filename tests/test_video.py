import json
import plistlib
import runpy
import unittest
from pathlib import Path
from types import SimpleNamespace as NS
from xml.etree import ElementTree

bundle = Path(__file__).resolve().parents[1] / 'PodMeta.bundle' / 'Contents'
video = 'AbCdEf12345'
playlist = 'PL1234567890123456'


class Results(list):
    Append = list.append


class Video(unittest.TestCase):
    def setUp(self):
        self.prefs = {p['id']:p['default'] for p in json.loads((bundle/'DefaultPrefs.json').read_text())}
        self.calls = []
        self.api = runpy.run_path(str(bundle/'Code/__init__.py'), init_globals=dict(
            Agent=NS(Artist=object,Album=object,TV_Shows=object), Locale=NS(Language=NS(English='en')),
            HTTP=NS(Request=self.request), XML=NS(ElementFromString=ElementTree.fromstring),
            Prefs=self.prefs, MetadataSearchResult=NS, Log=NS(Warn=lambda *args:None)))
        self.plugin=self.api['PodMetaVideo']()
        self.part=NS(file='/test/Example ['+playlist+']/Season 1/Example S01E01 ['+video+'].mp4')
        self.media=NS(show='Example',seasons={1:NS(episodes={1:NS(items=[NS(parts=[self.part])])})})
        self.ep=NS()
        self.metadata=NS(id=playlist,seasons={1:NS(episodes={1:self.ep})})

    def request(self,url,**kwargs):
        self.calls.append((url,kwargs))
        if 'googleapis.com' in url:
            key=video if '/videos?' in url else playlist
            return NS(content=json.dumps({'items':[dict(id=key,snippet=dict(title='API '+key))]}).encode())
        if 'oembed' in url:
            return NS(content=b'{"title":"Public"}')
        if 'acast.com' in url:
            return NS(content=b'<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Example</title><item><title>RSS</title><itunes:episode>1</itunes:episode></item></channel></rss>')
        return NS(content=b'<feed xmlns="http://www.w3.org/2005/Atom"><title>My playlist</title></feed>')

    def test_start(self):
        messages = []
        self.api['Log'].Debug = messages.append
        self.api['Start']()
        self.assertEqual(messages, ['PodMeta legacy agent initialized'])

    def test_keyless(self):
        self.assertEqual(plistlib.loads((bundle/'Info.plist').read_bytes())['PlexPluginClass'],'Agent')
        results=Results()
        self.plugin.search(results,self.media,'en')
        self.assertEqual(results[0].id,playlist)
        self.plugin.update(self.metadata,self.media,'en')
        self.assertEqual(self.metadata.title,'My playlist')
        self.assertEqual(self.ep.title,'Public')
        self.assertTrue(all('/test/' not in url for url,options in self.calls))

    def test_keyed(self):
        self.prefs['youtube_key']='sample'
        self.plugin.update(self.metadata,self.media,'en')
        self.assertEqual(self.ep.title,'API '+video)
        self.assertEqual(self.metadata.title,'API '+playlist)
        self.assertTrue(all('sample' not in url and options['headers']['X-Goog-Api-Key']=='sample' for url,options in self.calls))

    def test_feed(self):
        self.part.file='Example S01E01.mp4'
        self.prefs['feeds']='https://feeds.acast.com/test'
        results=Results()
        self.plugin.search(results,self.media,'en')
        self.metadata.id=results[0].id
        self.plugin.update(self.metadata,self.media,'en')
        self.assertEqual(self.ep.title,'RSS')
