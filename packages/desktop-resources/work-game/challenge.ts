interface ChallengeCommand { rulesVersion:number; id:string; revision:number; action:string; target:number; value:number; level:number }
interface ShopCustomer { id:number;arrival:number;patience:number;wants:number[];packed:number[];status:string }
interface FactoryTile {kind:string;direction:number;parts:{product:number;stage:number;wait:number}[];blocked:string}
interface GardenPlot {crop:number;growth:number;needed:number;previous:number}
interface ChallengeState {
 id:string;revision:number;rulesVersion:number;key:string;level:number;phase:string;score:number;
 mine?:MineState['round'];
 shop?:{phase:string;level:number;beat:number;stock:number[];customers:ShopCustomer[];served:number;lost:number;score:number;restocks:number;last:string};
 factory?:{phase:string;level:number;tick:number;limit:number;budget:number;tiles:FactoryTile[];input:number[];produced:number;delivered:number[];used:number;score:number};
 garden?:{phase:string;level:number;day:number;labor:number;watered:boolean;weather:boolean[];plots:GardenPlot[];inventory:number[];orders:{crop:number;due:number;status:string}[];score:number;delivered:number;last:string};
 records:{key:string;level:number;best:number;completions:number}[];
}
let challengeOpen=false, challengeTarget=0;
const productNames:[string,string][]=[["Bread","面包"],["Fruit","水果"],["Milk","牛奶"]];
const cropNames:[string,string][]=[["Wheat","小麦"],["Carrot","胡萝卜"],["Tomato","番茄"]];
const challengeNames:Record<string,[string,string]>={mine:["Mine expedition","矿场探索"],factory:["Little production line","小小流水线"],farm:["Six-day harvest","六日菜篮"],"convenience-store":["Evening rush","晚高峰值班"]};
const levelNames:Record<string,[string,string][]>= {
 mine:mineLevels,
 factory:[["First split","第一次分流"],["Route around the wall","绕过障碍"],["Compact workshop","紧凑车间"]],
 farm:[["Sunny week","晴天菜篮"],["Rain before rush orders","雨天急单"],["Crop rotation","轮作挑战"]],
 "convenience-store":[["Quick orders","单件快单"],["Full baskets","双件大单"],["Concentrated demand","集中客流"]],
};
const isChallengeEnded=(s?:ChallengeState)=>!!s&&["completed","returned","failed","exhausted","abandoned"].includes(s.phase);
async function sendChallenge(action:string,target=challengeTarget,value=0,chosenLevel?:number){
 if(sending||state.paused||state.challengeBusy)return;
 const s=state.challenge;
 const level=chosenLevel??Number(document.querySelector<HTMLSelectElement>('#challenge-level')!.value);
 await send({id:'',revision:'',action:'challenge',name:'',status:'',label:'',slot:0},'challenge',0,{
  rulesVersion:1,id:s?.id??'',revision:s?.revision??0,action,target,value,level,
 });
 for(let i=0;state.challengeBusy&&i<150;i++) {await new Promise(resolve=>setTimeout(resolve,20));await sync().catch(()=>{});}
 renderControls();world.refresh();
}
function challengeSelect(index:number){challengeTarget=index;renderChallenge();world.refresh()}
function challengeButton(action:string,en:string,zh:string,enabled:boolean,value=0,target=challengeTarget){
 const b=document.createElement('button');b.textContent=text(en,zh);b.dataset.action=action;b.dataset.value=String(value);
 b.disabled=!enabled||sending||state.paused||state.challengeBusy;
 b.onclick=()=>void sendChallenge(action,target,value);return b;
}
function renderChallenge(){
 const entry=document.getElementById('challenge-entry')!,open=document.querySelector<HTMLButtonElement>('#challenge-open')!;
 entry.hidden=state.scene==='market';
 open.textContent=challengeOpen?text('Back to jobs','返回日常'):text(...(challengeNames[state.scene]??['Play','自由开局']));
 open.disabled=!!round||sending||state.challengeBusy||!world.ready;
 document.getElementById('challenge-panel')!.hidden=!challengeOpen||state.scene==='mine';
 document.getElementById('actions')!.hidden=challengeOpen;
 const s=state.challenge;
 const retry=document.querySelector<HTMLButtonElement>('#challenge-retry')!;retry.hidden=!challengeOpen||!state.challengeError;retry.textContent=text('Retry saved game','重试读取存档');retry.disabled=sending||state.challengeBusy||state.paused;
 const records=document.getElementById('challenge-records')!;records.hidden=!challengeOpen;
 records.textContent=state.challengeError?text('Could not read or save this game. Retry to reconcile saved progress.','读取或保存失败，请重试核对存档。'):
 text('Challenge book · ','挑战册 · ')+(s?.records.length?s.records.map(r=>`${text(...levelNames[state.scene][r.level])}: ${r.best} ${text('best','最高分')} / ${r.completions} ${text('finishes','次完成')}`).join(' · '):text('No records yet. Progress is saved automatically.','暂无纪录。局面自动保存，可随时回来继续。'));
 if(!challengeOpen||state.scene==='mine')return;
 const ended=isChallengeEnded(s),ready=s?.phase==='ready',paused=s?.phase==='paused',playing=s?.phase==='playing',setup=s?.phase==='setup';
 const level=document.querySelector<HTMLSelectElement>('#challenge-level')!;
 options(level,levelNames[state.scene].map((name,i)=>[String(i),text(...name)]));level.setAttribute('aria-label',text('Challenge','挑战关卡'));level.disabled=!(ready||ended);if(s&&!ready&&!ended)level.value=String(s.level);
 const targets=document.querySelector<HTMLSelectElement>('#challenge-target')!;
 targets.setAttribute('aria-label',text('Selected object','选中对象'));
 const buttons=document.getElementById('challenge-actions')!;
 const active=!!playing&&!paused;
 const controls:HTMLButtonElement[]=[challengeButton('start',ended?'Play again':'Start challenge',ended?'再开一局':'开始挑战',!!ready||ended)];
 let status='',guide='',result='',details='';
 if(paused)result=text('Paused. Continue when ready.','已暂停，准备好后点击继续。');
 if(ended)result=text(`Finished · ${s!.score} points. Try another plan or another challenge.`,`本局结束 · ${s!.score} 分。可以改用另一种方案，或选择其他关卡。`);
 if(state.scene==='convenience-store'){
  const r=s?.shop;
  guide=text('Two trays, shelf capacity 6. Pack costs 1 beat, checkout 1, restock up to 3 units costs 3. Preview the next two arrivals; serve before patience runs out. Plan at your own pace.','两个托盘、货架容量 6。配一件耗 1 拍、收银 1 拍、补同类最多 3 件耗 3 拍。预告后两位顾客；耐心耗尽就离店，思考不限时。');
  status=r?text(`Beat ${r.beat} · Served ${r.served}/8 · Lost ${r.lost} · Stock `,`第 ${r.beat} 拍 · 已服务 ${r.served}/8 · 流失 ${r.lost} · 库存 `)+r.stock.map((n,i)=>`${text(...productNames[i])} ${n}`).join(' / '):'';
  const waiting=r?.customers.filter(c=>c.status==='waiting')??[];
  options(targets,waiting.map(c=>[String(c.id),`${text('Customer','顾客')} ${c.id+1} · ${text('Patience','耐心')} ${c.patience}`]));
  if(!waiting.some(c=>c.id===challengeTarget)&&waiting.length)challengeTarget=waiting[0].id;targets.value=String(challengeTarget);
  const customer=waiting.find(c=>c.id===challengeTarget);
  details=(customer?text('Selected order: ','当前订单：')+customer.wants.map((n,i)=>n?`${text(...productNames[i])} ${customer.packed[i]}/${n}`:'').filter(Boolean).join(' / '):'')+text(' · Next: ',' · 后续：')+(r?.customers.filter(c=>c.status==='upcoming').slice(0,2).map(c=>`#${c.id+1} +${c.arrival-(r?.beat??0)} ${text('beats','拍')} · `+c.wants.map((n,i)=>n?`${text(...productNames[i])}×${n}`:'').filter(Boolean).join('/')).join('; ')??'');
  for(let i=0;i<3;i++){
   if(setup){controls.push(challengeButton('stock',`${text(...productNames[i])} −`,`${text(...productNames[i])} −`,!!r&&r.stock[i]>0,r?Math.max(0,r.stock[i]-1):0,i));controls.push(challengeButton('stock',`${text(...productNames[i])} +`,`${text(...productNames[i])} +`,!!r&&r.stock.reduce((a,b)=>a+b,0)<6,r?Math.min(6,r.stock[i]+1):0,i));}
   else {
    controls.push(challengeButton('pack',`Pack ${productNames[i][0]}`,`配${productNames[i][1]}`,active&&!!customer&&!!r&&r.stock[i]>0&&customer.packed[i]<customer.wants[i],i));
    controls.push(challengeButton('restock',`Restock ${productNames[i][0]}`,`补${productNames[i][1]}`,active&&!!r&&r.stock.reduce((a,b)=>a+b,0)<6,0,i));
   }
  }
  controls.push(challengeButton('open','Open shop','开门营业',!!setup),challengeButton('checkout','Checkout','收银',active&&!!customer&&customer.packed.every((v,i)=>v===customer.wants[i])),challengeButton('wait','Wait 1 beat','等待 1 拍',active));
  if(ended&&r)result+=text(` ${r.served} served, ${r.lost} left; ${r.restocks} restocks cost ${r.restocks*3} beats.`,` 服务 ${r.served} 人，流失 ${r.lost} 人；补货 ${r.restocks} 次占用 ${r.restocks*3} 拍。`);
 }else if(state.scene==='farm'){
  const r=s?.garden;
  guide=text('Six game days, 3 labor/day. Plant or harvest: 1 labor; water all beds: 1. Rain waters for free. End day to grow; harvest the next day. Deliver before deadlines. Level 3 adds rotation penalties.','六个游戏日，每日 3 劳力。播种或收获耗 1，浇全部田耗 1；雨天自动浇水。日终生长、次日收获，截止前交单。第三关连续同种作物多需一天。');
  status=r?text(`Day ${r.day}/6 · Labor ${r.labor}/3 · ${r.weather[r.day-1]?'Rain':'Sun'} · Delivered ${r.delivered}/3 · Harvest `,`第 ${r.day}/6 日 · 劳力 ${r.labor}/3 · ${r.weather[r.day-1]?'雨天':'晴天'} · 交付 ${r.delivered}/3 · 收成 `)+r.inventory.map((n,i)=>`${text(...cropNames[i])} ${n}`).join(' / '):'';
  options(targets,[0,1,2].map(i=>[String(i),`${text('Plot','地块')} ${i+1}`]));targets.value=String(challengeTarget);
  const plot=r?.plots[challengeTarget];
  details=(plot&&plot.crop>=0?`${text(...cropNames[plot.crop])} ${plot.growth}/${plot.needed} · `:'')+(r?.orders.map(o=>`${text(...cropNames[o.crop])}: ${text('day','第')}${o.due} ${o.status==='delivered'?text('delivered','已交付'):o.status==='missed'?text('missed','已错过'):text('due','日截止')}`).join(' / ')??'');
  cropNames.forEach((name,i)=>controls.push(challengeButton('plant',`Plant ${name[0]}`,`种${name[1]}`,active&&!!r&&r.labor>0&&plot?.crop===-1,i)));
  controls.push(challengeButton('harvest','Harvest','收获',active&&!!r&&r.labor>0&&!!plot&&plot.crop>=0&&plot.growth>=plot.needed),challengeButton('water','Water all','浇全部田',active&&!!r&&r.labor>0&&!r.watered&&!r.weather[r.day-1]));
  r?.orders.forEach((o,i)=>controls.push(challengeButton('deliver',`Deliver ${cropNames[o.crop][0]}`,`交付${cropNames[o.crop][1]}`,active&&o.status==='open'&&r.inventory[o.crop]>0,0,i)));
  controls.push(challengeButton('endDay','End this day','结束今天',active));
  if(ended&&r)result+=text(` ${r.delivered}/3 orders delivered. Missed deadlines: ${r.orders.filter(o=>o.status==='missed').length}.`,` 完成 ${r.delivered}/3 单，错过 ${r.orders.filter(o=>o.status==='missed').length} 单截止日。`);
 }else if(state.scene==='factory'){
  const r=s?.factory;
  guide=text('Route A: press → exit; B: press → assembler → exit. Splitters send A straight, B clockwise. Arrows show outputs. Place/rotate before testing; reset keeps the layout. Each step advances one beat.','A：压制→出口；B：压制→装配→出口。分流器让 A 直行、B 顺时针转向。箭头为出料方向。试运行前布置，重置保留布局；每次推进一拍。');
  status=r?text(`Beat ${r.tick}/${r.limit} · Delivered A ${r.delivered[0]}/3, B ${r.delivered[1]}/3 · Tiles ${r.used}/${r.budget}`,`第 ${r.tick}/${r.limit} 拍 · 交付 A ${r.delivered[0]}/3，B ${r.delivered[1]}/3 · 占地 ${r.used}/${r.budget}`):'';
  options(targets,Array.from({length:30},(_,i)=>[String(i),`${i%6+1},${Math.floor(i/6)+1} · ${factoryLabel(r?.tiles[i].kind??'empty')}`]));targets.value=String(challengeTarget);
  const editable=active&&r?.tick===0&&!['source','exit','wall'].includes(r.tiles[challengeTarget]?.kind);
  for(const [action,en,zh] of [['belt','Belt →','传送带 →'],['press','Press →','压制台 →'],['assembler','Assembler →','装配台 →'],['splitter','Splitter →↓','分流器 →↓'],['buffer','Buffer →','缓冲区 →'],['rotate','Rotate','旋转'],['erase','Remove','移除']])controls.push(challengeButton(action,en,zh,!!editable));
  controls.push(challengeButton('step','Step 1 beat','推进 1 拍',active),challengeButton('reset','Reset trial','重置试运行',(active||ended)&&!!r&&r.tick>0));
  details=text('Input sequence: ','原料顺序：')+(r?.input.map(v=>v===0?'A':'B').join(' → ')??'');
  const tile=r?.tiles[challengeTarget];if(tile?.blocked)status+=` · ${blockLabel(tile.blocked)}`;
  if(ended&&r)result+=text(` ${r.tick} beats; ${r.used} tiles. Reset trial to refine this layout.`,` 用时 ${r.tick} 拍，占地 ${r.used} 格。可重置试运行，继续改进当前布局。`);
 }
 controls.push(challengeButton(paused?'resume':'pause',paused?'Continue':'Pause',paused?'继续':'暂停',active||!!setup||!!paused),challengeButton('abandon','End challenge','结束本局',active||!!setup||!!paused));
 // Keep existing button nodes during native replies so keyboard focus survives.
 if(buttons.childElementCount!==controls.length)buttons.replaceChildren(...controls);
 else controls.forEach((fresh,i)=>{const b=buttons.children[i] as HTMLButtonElement;b.textContent=fresh.textContent;b.dataset.action=fresh.dataset.action;b.dataset.value=fresh.dataset.value;b.disabled=fresh.disabled;b.onclick=fresh.onclick;});
 document.getElementById('challenge-guide')!.textContent=guide;
 document.getElementById('challenge-status')!.textContent=status||text('Choose a challenge. Your progress is saved automatically.','选择关卡开始，进度会自动保存。');
 document.getElementById('challenge-result')!.textContent=result;
 document.getElementById('challenge-details')!.textContent=details;
}
function factoryLabel(kind:string){const labels:Record<string,[string,string]>={empty:['Empty','空地'],source:['Input','进料'],exit:['Output','出货'],wall:['Wall','障碍'],belt:['Belt','传送带'],press:['Press','压制'],assembler:['Assembly','装配'],splitter:['Split','分流'],buffer:['Buffer','缓冲']};return text(...(labels[kind]??['','']))}
function blockLabel(kind:string){const labels:Record<string,[string,string]>={processing:['Processing','加工中'],noRoute:['No output route','缺少出料路线'],wrongStage:['Wrong processing stage','工序不匹配'],downstream:['Downstream blocked','下游堵塞']};return text(...labels[kind])}
function drawChallenge(w:WorkWorld){
 const layer=w.add.container(0,0).setDepth(1000);w.objects.push(layer);
 layer.add(w.add.graphics().fillStyle(state.dark?0x182830:0xf1eadb).fillRect(-1200,-800,3000,2000));
 const ink=state.dark?'#f4efdf':'#263d40';
 const label=(x:number,y:number,content:string,size=15)=>{const t=w.add.text(x,y,content,{fontFamily:'system-ui,sans-serif',fontSize:`${size}px`,color:ink,resolution:2,wordWrap:{width:150},align:'center'}).setOrigin(.5);layer.add(t);return t};
 const box=(x:number,y:number,width:number,height:number,index:number,fill:number)=>{const g=w.add.graphics().fillStyle(state.dark&&fill===0x9bbdab?0x345560:fill).fillRoundedRect(x-width/2,y-height/2,width,height,8).lineStyle(index===challengeTarget?3:1,index===challengeTarget?0xc58c38:0x879790).strokeRoundedRect(x-width/2,y-height/2,width,height,8);layer.add(g);layer.add(w.add.zone(x,y,width,height).setInteractive({useHandCursor:true}).setData('challengeTarget',index))};
 const s=state.challenge;
 label(288,24,text(...challengeNames[state.scene]),20).setWordWrapWidth(520);
 if(s?.shop){const r=s.shop;
  productNames.forEach((n,i)=>{box(112+i*174,78,158,64,-1,0x9bbdab);label(112+i*174,78,`${text(...n)} × ${r.stock[i]}`)});
  const waiting=r.customers.filter(c=>c.status==='waiting');waiting.forEach((c,i)=>{box(112+i*174,195,158,142,c.id,state.dark?0x345560:0xffffff);label(112+i*174,151,`${text('Customer','顾客')} ${c.id+1} · ${c.patience}`,17);label(112+i*174,204,c.wants.map((n,j)=>n?`${text(...productNames[j])} ${c.packed[j]}/${n}`:'').filter(Boolean).join('\n'))});
  if(isChallengeEnded(s)){label(288,190,text(`All 8 customers accounted for\nServed ${r.served} · Lost ${r.lost}`,`八位顾客已全部结算\n服务 ${r.served} · 流失 ${r.lost}`),20).setWordWrapWidth(500);}
  const preview=r.customers.filter(c=>c.status==='upcoming').slice(0,2).map(c=>`#${c.id+1} +${c.arrival-r.beat}: `+c.wants.map((n,i)=>n?`${text(...productNames[i])}×${n}`:'').filter(Boolean).join(' ')).join('\n');label(288,310,text('Next: ','接下来：')+preview,13).setWordWrapWidth(510);
 }else if(s?.garden){const r=s.garden;
  r.plots.forEach((p,i)=>{box(112+i*174,132,158,140,i,0x9bbdab);label(112+i*174,91,`${text('Plot','地块')} ${i+1}`);label(112+i*174,137,p.crop<0?text('Ready to plant','等待播种'):`${text(...cropNames[p.crop])}\n${p.growth}/${p.needed}`);label(112+i*174,179,p.crop>=0&&p.growth>=p.needed?text('Harvest ready','可收获'):'',12)});
  r.orders.forEach((o,i)=>{label(112+i*174,248,`${text(...cropNames[o.crop])}\n${text('Due day','截止日')} ${o.due}\n${o.status==='delivered'?text('Delivered','已交付'):o.status==='missed'?text('Missed','已错过'):text('Open order','待交付')}`,14)});
  label(288,322,r.weather.map((rain,i)=>`${i+1}:${rain?text('Rain','雨'):text('Sun','晴')}`).join('  '),13).setWordWrapWidth(520);
 }else if(s?.factory){const r=s.factory;
  r.tiles.forEach((t,i)=>{const x=70+i%6*87,y=68+Math.floor(i/6)*58;box(x,y,79,52,i,t.kind==='wall'?0x6b7074:t.kind==='empty'?(state.dark?0x2a434b:0xe1dccf):0x9bbdab);const arrow=['→','↓','←','↑'][t.direction];label(x,y-10,factoryLabel(t.kind)+(t.kind==='empty'||t.kind==='wall'||t.kind==='exit'?'':arrow),11).setColor(t.kind==='wall'?'#ffffff':ink);label(x,y+10,t.parts.map(p=>`${p.product===0?'A':'B'}${p.stage}`).join(' ')+(t.blocked?' !':''),13)});
 }else label(288,175,text('Choose a level and start.','选择关卡，开始挑战。'),20).setWordWrapWidth(450);
}
