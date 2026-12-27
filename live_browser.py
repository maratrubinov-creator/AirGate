import os,shutil
from playwright.sync_api import sync_playwright
base=os.environ['AUDIT_BASE']
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=shutil.which("google-chrome"))
 p=b.new_page(locale='ru-RU',viewport={"width":390,"height":800})
 p.set_default_timeout(7000)
 p.context.add_cookies([dict(name='s',value='bench',url=base)])
 p.route("**/*",lambda r:r.continue_() if r.request.url.startswith(base) else r.abort())
 errors=[]
 p.on('pageerror',lambda e: errors.append(type(e).__name__))
 print("system",flush=True)
 p.goto(base+'settings?part=system')
 p.locator("button[formaction$='backupnow']").click()
 p.wait_for_selector("form[action$='backupdel']",state="attached")
 print("backup",flush=True)
 import base64
 def snap(tag):
  p.wait_for_timeout(450)
  pic=base64.b64encode(p.locator('main').screenshot(animations="disabled")).decode()
  for i in range(0,len(pic),1800): print('PIC'+tag+'_'+pic[i:i+1800])
 for old in ['density','diagnostics']:
  p.goto(base+'settings?part='+old)
  assert p.locator('#density-label,#events,#checks,[href*="part=diagnostics"],[href*="part=density"]').count()==0
  assert p.locator('body').get_attribute('class')=='app'
  assert p.locator('.versions').count()
 p.goto(base+'settings?part=password')
 p.goto(base+'users')
 assert p.locator('input[name=name]').first.evaluate("el=>{el.value='   ';return !el.checkValidity()}")
 assert p.locator('#directory,#selection,#findUser,#batch,.pick,#sortUser').count()==0
 assert p.locator('.users .row').count()==2
 p.route("**/online",lambda r:r.abort())
 p.reload()
 p.locator("#online-lost").wait_for(state="visible")
 p.unroute("**/online")
 p.reload()
 p.wait_for_timeout(700)
 assert not p.locator("#online-lost").is_visible()
 p.set_viewport_size(dict(width=1120,height=430))
 p.goto(base+'user/aaaaaaaa')
 assert not p.locator('.p-sum,form.limits,#subscription,[data-card]').count()
 assert p.locator('.proto.sub').count() and p.locator('.cols .proto:not(.sub)').count()
 assert not p.locator('.p-dev,.history,form[action$="manage"],form[action$="forget"]').count()
 for label in ['История за 30 дней','Группа и заметка','Создать копию','Устройства']:
  assert not p.get_by_text(label,exact=True).count()
 p.set_viewport_size(dict(width=1120,height=710))
 import subprocess
 demo=subprocess.check_output(['qrencode','-t','SVG','-o','-','AirGate demo']).decode()
 p.locator('.proto.sub .qr').first.evaluate("(el,s)=>el.replaceChildren(new DOMParser().parseFromString(s,'image/svg+xml').documentElement)",demo)
 snap('USER')
 p.set_viewport_size(dict(width=390,height=1200))
 snap('PHONE')
 p.set_viewport_size(dict(width=1120,height=710))
 def toggle(name):
  p.locator('form[action$="userproto"]').filter(has=p.locator('input[value="'+name+'"]')).locator('button.switch').click()
 link=p.locator('[data-box=clash] summary')
 assert link.count()==1
 toggle('vision')
 toggle('hy2')
 link.wait_for(state='detached')
 print("clash-off",flush=True)
 toggle('vision')
 link.wait_for(state='attached')
 toggle('hy2')
 p.wait_for_timeout(1600)
 print("clash-on",flush=True)
 p.goto(base)
 assert not p.locator('#perf,.history').count()
 assert p.locator('#load').count()
 p.route("**/stats?*",lambda r:r.abort())
 p.wait_for_selector('#stats-lost',state='visible')
 p.unroute("**/stats?*")
 p.wait_for_selector('#stats-lost',state='hidden')
 print('stats recovered',flush=True)
 p.wait_for_timeout(400)
 assert not errors
 print("monitor-ok",flush=True)
 b.close()
