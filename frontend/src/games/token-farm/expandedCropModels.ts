import * as THREE from 'three'
import type { CropPrimitives } from './cropModels'
import type { CropId } from './crops'

export const EXPANDED_SEEDS = {
  bokchoy:['#796b44',.04,.03,.045,3], spinach:['#a5946a',.05,.035,.065,3], leek:['#5c4e3d',.035,.025,.055,4], celery:['#8d7651',.025,.02,.045,4],
  beet:['#ac8c5c',.07,.05,.07,2], garlic:['#e8dbb7',.075,.08,.055,2], onion:['#645543',.04,.025,.04,3], bean:['#b9b593',.11,.065,.08,2],
  okra:['#78805a',.055,.05,.055,2], zucchini:['#d7caa2',.1,.04,.16,1], sweetpotato:['#b47e6a',.16,.055,.09,1], cauliflower:['#78684d',.035,.03,.035,3],
  asparagus:['#535645',.055,.045,.055,2], artichoke:['#b7a37b',.065,.045,.1,2],
  blueberry:['#7a6c53',.025,.02,.035,4], raspberry:['#ac8963',.03,.02,.04,4], honeydew:['#d9cba5',.08,.025,.13,2], grape:['#a58760',.045,.035,.06,3],
  cantaloupe:['#dec79c',.08,.03,.14,2], cranberry:['#997354',.025,.02,.03,4], pineapple:['#ad9a6d',.05,.035,.07,3], passionfruit:['#5c4f43',.06,.03,.08,3],
  kiwi:['#594939',.025,.02,.035,5], dragonfruit:['#49483d',.03,.02,.04,4],
  poppy:['#62503e',.025,.02,.025,5], daffodil:['#b69b75',.095,.085,.09,1], carnation:['#6b5944',.035,.025,.045,3], gerbera:['#b1a07d',.025,.025,.12,3],
  iris:['#b69c76',.11,.05,.09,1], orchid:['#978264',.02,.018,.035,4], hibiscus:['#96704d',.07,.05,.07,2], lisianthus:['#8e7858',.025,.02,.035,4],
} as const

/** Distinct botanical families for the expanded library; all geometry belongs to the shared scene cache. */
export function createExpandedCropModels({ball,leaf,mesh,cylinder,cone}:CropPrimitives) {
  function stem(p:THREE.Object3D,x:number,y:number,z:number,h:number,r=.018,color='#6c904f') {
    return mesh(p,cylinder,color,x,y+h/2,z,r,h,r)
  }
  function blade(p:THREE.Object3D,x:number,y:number,z:number,a:number,size:number,width=1,color='#7d9d59') {
    const l=leaf(p,x,y,z,a,size,color);l.scale.x*=width;l.rotation.x=-.35;return l
  }
  function leafRing(p:THREE.Object3D,stage:number,color='#779c56',n=6,width=1) {
    for(let k=0;k<n;k++){const a=k*2.4;blade(p,Math.sin(a)*.04,.1+k%2*.045,Math.cos(a)*.04,a,.17+stage*.055,width,k%2?color:'#9bb970')}
  }
  function bloom(p:THREE.Object3D,color:string,r:number,n:number,layers=1,center=true) {
    for(let ring=0;ring<layers;ring++)for(let k=0;k<n;k++){
      const a=k*Math.PI*2/n+ring*.42,rr=r*(1-ring*.17),petal=ball(p,ring%2?new THREE.Color(color).lerp(new THREE.Color('#fff3df'),.2).getStyle():color,Math.sin(a)*rr*.58,ring*.035,Math.cos(a)*rr*.58,rr*.32,.025,rr*.65)
      petal.rotation.set(-ring*.12,a,0)
    }
    if(center)ball(p,'#d6b367',0,layers*.035,0,r*.2,.035,r*.2)
  }
  function leafy(p:THREE.Object3D,id:CropId,s:number) {
    if(id==='leek'||id==='garlic'||id==='onion'||id==='asparagus'){
      const count=id==='asparagus'?4:4+s
      for(let k=0;k<count;k++){
        const a=k*2.4,x=Math.sin(a)*.12,z=Math.cos(a)*.12,h=(id==='asparagus'?.36:.25)+s*.13+k%2*.05
        if(id==='asparagus'){
          stem(p,x,0,z,h,.028,'#8aab68')
          for(let j=0;j<5;j++){const scale=mesh(p,cone,j%2?'#728b5d':'#9caa7d',x+Math.sin(j*2.4)*.018,h-.1+j*.025,z+Math.cos(j*2.4)*.018,.032,.06,.032);scale.rotation.z=.12*Math.sin(j)}
        }else{
          const l=blade(p,x,.06,z,a,.28+s*.1,id==='leek'?.18:.25,id==='onion'?'#91ab67':'#7ca35c');l.rotation.x=-1.15
          if(s>=2&&k<3){
            if(id==='garlic'){for(let clove=0;clove<5;clove++){const angle=clove*1.256;ball(p,'#eadfc6',x+Math.sin(angle)*.055,.05,z+Math.cos(angle)*.055,.05,.07,.04)}}
            if(id==='onion'){ball(p,'#cfab78',x,.055,z,.11,.095,.11);for(let line=0;line<3;line++)ball(p,'#d9bf91',x+(line-1)*.035,.105,z+.07,.008,.025,.035)}
          }
        }
      }
      return
    }
    if(id==='celery'){
      for(let k=0;k<5;k++){const a=k*2.4,x=Math.sin(a)*.14,z=Math.cos(a)*.14,h=.2+s*.13;stem(p,x,0,z,h,.025,'#b2c88c');for(let j=0;j<3;j++)blade(p,x,h,z,a+j*.7,.13+s*.02,1,'#6f9858')}
      return
    }
    if(id==='bokchoy'||id==='spinach'){
      for(let k=0;k<5+s;k++){const a=k*2.4,size=.19+s*.06,x=Math.sin(a)*.06,z=Math.cos(a)*.06;const l=blade(p,x,.1+k%2*.07,z,a,size,id==='bokchoy'?1.3:.9,id==='bokchoy'?'#92b66f':'#618b51');l.rotation.x=id==='bokchoy'?-.6:-.2;if(id==='bokchoy')stem(p,x,.02,z,.13+s*.035,.022,'#d3d8ad')}
      return
    }
    if(id==='beet'||id==='sweetpotato'){
      leafRing(p,s,id==='beet'?'#779264':'#7d995a',6,1.15)
      if(id==='beet'){for(let k=0;k<4;k++)stem(p,Math.sin(k)*.05,.02,Math.cos(k)*.05,.13+s*.025,.012,'#a46578')}
      if(s>=2)for(let k=0;k<(id==='beet'?1:3);k++){const tuber=ball(p,id==='beet'?'#a35e75':'#b7797b',(k-1)*.14,.04,.1,.12+s*.018,.08,.1);if(id==='sweetpotato'){tuber.scale.x*=1.4;tuber.rotation.y=k*.8}}
      return
    }
    if(id==='cauliflower'){
      leafRing(p,s,'#71906c',7,1.3)
      if(s)for(let k=0;k<10+s*3;k++){const a=k*2.4,r=Math.sqrt(k/(10+s*3))*(.1+s*.04);ball(p,s===3?'#ece6c9':'#c2cc9c',Math.sin(a)*r,.17+s*.035+Math.sqrt(Math.max(0,.06-r*r))*.25,Math.cos(a)*r,.07,.07,.07)}
      return
    }
    if(id==='artichoke'){
      leafRing(p,s,'#8b9e83',6,.65);stem(p,0,.02,0,.2+s*.08,.03)
      if(s)for(let ring=0;ring<3;ring++)for(let k=0;k<7;k++){const a=k*Math.PI*2/7+ring*.5,bract=ball(p,k%2?'#9daf89':'#7e9a70',Math.sin(a)*(.1-ring*.025),.25+s*.08+ring*.065,Math.cos(a)*(.1-ring*.025),.065,.09,.05);bract.rotation.set(Math.cos(a)*.25,a,-Math.sin(a)*.25)}
      return
    }
    const h=.3+s*.18,climbing=id==='bean'
    stem(p,0,0,0,h,.024)
    if(climbing){for(const side of [-1,1])stem(p,side*.25,0,-.08,h+.08,.016,'#b4a07c');for(let j=0;j<3;j++){const rail=stem(p,-.25,.25+j*.19,-.08,.5,.012,'#c7b38d');rail.rotation.z=-Math.PI/2}}
    for(let k=0;k<4+s;k++){
      const a=k*2.4,x=Math.sin(a)*.2,z=Math.cos(a)*.2,y=id==='zucchini'?.13:.12+k*h*.1
      blade(p,x,y,z,a,.15+s*.025,id==='zucchini'?1.5:id==='okra'?1.1:.8)
      if(s===1&&k<2){const g=new THREE.Group();g.position.set(x,y+.06,z);p.add(g);bloom(g,id==='okra'?'#efdfa4':'#f0ca75',.08,5)}
      if(s<2||k>2)continue
      const fruit=new THREE.Group();fruit.position.set(x,y-.04,z+.07);fruit.scale.setScalar(s===3?1:.55);p.add(fruit)
      if(id==='zucchini'){const body=ball(fruit,'#8eaa64',0,.02,0,.095,.08,.25);body.rotation.y=a;ball(fruit,'#d3b15e',Math.sin(a)*.23,.02,Math.cos(a)*.23,.035,.03,.035)}
      else{const pod=mesh(fruit,cone,id==='okra'?'#8ba95c':'#77a25a',0,-.03,0,.045,.3,.045);pod.rotation.z=Math.PI+.18;stem(fruit,0,.1,0,.06,.012);if(id==='bean')for(let j=0;j<4;j++)ball(fruit,'#a5bc78',0,-.11+j*.055,.035,.025,.03,.015)}
    }
  }
  function fruit(p:THREE.Object3D,id:CropId,s:number) {
    if(id==='honeydew'||id==='cantaloupe'){
      for(let k=0;k<3;k++){const a=k*2.4;blade(p,Math.sin(a)*.17,.1,Math.cos(a)*.17,a,.2+s*.04,1.25)}
      if(s===1){const b=new THREE.Group();b.position.set(.2,.14,0);p.add(b);bloom(b,'#efd376',.08,5)}
      if(s>=2){const size=s===3?1:.55;const body=ball(p,id==='honeydew'?'#d9d89a':'#c8b37b',.05,.16,0,.3*size,.2*size,.24*size);body.rotation.y=.3;if(id==='cantaloupe')for(let k=0;k<7;k++){const a=k*Math.PI*2/7;const rib=ball(p,'#dfc99b',.05+Math.sin(a)*.22*size,.16,Math.cos(a)*.17*size,.018*size,.185*size,.018*size);rib.rotation.y=a}}
      return
    }
    if(id==='pineapple'){
      leafRing(p,s,'#859b6b',8,.4)
      if(s){const g=new THREE.Group();g.position.y=.14;g.scale.setScalar(.35+s*.22);p.add(g);ball(g,s===3?'#cfb267':'#9da36c',0,.22,0,.18,.25,.18);for(let k=0;k<28;k++){const a=k*2.4,y=.06+k%7*.05,r=Math.sqrt(Math.max(0,1-((y-.22)/.27)**2))*.18;ball(g,k%2?'#d9bd7b':'#ad955b',Math.sin(a)*r,y,Math.cos(a)*r,.034,.03,.025)}for(let k=0;k<7;k++){const l=blade(g,0,.45,0,k*2.4,.16,.35,'#6b8b58');l.rotation.x=-.9}}
      return
    }
    if(id==='dragonfruit'){
      const h=.35+s*.16;stem(p,0,0,0,h,.045,'#ab9a78')
      for(let k=0;k<3;k++){const a=k*2.09,x=Math.sin(a)*.17,z=Math.cos(a)*.17;const arm=stem(p,x,.13,z,h*.8,.035,'#6e9e69');arm.rotation.z=Math.sin(a)*.22;if(s>=2){const g=new THREE.Group();g.position.set(x,h*.5,z);g.scale.setScalar(s===3?1:.6);p.add(g);ball(g,'#d97598',0,0,0,.095,.13,.095);for(let j=0;j<7;j++){const b=blade(g,0,-.04+j%3*.05,0,j*2.4,.07,.6,'#a8ba72');b.rotation.x=-.6}}}
      return
    }
    const climbing=['grape','kiwi','passionfruit'].includes(id),h=(climbing?.45:.25)+s*(climbing?.18:.12)
    stem(p,0,0,0,h,.025,climbing?'#9e8b66':'#82935e')
    if(climbing){for(const side of [-1,1])stem(p,side*.25,0,-.08,h+.1,.02,'#b9a783');const rail=stem(p,-.28,h*.78,-.08,.56,.015,'#c6b58b');rail.rotation.z=-Math.PI/2}
    for(let k=0;k<4+s;k++){
      const a=k*2.4,x=Math.sin(a)*.19,z=Math.cos(a)*.19,y=.12+k*h*.09
      blade(p,x,y,z,a,.13+s*.02,id==='grape'?1.2:.85,id==='cranberry'?'#879b6c':'#719260')
      if(s===1&&k<2){const b=new THREE.Group();b.position.set(x,y+.05,z);p.add(b);bloom(b,'#f1dfcf',.065,5)}
      if(s<2||k>2)continue
      const ripe=s===3,size=ripe?1:.6,g=new THREE.Group();g.position.set(x,y-.03,z+.05);g.scale.setScalar(size);p.add(g)
      if(id==='grape')for(let j=0;j<9;j++){const row=Math.floor(j/3);ball(g,ripe?j%2?'#9278a7':'#7d668f':'#a5b478',(j%3-1)*(.045-row*.009),-.035-row*.055,(j%2)*.035,.043,.047,.043)}
      else if(id==='raspberry')for(let j=0;j<10;j++){const a=j*2.4,r=.045*(1-j/18);ball(g,ripe?'#ca7286':'#b3bf8a',Math.sin(a)*r,-.05+j*.011,Math.cos(a)*r,.024,.025,.024)}
      else if(id==='kiwi'){ball(g,ripe?'#a68f6e':'#a9b985',0,-.02,0,.075,.105,.065);for(let j=0;j<5;j++)ball(g,'#bda781',Math.sin(j*2.4)*.06,-.06+j*.02,.04,.007,.01,.005)}
      else if(id==='passionfruit')ball(g,ripe?'#a77c9a':'#a9ba78',0,0,0,.09,.09,.085)
      else for(let j=0;j<4;j++){const a=j*2.4,x=Math.sin(a)*.045,z=Math.cos(a)*.045;ball(g,ripe?id==='blueberry'?'#7889b5':'#b85f6d':'#a7b787',x,-j*.015,z,.04,.04,.04);if(ripe)ball(g,id==='blueberry'?'#a9bad7':'#e3a8ac',x,.025-j*.015,z,.014,.006,.014)}
    }
  }
  function flower(p:THREE.Object3D,id:CropId,s:number) {
    const colors:Partial<Record<CropId,string>>={poppy:'#db8c7c',daffodil:'#eee1a2',carnation:'#d995ad',gerbera:'#e3a17a',iris:'#9e8fc0',orchid:'#d7bfd3',hibiscus:'#e0a1b5',lisianthus:'#c3b0d2'}
    const color=colors[id]!,height=(id==='iris'?.85:id==='orchid'?.65:.7)*(.4+s*.2),clump=id==='daffodil'||id==='orchid'?2:1
    for(let k=0;k<clump;k++){
      const x=(k-(clump-1)/2)*.18,h=height-k*.08
      stem(p,x,.01,0,h,.015)
      for(let j=0;j<3+s;j++){const l=blade(p,x,id==='iris'||id==='daffodil'?.05:h*(.2+j*.1),0,j*2.4,.16+s*.02,id==='iris'||id==='daffodil'?.3:.7);if(id==='iris'||id==='daffodil')l.rotation.x=-1}
      if(!s)continue
      if(s===1){ball(p,'#a5b681',x,h,0,.05,.09,.05);continue}
      const head=new THREE.Group();head.position.set(x,h,0);head.scale.setScalar(s===3?1:.6);p.add(head)
      if(id==='iris'){
        for(let j=0;j<3;j++){const a=j*Math.PI*2/3,up=ball(head,color,Math.sin(a)*.06,.08,Math.cos(a)*.06,.07,.14,.05);up.rotation.y=a;const down=ball(head,'#b9aad4',Math.sin(a)*.14,-.015,Math.cos(a)*.14,.07,.035,.14);down.rotation.set(.4,a,0);ball(head,'#dfcc8b',Math.sin(a)*.1,.025,Math.cos(a)*.1,.02,.016,.055)}
      }else if(id==='daffodil'){
        bloom(head,'#f3e8c4',.2,6,1,false);const cup=mesh(head,cone,'#e3c776',0,.07,0,.065,.13,.065);cup.rotation.z=Math.PI;ball(head,'#b39451',0,.13,0,.035,.012,.035)
      }else if(id==='orchid'){
        for(let j=0;j<3;j++){const g=new THREE.Group();g.position.set((j-1)*.11,-Math.abs(j-1)*.04,.02);g.scale.setScalar(.7);head.add(g);bloom(g,color,.16,5,1,false);ball(g,'#aa7f9e',0,.025,0,.04,.025,.06)}
      }else if(id==='hibiscus'){
        bloom(head,color,.26,5);const stamen=stem(head,0,.02,0,.2,.009,'#dfc98b');stamen.rotation.z=.25;for(let j=0;j<4;j++)ball(head,'#d4a35d',-.04+j*.018,.21,0,.015,.012,.015)
      }else if(id==='poppy'){
        bloom(head,color,.22,4,1,false);ball(head,'#697353',0,.045,0,.045,.03,.045);for(let j=0;j<8;j++)ball(head,'#8d7959',Math.sin(j)*.06,.04,Math.cos(j)*.06,.014,.012,.014)
      }else bloom(head,color,id==='gerbera'?.25:.22,id==='gerbera'?18:8,id==='carnation'?4:id==='lisianthus'?3:2,id==='gerbera')
    }
  }
  return (p:THREE.Object3D,id:CropId,stage:number,category:string)=>category==='fruit'?fruit(p,id,stage):category==='flower'?flower(p,id,stage):leafy(p,id,stage)
}
