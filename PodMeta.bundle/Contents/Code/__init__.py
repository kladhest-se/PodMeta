# coding: utf-8
"""Independent legacy Plex audio and video podcast agent."""
from __future__ import unicode_literals
import hashlib
import json
import re
import time

NAME = 'PodMeta Agent'
LANGS = [Locale.Language.English, 'sv', 'de', 'fr', 'es', 'it', 'no', 'da', 'fi']
HOSTS = ('feeds.acast.com', 'feeds.megaphone.fm', 'feeds.simplecast.com',
         'feeds.buzzsprout.com', 'feeds.feedburner.com', 'feeds.libsyn.com',
         'rss.art19.com', 'feeds.omny.fm', 'anchor.fm', 'feeds.transistor.fm',
         'feeds.redcircle.com', 'feeds.captivate.fm', 'sverigesradio.se',
         'api.sr.se', 'images.acast.com', 'assets.pippa.io', 'image.simplecastcdn.com',
         'megaphone.imgix.net', 'is1-ssl.mzstatic.com')


def Start():
    Log.Debug('PodMeta legacy agent initialized')


def pref(key):
    return (Prefs[key] or '').strip()


# Plex's legacy sandbox permits direct field reads but omits reflection builtins.
def optional(read, default=None):
    try:
        return read()
    except (AttributeError, KeyError):
        return default


def available(read):
    try:
        read()
        return True
    except (AttributeError, KeyError):
        return False


def clean(value):
    if value and available(lambda: value.decode) and not available(lambda: value.isdecimal):
        try:
            value = value.decode('utf-8', 'replace')
        except UnicodeError:
            pass
    return re.sub(r'\s+', ' ', re.sub(r'<[^>]+>', ' ', value or '')).strip()


def norm(value):
    return re.sub(r'[\W_]+', ' ', clean(value).lower(), flags=re.UNICODE).strip()


def domain(url):
    m = re.match(r'^https://([a-z0-9.-]+)/[^\s\\]*$', url or '', re.I)
    return m.group(1).lower() if m else ''


def configured():
    return [v.strip() for v in re.split(r'[|\r\n]', pref('feeds')) if domain(v.strip())]


def trusted(url):
    host = domain(url)
    return host and (host in HOSTS or host.endswith('.mzstatic.com') or
                     host in [v.strip().lower() for v in pref('hosts').split(',')] or
                     host in [domain(v) for v in configured()])


def fetch(url, headers=None, limit=12582912):
    try:
        # Never pass directory credentials to a redirect target.
        data = HTTP.Request(url, headers=headers or {}, timeout=6, immediate=True,
                            follow_redirects=False, cacheTime=0 if headers else 3600).content
        if data and len(data) <= limit:
            return data
    except Exception:
        Log.Warn('PodMeta request failed for %s', domain(url))
    return None


def directory(path, index=False):
    headers = {}
    if index:
        key, secret = pref('index_key'), pref('index_secret')
        if not key or not secret:
            return {}
        stamp = str(int(time.time()))
        auth = hashlib.sha1((key + secret + stamp).encode('utf-8')).hexdigest()
        headers = {'User-Agent': 'PodMeta/1.0', 'X-Auth-Date': stamp,
                   'X-Auth-Key': key, 'Authorization': auth}
        url = 'https://api.podcastindex.org/api/1.0/' + path
    else:
        country = pref('country').upper()
        url = 'https://itunes.apple.com/' + path + '&country=' + (country if re.match('^[A-Z]{2}$', country) else 'SE')
    try:
        return json.loads(fetch(url, headers) or '{}')
    except ValueError:
        return {}


def text(node, tag):
    return clean(node.findtext(tag) or '')


def rss(url):
    if not trusted(url):
        return {}
    raw = fetch(url)
    if not raw or b'<!DOCTYPE' in raw.upper() or b'<!ENTITY' in raw.upper() or b'\x00' in raw:
        return {}
    try:
        ch = XML.ElementFromString(raw).find('channel')
        it = '{http://www.itunes.com/dtds/podcast-1.0.dtd}'
        cover = ch.find(it + 'image')
        episodes = []
        for item in ch.findall('item'):
            title = text(item, 'title')
            if title:
                episodes.append((title, text(item, 'description') or text(item, it + 'summary'),
                                 text(item, 'pubDate'), text(item, it + 'episode'), text(item, it + 'season')))
        return dict(title=text(ch, 'title'), summary=text(ch, 'description'),
                    publisher=text(ch, it + 'author'), episodes=episodes,
                    image=cover.get('href') if cover is not None else text(ch, 'image/url'),
                    genres=[g.get('text') for g in ch.findall(it + 'category') if g.get('text')])
    except Exception:
        Log.Warn('PodMeta could not parse RSS from %s', domain(url))
        return {}


def feed_id(url):
    return 'rss' + hashlib.sha256(url.encode('utf-8')).hexdigest()[:32]


def candidates(query, include_feeds=True):
    entries = []
    for url in (configured() if include_feeds else []):
        row = rss(url)
        if row.get('title'):
            entries.append((feed_id(url), row['title'], row.get('publisher')))
    term = String.Quote(query.encode('utf-8'), usePlus=True)
    for row in directory('search?entity=podcast&media=podcast&limit=12&term=' + term).get('results', []):
        if row.get('collectionId') and row.get('collectionName'):
            entries.append(('apple%s' % row['collectionId'], row['collectionName'], row.get('artistName')))
    for row in directory('search/byterm?max=12&q=' + term, True).get('feeds', []):
        if row.get('id') and row.get('title'):
            entries.append(('index%s' % row['id'], row['title'], row.get('author')))
    return entries


def lookup(key):
    for url in configured():
        if key == feed_id(url):
            return rss(url)
    if re.match('^apple[0-9]+$', key):
        results = directory('lookup?entity=podcast&id=' + key[5:]).get('results', [])
        if not results:
            return {}
        row = results[0]
        data = dict(title=row.get('collectionName'), image=row.get('artworkUrl600'),
                    publisher=row.get('artistName'), genres=row.get('genres'))
        url = row.get('feedUrl')
    elif re.match('^index[0-9]+$', key):
        row = directory('podcasts/byfeedid?id=' + key[5:], True).get('feed') or {}
        data = dict(title=row.get('title'), summary=row.get('description'),
                    image=row.get('image'), publisher=row.get('author'))
        url = row.get('url')
    else:
        return {}
    feed = rss(url)
    if feed.get('image') and feed.get('image') != data.get('image'):
        data['alternate_image'] = feed['image']
    for field, value in feed.items():
        if value and (field != 'image' or not data.get('image')):
            data[field] = value
    return data


def search(results, media, lang, manual, album):
    raw = clean(optional(lambda: media.title) or '')
    artist = optional(lambda: media.artist, '') or ''
    if not available(lambda: artist.strip):
        artist = optional(lambda: artist.title, '')
    artist = clean(artist)
    # Plex can send a single album as context for a shared artist.
    # Never use that album to name the whole artist automatically.
    if album or manual:
        raw = raw or clean(optional(lambda: media.album) or '')
    if not manual:
        if norm(artist) in ('unknown artist', 'various artists', 'unknown'):
            artist = ''
        if norm(raw) in ('unknown artist', 'unknown album', 'various artists', 'unknown'):
            return
        if not album and artist:
            raw = artist
    year = re.search(r'(?:^|[ (\-])((?:19|20)\d\d)\)?$', raw) if album else None
    query = clean(raw[:year.start()] if year else raw).strip(' -') or artist
    if not query:
        return
    suffix = '-' + year.group(1) if year else ''
    if not manual:
        for url in configured():
            row = rss(url)
            if norm(row.get('title')) == norm(query):
                results.Append(MetadataSearchResult(id=feed_id(url) + suffix, name=row['title'] + suffix, score=100, lang=lang))
                return
    found = candidates(query, manual)
    # Some original MP3s put the distributor in the album and the show in artist.
    if album and not manual and artist and norm(artist) != norm(query):
        if not [row for row in found if norm(row[1]) == norm(query)]:
            fallback = candidates(artist)
            if [row for row in fallback if norm(row[1]) == norm(artist)]:
                query = artist
                found = fallback
    exact_sources = set()
    for key, title, author in found:
        if norm(title) == norm(query) and author:
            exact_sources.add(norm(author))
    for key, title, author in found:
        exact = norm(title) == norm(query)
        if not exact and not manual:
            continue
        label = title + (' (%s)' % author if author else '') + suffix
        score = (100 if len(exact_sources) <= 1 else 75) if exact else 65
        results.Append(MetadataSearchResult(id=key + suffix, name=label, score=score, lang=lang))


def update(metadata, media, album):
    key, sep, year = metadata.id.partition('-')
    data = lookup(key)
    if not data.get('title'):
        return
    metadata.title = data['title'] + (' - ' + year if year else '')
    if data.get('summary'):
        metadata.summary = clean(data['summary'])
    if data.get('publisher') and album and available(lambda: metadata.studio):
        metadata.studio = data['publisher']
    if year and year.isdigit() and available(lambda: metadata.year):
        metadata.year = int(year)
    if available(lambda: metadata.genres):
        metadata.genres.clear()
        for value in data.get('genres') or ['Podcast']:
            metadata.genres.add(value)
    for cover in [data.get('image'), data.get('alternate_image')]:
        if not trusted(cover) or not available(lambda: metadata.posters):
            continue
        if cover in metadata.posters:
            break
        image = fetch(cover, limit=8388608)
        if image and image.startswith((b'\xff\xd8', b'\x89PNG', b'RIFF')):
            metadata.posters[cover] = Proxy.Media(image, sort_order=1)
            break
    if not album or not available(lambda: metadata.tracks):
        return
    # Feed order changes as episodes arrive. Match unique tagged titles only.
    by_title = {}
    for episode in data.get('episodes', []):
        if not year or not episode[2] or year in episode[2]:
            by_title.setdefault(norm(episode[0]), []).append(episode)
    tracks = optional(lambda: media.tracks, []) or []
    # Mapping iteration yields keys whose .title may be a string method.
    for track in optional(lambda: tracks.values(), tracks):
        track_title = optional(lambda: track.title)
        if not available(lambda: track_title.strip):
            continue
        title_key = norm(track_title)
        if not title_key:
            continue
        matches = by_title.get(title_key, [])
        if len(matches) != 1 or not optional(lambda: track.id, None):
            continue
        title, summary, date, number, season = matches[0]
        target = metadata.tracks[track.id]
        target.title = title
        if number and number.isdigit() and int(number) > 0 and available(lambda: target.index) and not optional(lambda: target.index, None):
            target.index = int(number)
        if summary and available(lambda: target.summary):
            target.summary = summary
        if date and available(lambda: target.originally_available_at):
            try:
                target.originally_available_at = Datetime.ParseDate(date).date()
            except Exception:
                pass


class PodMetaArtist(Agent.Artist):
    name = NAME
    languages = LANGS
    primary_provider = True
    accepts_from = ['com.plexapp.agents.localmedia']

    def search(self, results, media, lang, manual=False, **kwargs):
        search(results, media, lang, manual, False)

    def update(self, metadata, media, lang, force=False, **kwargs):
        update(metadata, media, False)


class PodMetaAlbum(Agent.Album):
    name = NAME
    languages = LANGS
    primary_provider = True
    accepts_from = ['com.plexapp.agents.localmedia']

    def search(self, results, media, lang, manual=False, **kwargs):
        search(results, media, lang, manual, True)

    def update(self, metadata, media, lang, force=False, **kwargs):
        update(metadata, media, True)


# Legacy TV scanner integration. Only public IDs ever leave the server.
VIDEO_ID = re.compile(r'^[A-Za-z0-9_-]{11}$')
CHANNEL_ID = re.compile(r'^UC[A-Za-z0-9_-]{22}$')
PLAYLIST_ID = re.compile(r'^(?:PL|UU|OLAK5uy_|FL|RD)[A-Za-z0-9_-]{10,100}$')
BRACKET = re.compile(r'\[([a-zA-Z0-9_-]+)\]')


def tv_name(media):
    return clean(optional(lambda: media.show, None) or optional(lambda: media.title, None) or '')


def tv_files(media):
    entries = []
    seasons = optional(lambda: media.seasons, {}) or {}
    for season in seasons:
        episodes = seasons[season].episodes
        for number in episodes:
            episode = episodes[number]
            for item in optional(lambda: episode.items, []) or []:
                for part in optional(lambda: item.parts, []) or []:
                    path = optional(lambda: part.file, '') or ''
                    if path:
                        entries.append((season, number, path.replace('\\', '/')))
    return entries


def tv_identity(media):
    title = tv_name(media)
    source = ''
    videos = {}
    for value in BRACKET.findall(title):
        if CHANNEL_ID.match(value) or PLAYLIST_ID.match(value):
            source = value
    for season, number, path in tv_files(media):
        for value in BRACKET.findall(path):
            if PLAYLIST_ID.match(value) or (not source and CHANNEL_ID.match(value)):
                source = value
        for value in BRACKET.findall(path.split('/')[-1]):
            if VIDEO_ID.match(value):
                videos[(season, number)] = value
    if source:
        title = title.replace('[' + source + ']', '').strip()
    return title, source, videos


def yt_json(url, headers=None):
    try:
        return json.loads(fetch(url, headers) or '{}')
    except ValueError:
        return {}


def yt_items(endpoint, ids):
    key = pref('youtube_key')
    if not key:
        return {}
    # Values are validated by the scanner before this call.
    result = yt_json('https://www.googleapis.com/youtube/v3/' + endpoint +
                     '?part=snippet&maxResults=50&id=' + ','.join(ids),
                     {'X-Goog-Api-Key':key})
    snippets = {}
    for row in result.get('items', []):
        if row.get('id') in ids and row.get('snippet'):
            snippets[row['id']] = row['snippet']
    return snippets


def yt_feed(source):
    if CHANNEL_ID.match(source):
        param = 'channel_id='
    elif PLAYLIST_ID.match(source):
        param = 'playlist_id='
    else:
        return {}, {}
    raw = fetch('https://www.youtube.com/feeds/videos.xml?' + param + source)
    if not raw or b'<!DOCTYPE' in raw.upper() or b'<!ENTITY' in raw.upper() or b'\x00' in raw:
        return {}, {}
    atom = '{http://www.w3.org/2005/Atom}'
    yt = '{http://www.youtube.com/xml/schemas/2015}'
    mrss = '{http://search.yahoo.com/mrss/}'
    try:
        root = XML.ElementFromString(raw)
        show = dict(title=root.findtext(atom + 'title'),
                    channelTitle=root.findtext(atom + 'author/' + atom + 'name'))
        rows = {}
        for entry in root.findall(atom + 'entry'):
            vid = entry.findtext(yt + 'videoId')
            if VIDEO_ID.match(vid or ''):
                rows[vid] = dict(title=entry.findtext(atom + 'title'),
                                 publishedAt=entry.findtext(atom + 'published'),
                                 description=entry.findtext(mrss + 'group/' + mrss + 'description'))
        return show, rows
    except Exception:
        return {}, {}


def yt_image(snippet, dest):
    for size in ['maxres', 'high', 'medium', 'default']:
        url = (snippet.get('thumbnails') or {}).get(size, {}).get('url') or ''
        if not domain(url).endswith(('.ytimg.com', '.ggpht.com', '.googleusercontent.com')):
            continue
        if url in dest:
            return
        data = fetch(url, limit=8388608)
        if data and data.startswith((b'\xff\xd8', b'\x89PNG', b'RIFF')):
            dest[url] = Proxy.Media(data, sort_order=1)
            return


def tv_episode(target, row, vid):
    if row.get('title'):
        target.title = row['title']
    if row.get('description'):
        target.summary = row['description']
    if row.get('publishedAt'):
        try:
            target.originally_available_at = Datetime.ParseDate(row['publishedAt']).date()
        except Exception:
            pass
    if available(lambda: target.thumbs):
        if not row.get('thumbnails') and vid:
            row['thumbnails'] = {'high':{'url':'https://i.ytimg.com/vi/' + vid + '/hqdefault.jpg'}}
        yt_image(row, target.thumbs)


def tv_update(metadata, media):
    title, source, videos = tv_identity(media)
    if CHANNEL_ID.match(metadata.id) or PLAYLIST_ID.match(metadata.id):
        source = metadata.id
    show, rows = {}, {}
    ids = sorted(set(videos.values()))
    if pref('youtube_key'):
        for i in range(0, len(ids), 50):
            rows.update(yt_items('videos', ids[i:i+50]))
        if not source and rows:
            channel = next(iter(rows.values())).get('channelId') or ''
            if CHANNEL_ID.match(channel):
                source = channel
        if source:
            kind = 'channels' if CHANNEL_ID.match(source) else 'playlists'
            show = yt_items(kind, [source]).get(source, {})
    if source and (not show or len(rows) < len(ids)):
        feed, recent = yt_feed(source)
        show = show or feed
        for vid in recent:
            if vid not in rows:
                rows[vid] = recent[vid]
    metadata.title = show.get('title') or title or metadata.title
    if show.get('description'):
        metadata.summary = show['description']
    if show.get('channelTitle'):
        metadata.studio = show['channelTitle']
    if available(lambda: metadata.posters):
        yt_image(show, metadata.posters)
    for position, vid in videos.items():
        row = rows.get(vid)
        if not row:
            row = yt_json('https://www.youtube.com/oembed?format=json&url=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3D' + vid)
            if not row.get('title'):
                continue
        season, number = position
        tv_episode(metadata.seasons[season].episodes[number], row, vid)


class PodMetaVideo(Agent.TV_Shows):
    name = NAME
    languages = LANGS
    primary_provider = True
    accepts_from = ['com.plexapp.agents.localmedia']

    def search(self, results, media, lang, manual=False, **kwargs):
        title, source, videos = tv_identity(media)
        if not source and not videos:
            for url in configured():
                row = rss(url)
                if title and norm(row.get('title')) == norm(title):
                    results.Append(MetadataSearchResult(id=feed_id(url), name=title, score=100, lang=lang))
                    break
            return
        if not source:
            if not title:
                return
            source = 'local' + hashlib.sha256(norm(title).encode('utf-8')).hexdigest()[:32]
        results.Append(MetadataSearchResult(id=source, name=title or source, score=100, lang=lang))

    def update(self, metadata, media, lang, force=False, **kwargs):
        if not re.match('^rss[0-9a-f]{32}$', metadata.id):
            tv_update(metadata, media)
            return
        data = lookup(metadata.id)
        if not data.get('title'):
            return
        metadata.title = data['title']
        metadata.summary = data.get('summary') or ''
        metadata.studio = data.get('publisher') or ''
        by_position = {}
        for title, summary, date, number, season in data.get('episodes', []):
            if number.isdigit() and (season or '1').isdigit():
                key = (int(season or '1'), int(number))
                by_position.setdefault(key, []).append(dict(title=title, description=summary, publishedAt=date))
        for season, number, path in tv_files(media):
            if str(season).isdigit() and str(number).isdigit():
                rows = by_position.get((int(season), int(number)), [])
                if len(rows) == 1:
                    tv_episode(metadata.seasons[season].episodes[number], rows[0], None)
