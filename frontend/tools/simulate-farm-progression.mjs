// Run from frontend: node tools/simulate-farm-progression.mjs [results.json]
import { createRequire } from 'node:module'
import { realpathSync } from 'node:fs'
import { mkdtemp, rm, writeFile, mkdir } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { resolve, dirname, join } from 'node:path'
import { pathToFileURL, fileURLToPath } from 'node:url'
const require = createRequire(import.meta.url)
const viteRequire = createRequire(realpathSync(require.resolve('vite/package.json')))
const temp = await mkdtemp(join(tmpdir(), 'farm-economy-'))
const bundle = join(temp, 'engine.mjs')
await viteRequire('esbuild').build({ entryPoints: [fileURLToPath(new URL('../src/games/token-farm/engine.ts', import.meta.url))], outfile: bundle, bundle: true, platform: 'node', format: 'esm', logLevel: 'silent' })
const e = await import(pathToFileURL(bundle).href)
await rm(temp, { recursive: true, force: true })
const resultPath = resolve(process.argv[2] ?? '../output/farm-crop-library60/assessment.json')
const DAY=86400000, MIN=60000, START=Date.UTC(2026,10,16,0)
// Optional cosmetic unlocks are not part of the core economy finish line.
const coreBuildings = e.BUILDINGS.filter(b => b.id !== 'gazebo')
const costs={expansion:Array.from({length:e.MAX_PLOTS-6},(_,i)=>e.unlockCost({unlocked:i+6})).reduce((a,b)=>a+b,0),lands:Array.from({length:e.MAX_PLOTS},(_,i)=>e.landUpgradePrice(i,1)+e.landUpgradePrice(i,2)).reduce((a,b)=>a+b,0),buildings:coreBuildings.reduce((sum,b)=>sum+b.costs.reduce((a,c)=>a+c,0),0)}
const patterns=[
{name:'continuous_5m',offsets:Array.from({length:288},(_,i)=>i*5)},
{name:'8h_day_10m',offsets:Array.from({length:49},(_,i)=>i*10)},
{name:'4_visits_day',offsets:[0,240,600,840]},
{name:'3_visits_day',offsets:[0,360,720]},
{name:'2_visits_day',offsets:[0,720]},
{name:'1_visit_day',offsets:[0]},
]
function analyse(pattern,upgradeEarly=false){
 const f=e.createFarm(START), milestones={}, operations={plant:0,harvest:0,care:0,buy:0,sell:0,expand:0,upgrade:0,building:0}, cropCounts={}, feedback={investmentVisits:0,longestGapVisits:0,lastInvestment:0,firstExpansionMinutes:null}
 // Each run starts with only the normal six plots, initial coins and seed gifts.
 const times=Array.from({length:240},(_,d)=>pattern.offsets.map(m=>START+d*DAY+m*MIN)).flat()
 function nextVisit(at,current){let lo=current+1,hi=times.length-1;while(lo<hi){const mid=(lo+hi)>>1;if(times[mid]<at)lo=mid+1;else hi=mid}return times[lo]??at}
 function chosen(index,now,j){
  const p=f.plots[index], durationFactor=1-(p.landLevel-1)*.12
  return e.unlockedCrops(f).map(c=>{
   let done=now
   for(let s=1;s<=e.seasonsFor(c.id);s++)done=nextVisit(done+c.grow*1000*(s===1?1:.65)*durationFactor,j)
   const yieldPerSeason=5+index%2+p.landLevel-1+1-.33
   const seed=f.seeds[c.id]>0?0:c.seed
   const profit=yieldPerSeason*c.price*e.seasonsFor(c.id)-seed
   return {c,score:profit/Math.max(MIN,done-now)}
  }).sort((a,b)=>b.score-a.score)[0].c
 }
 function record(now,j){
  const elapsedHours=(now-START)/3600000
  for(const n of [12,24,48,72,96,120,144,225,324,400])if(f.unlocked>=n&&!milestones['land'+n])milestones['land'+n]={hours:elapsedHours,visits:j+1,level:e.levelFor(f.xp)}
  if(f.unlocked===e.MAX_PLOTS&&f.plots.every(p=>p.landLevel===3)&&!milestones.allLandUpgraded)milestones.allLandUpgraded={hours:elapsedHours,visits:j+1}
  if(f.buildings.house===3&&!milestones.house)milestones.house={hours:elapsedHours,visits:j+1}
 }
 for(let j=0;j<times.length;j++){
  const now=times[j], investmentsBefore=operations.expand+operations.upgrade+operations.building
  e.settle(f,now)
  for(let i=0;i<f.unlocked;i++){
   const p=f.plots[i]
   if(p.crop&&e.plotPhase(p,now,i)!=='ready'){
    if(!p.watered&&!e.water(f,i,now))operations.care++
    for(let n=0;n<2;n++){const care=e.careNeeded(p,now,i);if(care==='weed'&&!e.weed(f,i,now))operations.care++;else if(care==='tend'&&!e.tend(f,i,now))operations.care++;else break}
   }
   if(e.plotPhase(p,now,i)==='ready') { const result=e.harvest(f,i,now);if('error'in result)throw Error(result.error);operations.harvest++ }
   if(f.plots[i].residue!=='none') e.clearPlot(f,i,now)
  }
  for(const c of e.CROPS){if(f.inventory[c.id]){e.sell(f,c.id,now);operations.sell++}while(!e.claimMastery(f,c.id)){ /* Claim every unlocked collection tier. */ } }
  e.claimDaily(f,now)
  while(!e.claimWeekly(f,now)){ /* Claim every reached weekly tier. */ }
  const preferred=chosen(0,now,j)
  const reserve=(n=f.unlocked)=>{return n*preferred.seed}
  const upgrade=()=>{for(let i=0;i<f.unlocked;i++)while(f.plots[i].landLevel<3&&!f.plots[i].crop&&f.coins>=e.landUpgradePrice(i,f.plots[i].landLevel)+reserve()) {if(e.upgradeLand(f,i))break;operations.upgrade++}}
  if(upgradeEarly)upgrade()
  while(f.unlocked<e.MAX_PLOTS&&f.coins>=e.unlockCost(f)+reserve(f.unlocked+1)) {if(e.unlockPlot(f))break;operations.expand++}
  if(upgradeEarly||f.unlocked===e.MAX_PLOTS)upgrade()
  if(f.unlocked===e.MAX_PLOTS&&f.plots.every(p=>p.landLevel===3))for(const b of coreBuildings)while(f.buildings[b.id]<3){if(e.upgradeBuilding(f,b.id))break;operations.building++}
  if(operations.expand+operations.upgrade+operations.building>investmentsBefore){feedback.investmentVisits++;feedback.longestGapVisits=Math.max(feedback.longestGapVisits,j-feedback.lastInvestment);feedback.lastInvestment=j;if(feedback.firstExpansionMinutes===null&&operations.expand)feedback.firstExpansionMinutes=(now-START)/MIN}
  record(now,j)
  if(f.unlocked===e.MAX_PLOTS&&f.plots.every(p=>p.landLevel===3)&&coreBuildings.every(b=>f.buildings[b.id]===3))return {pattern:pattern.name,upgradeEarly,elapsedHours:(now-START)/3600000,elapsedDays:(now-START)/DAY,visits:j+1,coins:f.coins,xp:f.xp,milestones,operations,cropCounts,feedback}
  for(let i=0;i<f.unlocked;i++)if(!f.plots[i].crop&&f.plots[i].residue==='none'){
   const c=chosen(i,now,j)
   if(!f.seeds[c.id]){if(e.buySeeds(f,c.id,1))continue;operations.buy++}
   const error=e.plant(f,i,c.id,now)
   if(error)throw Error(error)
   operations.plant++;cropCounts[c.id]=(cropCounts[c.id]??0)+1
   if(!f.plots[i].watered&&!e.water(f,i,now))operations.care++
  }
 }
 return {pattern:pattern.name,upgradeEarly,unfinished:true,land:f.unlocked,xp:f.xp,coins:f.coins,milestones}
}
const runs=[]
for(const p of patterns)for(const early of [false,true]){const r=analyse(p,early);runs.push(r);console.log(JSON.stringify(r))}
await mkdir(dirname(resultPath),{recursive:true})
await writeFile(resultPath,JSON.stringify({assumptions:'Normal initial resources; deterministic optimal crop selection for the next visit; actual care, weather, sales and milestone rules; manual actions are instantaneous. Excludes hired helper wages and travel, fertilizer, NPC visits, orders and workshop earnings. Estimates are not player statistics or a calendar gate.',costs,runs},null,2))
console.log(JSON.stringify({costs}))
