import type { PlayerState, WeaponType } from './types';

export const WEAPON_ORDER: WeaponType[] = ['pistol','rifle','gatling','shotgun','tech'];
export const WEAPON_STATS = {
  pistol: { name:'轻型手枪', damage:1, rate:1, range:24, bonus:0 },
  rifle: { name:'突击步枪', damage:1.5, rate:1.1, range:32, bonus:9 },
  gatling: { name:'旋转加特林', damage:1.9, rate:1.4, range:36, bonus:15 },
  shotgun: { name:'裂阵霰弹枪', damage:2.7, rate:.65, range:34, bonus:22 },
  tech: { name:'蓝束科技枪', damage:4.5, rate:1, range:45, bonus:32 },
} as const;
export const WEAPON_RANGE = Object.fromEntries(WEAPON_ORDER.map(w=>[w,WEAPON_STATS[w].range])) as Record<WeaponType,number>;

/** The renderer and damage calculation share the exact same beam footprint. */
export function techBeam(player:PlayerState) {
  return { x:player.x+.29, z:player.z+.85, range:WEAPON_RANGE.tech,
    halfWidth:1.45+(player.projectileCount-1)*.1,
    dps:player.damage*player.shotsPerSecond*WEAPON_STATS.tech.damage*player.crewCount };
}
