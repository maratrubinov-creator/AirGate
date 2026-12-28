import os,shutil,time,statistics
from playwright.sync_api import sync_playwright
base=os.environ['AUDIT_BASE']
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=shutil.which("google-chrome"))
 p=b.new_page(locale='ru-RU')
 p.context.add_cookies([dict(name='s',value='bench',url=base)])
 p.route("**/*",lambda r:r.continue_() if r.request.url.startswith(base) else r.abort())
 errors=[]
 p.on('pageerror',lambda e: errors.append(type(e).__name__))
 p.set_default_timeout(12000)
 for n in [10,1000]:
  for w in [390,1440]:
   p.set_viewport_size(dict(width=w,height=880))
   runs=[]
   for i in range(10):
    p.goto(base+'users?size='+str(n))
    p.evaluate('()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r)))')
    assert p.locator('[data-row]').count()==n
    data=p.evaluate("""()=>{let x=performance.getEntriesByType('navigation')[0];return [x.responseStart,x.domContentLoadedEventEnd,performance.getEntriesByName('first-contentful-paint')[0]?.startTime||0,document.querySelectorAll('*').length,document.documentElement.scrollWidth-innerWidth]}""")
    if i:runs.append(data)
   assert data[-1]<=0
   row=p.locator('[data-row]').last
   row.scroll_into_view_if_needed()
   row.locator('details summary').first.click()
   if n==10 and os.environ.get('PICTURES')=='1':
    import base64
    p.mouse.move(0,0)
    p.wait_for_timeout(300)
    clip=row.bounding_box()
    clip['y']=max(0,clip['y']-25)
    clip['height']=260
    pic=base64.b64encode(p.screenshot(clip=clip,animations='disabled')).decode()
    for j in range(0,len(pic),1800): print('CHROME PIC'+str(w)+'_'+pic[j:j+1800])
   row.locator('[data-edit]').first.click()
   assert p.locator(':popover-open input[name=id]').first.input_value()==('%08x'%n)
   p.keyboard.press('Escape')
   print('CHROME',n,w,*[round(statistics.median(v),1) for v in zip(*runs)],flush=True)
 assert not errors
 b.close()