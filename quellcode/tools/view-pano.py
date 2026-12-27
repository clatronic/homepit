from PIL import Image
import sys,os
for n in ['glass','cockpit','glassmid','cockpitmid']:
    o=Image.new('RGBA',(16384,5216))
    for q in range(8): o.paste(Image.open(f'pano-{n}-{q}.png'),(q*2048,0))
    o=o.convert('RGBa').resize((8192,2608),Image.BOX).convert('RGBA'); f=f'{sys.argv[1]}/view-{n}.webp'
    o.save(f,quality=55,method=6,alpha_quality=80); print(f,os.path.getsize(f))
    bg=Image.new('RGBA',o.size,(120,170,230,255)); bg.alpha_composite(o); bg.convert('RGB').resize((2048,652)).save(f'pv-{n}.png')
