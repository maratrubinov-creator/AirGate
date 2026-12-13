from playwright.sync_api import sync_playwright
import json, math
B='http://127.0.0.1:2999/de30/'; D='docs/'
G=1<<30
def wave(base,amp,n=60,k=0): return [round(base+amp*math.sin((i+k)/4.0)+amp*.45*math.sin((i+k)*1.7),2) for i in range(n)]
def fake(route):
    r=route.fetch(); d=r.json()
    vals={'cpu':(11,6),'ram':(31,.4),'swap':(4,.05),'disk':(18,.02),'rx':(2.6e5,9e4),'tx':(4.6e5,1.4e5),'vless':(4,.4),'hy2':(1,.0),'awg':(0,0),'tg':(0,0)}
    for name,s in d['series'].items():
        key=name.split(':')[0]
        if key in vals:
            base,amp=vals[key]; p=wave(base,amp,k=len(key)*3)
            if key in ('vless','hy2','awg'): p=[max(0,round(x)) for x in p]; p[-1]=round(base)
            s['p']=p; s['avg']=sum(p)/len(p); s['max']=max(p)
            if key in d['now']: d['now'][key]=p[-1]
    d.update(cores=2,threads=2,mhz=2400,ram_used=int(1.25*G),ram_total=4*G,swap_used=41<<20,swap_total=G,disk_used=7*G,disk_total=40*G,
             rx_total=46*G,tx_total=61*G,uptime=12*86400+3600,tcp=67,udp=7,panel_up=3*86400,panel_mem=14<<20)
    mem={'Xray':38,'Hysteria 2':21,'Веб-сервер':44,'Панель':14}
    d.update(ip4='203.0.113.10',ip6='2001:db8::10')  # documentation addresses, never real ones
    for m in d['modules']:
        m['state']='ok'; m['up']=3*86400; m['mem']=mem.get(m['name'],20)<<20
        if m.get('note')=='не работает': m['note']='в ядре системы'
    route.fulfill(response=r,json=d)
with sync_playwright() as p:
    b=p.chromium.launch(args=['--no-proxy-server']); errs=[]
    def page(w,h,scale,touch=False):
        c=b.new_context(viewport={'width':w,'height':h},device_scale_factor=scale,has_touch=touch,is_mobile=touch)
        c.add_cookies([{'name':'s','value':'x','url':B}])
        c.route('**/de30/stats*',fake)
        pg=c.new_page(); pg.on('console',lambda m: errs.append(m.text) if m.type=='error' else None); return pg
    def desk(name,path,w,h,scale,act=None):
        pg=page(w,h,scale); pg.goto(B+path); pg.wait_for_timeout(3000)
        if act: act(pg)
        pg.screenshot(path=D+name+'.png')
    desk('server','',1600,900,1.2)
    def gear(pg): pg.locator('.gear').nth(3).click(); pg.wait_for_timeout(400)
    desk('protocols','protocols',1280,720,1.5,gear)
    desk('users','users',1280,520,1.5)
    def add(pg): pg.click('button[popovertarget="add-user"]'); pg.wait_for_timeout(500)
    desk('adduser','users',1280,720,1.5,add)
    pg=page(1280,960,1.5); pg.goto(B+'users'); pg.locator('a.name').first.click(); pg.wait_for_load_state(); pg.wait_for_timeout(1500); pg.screenshot(path=D+'user.png')
    def prev(pg):
        pg.click('button[data-preview="new"]'); pg.wait_for_timeout(900)
        pg.evaluate("document.querySelector('iframe').scrollIntoView({block:'center'})"); pg.wait_for_timeout(300)
    desk('webserver','site',1280,520,1.5)
    desk('site','site?part=generator&template=workshop',1280,900,1.5,prev)
    for name,path in (('mobile-server',''),('mobile-users','users')):
        pg=page(390,780,2,True); pg.goto(B+path); pg.wait_for_timeout(3000); pg.screenshot(path=D+name+'.png')
    pg=page(390,780,2,True); pg.goto(B+'users'); pg.click('.burger'); pg.wait_for_timeout(600); pg.screenshot(path=D+'mobile-menu.png')
    print(errs); b.close()
from PIL import Image
s=Image.new('RGB',(1300,1540),'#555')
for i,n in enumerate('server protocols users user webserver site'.split()):
    im=Image.open(D+n+'.png'); im.thumbnail((640,380)); s.paste(im,(5+(i%2)*645,5+(i//2)*385))
x=655
for n in ('mobile-server','mobile-users','mobile-menu'):
    im=Image.open(D+n+'.png'); im.thumbnail((205,370)); s.paste(im,(x,1160)); x+=212
s.save('/tmp/shots/docs.png')
