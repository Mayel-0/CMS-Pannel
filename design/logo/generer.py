"""Logo Établi : lettres en contours (Bricolage Grotesque, licence OFL), accent redessiné en languette de mètre ruban.
Usage : python3 design/logo/generer.py   (pip install fonttools brotli). Écrit les SVG dans design/logo/."""
import os
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.boundsPen import BoundsPen

ICI = os.path.dirname(os.path.abspath(__file__))
VERT, VERT2, JAUNE, ENCRE, BLANC = '#1B3832', '#25473F', '#F5B82E', '#15211D', '#FFFFFF'
f = TTFont(os.path.join(ICI, '../../web/src/fonts/bricolage-grotesque.woff2'))
axes = {a.axisTag: a for a in f['fvar'].axes}
veut = {'wght': 780, 'wdth': 88, 'opsz': 96}
f = instantiateVariableFont(f, {t: max(a.minValue, min(a.maxValue, veut.get(t, a.defaultValue))) for t, a in axes.items()})
GS, CMAP, HMTX = f.getGlyphSet(), f.getBestCmap(), f['hmtx']
EM = f['head'].unitsPerEm

def glyphe(c, x, y, k):
    """Contour d'une lettre posée en (x, y), hauteur vers le bas (repère SVG)."""
    p = SVGPathPen(GS, ntos=lambda v: ('%.2f' % v).rstrip('0').rstrip('.'))
    GS[CMAP[ord(c)]].draw(TransformPen(p, (k, 0, 0, -k, x, y)))
    return p.getCommands()

def bornes(c):
    b = BoundsPen(GS); GS[CMAP[ord(c)]].draw(b); return b.bounds

def languette(x, y, w, h, encoches=0, trou=VERT):
    """Bout de mètre ruban : une bande inclinée, coupée droit, avec un crochet à l'extrémité. (x, y) = coin bas gauche."""
    pente = -.36 * w
    pts = [(x, y), (x + w, y + pente), (x + w, y + pente - h), (x, y - h)]
    d = 'M' + 'L'.join('%.2f %.2f' % p for p in pts) + 'Z'
    # crochet : la petite équerre qui accroche la planche, à droite
    c = .2 * h
    d += 'M%.2f %.2fL%.2f %.2fL%.2f %.2fL%.2f %.2fZ' % (x + w, y + pente - h, x + w + c, y + pente - h - c * .36, x + w + c, y + pente + .42 * h, x + w, y + pente + .42 * h)
    traits = ''
    for i in range(encoches):
        t = (i + 1) / (encoches + 1); px, py = x + t * w, y + t * pente - h
        l = h * (.5 if i % 2 else .34)
        traits += '<path d="M%.2f %.2fv%.2f" stroke="%s" stroke-width="%.2f"/>' % (px, py, l, trou, h * .11)
    return d, traits

def svg(w, h, corps, titre='Établi'):
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {w:g} {h:g}" role="img" aria-label="{titre}">{corps}</svg>\n'

def e_accent(cx, base, haut_e, coul, acc, encoches, trou, gras=1.0):
    """« é » centré sur cx. haut_e : hauteur du e."""
    x0, y0, x1, y1 = bornes('e'); k = haut_e / (y1 - y0)
    w = (x1 - x0) * k; x = cx - w / 2
    corps = f'<path fill="{coul}" d="{glyphe("e", x - x0 * k, base + y0 * k, k)}"/>'
    lw, lh = w * .56 * gras, w * .2 * gras
    d, t = languette(cx - w * .16, base - haut_e - w * .07, lw, lh, encoches, trou)
    return corps + f'<path fill="{acc}" d="{d}"/>' + t

def mot(coul, acc, trou, encoches=3, marge=0):
    k = 100 / EM; x, y, corps = marge, 100, ''
    paires = {'ta': -1.5, 'et': -.5}
    texte = 'etabli'
    for i, c in enumerate(texte):
        corps += f'<path fill="{coul}" d="{glyphe(c, x, y, k)}"/>'
        if i == 0:
            b = bornes('e'); we = (b[2] - b[0]) * k; h = b[3] * k; cx = x + (b[0] + b[2]) / 2 * k
            d, t = languette(cx - we * .16, y - h - we * .1, we * .56, we * .2, encoches, trou)
            corps += f'<path fill="{acc}" d="{d}"/>' + t
        x += HMTX[CMAP[ord(c)]][0] * k + .7 + paires.get(texte[i:i + 2], 0)
    return corps, x

def tuile(r=14, fond=VERT, encoches=0):
    return svg(64, 64, f'<rect width="64" height="64" rx="{r}" fill="{fond}"/>' + e_accent(31, 57, 37, BLANC, JAUNE, encoches, fond, 1.22))

def ecrire(nom, s):
    os.makedirs(os.path.dirname(os.path.join(ICI, nom)), exist_ok=True)
    open(os.path.join(ICI, nom), 'w').write(s)

def principal(coul, acc, trou, enc=3):
    corps, w = mot(coul, acc, trou, enc)
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 18 {w:.1f} 86" role="img" aria-label="Établi">{corps}</svg>\n'

# Les deux autres pistes étudiées, gardées pour la planche (non retenues).
def piste_planches():
    """« E » fait de trois planches posées sur un montant : lisible, mais dit « menuiserie » plus que « votre site »."""
    return svg(64, 64, f'<rect width="64" height="64" rx="14" fill="#F0F2EA"/><path fill="{VERT}" d="M14 12h10v40H14z"/><path fill="{JAUNE}" d="M27 12h24v9H27z"/><path fill="{VERT}" d="M27 27.5h18v9H27zM27 43h24v9H27z"/>', 'Piste planches')

def piste_etiquette():
    """Étiquette d'atelier accrochée à un panneau percé : proche de l'éditeur, mais évoque d'abord un prix."""
    pts = ''.join(f'<circle cx="{x}" cy="{y}" r="2" fill="#769A8F"/>' for x in (12, 32, 52) for y in (12, 52))
    return svg(64, 64, f'<rect width="64" height="64" rx="14" fill="{VERT}"/>{pts}<path fill="{JAUNE}" d="M12 23h28l12 9-12 9H12z"/><circle cx="20" cy="32" r="3.5" fill="{VERT}"/>', 'Piste étiquette')

if __name__ == '__main__':
    ecrire('etabli-fonce.svg', principal(VERT, JAUNE, VERT))       # sur fond clair
    ecrire('etabli-clair.svg', principal(BLANC, JAUNE, VERT))      # sur fond vert
    ecrire('etabli-noir.svg', principal('#000000', '#000000', BLANC))
    ecrire('etabli-blanc.svg', principal(BLANC, BLANC, '#000000'))
    ecrire('symbole.svg', tuile(encoches=2))                       # avatar, 48 px et plus
    ecrire('favicon.svg', tuile())                                 # 16 à 32 px : sans graduations
    ecrire('icone-pleine.svg', tuile(r=0))                         # iPhone et Android arrondissent eux-mêmes
    ecrire('pistes/planches.svg', piste_planches())
    ecrire('pistes/etiquette.svg', piste_etiquette())
