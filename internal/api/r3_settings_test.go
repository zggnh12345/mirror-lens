package api

import (
	"github.com/zggnh12345/mirror-lens/internal/config"
	"gopkg.in/yaml.v3"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Exercises the shipped HTML event handlers against real authenticated API routes.
// jsdom is an optional external test dependency, never shipped in the binary.
func TestR3SettingsCredentialEntry(t *testing.T) {
	_, cs, h := newCredAPIFixture(t)
	ck := setupPanel(t, h)
	rec := credReq(h, "PUT", "/api/credentials/quay.io", `{"mode":"basic","username":"robot","password":"r3-fixture-only"}`, ck, true, true)
	if rec.Code != 200 {
		t.Fatalf("seed status %d", rec.Code)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(ck)
		r.Header.Set("X-Forwarded-Proto", "https")
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()
	r3RunDOM(t, srv.URL, r3CredentialDriver)
	if _, ok, err := cs.Get("quay.io"); err != nil || ok {
		t.Fatalf("explicit delete not persisted: exists=%v err=%v", ok, err)
	}
	c, ok, err := cs.Get("gcr.io")
	if err != nil || !ok || c.Username != "added" {
		t.Fatal("add did not persist")
	}
}

func r3RunDOM(t *testing.T, url, driver string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	if os.Getenv("R3_JSDOM") == "" {
		t.Skip("set R3_JSDOM to external jsdom module directory for entry integration")
	}
	script := r3DOMHarness + driver + "\n})().catch(e=>{console.error(e.message);process.exit(1)});"
	f := t.TempDir() + "/settings.cjs"
	if err = os.WriteFile(f, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, f, url)
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("DOM entry failed: %v\n%s", err, out)
	}
	t.Log(strings.TrimSpace(string(out)))
}

const r3DOMHarness = `
const assert=require('node:assert/strict');
const {JSDOM,VirtualConsole}=require(process.env.R3_JSDOM);
(async()=>{
const base=process.argv[2],writes=[],errors=[];
const html=await (await fetch(base+'/settings')).text();
const vc=new VirtualConsole();vc.on('jsdomError',e=>errors.push(e.message));
const dom=new JSDOM(html,{url:base+'/settings',runScripts:'dangerously',virtualConsole:vc,beforeParse(w){
 w.matchMedia=()=>({matches:false,addEventListener(){}});w.scrollTo=()=>{};w.HTMLElement.prototype.scrollIntoView=function(){};
 w.confirm=()=>true;
 w.fetch=async(path,opt={})=>{const method=opt.method||'GET';if(method!=='GET')writes.push({path,method,headers:opt.headers,body:JSON.parse(opt.body||'{}')});return fetch(new URL(path,base),opt)};
 }});
const w=dom.window,d=w.document,$=s=>d.querySelector(s);
async function until(fn,label){for(let i=0;i<300;i++){if(fn())return;await new Promise(r=>setTimeout(r,10))}throw Error('timeout: '+label)}
const click=s=>{assert.ok($(s),'missing control '+s);$(s).click()};
await until(()=>w.ML_CSRF,'initial admin state');
`

const r3CredentialDriver = `
await until(()=>w.crRows.length,'initial credential load');
click('[data-tab="creds"]');
assert.equal($('#crForm').hidden,true,'credential form must be hidden until entry');
assert.equal($('#crList').textContent.includes('gcr.io'),false,'Absent is not configured');
assert.ok([...$('#crList').querySelectorAll('button')].some(b=>b.textContent==='管理'),'list needs manage entry');
[...$('#crList').querySelectorAll('button')].find(b=>b.textContent==='管理').click();
assert.ok($('#mgmtSheet').classList.contains('on'),'manage opens modal');
assert.equal($('#crHost').value,'quay.io');assert.equal($('#crMode').value,'basic');assert.equal($('#crUser').value,'robot');assert.equal($('#crPass').value,'');
$('#crUser').value='updated';click('#crSave');
await until(()=>w.crRows.some(r=>r.host==='quay.io'&&r.username==='updated'),'readback update');
const put=writes.find(x=>x.path==='/api/credentials/quay.io'&&x.method==='PUT');
assert.deepEqual(put.body,{mode:'basic',username:'updated',expected_gen:1});
assert.equal(put.headers['X-CSRF-Token'],w.ML_CSRF,'CSRF preserved');
assert.equal($('#crPass').value,'');
click('#crDelete');await until(()=>!w.crRows.some(r=>r.host==='quay.io'&&r.state==='Ready'),'readback delete');
assert.ok(writes.some(x=>x.method==='DELETE'&&x.body.expected_gen===2),'explicit generation delete');
click('#crAdd');assert.ok($('#mgmtSheet').classList.contains('on'),'add opens modal');
$('#crHost').value='gcr.io';$('#crHost').dispatchEvent(new w.Event('change'));$('#crMode').value='basic';$('#crUser').value='added';$('#crPass').value='new-fixture-only';click('#crSave');
await until(()=>w.crRows.some(r=>r.host==='gcr.io'&&r.username==='added'),'readback add');
assert.equal($('#crPass').value,'');assert.equal(d.body.textContent.includes('new-fixture-only'),false);
const realFetch=w.fetch;w.fetch=async(p,o)=>p==='/api/credentials'?{ok:false,status:503,json:async()=>({error:'fixture unavailable'})}:realFetch(p,o);
await w.loadCreds();assert.ok($('#crList').textContent.includes('重试'),'failed list has retry state');
assert.deepEqual(errors,[]);console.log('credential entry: manage/add/keep-secret/delete/CSRF/readback PASS');dom.window.close();
`

func TestR3SettingsPositiveSeedEntry(t *testing.T) {
	c := config.Default()
	c.Data = t.TempDir()
	path := t.TempDir() + "/config.yaml"
	b, err := yaml.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	_, h := newTestServerOpts(t, WithConfig(c, path))
	ck := setupPanel(t, h)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.AddCookie(ck); h.ServeHTTP(w, r) }))
	defer srv.Close()
	r3RunDOM(t, srv.URL, r3SeedDriver)
}

const r3SeedDriver = `
await w.loadConfig();
let cb=$('input[data-seed]');assert.ok(cb,'positive seed checkbox');assert.equal(cb.checked,true,'no_seed=false is checked');
cb.checked=false;cb.dispatchEvent(new w.Event('change'));await w.saveCfg();
assert.deepEqual(writes.at(-1).body,{values:{no_seed:'true'}});
await w.loadConfig();cb=$('input[data-seed]');assert.equal(cb.checked,false,'readback disabled seed');
cb.checked=true;cb.dispatchEvent(new w.Event('change'));await w.saveCfg();
assert.deepEqual(writes.at(-1).body,{values:{no_seed:'false'}});
await w.loadConfig();assert.equal($('input[data-seed]').checked,true,'readback enabled seed');
assert.equal(w.findFieldMeta('sources.max_candidates').label,'源请求上限');
assert.equal(w.findFieldMeta('limits.global_rps').unit,'次/秒');
assert.equal(w.findFieldMeta('limits.ip_per_minute').unit,'次/分钟');
assert.equal($('#ghTokenForm').hidden,true,'GitHub management form hidden');
click('#ghTokenManage');assert.ok($('#mgmtSheet').classList.contains('on'));
const before=writes.length;click('#ghTokenSave');await new Promise(r=>setTimeout(r,30));assert.equal(writes.length,before,'blank token preserves state without write');
$('#ghToken').value='ghp_fixture_token_for_r3_only';click('#ghTokenSave');
await until(()=>$('#ghTokenBadge').textContent.includes('已配置'),'token GET readback');
assert.equal($('#ghToken').value,'');assert.equal(w.localStorage.getItem('ml.ghTokenMask'),null);
assert.equal($('#ghTokenHint').textContent.includes('（'),false,'no redundant configured parentheses');
click('#ghTokenClear');await until(()=>$('#ghTokenBadge').textContent.includes('未配置'),'clear GET readback');
assert.deepEqual(writes.at(-1).body,{values:{'github.token':''}});
for(const [panel,entry] of [['crossPanel','cross'],['trustPanel','trust'],['schedPanel','schedule'],['racePanel','race'],['tokenPanel','token'],['purgePanel','purge']]){
 w.closeManagement();assert.equal($('#'+panel).hidden,true,panel+' hidden when closed');click('[data-scroll="'+entry+'"]');assert.ok($('#mgmtBody #'+panel),entry+' entry moves form into sheet');
 d.dispatchEvent(new w.KeyboardEvent('keydown',{key:'Escape'}));assert.equal($('#'+panel).hidden,true,panel+' restored hidden');
}
click('[data-scroll="schedule"]');click('[data-smode="manual"]');await until(()=>w.__schedState().sheetOn,'manual order modal');
assert.equal($('#mgmtSheet').classList.contains('on'),false,'only one overlay for manual settings');
const goodFetch=w.fetch;w.fetch=async(p,o)=>(p==='/api/star-race'||p==='/api/cross-registry')?{ok:false,status:503,json:async()=>({error:'fixture unavailable'})}:goodFetch(p,o);
await w.loadRaceHosts();await w.loadCross();assert.ok($('#raceList').textContent.includes('读取失败'));assert.ok($('#crossMsg').textContent.includes('读取失败'));assert.ok($('#crossBadge').textContent.includes('读取失败'));
await new Promise(r=>setTimeout(r,100));assert.deepEqual(errors,[]);console.log('positive no_seed: real PUT payload and GET readback both directions PASS');dom.window.close();
`

func TestR3SettingsPresentationContract(t *testing.T) {
	b, err := os.ReadFile("web/settings.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, old := range []string{"acHit", "acFlow", "acVerify", "acFree", "acPar", "a1-substats", "站内竞速", "跨站加速", "最多尝试源数", "系统设置", "未分组", "本机记忆", "值不回显；换设备"} {
		if strings.Contains(s, old) {
			t.Errorf("obsolete UI residue: %s", old)
		}
	}
	for _, keep := range []string{`id="uDocker"`, `id="uRaw"`, `id="uGit"`, `id="acCache"`, `id="tokenPanel"`, `id="purgePanel"`} {
		if !strings.Contains(s, keep) {
			t.Errorf("lost retained entry %s", keep)
		}
	}
	for _, f := range cfgSchema {
		if f.Section == "入口限流" && f.Kind != "bool" && !strings.Contains(f.Label, "上限") && !strings.Contains(f.Label, "时限") && f.Key != "limits.trusted_proxies" {
			t.Errorf("unified limit label: %s %s", f.Key, f.Label)
		}
	}
}
