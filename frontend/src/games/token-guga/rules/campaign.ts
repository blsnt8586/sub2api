import { createInitialState as originalState } from './level';
import { SQUAD_OFFSETS } from './squad';
import { updateGateCharge } from './gates';
import type { GameState, GateState, EnemyState, ObstacleState, PickupState, UpgradeType, LevelId, PlayerState, WeaponType } from './types';

export const CAMPAIGN_DURATION = 36;
export const THEMES = ['晨光跨海桥', '暮色海湾', '霓虹海港', '极光长桥', '金色终点'];
export const CHAPTER_SPEED = [1,1.1,1.22,1.36,1.52] as const;
const MONSTER_HEALTH_SCALE = [1.25,1.45,1.7,2,2.4] as const;
export const PURIFICATION_HITS = {
  gate: [20,52,120,232,280],
  crew: [24,80,192,376,460],
  weapon: [24,72,168,328,400],
  pickup: [8,16,28,44,64],
} as const;
// Increase within each chapter, with reduced final-chapter purification pressure.
const GATE_HITS_PER_STAGE = {
  gate: [2,4,8,14,14],
  crew: [2,6,12,22,24],
  weapon: [2,6,10,18,20],
} as const;

export function carryBuild(state: GameState, previous: PlayerState): void {
  Object.assign(state.player, {
    x: previous.x, hp: previous.hp,
    weapon: previous.weapon, crewCount: Math.max(1,Math.min(SQUAD_OFFSETS.length,Math.floor(previous.crewCount))),
    damage: previous.damage, shotsPerSecond: previous.shotsPerSecond,
    projectileCount: previous.projectileCount, shield: Math.min(1,previous.shield), bombCharges:previous.bombCharges||0,
  });
  updateTechRecoveryGates(state);
}

/** Configure recovery choices at stage entry or when upgrading an old save. */
export function updateTechRecoveryGates(state:GameState):void {
  if(state.levelId<45)return;
  const layout=createCampaignState(state.levelId,state.player.weapon);
  for(const gate of state.gates){
    if(gate.used||gate.z<=state.player.z)continue;
    const fresh=layout.gates.find(g=>g.id===gate.id);
    if(!fresh||fresh.positiveType===gate.positiveType||!(fresh.positiveType==='weaponTech'||gate.positiveType==='weaponTech'))continue;
    const progress=Math.max(0,Math.min(1,gate.shotCharge/Math.max(1,gate.shotChargeMax)));
    Object.assign(gate,fresh,{shotCharge:Math.floor(progress*fresh.shotChargeMax)});
    updateGateCharge(gate);
  }
}

export function createCampaignState(stage: number,weapon:WeaponType='pistol'): GameState {
  stage = Math.max(1, Math.min(50, Math.round(stage)));
  const source = originalState((1 + Math.floor((stage - 1) / 10)) as LevelId);
  const chapter = Math.floor((stage - 1) / 10);
  const difficulty = (1 + (stage - 1) * .13) * [1,1.45,1.9,2.6,3.4][chapter];
  const bossStage = stage % 10 === 0;
  const healthScale = stage >= 5 ? 1.15 : 1;
  const enemies: EnemyState[] = [], obstacles: ObstacleState[] = [];
  const pickups: PickupState[] = [], gates: GateState[] = [];
  const count = 96 + (stage-1)*3 + chapter*42;
  const packs = 20 + chapter*3, columns = [3,4,4,5,5][chapter];
  // Every ten stages changes the enemy mix and pressure profile, so chapters play differently.
  const archetypes = ([
    ['grunt','grunt','grunt','sprinter','tank','flyer'],
    ['sprinter','sprinter','grunt','flyer','tank','sprinter'],
    ['tank','grunt','tank','flyer','sprinter','tank'],
    ['flyer','flyer','sprinter','tank','grunt','flyer'],
    ['tank','sprinter','flyer','tank','sprinter','flyer'],
  ] as const)[chapter];
  // Seeded irregular groups: preserve the row cap without forming a rigid grid.
  function addPack(wave: number, size: number, startZ: number): void {
    let seed=(stage*104729+wave*7919)>>>0;
    const random=()=>{seed=(seed+0x6d2b79f5)>>>0;let t=seed;t=Math.imul(t^(t>>>15),t|1);t^=t+Math.imul(t^(t>>>7),t|61);return ((t^(t>>>14))>>>0)/4294967296;};
    // Guide compact groups across the road gradually, instead of centring every wave.
    const sweepWidth=columns===3?1.32:columns===4?1.15:.98;
    const center=Math.sin(stage*2.399963+wave*.58)*sweepWidth+(random()-.5)*.08;
    let row=0,col=0,rowCount=0,rowZ=0,rowX=0,spacing=0,reverse=false;
    for (let index=0;index<size;index++) {
      if(col>=rowCount){
        if(index>0){row++;rowZ+=.95+random()*.15;}
        rowCount=Math.min(size-index,columns-(row>0&&random()<.35?1:0));col=0;
        rowX=(random()-.5)*.28;spacing=.53+random()*.08;reverse=random()<.5;
      }
      const archetype = archetypes[(wave + row + col + stage) % archetypes.length];
      const previousHp = Math.round(({grunt:9,sprinter:10,tank:25,flyer:11}[archetype]) * 1.4 * Math.pow(difficulty,2.05));
      const tunedHp = Math.round(Math.round(previousHp * MONSTER_HEALTH_SCALE[chapter] * (archetype==='tank'?1.15:1))*.9);
      const chapterHp = chapter===4?Math.round(tunedHp*.8):tunedHp;
      const hp = Math.round(Math.max(1,Math.round(chapterHp*.8))*healthScale);
      const slot=reverse?rowCount-1-col:col;
      const x = center+rowX+(slot-(rowCount-1)/2)*spacing+(random()-.5)*.11;
      const z = startZ+rowZ+(index===0?0:.06+random()*.58);
      enemies.push({id:stage * 10000 + enemies.length,x,
        z, hp,maxHp:hp,spawnAt:0,packId:wave,packRow:row,
        speed:archetype === 'sprinter' ? (chapter===1?2.2:chapter===4?2:1.4) : archetype==='flyer'&&chapter>=3?1.05:.4,
        radius:archetype === 'tank' ? .38 : .29,
        damage:(archetype === 'tank' ? 12 : 8) + chapter * 2,
        boss:false,archetype,altitude:archetype==='flyer' ? .7 : 0,
        movementPhase:random()*Math.PI*2,alive:true,hitFlash:0});
      col++;
    }
  }
  for (let wave=0;wave<packs;wave++) {
    const size=Math.floor(count/packs)+(wave<count%packs?1:0);
    addPack(wave,size,48+wave*((bossStage?156:136)/(packs-1)));
  }
  // The final stage adds a visible, tightly packed monster tide before the boss.
  if(stage===50)for(let i=0;i<4;i++)addPack(packs+i,20+i*4,[174,184,194,204][i]);
  // Non-boss stages end in three visible clusters, instead of a point-blank spawn.
  // They already exist down the road and can be hit as soon as bullets reach them.
  if (!bossStage) for(let i=0;i<3;i++)addPack(packs+i,6+chapter,[197,211,225][i]);
  if (bossStage) {
    const hp = Math.round(Math.round(180 * Math.pow(1+stage*.13,3.4)*[18,36,70,125,220][chapter])*healthScale);
    enemies.push({id:stage*10000+999,x:0,z:224,hp,maxHp:hp,speed:.15,radius:1.35,
      damage:16,boss:true,archetype:'boss',altitude:0,movementPhase:0,alive:true,hitFlash:0,bossSkillCooldown:2.4,bossAttackCountdown:0,bossAttackLanes:[],bossAttackSkill:0});
  }
  // Unlocks spaced across the campaign; normal damage and rate remain repeatable.
  const damage = {type:'damage' as UpgradeType,amount:3+chapter,label:'火力 +'+(3+chapter),color:0x7fe6f1};
  const rate = {type:'fireRate' as UpgradeType,amount:.2,label:'射速 +0.20',color:0x9de47b};
  const crew = {type:'crew' as UpgradeType,amount:1,label:'咕嘎 +1',color:0x66e7db};
  const multi = {type:'multishot' as UpgradeType,amount:1,label:'平行弹道 +1',color:0xc9a8ff};
  const negative = {type:'damageDown' as UpgradeType,amount:3+chapter,label:'火力 -'+(3+chapter),color:0xff657b};
  const rateDown = {type:'fireRateDown' as UpgradeType,amount:.2+chapter*.025,label:'射速 -'+Math.round((.2+chapter*.025)*100)+'%',color:0xff657b};
  const crewDown = {type:'crewDown' as UpgradeType,amount:1,label:'咕嘎 -1',color:0xff657b};
  const main = [stage % 3 === 1 ? crew : damage, stage % 8 === 0 ? multi : rate, damage, rate];
  if (stage >= 5 && stage <= 7) main[2] = {type:'weaponRifle',amount:1,label:'突击步枪强化',color:0x8bbbfa};
  if (stage >= 20 && stage <= 22) main[2] = {type:'weaponGatling',amount:1,label:'加特林强化',color:0xffc174};
  if (stage >= 33 && stage <= 35) main[2] = {type:'weaponShotgun',amount:1,label:'霰弹枪强化',color:0xffa069};
  if (stage >= 45 && stage <= 47 && weapon!=='tech') main[2] = {type:'weaponTech',amount:1,label:'科技光柱强化',color:0x60a5ff};
  if(stage>45&&weapon!=='tech'){
    const tech={type:'weaponTech' as UpgradeType,amount:1,label:'科技光柱强化',color:0x60a5ff};
    main[0]=tech;main[2]=tech;
  }
  for (let i=0; i<4; i++) {
    const alternate = i === 0 ? rate : i === 1 ? damage : i === 2 ? crew : damage;
    [main[i],alternate].forEach((o,k)=>{
      const side = (k === ((stage+i)%2) ? -1 : 1) as -1|1;
      const penalty = o.type==='crew'?crewDown:o.type==='fireRate'?rateDown:negative;
      const kind=o.type==='crew'?'crew':o.type.startsWith('weapon')?'weapon':'gate';
      const shotChargeMax=stage<=3
        ? (kind==='crew'?[8,10,12]:[6,8,10])[stage-1]
        : PURIFICATION_HITS[kind][chapter]+GATE_HITS_PER_STAGE[kind][chapter]*((stage-1)%10);
      gates.push({id:stage*100+i*2+k,pairId:i,side,x:side*1.4,z:[28,83,139,193][i],
        ...penalty,negative:true,used:false,baseType:penalty.type,baseAmount:penalty.amount,
        baseLabel:penalty.label.replace(/\s[+-][\d.]+$/,''),baseColor:penalty.color,
        positiveType:o.type,positiveAmount:o.amount,positiveLabel:o.label,
        shootable:true,shotCharge:0,shotChargeMax,hitFlash:0});
    });
  }
  for (let i=0;i<3;i++) {
    const hp = Math.round((15+i*8)*difficulty);
    obstacles.push({id:stage*100+i,x:i%2?1.6:-1.6,z:48+i*66,hp,maxHp:hp,
      radius:.55,collisionDamage:1,fatal:false,alive:true,hitFlash:0,
      label:['补给箱','护盾箱','能量舱'][i],rewardType:i===0?'damage':'shield',
      rewardAmount:i===0?3+chapter:1,rewardLabel:i===0?'火力 +'+(3+chapter):'护盾 +1'});
  }
  for(let i=0;i<6;i++)pickups.push({id:stage*10+i,x:i%2?1.35:-1.35,z:45+i*34,
    type:['shield','magnet','bomb','magnet','shield','bomb'][i] as PickupState['type'],
    amount:i===1?12:i===3?10:1,radius:.75,collected:false,negative:true,shotCharge:0,shotChargeMax:PURIFICATION_HITS.pickup[chapter]});
  // One life cell, once every four stages. No automatic healing on crossing a line.
  if(stage%4===0)pickups.push({id:stage*10+6,x:0,z:162,type:'heal',amount:1,radius:.75,collected:false,negative:true,shotCharge:0,shotChargeMax:PURIFICATION_HITS.pickup[chapter]});
  return {...source,levelId:stage as LevelId,status:'ready',time:0,score:0,
    levelEnd:230,enemies,obstacles,pickups,gates,hazards:[],
    segments:[{id:1,startZ:0,endZ:231,biome:'surface',vehicle:'onFoot',title:THEMES[chapter]}],
    currentSegmentId:1,vehicle:'onFoot',
      player:{...source.player,hp:4,maxHp:4,shield:0,shieldMax:1,bombCharges:0,damage:12,shotsPerSecond:4.8,weapon},
    bullets:[],events:[]};
}
