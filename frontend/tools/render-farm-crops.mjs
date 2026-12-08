// Requires Playwright + Chromium and the local Vite dev server; never opens the game or a user session.
import { writeFile, mkdir } from 'node:fs/promises'
import { resolve, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
const { chromium } = await import(process.env.FARM_PLAYWRIGHT_MODULE ?? 'playwright')
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const output = resolve(root, process.env.FARM_ART_OUTPUT ?? '../output/farm-crop-library60')
await mkdir(output, { recursive: true })
const browser = await chromium.launch({ executablePath: process.env.FARM_CHROME_PATH, args: ['--no-sandbox', '--enable-unsafe-swiftshader', '--use-angle=swiftshader-webgl'] })
try {
  const context = await browser.newContext({viewport:{width:1700,height:1200}})
  await context.route(url=>url.pathname.startsWith('/api/') || url.pathname==='/setup/status',route=>route.abort())
  await context.route('**/__farm-crop-art',route=>route.fulfill({contentType:'text/html',body:'<!doctype html><html><body style="margin:0;background:#f7f4e8"><canvas id="art"></canvas></body></html>'}))
  const page = await context.newPage()
  await page.goto(`${process.env.FARM_DEV_ORIGIN ?? 'http://localhost:3000'}/__farm-crop-art`)
  const { crops } = await page.evaluate(async()=>{
    const {cropArtwork}=await import('/tools/farm-crop-artwork.ts'),{CROPS,ADDED_CROP_IDS}=await import('/src/games/token-farm/crops.ts')
    window.art=cropArtwork(document.querySelector('canvas'))
    return {crops:CROPS.filter(c=>ADDED_CROP_IDS.includes(c.id))}
  })
  const images=[]
  for(const crop of crops) {
    const data=await page.evaluate(id=>window.art.render(id),crop.id)
    await writeFile(`${output}/${crop.id}.png`,Buffer.from(data.split(',')[1],'base64'))
    const stages=[]
    for(const phase of ['seed','sprout','young','flower','grown','ready'])stages.push(await page.evaluate(({id,phase})=>window.art.render(id,phase),{id:crop.id,phase}))
    images.push({...crop,stages})
  }
  await page.evaluate(images=>{
    window.art.dispose();document.body.innerHTML='<h1 style="margin:24px 36px;color:#536448;font:600 26px sans-serif">TOKEN 农场 · 新品种生长阶段</h1>'
    for(const item of images){const row=document.createElement('div');row.style.cssText='display:grid;grid-template-columns:140px repeat(6,1fr);align-items:center;gap:12px;padding:12px 36px;border-bottom:1px solid #d9ddca';row.innerHTML=`<strong style="font:600 20px sans-serif;color:#526548">${item.name}</strong>`+item.stages.map((src,i)=>`<div style="text-align:center"><img src="${src}" style="width:180px;height:180px;object-fit:contain"/><small style="display:block;color:#7d826b;font:14px sans-serif">${['播种','出苗','幼株','生长 / 花苞','膨大 / 初花','成熟'][i]}</small></div>`).join('');document.body.append(row)}
  },images)
  await page.screenshot({path:`${output}/growth-stages.png`,fullPage:true})
  await writeFile(`${output}/catalog.json`,JSON.stringify(crops,null,2))
  console.log(`Rendered ${crops.length} original crop illustrations and the growth contact sheet to ${output}`)
} finally {await browser.close()}
