package main

import (
 "fmt"
 "net/http"
 "net/http/httptest"
 "strings"
 "sort"
 "testing"
 "time"
)

// Synthetic data only. No live server, network listener or real subscriptions.
func TestPanelTimings(t *testing.T) {
  if !strings.Contains(string(qr("demo")), "<svg") {t.Fatal("QR renderer missing")}
  dir:=t.TempDir()
  oldTask,oldSite,oldCert,original:=taskDir,siteDir,certDir,asked
  defer func(){taskDir,siteDir,certDir,asked=oldTask,oldSite,oldCert,original}()
  taskDir,siteDir,certDir=dir,dir,dir
  d:=NewData("example.org","demo")
  s:=&server{dir:dir,data:d,mon:newMonitor(),sessions:map[string]session{sid("bench"):{"demo",time.Now().Add(time.Hour)}},asked:time.Now().Add(time.Hour)}
  s.mon.units=map[string]unit{"vpnpanel-xray":{Active:true},"nginx":{Active:true}}
  s.mon.history=make([]sample,samplesKept)
  s.mon.taken=samplesKept
  for i:=range s.mon.history { for j:=range metricNames {s.mon.history[i][j]=float64((i+j)%100)} }
  query:=func(period int)string{
    u:="stats?"
    for _,m:=range metricNames {u+=fmt.Sprintf("q=%s:%d&",m,period)}
    return u
  }
  base:=s.base()
  req:=func(path string)*http.Request{
    r:=httptest.NewRequest("GET",base+path,nil)
    r.AddCookie(&http.Cookie{Name:"s",Value:"bench"})
    return r
  }
  get:=func(path string)int{
    w:=httptest.NewRecorder()
    s.ServeHTTP(w,req(path))
    if w.Code!=200 {t.Errorf("status %d",w.Code)}
    return w.Body.Len()
  }
  measure:=func(name string,fn func()int){
    n:=fn()
    values:=make([]float64,21)
    for i:=range values {
      start:=time.Now()
      fn()
      values[i]=float64(time.Since(start).Nanoseconds())/1e6
    }
    sort.Float64s(values)
    t.Logf("PERF n=%d %s median=%.3fms p95=%.3fms bytes=%d",len(d.Devices),name,values[10],values[19],n)
  }
  for _,n:=range []int{10,100,500}{
    for len(d.Devices)<n { d.Devices=append(d.Devices,Device{ID:randHex(8),Name:fmt.Sprintf("Demo %d",len(d.Devices)),UUID:newUUID(),Token:randHex(16)}) }
    measure("users",func()int{return get("users")})
    measure("users_render",func()int{
       w:=httptest.NewRecorder()
       s.show(w,req("users"),view{Data:d,Tab:"users",CSRF:"demo",Switches:switches(d,Device{})})
       return w.Body.Len()
    })
    measure("detail",func()int{return get("user/"+d.Devices[0].ID)})
    if n==10 {
      if release!="0.105" {measure("profile_blocks",func()int{return get("user/"+d.Devices[0].ID+"?profiles=1")})
      measure("sub_qr",func()int{return get("user/"+d.Devices[0].ID+"?qr=sub")})}
    }
    measure("online_cached",func()int{return get("online")})
    measure("settings_density",func()int{return get("settings?part=density")})
    measure("settings_minimal_render",func()int{
       w:=httptest.NewRecorder()
       s.show(w,req("settings?part=density"),view{Data:d,Tab:"settings",Part:"density",Parts:partsOf("settings"),CSRF:"demo"})
       return w.Body.Len()
    })
    measure("save",func()int{d.Compact=!d.Compact;if err:=save(dir,d);err!=nil{t.Fatal(err)};return 0})
    if n==10 {
      measure("server",func()int{return get("")})
      measure("protocols",func()int{return get("protocols")})
      measure("stats2m",func()int{return get(query(120))})
      measure("stats12h_uncached",func()int{clear(s.mon.cache);return get(query(43200))})
      measure("stats12h",func()int{return get(query(43200))})
      measure("qr",func()int{qr(strings.Repeat("x",230));return 0})
      calls:=0
      asked=func(name,arg string)string{calls++;return ""}
      measure("density_no_version_exec",func()int{return get("settings?part=density")})
      t.Logf("PERF version_queries_per_density_request=%d",calls/22)
      started,done:=make(chan struct{}),make(chan struct{})
      asked=func(name,arg string)string{
        if started!=nil { close(started);started=nil;time.Sleep(100*time.Millisecond) }
        return ""
      }
      wait:=started
      go func(){defer close(done);get("settings?part=updates")}()
      select{case <-wait: case <-done:t.Fatal("version lookup absent");case <-time.After(5*time.Second):t.Fatal("lookup timeout")}
      begin:=time.Now()
      get(query(120))
      t.Logf("PERF stats_blocked_by_100ms_version_lookup=%.3fms",float64(time.Since(begin).Nanoseconds())/1e6)
      <-done
      asked=original
    }
  }
}
