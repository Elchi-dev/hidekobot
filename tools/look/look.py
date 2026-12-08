#!/usr/bin/env python3
"""Look at the site the way a person does: every page, both themes, desktop and phone.

Run the server in dev mode first (see README), then:
    python3 tools/look/look.py                  # all shots into /tmp/look, plus contact sheets
    python3 tools/look/look.py --only panel     # only shots whose name contains "panel"
    python3 tools/look/look.py --frames theme   # an interaction, frame by frame (see FRAMES)
Console errors and failed requests are printed; the run fails if there are any.
Needs: pip install playwright pillow, and a Chrome at /usr/bin/google-chrome.
"""
import argparse, asyncio, os, sys
from playwright.async_api import async_playwright

VIEWS = {'desk': (1440, 900), 'phone': (390, 844)}
# name, path, sign in as (dev users: elchi, kazu, mod), extra steps
SHOTS = [
    ('start', '/', None, []),
    ('start-lanterns', '/', None, [('scroll', 1100)]),
    ('befehle', '/befehle', None, [('wait', 1500)]),
    ('rangliste', '/rangliste?beispiel', None, [('wait', 1200)]),
    ('missing', '/gibts-nicht', None, []),
    ('profil', '/p/@nachtfalter_', None, [('wait', 600)]),
    ('profil-dev', '/p/@elchi_dev', None, [('wait', 600)]),
    ('verbinden', '/verbinden', None, []),
    ('login', '/panel', None, []),
    ('panel-home', '/panel', 'elchi', []),
    ('panel-befehle', '/panel/befehle', 'elchi', []),
    ('panel-edit', '/panel/befehle?b=dc', 'elchi', []),
    ('panel-neu', '/panel/befehle?b=neu', 'mod', []),
    ('panel-verbindungen', '/panel/verbindungen', 'elchi', []),
    ('panel-economy', '/panel/economy', 'elchi', []),
    ('panel-nutzer', '/panel/nutzer', 'elchi', []),
    ('panel-person', '/panel/nutzer/400', 'elchi', []),
    ('panel-zugriff', '/panel/zugriff', 'mod', []),
    ('setup-1', '/panel/einrichtung', 'kazu', [('js', "sessionStorage.setItem('hk-wiz','1')"), ('reload',), ('wait', 900)]),
    ('setup-3', '/panel/einrichtung', 'kazu', [('js', "sessionStorage.setItem('hk-wiz','3')"), ('reload',), ('wait', 3200)]),
    ('components', '/dev/stil', None, []),
]
GL = ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist']

async def shoot(b, base, out, name, path, who, steps, theme, view, problems):
    w, h = VIEWS[view]
    ctx = await b.new_context(viewport={'width': w, 'height': h}, device_scale_factor=1)
    await ctx.add_cookies([{'name': 'hideko-theme', 'value': theme, 'url': base}])
    pg = await ctx.new_page()
    tag = f'{name}.{theme}.{view}'
    pg.on('console', lambda m: problems.append(f'{tag}: console {m.type}: {m.text}') if m.type in ('error', 'warning') and 'GL Driver Message' not in m.text and not (name == 'missing' and '404' in m.text) else None)
    pg.on('pageerror', lambda e: problems.append(f'{tag}: {e}'))
    pg.on('requestfailed', lambda r: problems.append(f'{tag}: failed {r.url}'))
    pg.on('response', lambda r: problems.append(f'{tag}: {r.status} {r.url}') if r.status >= 400 and 'gibts-nicht' not in r.url and not r.url.endswith('/panel/einrichtung/status') else None)
    if who:
        await pg.goto(f'{base}/dev/login?als={who}&weiter=/')
    await pg.goto(base + path)
    await pg.wait_for_timeout(1800)
    for s in steps:
        if s[0] == 'scroll': await pg.mouse.wheel(0, s[1]); await pg.wait_for_timeout(900)
        elif s[0] == 'wait': await pg.wait_for_timeout(s[1])
        elif s[0] == 'js': await pg.evaluate(s[1])
        elif s[0] == 'reload': await pg.reload(); await pg.wait_for_timeout(1200)
    await pg.screenshot(path=os.path.join(out, tag + '.png'))
    await ctx.close()

def sheets(out, names):
    from PIL import Image
    for name in names:
        tiles = []
        for theme in ('light', 'dark'):
            for view in ('desk', 'phone'):
                p = os.path.join(out, f'{name}.{theme}.{view}.png')
                if os.path.exists(p): tiles.append(Image.open(p))
        if not tiles: continue
        H = 600
        tiles = [t.resize((int(t.width * H / t.height), H)) for t in tiles]
        sheet = Image.new('RGB', (sum(t.width for t in tiles) + 12 * (len(tiles) - 1), H), (40, 40, 40))
        x = 0
        for t in tiles: sheet.paste(t, (x, 0)); x += t.width + 12
        sheet.save(os.path.join(out, f'sheet-{name}.png'))

async def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--base', default='http://127.0.0.1:13080')
    ap.add_argument('--out', default='/tmp/look')
    ap.add_argument('--only', default='')
    ap.add_argument('--views', default='desk,phone')
    ap.add_argument('--themes', default='light,dark')
    a = ap.parse_args()
    os.makedirs(a.out, exist_ok=True)
    problems, names = [], []
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path='/usr/bin/google-chrome', args=GL)
        for name, path, who, steps in SHOTS:
            if a.only and a.only not in name: continue
            names.append(name)
            for theme in a.themes.split(','):
                for view in a.views.split(','):
                    await shoot(b, a.base, a.out, name, path, who, steps, theme, view, problems)
        await b.close()
    sheets(a.out, names)
    for pr in problems: print('PROBLEM', pr)
    print(f'{len(names)} pages, sheets in {a.out}')
    sys.exit(1 if problems else 0)

asyncio.run(main())
