import json
import plistlib
import runpy
import unittest
from pathlib import Path
from types import SimpleNamespace as NS
from urllib.parse import quote_plus
from xml.etree import ElementTree

bundle = Path(__file__).resolve().parents[1] / 'PodMeta.bundle' / 'Contents'
feed = 'https://feeds.acast.com/public/shows/example'
sample = b'''<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
<title>Example</title><description>Summary</description><itunes:author>Publisher</itunes:author>
<itunes:category text="News"/><item><title>News today</title><description>Episode</description>
<pubDate>Tue, 01 Jan 2025 12:00:00 GMT</pubDate></item></channel></rss>'''


class Results(list):
    Append = list.append


class PluginTests(unittest.TestCase):
    def setUp(self):
        self.prefs = {p['id']:p['default'] for p in json.loads((bundle/'DefaultPrefs.json').read_text())}
        self.calls = []
        self.api = runpy.run_path(str(bundle/'Code/__init__.py'), init_globals=dict(
            Agent=NS(Artist=object,Album=object,TV_Shows=object), Locale=NS(Language=NS(English='en')),
            HTTP=NS(Request=self.request), XML=NS(ElementFromString=ElementTree.fromstring),
            Prefs=self.prefs, MetadataSearchResult=NS, Log=NS(Warn=lambda *args:None),
            String=NS(Quote=lambda s,usePlus:quote_plus(s))))

    def request(self,url,**kwargs):
        self.calls.append((url,kwargs))
        if url == feed:
            return NS(content=sample)
        if 'podcastindex.org/' in url:
            return NS(content=b'{"feeds":[{"id":44,"title":"Example"}]}')
        return NS(content=json.dumps({'results':[dict(collectionId=23,collectionName='Example',feedUrl=feed)]}).encode())

    def test_album(self):
        self.assertEqual(plistlib.loads((bundle/'Info.plist').read_bytes())['PlexPluginClass'],'Agent')
        album = self.api['PodMetaAlbum']()
        media = NS(title='Example - 2025',tracks=[NS(id=1,title='News Today')])
        results = Results()
        album.search(results, media, 'sv')
        self.assertEqual(results[0].id,'apple23-2025')
        record = NS(id=results[0].id,tracks={1:NS(summary='')},genres=set(),studio='',year=0)
        album.update(record,media,'sv')
        self.assertEqual((record.studio,record.summary,record.year),('Publisher','Summary',2025))
        self.assertEqual(record.tracks[1].summary,'Episode')
        self.assertIn('News',record.genres)

    def test_mixed_tracks(self):
        for tracks in (['key', NS(title=42), NS(id=1,title='News Today')],
                       {'key': NS(id=1,title='News Today')}):
            record = NS(id='apple23-2025', tracks={1:NS(summary='')})
            self.api['PodMetaAlbum']().update(record, NS(tracks=tracks), 'en')
            self.assertEqual(record.tracks[1].summary, 'Episode')

    def test_shared_artist_does_not_inherit_album(self):
        media = NS(title=None, artist='[Unknown Artist]', album='Example')
        results = Results()
        self.api['PodMetaArtist']().search(results, media, 'en')
        self.assertEqual(self.calls, [])
        self.api['PodMetaAlbum']().search(results, media, 'en')
        self.assertEqual(results[0].id, 'apple23')
        media.artist = 'Publisher'
        results = Results()
        self.api['PodMetaArtist']().search(results, media, 'en')
        self.assertEqual(results, [])

    def test_artist(self):
        self.prefs['feeds']=feed
        results=Results()
        self.api['PodMetaArtist']().search(results,NS(title='Example'),'en')
        self.assertTrue(results[0].id.startswith('rss'))
        self.assertEqual(len(self.calls),1)
        self.assertFalse(self.api['trusted']('https://feeds.acast.com@127.0.0.1/test'))

    def test_index(self):
        self.prefs.update(index_key='key',index_secret='test')
        results=list(self.api['candidates']('Example'))
        self.assertEqual(results[-1][0],'index44')
        self.assertFalse(self.calls[-1][1]['follow_redirects'])
        self.assertNotIn('Authorization', self.calls[0][1]['headers'])

    def test_publisher_album(self):
        title = 'Fråga Anders och Måns'
        cover = 'https://assets.pippa.io/show.jpg'
        def request(url, **kwargs):
            if url == cover:
                return NS(content=b'\xff\xd8image')
            if url == feed:
                return NS(content=sample.replace(b'Example',title.encode()).replace(b'<itunes:category',('<itunes:image href="'+cover+'"/><itunes:category').encode()).replace(b'<item>',b'<item><itunes:episode>239</itunes:episode>'))
            hits = [] if 'Somrig' in url else [dict(collectionId=23,collectionName=title,feedUrl=feed,artworkUrl600='https://is1-ssl.mzstatic.com/bad')]
            return NS(content=json.dumps({'results':hits}).encode())
        self.api['HTTP'].Request=request
        self.api['update'].__globals__['Proxy']=NS(Media=lambda data,sort_order:data)
        media=NS(title='Somrig Ostsås AB | Acast',artist=title,tracks=[NS(id=1,title='News Today')])
        results=Results()
        agent=self.api['PodMetaAlbum']()
        agent.search(results,media,'sv')
        record=NS(id=results[0].id,posters={},tracks={1:NS(index=0)})
        agent.update(record,media,'sv')
        self.assertEqual((record.title,record.tracks[1].index),(title,239))
        self.assertIn(cover,record.posters)

    def test_plex_album_without_title(self):
        title = 'Fråga Anders och Måns'
        def request(url, **kwargs):
            self.assertIn('Fr%C3%A5ga+Anders+och+M%C3%A5ns', url)
            return NS(content=json.dumps({'results':[dict(collectionId=1560886589, collectionName=title)]}).encode())
        self.api['HTTP'].Request = request
        # Legacy Plex quotes Unicode code points directly (å becomes %E5).
        self.api['String'].Quote = lambda s,usePlus: quote_plus(
            s.encode('latin-1') if isinstance(s, str) else s)
        for album in [title, title.encode('utf-8')]:
            results = Results()
            media = NS(title=None, album=album, artist='Somrig Ostsås AB | Acast'.encode('utf-8'))
            self.api['PodMetaAlbum']().search(results, media, 'sv')
            self.assertEqual(results[0].id, 'apple1560886589')
