import type { GateState, UpgradeType } from './types';

/** Derive the actual gate reward/penalty from its saved hit count. */
export function updateGateCharge(gate:GateState):void {
  if(!gate.positiveType)return;
  const progress=Math.max(0,Math.min(1,gate.shotCharge/Math.max(1,gate.shotChargeMax)));
  const positiveType=gate.positiveType,positiveAmount=gate.positiveAmount||0;
  if(progress<.5){
    gate.type=gate.baseType;
    const units=gate.baseType==='fireRateDown'?100:1;
    gate.amount=Math.min(gate.baseAmount,Math.ceil(gate.baseAmount*(1-progress*2)*units-1e-8)/units);
    gate.negative=true;
    gate.color=progress>=.25?0xffa94d:gate.baseColor;
    gate.label=gate.baseType==='fireRateDown'?`射速 -${Math.round(gate.amount*100)}%`:`${gate.baseLabel} -${gate.amount}`;
    return;
  }
  gate.type=positiveType;gate.negative=false;
  const isWeapon=positiveType.startsWith('weapon');
  const units=positiveType==='fireRate'?100:1;
  gate.amount=isWeapon?(progress>=1?positiveAmount:0):Math.floor(positiveAmount*(progress*2-1)*units+1e-8)/units;
  gate.color=gate.amount>0?0x4ade80:0xfacc15;
  if(progress>=1){gate.amount=positiveAmount;gate.label=gate.positiveLabel!;return;}
  if(isWeapon){gate.label=`武器净化 ${Math.floor(progress*100)}%`;return;}
  const names:Partial<Record<UpgradeType,string>>={damage:'火力',fireRate:'射速',crew:'咕嘎',multishot:'平行弹道',heal:'生命'};
  const value=gate.amount===0?'0':'+'+(positiveType==='fireRate'?gate.amount.toFixed(2).replace(/0$/,''):gate.amount);
  gate.label=`${names[positiveType]||gate.baseLabel} ${value}`;
}
