"""Normalize the two reviewed CSRC PDF editions for -import-statutes.
Run with pymupdf installed and an output directory as the first argument.
The same version pin is used by the weekly Go source check.
"""
from pathlib import Path
import hashlib, html, re, sys, urllib.request
import pymupdf

root = Path(__file__).resolve().parent.parent
registry = (root / 'backend/statutes.go').read_text('utf-8')
pins = (root / 'backend/pdf_sources.go').read_text('utf-8')
dest = Path(sys.argv[1])
dest.mkdir(exist_ok=True, parents=True)
for name, expected in re.findall(r'"([^"]+)":\s*"([a-f0-9]{64})"', pins):
    url = re.search(r'\{"' + re.escape(name) + r'", "(https://[^"]+)"', registry)[1]
    if len(sys.argv) > 2:
        data = (Path(sys.argv[2]) / (name+'.pdf')).read_bytes()
    else:
        with urllib.request.urlopen(url, timeout=30) as r:
            data = r.read(8*1024*1024)
    if hashlib.sha256(data).hexdigest() != expected:
        raise ValueError(name + ' 发布文件有变化，请先核对版本')
    with pymupdf.open(stream=data, filetype='pdf') as book:
        lines = [s.strip() for page in book for s in page.get_text().splitlines()]
    out = [name]
    started = False
    for line in lines:
        if not line or re.fullmatch(r'证监会规章|证监会发布|-\s*\d+\s*-',line):
            continue
        if re.fullmatch(r'第[一二三四五六七八九十]+条',line) or re.match(r'^第[一二三四五六七八九十]+章',line):
            started = True
            out.append(line)
        elif started:
            if out[-1].endswith(('。','；')) or line.startswith('（') and '）' in line[:6] and out[-1].endswith('：'):
                out[-1]+='<br>'
            out[-1]+=line.replace(' ','')
    doc=''.join('<p>'+html.escape(s).replace('&lt;br&gt;', '<br>')+'</p>\n' for s in out)
    (dest / (name+'.html')).write_text(doc,encoding='utf-8')
    print(name, len(out)-1)
