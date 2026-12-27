import os,shutil,pathlib
from playwright.sync_api import sync_playwright
root=pathlib.Path(os.environ['UI_DIR'])
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=shutil.which("google-chrome"))
 p=b.new_page(locale="ru-RU")
 print("AUDIT chrome",b.version)
 errors=[]
 p.on('pageerror',lambda e: errors.append(type(e).__name__))
 p.route('**/*',lambda r:r.fulfill(content_type="text/html",body=html) if r.request.is_navigation_request() else (r.fulfill(content_type='text/html',body=(root/'fragment.txt').read_text()) if 'profiles=1' in r.request.url else (r.fulfill(status=204,headers={'X-Panel-Batch':'sample'}) if r.request.method=='POST' or 'switch-result' in r.request.url else r.abort())))
 count=0
 failed=[]
 for file in sorted(root.glob('*.html')):
  if file.stem=='after':continue
  html=file.read_text()
  p.goto('https://panel.invalid/'+file.stem)
  over=[]; clips=set()
  for w in [320,390,768,800,1024,1440]:
   p.set_viewport_size(dict(width=w,height=880))
   for compact,dark in [(False,False),(False,True),(True,False),(True,True)]:
    p.emulate_media(color_scheme='dark' if dark else 'light')
    diff,cut=p.evaluate("""c=>{document.body.classList.toggle('compact',c);return [document.documentElement.scrollWidth-innerWidth,Array.from(document.querySelectorAll('button,a,summary,label,h1,h2,h3,.muted')).filter(x=>x.offsetWidth&&x.scrollWidth>x.clientWidth+3&&x.clientWidth&&getComputedStyle(x).overflowX!='auto').map(x=>x.tagName+'.'+x.className)]}""",compact)
    count+=1
    if diff>0:
     over.append((w,compact,diff))
     if not dark and not compact:print('AUDIT wide',p.evaluate("""[...document.querySelectorAll('main *')].filter(el=>el.getBoundingClientRect().right>innerWidth&&el.offsetWidth).map(x=>[x.tagName,x.className,Math.round(x.getBoundingClientRect().right)]).slice(0,5)"""))
    clips.update(cut)
  if over: failed.append(file.stem)
  print("AUDIT",file.stem,"overflow",over,"clip",sorted(clips)[:6],"buttons",p.locator("button").count())
  if file.stem=="password":
   import base64
   p.emulate_media(color_scheme='light')
   p.set_viewport_size(dict(width=390,height=520))
   p.evaluate("document.body.classList.remove('compact')")
   p.wait_for_timeout(500)
   assert p.locator('.side').bounding_box()['x']+p.locator('.side').bounding_box()['width']<=0
   enc=base64.b64encode(p.screenshot(animations="disabled")).decode()
   for i in range(0,len(enc),2000):print("QAPNG"+enc[i:i+2000])
  if file.stem=="detail":
   import base64
   p.set_viewport_size(dict(width=800,height=850))
   p.wait_for_timeout(450)
   enc=base64.b64encode(p.locator('.p-sum').screenshot(animations="disabled")).decode()
   for i in range(0,len(enc),2000):print("QASUM"+enc[i:i+2000])
   print("AUDIT clash", "Ссылка для Clash" in html,"Ссылка для Clash" in (root/"after.html").read_text(),p.locator('[data-box]').count())
   btn=p.locator('form[action$="userproto"]').filter(has=p.locator('input[value="vision"]')).locator('button.switch')
   if btn.count():
    btn.first.evaluate("el=>el.click()")
    p.wait_for_timeout(2500)
    print("AUDIT post clash",p.locator("summary").filter(has_text="Ссылка для Clash").count(),p.locator("#fail").is_visible())
  if file.stem=="users":
   for i in [0,3,2,1]:
    try:
     x=p.locator("[data-edit]").nth(i)
     x.evaluate("x=>x.closest('details').open=true")
     x.click(timeout=1500)
     print('AUDIT dialog',i,p.locator(':popover-open input[name=id]').first.input_value(timeout=1000)==('aaaaaaaa' if i<2 else 'bbbbbbbb'))
     p.keyboard.press('Escape')
    except Exception as e: print('AUDIT dialog failure',i,type(e).__name__)
 print("AUDIT cases",count,"js errors",errors[:5])
 assert not failed and count==360 and not errors
 b.close()
