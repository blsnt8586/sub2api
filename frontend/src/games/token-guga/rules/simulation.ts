import { createCampaignState as createInitialState, updateTechRecoveryGates, CHAPTER_SPEED } from './campaign';
import { SQUAD_OFFSETS } from './squad';
import { WEAPON_ORDER, WEAPON_STATS, WEAPON_RANGE, techBeam } from './weapons';
import { boxContact, ovalContact } from './contact';
import { updateGateCharge } from './gates';
export { WEAPON_RANGE } from './weapons';
import type { EnemyState, GameState, GateState, HazardState, ObstacleState, UpgradeType, VehicleMode, WeaponType } from './types';

const TRACK_HALF_WIDTH = 2;
export const BULLET_SPEED = 32;
const GATE_CENTER_DEAD_ZONE = 0.32;
const GATE_POSITIVE_COLOR = 0x4ade80;
const GATE_NEUTRAL_COLOR = 0xfacc15;
const NEGATIVE_GATE_CONVERSION: Partial<Record<UpgradeType, UpgradeType>> = {
  damageDown: 'damage',
  fireRateDown: 'fireRate',
  crewDown: 'crew',
};
const PROJECTILE_WINDOW = Math.max(...Object.values(WEAPON_RANGE)) + 4;
const VEHICLE_SPEED: Record<VehicleMode, number> = {
  onFoot: 6.4,
  car: 9,
  minecart: 8.4,
  plane: 11,
  submarine: 7.2,
};

export function selectGateSide(pair: readonly GateState[], playerX: number): -1 | 1 {
  if (Math.abs(playerX) > GATE_CENTER_DEAD_ZONE) return playerX < 0 ? -1 : 1;
  const safeChoices = pair.filter((candidate) => !candidate.negative);
  if (safeChoices.length === 1) return safeChoices[0].side;
  return playerX < 0 ? -1 : 1;
}

export class GameSimulation {
  state: GameState;
  private desiredX = 0;
  private readonly previousEnemy = new WeakMap<EnemyState, { x:number; z:number }>();
  private beamFeedbackClock = 0;
  private beamChargeClock = 0;

  constructor(levelId = 1) {
    this.state = createInitialState(levelId);
  }

  start(): void {
    if (this.state.status === 'ready') this.state.status = 'running';
  }

  startLevel(levelId: number): void {
    this.state = createInitialState(levelId);
    this.desiredX = 0;
    this.state.status = 'running';
  }

  restart(levelId = this.state.levelId): void {
    this.startLevel(levelId);
  }

  setMove(normalizedX: number): void {
    this.desiredX = Math.max(-1, Math.min(1, normalizedX)) * TRACK_HALF_WIDTH;
  }

  update(dt: number): void {
    if (this.state.status !== 'running') return;
    const safeDt = Math.min(dt, 0.05);
    const { player } = this.state;
    player.crewCount = Math.max(1,Math.min(SQUAD_OFFSETS.length,Math.floor(player.crewCount)));
    this.state.events.length = 0;
    this.state.time += safeDt;
    this.state.comboTimer = Math.max(0, this.state.comboTimer - safeDt);
    if (this.state.comboTimer === 0) this.state.combo = 1;
    player.magnetTimer = Math.max(0, player.magnetTimer - safeDt);
    player.hitCooldown = Math.max(0,(player.hitCooldown??0)-safeDt);

    const boss = this.state.enemies.find((item) => item.boss && item.alive);
    const bossDistance = boss ? boss.z - player.z : Infinity;
    const chapterSpeed=CHAPTER_SPEED[Math.floor((this.state.levelId-1)/10)];
    const runSpeed = bossDistance <= 9 ? 0 : (bossDistance < 16 ? 1.15 : VEHICLE_SPEED[this.state.vehicle]) * chapterSpeed;
    const fromX = player.x, fromZ = player.z;
    player.z += runSpeed * safeDt;
    player.x += (this.desiredX - player.x) * Math.min(1, safeDt * 11);
    player.shotCooldown -= safeDt;

    this.resolveSegment();
    this.resolveGates(fromX, fromZ);
    this.updatePickups(safeDt, fromX, fromZ);
    this.resolveHazards();
    this.resolveObstacleCollisions(fromX, fromZ);
    this.updateEnemies(safeDt);
    this.autoFire();
    this.updateBullets(safeDt);
    this.updateTechBeam(safeDt);
    this.resolveEscapedEnemies();

    for (const enemy of this.state.enemies) enemy.hitFlash = Math.max(0, enemy.hitFlash - safeDt);
    for (const obstacle of this.state.obstacles) obstacle.hitFlash = Math.max(0, obstacle.hitFlash - safeDt);
    for (const gate of this.state.gates) gate.hitFlash = Math.max(0, gate.hitFlash - safeDt);
    this.state.bullets = this.state.bullets.filter((bullet) =>
      bullet.alive && Math.abs(bullet.z - player.z) < PROJECTILE_WINDOW,
    );

    if (player.hp <= 0) {
      player.hp = 0;
      this.state.status = 'lost';
    } else if (player.z >= this.state.levelEnd && !this.state.enemies.some(e => e.boss && e.alive)) {
      this.state.status = 'won';
      this.state.score += 1000;
    }
  }

  private resolveSegment(): void {
    const segment = this.state.segments.find((candidate, index) =>
      this.state.player.z >= candidate.startZ &&
      (this.state.player.z < candidate.endZ || index === this.state.segments.length - 1),
    );
    if (!segment || segment.id === this.state.currentSegmentId) return;
    this.state.currentSegmentId = segment.id;
    this.state.vehicle = segment.vehicle;
    this.state.events.push({
      type: 'segmentChanged',
      segmentId: segment.id,
      biome: segment.biome,
      vehicle: segment.vehicle,
      title: segment.title,
    });
  }

  private resolveGates(fromX: number, fromZ: number): void {
    const { player, gates } = this.state;
    for (const gate of gates) {
      if (gate.used || player.z < gate.z) continue;
      const pair = gates.filter((candidate) => candidate.pairId === gate.pairId);
      const chosenSide = selectGateSide(pair, player.z > fromZ && gate.z >= fromZ
        ? fromX + (player.x - fromX) * (gate.z - fromZ) / (player.z - fromZ) : player.x);
      const chosen = pair.find((candidate) => candidate.side === chosenSide);
      pair.forEach((candidate) => { candidate.used = true; });
      if (!chosen) continue;

      if (chosen.type === 'damage') player.damage += chosen.amount;
      if (chosen.type === 'fireRate') player.shotsPerSecond += chosen.amount;
      if (chosen.type === 'heal' && chosen.amount>0) player.hp = Math.min(player.maxHp, player.hp + 1);
      if (chosen.type === 'multishot') {
        player.projectileCount = Math.min(7, player.projectileCount + chosen.amount);
      }
      if (chosen.type === 'crew') {
        player.crewCount = Math.min(SQUAD_OFFSETS.length, player.crewCount + chosen.amount);
      }
      const weaponRewards:Partial<Record<UpgradeType,WeaponType>>={weaponRifle:'rifle',weaponGatling:'gatling',weaponShotgun:'shotgun',weaponTech:'tech'};
      const rewardWeapon=weaponRewards[chosen.type];
      if (rewardWeapon && chosen.amount>0) {
        if(WEAPON_ORDER.indexOf(rewardWeapon)>WEAPON_ORDER.indexOf(player.weapon)){
          player.weapon=rewardWeapon;
          // Existing projectiles retain their original weapon appearance and damage.
          player.shotCooldown=0;
          if(rewardWeapon==='tech')updateTechRecoveryGates(this.state);
        }
        player.damage += WEAPON_STATS[rewardWeapon].bonus;
        player.shotsPerSecond=Math.max(player.shotsPerSecond,rewardWeapon==='rifle'?4.8:6.4);
      }
      if (chosen.type === 'damageDown') player.damage = Math.max(4, player.damage - chosen.amount);
      if (chosen.type === 'fireRateDown') player.shotsPerSecond = Math.max(1, player.shotsPerSecond * (1 - chosen.amount));
      if (chosen.type === 'crewDown') player.crewCount = Math.max(1, player.crewCount - chosen.amount);
      this.state.score += chosen.negative ? -50 : 100;
      this.state.events.push({ type: 'gate', label: chosen.label, color: chosen.color, negative: chosen.negative });
      if(chosen.type==='fireRate' && !chosen.negative && chosen.amount>0)this.state.events.push({type:'fireRateBoost',x:player.x,amount:chosen.amount});
      if(chosen.type==='fireRateDown')this.state.events.push({type:'fireRatePenalty',x:player.x,amount:chosen.amount});
      break;
    }
  }

  private updatePickups(dt: number, fromX: number, fromZ: number): void {
    const { player } = this.state;
    for (const item of this.state.pickups) {
      if (item.collected) continue;
      const itemX = item.x, itemZ = item.z;
      const dz = item.z - player.z;
      if (!item.negative && player.magnetTimer > 0 && Math.abs(dz) < 6) {
        const pull = Math.min(1, dt * 8);
        item.x += (player.x - item.x) * pull;
        item.z += (player.z - item.z) * pull;
      }
      if (ovalContact(fromX - itemX, fromZ - itemZ, player.x - fromX - (item.x - itemX),
        player.z - fromZ - (item.z - itemZ), item.radius + .55, item.radius + .75) === Infinity) continue;
      item.collected = true;
      if(item.negative){
        player.damage=Math.max(4,player.damage-(3+Math.floor((this.state.levelId-1)/10)));
        this.state.events.push({type:'gate',label:'未净化道具 · 火力 -'+(3+Math.floor((this.state.levelId-1)/10)),color:0xff657b,negative:true});
        continue;
      }
      this.applyPickup(item);
      this.state.score += 125;
      this.state.events.push({ type: 'pickup', pickupId: item.id, pickupType: item.type, amount: item.amount });
    }
  }

  private applyPickup(item: GameState['pickups'][number]): void {
    const { player } = this.state;
    if (item.type === 'shield') player.shield = Math.min(1, player.shield + 1);
    if (item.type === 'heal') player.hp = Math.min(player.maxHp, player.hp + 1);
    if (item.type === 'magnet') player.magnetTimer = Math.max(player.magnetTimer, item.amount);
    if (item.type === 'bomb') { player.bombCharges=Math.min(3,(player.bombCharges||0)+1);return; }
  }

  /** Detonate one collected charge on demand; returns false when no charge is ready. */
  useBomb(): boolean {
    const {player,enemies,obstacles}=this.state;
    if(this.state.status!=='running'||(player.bombCharges||0)<=0)return false;
    player.bombCharges--;
    const radius=45,damage=player.damage*22;
    let enemiesHit=0,enemiesDefeated=0,obstaclesHit=0,obstaclesDestroyed=0;
    for(const enemy of enemies){
      if(!enemy.alive||(enemy.spawnAt??0)>player.z||enemy.z<player.z||enemy.z-player.z>radius)continue;
      enemiesHit++;const blastDamage=enemy.boss?Math.max(damage,enemy.maxHp*.3):enemy.hp;
      enemy.hp-=blastDamage;enemy.hitFlash=.3;
      if(enemy.hp<=0){enemiesDefeated++;this.defeatEnemy(enemy);}
      this.state.events.push({type:'enemyHit',enemyId:enemy.id,x:enemy.x,z:enemy.z,damage:blastDamage});
    }
    for(const obstacle of obstacles){
      if(!obstacle.alive||obstacle.z<player.z||obstacle.z-player.z>radius)continue;
      obstaclesHit++;obstacle.hp-=damage;obstacle.hitFlash=.25;
      if(obstacle.hp<=0){obstaclesDestroyed++;this.destroyObstacle(obstacle);}
    }
    this.state.events.push({type:'bombDetonated',x:player.x,z:player.z,damage,radius,targetsHit:enemiesHit+obstaclesHit,targetsDestroyed:enemiesDefeated+obstaclesDestroyed,enemiesHit,enemiesDefeated,obstaclesHit,obstaclesDestroyed});
    return true;
  }

  private resolveObstacleCollisions(fromX: number, fromZ: number): void {
    const { player } = this.state;
    for (const obstacle of this.state.obstacles) {
      if (!obstacle.alive) continue;
      if (boxContact(fromX - obstacle.x, fromZ - obstacle.z, player.x - fromX, player.z - fromZ,
        obstacle.radius + .32, obstacle.radius + .4) === Infinity) continue;
      obstacle.alive = false;
      const damage = obstacle.fatal ? player.hp + player.shield : obstacle.collisionDamage;
      this.state.events.push({
        type: 'obstacleCollision',
        obstacleId: obstacle.id,
        amount: damage,
        fatal: obstacle.fatal,
      });
      if (obstacle.fatal) {
        player.shield = 0;
        player.hp = 0;
      } else {
        this.damagePlayer(damage);
      }
    }
  }

  private updateEnemies(dt: number): void {
    const { player } = this.state;
    for (const enemy of this.state.enemies) {
      if (!enemy.alive) continue;
      if ((enemy.spawnAt ?? 0) > player.z) continue;
      let previous=this.previousEnemy.get(enemy);
      if(!previous){previous={x:enemy.x,z:enemy.z};this.previousEnemy.set(enemy,previous);}
      previous.x=enemy.x; previous.z=enemy.z;
      const dz = enemy.z - player.z;
      if (!enemy.boss&&enemy.speed > 0 && dz > 0.2 && dz < 11) enemy.z -= enemy.speed * dt;
      if (enemy.archetype === 'flyer') {
        enemy.x += Math.sin(this.state.time * 3.2 + enemy.movementPhase) * dt * 0.68;
        enemy.x = Math.max(-2.45, Math.min(2.45, enemy.x));
      }

      const touching = SQUAD_OFFSETS.slice(0,player.crewCount).some(member=>
        Math.abs(enemy.z-(player.z+member.z))<enemy.radius+.4 &&
        Math.abs(enemy.x-(player.x+member.x))<enemy.radius+.32);
      if (touching && enemy.boss) {
        // Boss duels hold the runner at the arena line; pressure comes from telegraphed skills.
        if(this.state.player.z>=enemy.z-8){this.damagePlayer(1);enemy.z += 1.8;}
      }
      if(enemy.boss)this.updateBossSkills(enemy,dt);
    }
  }

  private updateBossSkills(boss:EnemyState,dt:number):void{
    const player=this.state.player,chapter=Math.floor((this.state.levelId-1)/10),skillCount=chapter+1;
    const cooldown=Math.max(1.6,3.2-chapter*.4);
    boss.bossAttackFlash=Math.max(0,(boss.bossAttackFlash||0)-dt);
    // Clamp saved long cooldowns too, so resumed boss fights use the faster cadence.
    boss.bossSkillCooldown=Math.min(boss.bossSkillCooldown??cooldown,cooldown)-dt;
    if((boss.bossAttackCountdown??0)>0){
      boss.bossAttackCountdown=Math.max(0,(boss.bossAttackCountdown??0)-dt);
      // The final boss tracks the runner only during the early warning, then locks its target.
      if(boss.bossAttackSkill===5&&boss.bossAttackCountdown>.45)boss.bossAttackLanes=[player.x<-.45?0:player.x>.45?2:1];
      if(boss.bossAttackCountdown===0){
        const laneX=[-1.35,0,1.35],hit=(boss.bossAttackLanes||[]).some(i=>Math.abs(player.x-laneX[i])<.57);
        if(hit){
          let absorbed=false,crewLost=false,healthLost=false;
          if(player.shield>0){player.shield=0;absorbed=true;this.state.events.push({type:'shieldHit',absorbed:1,remaining:0,source:'collision'});}
          else if(player.crewCount>1){player.crewCount--;crewLost=true;}
          else{player.hp=Math.max(0,player.hp-1);healthLost=true;}
          this.state.events.push({type:'bossAttackHit',skill:boss.bossAttackSkill||1,absorbed,crewLost,healthLost});
        }
        boss.bossAttackFlash=.28;
        boss.bossSkillCooldown=cooldown;
      }
      return;
    }
    if(boss.z-player.z>16||boss.bossSkillCooldown>0)return;
    const skill=((boss.bossAttackSkill||0)%skillCount)+1;boss.bossAttackSkill=skill;
    const playerLane=player.x<-0.45?0:player.x>0.45?2:1;
    let lanes:number[];
    if(skill===1)lanes=[playerLane];
    else if(skill===2)lanes=[playerLane,playerLane===1?0:1];
    else if(skill===3)lanes=[0,2];
    else if(skill===4)lanes=[(playerLane+1)%3,(playerLane+2)%3];
    else lanes=[playerLane];
    boss.bossAttackLanes=lanes;boss.bossAttackCountdown=Math.max(.72,1.35-chapter*.11);
    const labels=['单点雷击','双线扫荡','两翼轰炸','交叉火网','追踪重击'];
    this.state.events.push({type:'bossAttackWarning',skill,lanes,label:labels[skill-1]});
  }

  /** Every survivor behind the defensive line costs one full cell, regardless of X. */
  private resolveEscapedEnemies(): void {
    const { player } = this.state;
    let escaped=0;
    for(const enemy of this.state.enemies){
      if(!enemy.alive||enemy.boss||(enemy.spawnAt??0)>player.z||enemy.z>=player.z-.8)continue;
      enemy.alive=false;
      escaped++;
    }
    if(escaped){
      // Escape penalties bypass shields and contact cooldown; no survivor is forgiven.
      const absorbed=Math.min(player.shield,escaped);
      if(absorbed){player.shield=0;this.state.events.push({type:'shieldHit',absorbed,remaining:0,source:'escape'});}
      const healthDamage=escaped-absorbed;
      player.hp=Math.max(0,player.hp-healthDamage);
      this.state.events.push({type:'playerHit',amount:escaped,healthDamage,source:'escape'});
    }
  }

  private damagePlayer(amount: number): void {
    const { player } = this.state;
    if ((player.hitCooldown??0)>0) return;
    player.hitCooldown=.45;
    amount=1;
    const absorbed = Math.min(player.shield, amount);
    if (absorbed > 0) {
      player.shield = 0;
      this.state.events.push({ type: 'shieldHit', absorbed, remaining: 0, source:'collision' });
    }
    const healthDamage = amount - absorbed;
    if (healthDamage <= 0) return;
    player.hp -= healthDamage;
    this.state.events.push({ type: 'playerHit', amount: healthDamage, source:'collision' });
  }

  private autoFire(): void {
    const { player } = this.state;
    if (player.shotCooldown > 0) return;
    const stats=WEAPON_STATS[player.weapon];
    if(player.weapon==='tech'){
      player.shotCooldown=1/Math.min(8,player.shotsPerSecond);
      this.state.events.push({type:'shot',x:player.x,z:player.z});
      return;
    }
    for (let memberIndex = 0; memberIndex < player.crewCount; memberIndex += 1) {
      const member = SQUAD_OFFSETS[memberIndex];
      const originX = player.x + member.x + .29;
      const originZ = player.z + 0.85 + member.z;
      const pellets=player.weapon==='shotgun'?5+(player.projectileCount-1)*2:player.projectileCount;
      for (let index = 0; index < pellets; index += 1) {
        const angle=player.weapon==='shotgun'?(index-(pellets-1)/2)/((pellets-1)/2)*.24:0;
        const offset = player.weapon==='shotgun'?0:(index - (player.projectileCount - 1) / 2) * .2;
        this.state.bullets.push({
          id: this.state.nextBulletId++,
          x: originX + offset,
          z: originZ,
          vx: Math.sin(angle)*BULLET_SPEED,
          vz: Math.cos(angle)*BULLET_SPEED,
          damage: player.damage*stats.damage,
          remainingRange: WEAPON_RANGE[player.weapon],
          alive: true,
          weapon:player.weapon,phase:this.state.nextBulletId*2.39996,
        });
      }
    }
    player.shotCooldown = 1 / (player.shotsPerSecond*stats.rate);
    this.state.events.push({ type: 'shot', x: player.x, z: player.z });
  }

  private updateTechBeam(dt:number):void {
    const {player}=this.state;
    if(player.weapon!=='tech'){this.beamFeedbackClock=0;this.beamChargeClock=0;return;}
    const beam=techBeam(player);
    const within=(x:number,z:number,radius=0)=>z>=beam.z&&z<=beam.z+beam.range&&Math.abs(x-beam.x)<=beam.halfWidth+radius;
    // Tech beams instantly complete every gate they touch, on the first contact frame.
    for(const gate of this.state.gates){
      if(gate.used||!gate.shootable||gate.shotCharge>=gate.shotChargeMax||!within(gate.x,gate.z,1.08))continue;
      gate.shotCharge=gate.shotChargeMax-1;
      this.chargeGate(gate);
    }
    this.beamFeedbackClock+=dt;
    // Count sustained contact in projectile-equivalent hits from the whole squad.
    this.beamChargeClock+=dt*Math.max(10,player.shotsPerSecond*player.crewCount);
    // Continuous damage is integrated in short ticks, independently of projectile cooldown.
    if(this.beamFeedbackClock<.08)return;
    const elapsed=this.beamFeedbackClock;this.beamFeedbackClock=0;
    const scale=(x:number)=>.22+.78*Math.pow(1-Math.min(1,Math.abs(x-beam.x)/beam.halfWidth),1.5);
    for(const enemy of this.state.enemies){
      if(!enemy.alive||(enemy.spawnAt??0)>player.z||!within(enemy.x,enemy.z,enemy.radius))continue;
      const damage=beam.dps*scale(enemy.x)*elapsed;
      enemy.hp-=damage;enemy.hitFlash=.12;
      this.state.events.push({type:'enemyHit',enemyId:enemy.id,x:enemy.x,z:enemy.z,damage});
      if(enemy.hp<=0)this.defeatEnemy(enemy);
    }
    for(const obstacle of this.state.obstacles){
      if(!obstacle.alive||!within(obstacle.x,obstacle.z,obstacle.radius))continue;
      const damage=beam.dps*scale(obstacle.x)*elapsed;obstacle.hp-=damage;obstacle.hitFlash=.12;
      this.state.events.push({type:'obstacleHit',obstacleId:obstacle.id,x:obstacle.x,z:obstacle.z,damage});
      if(obstacle.hp<=0)this.destroyObstacle(obstacle);
    }
    const pulses=Math.floor(this.beamChargeClock+1e-8);this.beamChargeClock-=pulses;
    for(let i=0;i<pulses;i++){
      for(const item of this.state.pickups){
        if(item.collected||!item.negative||!within(item.x,item.z,.3))continue;
        item.shotCharge=(item.shotCharge||0)+1;
        if(item.shotCharge>=(item.shotChargeMax||1)){
          item.negative=false;
          this.state.events.push({type:'gateCharged',gateId:item.id,label:'道具净化成功',color:GATE_POSITIVE_COLOR,converted:true,progress:1});
        }
      }
    }
  }

  private resolveHazards(): void {
    const { hazards, player } = this.state;
    const waves = new Map<number, HazardState[]>();
    for (const hazard of hazards) {
      if (hazard.resolved) continue;
      const wave = waves.get(hazard.waveId) ?? [];
      wave.push(hazard);
      waves.set(hazard.waveId, wave);
    }

    for (const [waveId, wave] of waves) {
      const lead = wave[0];
      const distance = lead.z - player.z;
      if (!lead.warned && distance <= 20) {
        wave.forEach((hazard) => { hazard.warned = true; });
        this.state.events.push({
          type: 'hazardWarning',
          waveId,
          label: lead.label,
          color: lead.color,
        });
      }
      if (player.z < lead.z) continue;

      wave.forEach((hazard) => { hazard.resolved = true; });
      const collision = wave.find((hazard) =>
        Math.abs(hazard.x - player.x) < hazard.radius + 0.32,
      );
      if (collision) {
        this.damagePlayer(collision.damage);
        this.state.events.push({
          type: 'hazardHit',
          waveId,
          x: collision.x,
          z: collision.z,
          amount: collision.damage,
          label: collision.label,
          color: collision.color,
        });
      } else {
        const score = 200;
        this.state.score += score;
        this.state.challengeDodges += 1;
        this.state.events.push({
          type: 'hazardAvoided',
          waveId,
          x: player.x,
          z: lead.z,
          score,
          color: 0xb9f34a,
        });
      }
    }
  }

  private nextGatePair(): GateState[] {
    const { gates, player } = this.state;
    let next: GateState | undefined;
    for (const g of gates) if (!g.used && g.z >= player.z-.5 && (!next || g.z<next.z)) next=g;
    return next ? gates.filter(g=>g.pairId===next.pairId && !g.used && g.shootable) : [];
  }

  private updateBullets(dt: number): void {
    const playerZ = this.state.player.z;
    const enemies = this.state.enemies.filter(e=>e.alive && (e.spawnAt??0)<=playerZ && e.z>=playerZ-3 && e.z<playerZ+PROJECTILE_WINDOW).sort((a,b)=>(a.z-a.radius)-(b.z-b.radius));
    const obstacles = this.state.obstacles.filter(o=>o.alive && o.z>=playerZ-3 && o.z<playerZ+PROJECTILE_WINDOW).sort((a,b)=>(a.z-a.radius)-(b.z-b.radius));
    const pickups=this.state.pickups.filter(p=>!p.collected&&p.negative&&p.z>=playerZ&&p.z<playerZ+PROJECTILE_WINDOW).sort((a,b)=>a.z-b.z);
    const gatePair = this.nextGatePair();
    for (const bullet of this.state.bullets) {
      if (!bullet.alive) continue;
      const x = bullet.x, z = bullet.z, speed = Math.hypot(bullet.vx, bullet.vz);
      const travel = speed ? Math.min(dt, Math.max(0, bullet.remainingRange) / speed) : 0;
      if (!speed || travel <= 0) {bullet.alive=false;continue;}
      const dx = bullet.vx * travel, dz = bullet.vz * travel, elapsedFraction=travel/dt;
      let selectedGate:GateState | undefined;
      let first = Infinity, obstacle: ObstacleState | undefined, enemy: EnemyState | undefined;
      let pickup: GameState['pickups'][number] | undefined, kind = '';
      // Ordered broad phase, then exact entry time. Cover wins exact ties.
      for (const o of obstacles) {
        if (o.z-o.radius-.2 > z+dz) break;
        if (!o.alive || o.z+o.radius+.2 < z) continue;
        const t = boxContact(x-o.x,z-o.z,dx,dz,o.radius+.2,o.radius+.2);
        if (t < first) { first=t; obstacle=o; kind='crate'; }
      }
      for (const e of enemies) {
        if (e.z-e.radius-.2 > z+dz) break;
        const prev=this.previousEnemy.get(e) ?? e;
        if (!e.alive || Math.max(prev.z,e.z)+e.radius+.2 < z) continue;
        const t = ovalContact(x-prev.x,z-prev.z,dx-(e.x-prev.x)*elapsedFraction,
          dz-(e.z-prev.z)*elapsedFraction,e.radius+.2,e.radius+.2);
        if (t < first) { first=t; enemy=e; kind='enemy'; }
      }
      for (const p of pickups) {
        if (p.z-.3 > z+dz) break;
        if (!p.negative || p.collected) continue;
        const t = ovalContact(x-p.x,z-p.z,dx,dz,.65,.3);
        if (t < first) { first=t; pickup=p; kind='pickup'; }
      }
      for (const gate of gatePair) {
        if(gate.shotCharge >= gate.shotChargeMax)continue;
        const t = boxContact(x-gate.x,z-gate.z,dx,dz,1.08,.25);
        if (t < first) { first=t; selectedGate=gate; kind='gate'; }
      }
      const fraction = Math.min(1, first);
      bullet.x += dx*fraction; bullet.z += dz*fraction;
      bullet.remainingRange -= speed*travel*fraction;
      if (!kind) { if (travel < dt || bullet.remainingRange <= 1e-8 || !speed) bullet.alive=false; continue; }
      if (kind === 'crate' && obstacle) {
        bullet.alive = false;
        obstacle.hp -= bullet.damage;
        obstacle.hitFlash = 0.1;
        this.state.events.push({
          type: 'obstacleHit',
          obstacleId: obstacle.id,
          x: bullet.x,
          z: bullet.z,
          damage: bullet.damage,
        });
        if (obstacle.hp <= 0) this.destroyObstacle(obstacle);
        continue;
      }

      if(kind === 'pickup' && pickup){
        bullet.alive=false;pickup.shotCharge=(pickup.shotCharge||0)+1;
        if(pickup.shotCharge>=(pickup.shotChargeMax||1)){
          pickup.negative=false;
          this.state.events.push({type:'gateCharged',gateId:pickup.id,label:'道具净化成功',color:GATE_POSITIVE_COLOR,converted:true,progress:1});
        }
        continue;
      }
      if (kind === 'gate' && selectedGate) {
        bullet.alive = false;
        this.chargeGate(selectedGate);
        continue;
      }

      if (!enemy) continue;

      bullet.alive = false;
      enemy.hp -= bullet.damage;
      enemy.hitFlash = 0.18;
      this.state.events.push({
        type: 'enemyHit',
        enemyId: enemy.id,
        x: bullet.x,
        z: bullet.z,
        damage: bullet.damage,
      });
      if (enemy.hp <= 0) this.defeatEnemy(enemy);
    }
  }

  private destroyObstacle(obstacle: ObstacleState): void {
    if (!obstacle.alive) return;
    obstacle.hp = 0;
    obstacle.alive = false;
    this.state.score += 120;
    this.state.events.push({
      type: 'obstacleDestroyed',
      obstacleId: obstacle.id,
      x: obstacle.x,
      z: obstacle.z,
    });
    this.applyObstacleReward(obstacle);
  }

  private applyObstacleReward(obstacle: ObstacleState): void {
    const { player } = this.state;
    const colors = {
      damage: 0xffd24a,
      fireRate: 0x67e8f9,
      crew: 0x93f65b,
      shield: 0x52a9ff,
    } as const;
    if (obstacle.rewardType === 'damage') player.damage += obstacle.rewardAmount;
    if (obstacle.rewardType === 'fireRate') player.shotsPerSecond += obstacle.rewardAmount;
    if (obstacle.rewardType === 'crew') {
      player.crewCount = Math.min(SQUAD_OFFSETS.length, player.crewCount + obstacle.rewardAmount);
    }
    if (obstacle.rewardType === 'shield') {
      player.shield = Math.min(1, player.shield + 1);
    }
    this.state.score += 80;
    this.state.events.push({
      type: 'obstacleReward',
      obstacleId: obstacle.id,
      label: obstacle.rewardLabel,
      color: colors[obstacle.rewardType],
    });
  }

  private chargeGate(gate: GateState): void {
    if (!gate.shootable || gate.used || gate.shotCharge >= gate.shotChargeMax) return;
    const wasNegative = gate.negative;
    const wasPositive = !gate.negative && gate.amount>0;
    gate.shotCharge = Math.min(gate.shotChargeMax, gate.shotCharge + 1);
    gate.hitFlash = 0.14;
    const progress = gate.shotCharge / gate.shotChargeMax;
    if(gate.positiveType){
      updateGateCharge(gate);
      this.state.events.push({type:'gateCharged',gateId:gate.id,label:gate.label,color:gate.color,converted:!wasPositive&&!gate.negative&&gate.amount>0,progress});
      return;
    }
    const convertedType = NEGATIVE_GATE_CONVERSION[gate.baseType];

    if (convertedType) {
      const signedAmount = gate.baseAmount * (progress * 2 - 1);
      if (signedAmount < -0.001) {
        gate.type = gate.baseType;
        gate.amount = this.roundGateAmount(gate.baseType, Math.abs(signedAmount));
        gate.negative = true;
        gate.color = progress >= 0.34 ? 0xffa94d : gate.baseColor;
      } else if (signedAmount > 0.001) {
        gate.type = convertedType;
        gate.amount = this.roundGateAmount(convertedType, signedAmount);
        gate.negative = false;
        gate.color = GATE_POSITIVE_COLOR;
      } else {
        gate.type = convertedType;
        gate.amount = 0;
        gate.negative = false;
        gate.color = GATE_NEUTRAL_COLOR;
      }
    } else {
      gate.amount = this.roundGateAmount(gate.baseType, gate.baseAmount * (1 + progress * 0.5));
      gate.negative = false;
      gate.color = gate.baseColor;
    }

    gate.label = this.formatGateLabel(gate);
    this.state.events.push({
      type: 'gateCharged',
      gateId: gate.id,
      label: gate.label,
      color: gate.color,
      converted: wasNegative && !gate.negative,
      progress,
    });
  }

  private roundGateAmount(type: UpgradeType, amount: number): number {
    if (type === 'crew' || type === 'crewDown') return amount <= 0 ? 0 : Math.max(1, Math.round(amount));
    if (type === 'fireRate' || type === 'fireRateDown') return Math.round(amount * 100) / 100;
    return Math.round(amount);
  }

  private formatGateLabel(gate: GateState): string {
    if (gate.amount <= 0) return `${gate.baseLabel} 已净化`;
    if (gate.type === 'fireRateDown') return `${gate.baseLabel} -${Math.round(gate.amount * 100)}%`;
    if (gate.type === 'fireRate') return `${gate.baseLabel} +${gate.amount.toFixed(2).replace(/0$/, '')}`;
    return `${gate.baseLabel} ${gate.negative ? '-' : '+'}${gate.amount}`;
  }

  private defeatEnemy(enemy: EnemyState): void {
    if (!enemy.alive) return;
    enemy.hp = 0;
    enemy.alive = false;
    if (!enemy.boss) {
      this.state.combo = this.state.comboTimer > 0 ? Math.min(99, this.state.combo + 1) : 1;
      this.state.comboTimer = 2.4;
      this.state.bestCombo = Math.max(this.state.bestCombo, this.state.combo);
      this.state.kills += 1;
    }
    this.state.score += Math.round((enemy.boss ? 500 : 75) * this.state.combo);
    this.state.events.push({
      type: 'enemyDefeated',
      enemyId: enemy.id,
      x: enemy.x,
      z: enemy.z,
      boss: enemy.boss,
      combo: this.state.combo,
    });
  }
}
