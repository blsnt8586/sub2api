"""Exercise the farm builder in local Vite. Run with `python ... [mobile] [gazebo|hive|sprinkler|smartwater|spray|buildshop|meadow|fence [winter]]`.
All API traffic is intercepted before navigation and all saves are in memory.
"""
import base64
import io
import json
import sys
from PIL import Image, ImageStat
from pathlib import Path

from playwright.sync_api import sync_playwright, expect

mobile = 'mobile' in sys.argv
gazebo = 'gazebo' in sys.argv
hive = 'hive' in sys.argv
sprinkler = 'sprinkler' in sys.argv
smartwater = 'smartwater' in sys.argv
spray = 'spray' in sys.argv
buildshop = 'buildshop' in sys.argv
fence = 'fence' in sys.argv
meadow = fence or 'meadow' in sys.argv
winter = 'winter' in sys.argv
out = Path(__file__).resolve().parents[2] / 'output/farm-building-v2'
out.mkdir(exist_ok=True, parents=True)
prefix = 'mobile' if mobile else 'desktop'
origin = 'http://127.0.0.1:3000'
user = dict(id=99352701, role='admin', email='builder@example.invalid', status='active', username='建造验收', balance=0)
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path='/usr/bin/google-chrome', args=['--no-sandbox', '--use-angle=swiftshader', '--enable-unsafe-swiftshader'])
    ctx = browser.new_context(viewport=dict(width=390 if mobile else 1440, height=844 if mobile else 900), has_touch=mobile, service_workers='block', reduced_motion='no-preference' if spray else 'reduce')
    cloud, errors, writes = {}, [], []

    def route(r):
        key = r.request.url.split('/api/v1/')[-1].split('?')[0]
        data = {'auth/me': user, 'token-park/profile': {'game_name': '小园丁'}, 'token-park/status': {'eligible': True, 'rewards': {}}, 'settings/public': {'token_park_visible_games': {'farm': True}, 'site_name': 'Sub2API'}}.get(key, [])
        if key == 'token-park/games/farm/progress':
            if r.request.method == 'PUT':
                payload = r.request.post_data_json
                assert payload['expected_updated_at'] == cloud['updated_at']
                writes.append(payload['state'])
                cloud.update(state=json.dumps(payload['state']), updated_at=f'mock-{len(writes)}')
            data = cloud
        r.fulfill(json={'code': 0, 'data': data})

    ctx.route('**/api/v1/**', route)
    ctx.route('**/setup/status*', lambda r: r.fulfill(json={'needs_setup': False}))
    ctx.route_web_socket('**/*', lambda ws: None)
    seed = {'auth_token': 'fixture', 'auth_user': json.dumps(user), 'locale': 'zh', 'admin_guide_99352701_admin_v4_interactive': 'true', 'user_guide_99352701_admin_v4_interactive': 'true'}
    ctx.add_init_script('Object.entries(' + json.dumps(seed) + ').forEach(([k,v])=>localStorage.setItem(k,v))')
    if spray: ctx.add_init_script('performance.setResourceTimingBufferSize(5000)')
    page = ctx.new_page()
    page.set_default_timeout(45000)
    page.on('pageerror', lambda error: errors.append(str(error)))
    page.on('console', lambda msg: errors.append(msg.text) if 'Shader Error' in msg.text else None)
    page.goto(origin + '/games/token-farm/weather/manifest.json')
    farm = page.evaluate('''async ([gazebo,hive,sprinkler,smartwater,spray,meadow,winter]) => {
      const {createFarm,plant} = await import('/src/games/token-farm/engine.ts');
      const {initialVillage} = await import('/src/games/token-farm/villageLayout.ts');
      const f=createFarm(Date.now()); plant(f,0,'carrot',Date.now());
      if (meadow) {
        const {farmCalendar,weatherAt}=await import('/src/games/token-farm/weather.ts'); const now=Date.now();
        f.id='outer-meadow-fixture';
        for (let h=winter?130:0;h<260;h+=.12) {
          const origin=now-h*3600000, cal=farmCalendar(now,f.id,origin);
          if (cal.season.id===(winter?'winter':'spring') && cal.light.daylight>.98 && (winter||weatherAt(now,f.id,origin).id==='sunny')){f.createdAt=origin; break}
        }
        f.weatherSince=f.createdAt; f.unlocked=173; f.landSlots=Array.from({length:173},(_,i)=>i);
        f.layout=initialVillage(f); f.version=12; return f
      }
      if (smartwater || spray) {
        f.version=12; f.xp=10000; f.seeds.rose=5;
        if (smartwater) { f.unlocked=173; f.landSlots=Array.from({length:173},(_,i)=>i) }
        f.layout=initialVillage(f);
        for (let i=0;i<(smartwater?15:1);i++) {f.irrigation[i]=true; f.layout.push({kind:'sprinkler',id:`sprinkler:${i}`,x:smartwater?-13:-1,z:smartwater?i-7:0,r:0})}
        if (spray) f.plots[0]=(await import('/src/games/token-farm/engine.ts')).emptyPlot();
        return f
      }
      if (gazebo) {f.decorations.gazebo=true; f.xp=2450; f.coins=20000; f.buildings.garden=3; delete f.buildings.gazebo}
      if (hive) f.decorations.flowerbeds = true;
      if (sprinkler) f.irrigation[0] = true;
      f.layout=initialVillage(f); f.version=11;
      if (sprinkler) f.layout.push({id:"sprinkler:0",kind:"sprinkler",x:1,z:0,r:0}); // v11 on-bed fixture
      if (hive) Object.assign(f.layout.find(i=>i.kind==='hive'),{x:0,z:2});
      if (gazebo) Object.assign(f.layout.find(i=>i.kind==='gazebo'),{x:0,z:2,r:0});
      Object.assign(f.layout.find(i=>i.id==='plot:5'),{x:-4,z:2}); return f
    }''', [gazebo,hive,sprinkler,smartwater,spray,meadow,winter])
    cloud.update(state=json.dumps(farm), updated_at='mock-origin')
    page.goto(origin + '/arcade/farm', wait_until='domcontentloaded')

    def button(name):
        return page.get_by_role('button', name=name, exact=True)

    def click(element):
        element.tap() if mobile else element.click()

    def edit():
        page.locator('.three-plot-labels').wait_for()
        click(button('更多'))
        click(button('建造'))
        page.locator('.shelf').wait_for()

    def state():
        return page.evaluate("JSON.parse(localStorage.getItem('token-farm-v1:99352701')).state")

    def cell(x, z, height=.30, editing=True):
        # Input via the actual canvas, with the camera framing used when edit mode opened.
        sx, sy = page.evaluate('''async ([x,z,y,fixture,editing])=>{
          const {farmCameraLayout} = await import('/src/games/token-farm/cameraLayout.ts');
          const {GRID} = await import('/src/games/token-farm/villageLayout.ts');
          const c=document.querySelector('.farm-three canvas'), b=c.getBoundingClientRect();
          const a=farmCameraLayout(fixture.landSlots,c.clientWidth,c.clientHeight,editing,fixture.layout,editing);
          const dir=a.position.clone().sub(a.target).normalize(), right=dir.clone().set(dir.z,0,-dir.x).normalize(), up=dir.clone().cross(right);
          const w=dir.clone().set(GRID.x+x*GRID.size,y,GRID.z+z*GRID.size).sub(a.position);
          const sx=b.x+(w.dot(right)-a.left)/(a.right-a.left)*b.width,sy=b.y+(a.top-w.dot(up))/(a.top-a.bottom)*b.height;
          if(document.elementFromPoint(sx,sy)!==c) throw Error(`Cell ${x},${z} covered by ${document.elementFromPoint(sx,sy)?.outerHTML.slice(0,100)}`);
          return [sx,sy]
        }''', [x, z, height, state(), editing])
        page.touchscreen.tap(sx, sy) if mobile else page.mouse.click(sx, sy)
        return sx, sy

    def snap(label):
        page.screenshot(path=out / f'{prefix}-{label}.png')

    if meadow:
        page.locator('.three-plot-labels').wait_for()
        expect(page.locator('.farm-clock')).to_contain_text('冬季' if winter else '春季')
        for _ in range(4): click(button('拉远视角'))
        canvas = page.locator('.farm-three canvas')
        def capture():
            image = Image.open(io.BytesIO(canvas.screenshot())).convert('RGB')
            w,h=image.size; patch=image.crop((int(.79*w),int(.42*h),int(.96*w),int(.6*h)))
            return len(patch.resize((60,55)).getcolors(4000) or []) > 50 and min(ImageStat.Stat(patch).stddev)>2
        assert capture(), 'Outer edge rendered as a flat empty background'
        box=canvas.bounding_box()
        if not mobile:
            # Look out across the right boundary, matching the original empty-space report.
            y=box['y']+box['height']*.53
            page.mouse.move(box['x']+box['width']*.86,y); page.mouse.down()
            page.mouse.move(box['x']+box['width']*.26,y,steps=14); page.mouse.up()
            assert capture(), 'Panning to the estate boundary exposed the clear color'
        snap(('estate-fence-' if fence else 'outer-meadow-')+('winter' if winter else 'spring'))
        assert state()['layout']==farm['layout'] and state()['coins']==farm['coins'] and not errors,errors
        print(f'{prefix}: meadow rendered at wide zoom; fixture farm and layout intact'); browser.close(); sys.exit(0)

    if smartwater:
        edit(); click(button('智能整理'))
        card = page.locator('.smart-coverage')
        expect(card).to_contain_text('0 → 173'); expect(card).to_contain_text('全部覆盖')
        snap('smart-water-preview'); click(button('取消预览')); assert state()['layout'] == farm['layout']
        click(button('智能整理')); click(button('横向田垄')); expect(card).to_contain_text('0 → 173')
        click(button('应用整理')); click(button('完成建造')); expect(page.locator('.save-status')).to_have_text('已保存')
        saved=writes[-1]; assert saved['coins']==farm['coins'] and saved['landSlots']==farm['landSlots']
        heads=[i for i in saved['layout'] if i['kind']=='sprinkler']; beds=[i for i in saved['layout'] if i['kind']=='plot']
        assert len(heads)==15 and len(beds)==173 and all(any((h['x']-b['x'])**2+(h['z']-b['z'])**2<=4 for h in heads) for b in beds)
        page.reload(wait_until='domcontentloaded'); edit(); assert state()['layout']==saved['layout'] and not errors,errors
        print(f'{prefix}: smart arrangement 0 -> 173, preview, cancel, apply and reload passed'); browser.close(); sys.exit(0)

    if spray:
        page.locator('.three-plot-labels').wait_for()
        click(page.locator('.dock-tool-toggle')); click(page.locator('[data-tool=plant]')); click(button('花卉')); click(page.locator('[data-seed=sunflower]')); click(page.locator('.field-plant-confirm'))
        page.evaluate("""async () => {
          // Capture the actual WebGL framebuffer during render, before browser compositing clears it.
          const url=performance.getEntriesByType('resource').find(e=>e.name.includes('/deps/three.js?')).name;
          const {InstancedMesh,Vector3}=await import(url), orig=InstancedMesh.prototype.setMatrixAt;
          const {GRID}=await import('/src/games/token-farm/villageLayout.ts');
          window.__waterFrames=[]; let last=-1e4;
          InstancedMesh.prototype.setMatrixAt=function(i,m){
            if(this.name==='active-sprinkler-water' && !window.__water){
              window.__water=this;
              this.onAfterRender=(renderer,scene,camera)=>{
                const now=performance.now(); if(now-last<90 || window.__waterFrames.length>=30)return;
                last=now; const src=renderer.domElement,c=document.createElement('canvas'); c.width=320; c.height=208;
                const p=new Vector3(GRID.x-.5*GRID.size,1,GRID.z).project(camera), cx=(1+p.x)*src.width/2,cy=(1-p.y)*src.height/2;
                const px=new Vector3(GRID.x-.5*GRID.size+1,1,GRID.z).project(camera);
                const w=Math.abs(px.x-p.x)*src.width/2*6,h=w*c.height/c.width;
                c.getContext('2d').drawImage(src,cx-w/2,cy-h/2,w,h,0,0,c.width,c.height);
                window.__waterFrames.push([now,c.toDataURL('image/png').split(',')[1]]);
              }
            }
            return orig.call(this,i,m)
          };
        }""")
        assert not page.evaluate('!!window.__water')
        page.locator('[data-plot="0"]').focus(); page.keyboard.press('Enter')
        try:
            page.wait_for_function('window.__waterFrames.length >= 2',timeout=20000)
        except Exception:
            print('spray debug',page.evaluate('({got:!!window.__water, count:window.__water?.count, frames:window.__waterFrames.length})'),errors,state()['plots'][0],flush=True); raise
        page.wait_for_function('window.__water.count===0 && !window.__water.visible')
        assert state()['plots'][0]['crop']=='sunflower' and state()['plots'][0]['watered']
        captured=page.evaluate('window.__waterFrames')
        frames=[Image.open(io.BytesIO(base64.b64decode(image))).convert('RGB') for _,image in captured]
        delays=[max(40,int(b[0]-a[0])) for a,b in zip(captured,captured[1:])]+[180]
        frames[0].save(out/f'{prefix}-sunflower-spray.gif',save_all=True,append_images=frames[1:],duration=delays,loop=0)
        frames[len(frames)//2].save(out/f'{prefix}-sunflower-spray.png')
        assert not errors,errors
        print(f'{prefix}: observed animated WebGL spray after planting a sunflower; soil auto-watered without a saved visual effect'); browser.close(); sys.exit(0)

    if sprinkler:
        page.locator('.three-plot-labels').wait_for()
        expect(page.locator('.sprinkler-marker,[data-sprinkler]')).to_have_count(0)
        expect(page.locator('.sprinkler-readout')).to_have_count(0)
        assert not any(i['id']=='plot:1' for i in state()['layout']) and len(state()['landSlots'])==6
        snap('grass-sprinkler-idle'); cell(1,0,.40,False)
        expect(page.locator('.sprinkler-readout')).to_contain_text('覆盖 4 块菜地'); snap('grass-sprinkler-range')
        cell(1,0,.40,False); expect(page.locator('.sprinkler-readout')).to_have_count(0)
        edit(); cell(1,1,.53); click(button('收起菜地'))
        cell(1,0,.40); expect(page.locator('.build-wheel')).to_have_attribute('aria-label','喷灌器的操作')
        original = state()['layout']
        click(button('移动')); cell(0,0,.53)
        arc = page.locator('.build-wheel[data-layout=arc]')
        expect(arc.locator('.invalid')).to_contain_text('这里是菜地'); expect(button('确认安装')).to_be_disabled()
        target = cell(1,1); expect(button('确认安装')).to_be_enabled()
        expect(arc).to_contain_text('覆盖 3 块菜地'); expect(page.locator('.builder')).to_have_count(0)
        def confirm_center():
            b = button('确认安装').bounding_box()
            return [b['x'] + b['width']/2, b['y'] + b['height']/2]
        cx, cy = confirm_center()
        assert abs(cx-target[0]) < 10 and 15 < abs(cy-target[1]) < 110, (target, (cx,cy))
        click(button('旋转预览')); assert state()['layout'] == original
        click(button('取消放置')); assert state()['layout'] == original
        cell(1,0,.40); click(button('移动')); cell(1,1); expect(arc).to_be_visible()
        click(button('旋转预览'))
        previous = confirm_center()
        def wait_for_camera(moved):
            page.wait_for_function('''([x,y,moved])=>{const r=document.querySelector('.placement-arc [data-action=confirm]')?.getBoundingClientRect();
                return r && (Math.hypot(r.x+r.width/2-x,r.y+r.height/2-y)>2)===moved}''', arg=[*previous,moved])
        # This fixture's head is almost exactly at the mobile zoom pivot.
        for _ in range(5 if mobile else 1):
            click(button('拉近视角'))
        wait_for_camera(True)
        click(button('重置农场视角')); wait_for_camera(False)
        expect(arc).to_contain_text('覆盖 3 块菜地'); snap('grass-sprinkler-placement')
        click(button('确认安装')); click(button('完成建造')); expect(page.locator('.save-status')).to_have_text('已保存',timeout=20000)
        saved=writes[-1]; assert saved['version']==12 and saved['coins']==farm['coins'] and saved['landSlots']==farm['landSlots']
        head = next(i for i in saved['layout'] if i['kind'] == 'sprinkler'); assert (head['x'],head['z'],head['r']) == (1,1,1)
        page.reload(wait_until='domcontentloaded'); page.locator('.three-plot-labels').wait_for(); cell(1,1,.40,False)
        expect(page.locator('.sprinkler-readout')).to_contain_text('覆盖 3 块菜地')
        edit(); cell(1,1,.40); click(button('拆除')); click(page.locator('[data-kind=sprinkler]'))
        cell(1,0); expect(arc).to_contain_text('块菜地'); expect(page.locator('.builder')).to_have_count(0)
        assert not any(i['kind'] == 'sprinkler' for i in state()['layout'])
        click(button('确认安装')); expect(page.locator('.shelf')).to_be_visible()
        assert [(i['x'],i['z']) for i in state()['layout'] if i['kind']=='sprinkler'] == [(1,0)]
        assert state()['coins'] == farm['coins'] and not errors,errors
        print(f'{prefix}: on-map rotation, cancel, new installation, blocked overlap, camera tracking, move, save and reload passed'); browser.close(); sys.exit(0)

    if hive:
        edit()
        card = page.locator('[data-kind="hive"]')
        expect(card.locator('.stock-line > span')).to_have_text(['场上 1', '可摆 0'])
        page.wait_for_function("s=>{const i=document.querySelector(s);return i?.complete&&i.naturalWidth>0}", arg='[data-kind="hive"] img')
        cell(0, 2, 1.55)
        expect(page.locator('.build-wheel')).to_have_attribute('aria-label', '花径蜂箱的操作')
        click(button('原地旋转')); click(button('移动')); cell(1, 3); click(button('确认移动'))
        moved = next(i for i in state()['layout'] if i['kind'] == 'hive')
        assert (moved['x'], moved['z'], moved['r']) == (1,3,1)
        cell(1,3,1.55); click(button('拆除'))
        expect(card.locator('.stock-line > span')).to_have_text(['场上 0', '可摆 1'])
        click(card); cell(0,2); click(button('确认放置')); click(button('完成建造'))
        expect(page.locator('.save-status')).to_have_text('已保存', timeout=20000)
        assert len([i for i in writes[-1]['layout'] if i['kind']=='hive']) == 1 and writes[-1]['coins'] == farm['coins']
        page.reload(wait_until='domcontentloaded'); page.locator('.three-plot-labels').wait_for()
        snap('beehive-scene')
        assert state()['decorations']['flowerbeds'] and not errors, errors
        print(f'{prefix}: hive selected by its roof, rotated, moved, stored, replaced, and reloaded without cost')
        browser.close(); sys.exit(0)

    if gazebo:
        # Start with a paid, moved pavilion from a save predating levelled pavilions.
        edit()
        click(button('建筑'))
        cell(.5, 2.5, 2.15)
        click(button('升级凉亭'))
        panel = page.locator('.building-preview-panel[data-building="gazebo"]')
        expect(panel.locator('h3')).to_have_text('溪畔木亭')
        for n in (1, 2, 3):
            click(panel.locator(f'[data-preview-stage="{n}"]'))
            expect(page.locator('.three-building-actions [data-building="gazebo"]')).to_be_hidden()
            page.wait_for_timeout(350)
            snap(f'gazebo-preview-{n}')
        click(button('关闭建筑升级'))
        assert state()['coins'] == 20000 and state()['buildings']['gazebo'] == 1
        assert not any(w['buildings']['gazebo'] != 1 for w in writes)
        marker = page.locator('.three-building-actions [data-building="gazebo"]')
        click(marker)
        click(panel.locator('.building-upgrade'))
        assert state()['buildings']['gazebo'] == 2 and state()['coins'] == 18200
        click(button('更多')); click(button('设施')); click(button('查看升级'))
        expect(panel.locator('h3')).to_have_text('花廊凉亭')
        click(panel.locator('.building-upgrade'))
        expect(page.locator('.save-status')).to_have_text('已保存', timeout=20000)
        assert writes and writes[-1]['buildings']['gazebo'] == 3 and writes[-1]['coins'] == 6200
        assert writes[-1]['layout'] == farm['layout'] and writes[-1]['buildings']['garden'] == 3
        page.reload(wait_until='domcontentloaded')
        page.locator('.three-plot-labels').wait_for()
        click(button('更多')); click(button('设施')); click(button('查看外观'))
        expect(panel.locator('h3')).to_have_text('流萤灯亭')
        expect(panel.locator('.building-upgrade')).to_have_count(0)
        assert state()['coins'] == 6200 and not errors, errors
        print(f'{prefix}: moved v11 gazebo, previews, paid upgrades, save/reload and unchanged orchard verified')
        browser.close()
        sys.exit(0)

    edit()
    def stock(kind, placed, available):
        spans = page.locator(f'[data-kind="{kind}"] .stock-line > span')
        expect(spans).to_have_text([f'场上 {placed}', f'可摆 {available}'])

    stock('cart', 1, 1)
    stock('tools', 1, 0)
    stock('hive', 0, 0)
    stock('plot', 6, 0)
    page.locator('.builder').screenshot(path=out / f'{prefix}-stock.png')
    click(button('手推车'))
    cell(0, 2); click(button('确认放置'))
    stock('cart', 2, 0)
    expect(button('手推车')).to_contain_text('添置 · 60 金币')
    if buildshop:
        coins = farm['coins']
        assert state()['coins'] == coins
        original = state()['layout']
        click(button('手推车')); cell(0, 0)
        buy = button('购买并放置 · 60 金币')
        expect(buy).to_be_disabled(); cell(1, 2); expect(buy).to_be_enabled()
        snap('buildshop-quote'); click(button('取消放置'))
        assert state()['layout'] == original and state()['coins'] == coins
        click(button('手推车')); cell(1, 2); click(buy); stock('cart', 3, 0)
        assert state()['coins'] == coins - 60 and state()['buildStock']['cart'] == 3
        cell(1, 2, .55); click(button('拆除')); stock('cart', 2, 1)
        expect(button('手推车')).to_contain_text('库存 · 免费摆放'); snap('buildshop-stock')
        click(button('手推车')); cell(1, 2); click(button('确认放置')); stock('cart', 3, 0)
        click(button('完成建造')); expect(page.locator('.save-status')).to_have_text('已保存', timeout=20000)
        saved = writes[-1]; assert saved['coins'] == coins - 60 and saved['buildStock']['cart'] == 3
        page.reload(wait_until='domcontentloaded'); edit(); stock('cart', 3, 0)
        assert state()['layout'] == saved['layout'] and state()['coins'] == coins - 60 and not errors, errors
        print(f'{prefix}: verified starter stock, blocked placement, cancel, coin purchase, free reuse and reload'); browser.close(); sys.exit(0)
    cell(0, 2, .55)
    click(button('拆除'))
    stock('cart', 1, 1)
    click(button('建筑'))
    page.wait_for_function("[...document.querySelectorAll('.card img')].every(el=>el.complete && el.naturalWidth>0)")
    snap('catalog')
    cell(9, 2, 2.25)  # Click the apple canopy, above its ground footprint.
    expect(page.locator('.build-wheel[data-layout="ring"]')).to_have_attribute('aria-label', '苹果树的操作')
    snap('selected')
    # Select a different object while one is selected.
    cell(0, 0, .53)
    wheel = page.locator('.build-wheel[data-layout="ring"]')
    expect(wheel).to_have_attribute('aria-label', '菜地 1的操作')
    expect(wheel.locator('button')).to_have_count(4)
    click(button('原地旋转'))
    assert any(i['id'] == 'plot:0' and i['r'] == 1 for i in state()['layout'])
    assert state()['coins'] == farm['coins'] and state()['plots'][0]['readyAt'] == farm['plots'][0]['readyAt']
    def center_of_tool():
        return button('移动').evaluate('el=>{const r=el.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}')
    original = center_of_tool()
    click(button('拉近视角'))
    page.wait_for_function('''([x,y])=>{const r=document.querySelector('.build-wheel [data-action=move]').getBoundingClientRect();
        return Math.hypot(r.x+r.width/2-x,r.y+r.height/2-y)>2}''', arg=original)
    click(button('重置农场视角'))
    page.wait_for_function('''([x,y])=>{const r=document.querySelector('.build-wheel [data-action=move]').getBoundingClientRect();
        return Math.hypot(r.x+r.width/2-x,r.y+r.height/2-y)<2}''', arg=original)
    snap('plot-wheel')
    with Image.open(out / f'{prefix}-plot-wheel.png') as shot:
        x, y = map(int, original)
        assert min(ImageStat.Stat(shot.convert('RGB').crop((x+42,y-12,x+78,y+12))).stddev) > 3
    click(button('移动'))
    cell(1, 0)
    expect(page.locator('.arc-caption.invalid')).to_contain_text('已有菜地')
    cell(-1, 1); click(button('确认移动'))
    expect(page.locator('.shelf')).to_be_visible()
    assert state()['plots'][0]['readyAt'] == farm['plots'][0]['readyAt']
    assert any(i['id'] == 'plot:0' and (i['x'], i['z']) == (-1, 1) for i in state()['layout'])
    click(button('园艺'))
    click(page.locator('[data-kind="rock"]'))
    cell(0, 0); click(button('确认放置'))
    rock = next(i for i in state()['layout'] if i['kind'] == 'rock' and i['x'] == 0 and i['z'] == 0)
    cell(0, 0, .58)
    expect(wheel).to_have_attribute('aria-label', '景石的操作')
    click(button('拆除'))
    assert all(i['id'] != rock['id'] for i in state()['layout'])
    cell(-1, 1, .53)
    click(button('收起菜地'))
    click(button('保留作物'))
    assert state()['plots'][0]['crop'] == 'carrot'
    click(button('收起菜地'))
    click(button('确认清除并收起'))
    click(button('田园'))
    expect(button('摆回菜地')).to_contain_text('1 块可免费摆回')
    stock('plot', 5, 1)
    click(button('摆回菜地'))
    cell(0, 0); click(button('确认放置'))
    assert state()['coins'] == farm['coins'] and state()['plots'][0]['crop'] is None
    click(button('开垦新地'))
    price = button('开垦 · 100 金币')
    expect(price).to_have_count(0)
    cell(-1, 1)
    assert state()['unlocked'] == 6 and state()['coins'] == farm['coins']
    click(price)
    assert state()['unlocked'] == 7 and state()['coins'] == farm['coins'] - 100
    stock('plot', 7, 0)
    before = state()
    click(button('智能整理'))
    click(button('横向田垄'))
    expect(button('应用整理')).to_be_enabled()
    snap('smart')
    click(button('取消预览'))
    assert state()['layout'] == before['layout']
    click(button('智能整理'))
    click(button('横向田垄'))
    click(button('应用整理'))
    after = state()
    assert after['layout'] != before['layout'] and after['coins'] == before['coins'] and after['plots'] == before['plots']
    assert [i for i in before['layout'] if i['kind'] != 'plot'] == [i for i in after['layout'] if i['kind'] != 'plot']
    click(button('完成建造'))
    expect(page.locator('.save-status')).to_contain_text('已保存', timeout=30000)
    assert writes[-1]['layout'] == after['layout']
    page.reload(wait_until='domcontentloaded')
    edit()
    assert state()['layout'] == after['layout']
    assert not errors, errors
    print(f'{prefix}: passed selection, move, collision, place, remove, free return, paid expansion, smart preview/cancel/apply, reload ({len(writes)} mock saves)')
    browser.close()
