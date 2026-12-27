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
 for compact in [True,False]:
  p.goto(base+'settings?part=density')
  p.locator(".density button").click()
  p.wait_for_selector("body.compact" if compact else "body:not(.compact)")
 print("density",flush=True)
 p.goto(base+'users')
 assert p.locator('input[name=name]').first.evaluate("el=>{el.value='   ';return !el.checkValidity()}")
 print("name",flush=True)
 p.fill('#findUser','анн')
 assert p.locator('[data-row]:visible').count()==1
 p.click('#selection')
 p.check('#allVisible')
 p.fill('#findUser','Ш')
 assert p.locator('.pick:checked').count()==0
 p.click('#clearUser')
 p.check('#allVisible')
 p.fill('#groupChange input','Команда')
 p.check('#batch input[name=sure]')
 p.click('#applyBatch')
 p.wait_for_selector('[data-group="Команда"]')
 assert p.locator('[data-group="Команда"]').count()==2
 p.select_option('#statusUser','off')
 assert p.locator('[data-row]:visible').count()==1
 p.click('#clearUser')
 p.select_option('#sortUser','name')
 print("directory",flush=True)
 p.goto(base+'user/aaaaaaaa')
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
 p.route("**/online",lambda r:r.abort())
 p.reload()
 p.locator("#online-lost").wait_for(state="visible")
 p.unroute("**/online")
 p.reload()
 p.wait_for_timeout(700)
 assert not p.locator("#online-lost").is_visible()
 import base64
 p.goto(base)
 p.locator('#perf summary').click()
 p.wait_for_function("document.getElementById('latency').textContent.includes('мс')")
 assert p.locator('#routines').inner_text()!='—'
 assert p.locator('#loadavg').inner_text()!='—'
 p.route("**/stats?*",lambda r:r.abort())
 p.wait_for_selector('#stats-lost',state='visible')
 p.unroute("**/stats?*")
 p.wait_for_selector('#stats-lost',state='hidden')
 print('stats recovered',flush=True)
 p.wait_for_timeout(400)
 pic=base64.b64encode(p.locator('#perf').screenshot(animations='disabled')).decode()
 for i in range(0,len(pic),1800): print('PIC'+pic[i:i+1800])
 assert not errors
 print("monitor-ok",flush=True)
 b.close()
