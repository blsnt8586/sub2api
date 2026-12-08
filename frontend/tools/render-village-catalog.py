"""Bake the local Three.js village models into catalog WebPs using the dev server."""
import base64
import io
import os
import sys
from pathlib import Path
from PIL import Image
from playwright.sync_api import sync_playwright

origin = os.getenv('FARM_DEV_ORIGIN', 'http://127.0.0.1:3000')
out = Path(__file__).resolve().parents[1] / 'public/games/token-farm/build-catalog'
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv('CHROME_BIN', '/usr/bin/google-chrome'), args=['--no-sandbox','--use-angle=swiftshader','--enable-unsafe-swiftshader'])
    page = browser.new_page(service_workers='block')
    page.route('**/api/**', lambda route: route.abort())
    page.route('**/catalog-studio', lambda route: route.fulfill(content_type='text/html',body='<canvas style="width:160px;height:160px"></canvas>'))
    # Add access to the model factory only inside this isolated baking page.
    def studio_module(route):
        response = route.fetch()
        source = response.text(); marker = 'buildPreview(value) {'
        assert source.count(marker)==1
        route.fulfill(response=response,body=source.replace(marker,'studio: {THREE, makeVillageItem, bedGroups, villagers, gardener, chickens}, '+marker))
    page.route('**/src/games/token-farm/scene.ts*',studio_module)
    page.goto(origin+'/catalog-studio')
    page.evaluate('''async()=>{
      const {createFarmScene}=await import('/src/games/token-farm/scene.ts');
      const {CATALOG}=await import('/src/games/token-farm/villageLayout.ts');
      const farm=createFarmScene(document.querySelector('canvas'),()=>{},()=>{});
      farm.update({unlocked:6,gardenPage:0,visiting:false,badges:7,focus:0,irrigation:[],decorations:{},buildings:{house:1,workshop:1,garden:1,windmill:1,pond:2,gazebo:1},plots:[{phase:'empty',locked:false,level:1}]});
      window.kinds=Object.keys(CATALOG);window.farm=farm;
      await Promise.all([farm.studio.villagers.ready,farm.studio.gardener.ready,...farm.studio.chickens.map(c=>c.ready)]);
    }''')
    page.wait_for_load_state('networkidle')
    requested = sys.argv[1:] or page.evaluate('kinds')
    if set(requested) - set(page.evaluate('kinds')): raise ValueError('Unknown catalogue kind')
    images=page.evaluate('''(requested)=>{
      const {THREE:T,makeVillageItem,bedGroups,villagers,gardener}=farm.studio;
      const renderer=new T.WebGLRenderer({antialias:true,alpha:true});renderer.setSize(240,240);renderer.setClearColor(0,0);
      renderer.toneMapping=T.ACESFilmicToneMapping;renderer.toneMappingExposure=1.15;
      const studio=new T.Scene(),sun=new T.DirectionalLight(0xfff4dc,2.5);sun.position.set(-5,8,5);
      studio.add(new T.HemisphereLight(0xfff8e9,0xc9c2a3,2.1),sun);
      const images={};for(const kind of requested){
        const node=kind==='plot'?bedGroups[0]:kind==='gardener'?gardener.root: villagers.actors.find(a=>a.id===kind)?.root??makeVillageItem({kind});
        studio.add(node);node.visible=true;node.position.set(0,0,0);node.updateMatrixWorld(true);
        const bounds=new T.Box3().setFromObject(node),c=bounds.getCenter(new T.Vector3());if(bounds.isEmpty())throw Error(kind);
        const camera=new T.OrthographicCamera(-1,1,1,-1,.01,100);camera.position.copy(c).add(new T.Vector3(4,3.4,6).normalize().multiplyScalar(20));camera.lookAt(c);camera.updateMatrixWorld();
        const view=bounds.clone().applyMatrix4(camera.matrixWorldInverse);const size=view.getSize(new T.Vector3()),radius=Math.max(size.x,size.y)*.52;
        Object.assign(camera,{left:-radius,right:radius,top:radius,bottom:-radius});camera.updateProjectionMatrix();renderer.render(studio,camera);images[kind]=renderer.domElement.toDataURL();node.removeFromParent();
      }renderer.dispose();return images
    }''', requested)
    out.mkdir(parents=True,exist_ok=True)
    for kind,data in images.items():
        img=Image.open(io.BytesIO(base64.b64decode(data.split(',')[1]))).convert('RGBA'); box=img.getchannel('A').getbbox(); assert box,kind
        icon=img.crop(box);icon.thumbnail((144,134),Image.Resampling.LANCZOS);tile=Image.new('RGBA',(160,150));tile.paste(icon,((160-icon.width)//2,(150-icon.height)//2));tile.save(out/(kind+'.webp'),quality=90)
    browser.close();print('Baked',len(images),'village models')
