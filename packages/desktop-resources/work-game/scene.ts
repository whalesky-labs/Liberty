/// <reference path="./world.ts" />
/// <reference path="./mine.ts" />
/// <reference path="./challenge.ts" />
type MapKey = "farm" | "market" | "factory" | "mine" | "convenience-store";
interface WorkObject {
  id: string;
  name: string;
  status: string;
  label: string;
  action: string;
  revision: string;
  slot: number;
  art?: string;
  hint?: string;
}
interface WorkState {
  protocol: number;
  session: string;
  frame: number;
  last: number;
  scene: MapKey;
  locale: string;
  busy: boolean;
  paused: boolean;
  dark: boolean;
  reduced: boolean;
  objects: WorkObject[];
  seeds?: { key: string; name: string }[];
  notice: string;
  mine?: MineState;
  challenge?: ChallengeState;
  challengeBusy: boolean;
  challengeError: boolean;
  assembly?: {
    order: number[];
    position: number;
    remaining: number;
    ended: boolean;
  };
}
declare const mygo: {
  on(name: string, listener: (state: WorkState) => void): void;
};
const field = document.querySelector<HTMLDivElement>("#field")!;
const target = document.querySelector<HTMLSelectElement>("#target")!;
const seed = document.querySelector<HTMLSelectElement>("#seed")!;
const act = document.querySelector<HTMLButtonElement>("#act")!;
const notice = document.querySelector<HTMLDivElement>("#notice")!;
const roundPanel = document.querySelector<HTMLDivElement>("#round")!;
let state: WorkState,
  sending = false,
  message = "",
  game: Phaser.Game;
let round:
  | { object: WorkObject; steps: number[]; position: number }
  | undefined;
const text = (en: string, zh: string) => (state.locale === "en-US" ? en : zh);
const names = {
  farm: ["Farm", "农场种菜"],
  market: ["Niuma Market", "牛马市场"],
  factory: ["Factory", "工厂打螺丝"],
  mine: ["Mine", "矿场挖矿"],
  "convenience-store": ["Convenience Store", "便利店值班"],
} as const;
const actions: Record<string, [string, string]> = {
  enter: ["Enter", "进入"],
  plant: ["Plant", "播种"],
  water: ["Water", "浇水"],
  harvest: ["Harvest", "采收"],
  start: ["Start job", "开始打工"],
  care: ["Care", "照看"],
  claim: ["Claim", "领取"],
};
const selected = () => state.objects.find((entry) => entry.id === target.value);
function options(select: HTMLSelectElement, values: [string, string][]) {
  if (
    values.length === select.length &&
    values.every(
      ([id, name], i) =>
        select.options[i].value === id && select.options[i].text === name,
    )
  )
    return;
  const current = select.value;
  select.replaceChildren(...values.map(([id, name]) => new Option(name, id)));
  select.value = values.some(([id]) => id === current) ? current : (values[0]?.[0] ?? "");
}
function labels(): string[] {
  switch (state.scene) {
    case "factory":
      return [
        text("Bolt", "螺栓"),
        text("Washer", "垫圈"),
        text("Gear", "齿轮"),
      ];
    case "mine":
      return [
        text("Near vein", "近处矿脉"),
        text("Lower vein", "下层矿脉"),
        text("Deep vein", "深处矿脉"),
      ];
    default:
      return [
        text("Bread shelf", "面包架"),
        text("Fruit shelf", "水果架"),
        text("Checkout", "收银台"),
      ];
  }
}
function renderControls() {
  const title = names[state.scene];
  document.querySelector("h1")!.textContent = text(title[0], title[1]);
  document.documentElement.lang = state.locale;
  document.body.classList.toggle("dark", state.dark);
  document.body.dataset.map = state.scene;
  options(
    target,
    state.objects.map((o) => [o.id, `${o.name} · ${o.label}`]),
  );
  options(
    seed,
    (state.seeds ?? []).map((s) => [s.key, s.name]),
  );
  const o = selected();
  if (
    round &&
    (round.object.id !== o?.id || round.object.revision !== o?.revision)
  )
    round = undefined;
  seed.hidden = o?.action !== "plant";
  seed.setAttribute("aria-label", text("Seed", "种子"));
  target.setAttribute("aria-label", text("Target", "操作对象"));
  field.setAttribute("aria-label", text("Game map", "游戏地图"));
  const action = actions[o?.action ?? ""];
  act.textContent = action
    ? text(...action)
    : o?.hint || o?.label || text("Loading…", "加载中…");
  act.disabled =
    !world.ready || !action || sending || state.busy || state.paused || !!round;
  target.disabled = !!round;
  notice.textContent = message || (challengeOpen ? "" : state.notice);
  for (const [id, name] of [
    ["minus", text("Zoom out", "缩小")],
    ["plus", text("Zoom in", "放大")],
    ["center", text("Center on character", "回到角色")],
  ]) {
    const b = document.getElementById(id)!;
    b.title = name;
    b.setAttribute("aria-label", name);
  }
  roundPanel.hidden = !round;
  if (round) {
    const parts = labels();
    const step = round.steps[round.position];
    const prompt =
      state.scene === "mine"
        ? text("Excavate", "开采")
        : state.scene === "factory"
          ? text("Fit part", "装配零件")
          : text("Order", "顾客订单");
    roundPanel.querySelector("span")!.textContent =
      `${prompt} ${round.position + 1}/${round.steps.length} · ${parts[step]}`;
    const pieces = document.querySelector("#pieces")!;
    if (!pieces.childElementCount)
      parts.forEach((name, i) => {
        const b = document.createElement("button");
        b.textContent = name;
        b.onclick = () => void playPiece(i);
        pieces.append(b);
      });
    Array.from(pieces.children).forEach((button, i) => button.classList.toggle("requested", i === step));
    const cancel = document.querySelector<HTMLButtonElement>("#cancel")!;
    cancel.textContent = text("Leave round", "结束本局");
  } else document.querySelector("#pieces")!.replaceChildren();
  renderMine();
  renderChallenge();
}

function receive(next: WorkState) {
  if (
    next.protocol !== 1 ||
    (state && (state.session !== next.session || next.frame <= state.frame))
  )
    return;
  state = next;
  if(next.challenge?.mine) state.mine={id:next.challenge.id,revision:next.challenge.revision,round:{...next.challenge.mine,phase:next.challenge.phase}};
  if (next.scene === "factory") {
    const a = next.assembly,
      o = selected();
    if (a && !a.ended && o)
      round = {
        object: o,
        steps: a.order.map((n) => n - 1),
        position: a.position,
      };
    else round = undefined;
  }
  renderControls();
  world.refresh();
  if (game) {
    if (state.paused || document.hidden) game.loop.sleep();
    else if (!game.loop.running) game.loop.wake();
  }
}
async function sync(path = "state") {
  const res = await fetch(path);
  if (!res.ok) throw new Error("state");
  receive(await res.json());
}
async function send(o: WorkObject, action = o.action, part = 0, challenge?: ChallengeCommand) {
  if (sending || state.paused) return;
  sending = true;
  message = "";
  renderControls();
  try {
    const res = await fetch("command", {
      method: "POST",
      body: JSON.stringify({
        protocol: 1,
        session: state.session,
        request: state.last + 1,
        action,
        id: o.id,
        revision: o.revision,
        seed: action === "plant" ? seed.value : "",
        part,
        challenge,
      }),
    });
    if (!res.ok)
      message = text(
        "The map changed. Select the action again.",
        "地图状态已变化，请重新选择操作。",
      );
    await sync();
  } catch {
    message = text(
      "Connection interrupted. Checking the saved map…",
      "连接中断，正在核对存档…",
    );
    void sync().catch(() => {});
  } finally {
    sending = false;
    renderControls();
  }
}
function interact(o: WorkObject) {
  if (!o.action || sending || state.paused || round) return;
  if (state.busy) {
    message = text(
      "Map refreshing. Choose the action again.",
      "地图正在刷新，请再选择一次操作。",
    );
    renderControls();
    return;
  }
  if (o.action !== "care") {
    void send(o);
    return;
  }
  if (state.scene === "factory") {
    void send(o, "assemble");
    return;
  }
  const first = (o.slot - 1) % 3;
  round = {
    object: o,
    steps:
      state.scene === "mine"
        ? [first, (first + 1) % 3, (first + 2) % 3]
        : [first % 2, 1 - (first % 2), 2],
    position: 0,
  };
  message = "";
  renderControls();
  world.refresh();
}
async function playPiece(i: number) {
  if (!round || sending || state.paused) return;
  if (state.scene === "factory") {
    await send(round.object, "fit", i + 1);
    return;
  }
  if (round.steps[round.position] !== i) {
    message = text("Check the highlighted target.", "请核对当前目标。");
    renderControls();
    return;
  }
  message = "";
  round.position++;
  if (round.position === round.steps.length) {
    const o = round.object;
    round = undefined;
    await send(o);
  }
  renderControls();
  world.refresh();
}

const world = new WorkWorld();
target.onchange = () => {
  message = "";
  renderControls();
  world.refresh();
  const o = selected();
  if (world.ready && o) {
    const s = world.map.stations[o.slot - 1];
    if (s) world.reveal(s.foot[0], s.foot[1] - s.height / 2, 32);
  }
};
act.onclick = () => {
  const o = selected();
  if (o) world.approach(o);
};
document.querySelector<HTMLButtonElement>("#cancel")!.onclick = () => {
  if (round && state.scene === "factory") {
    void send(round.object, "leave");
    return;
  }
  round = undefined;
  renderControls();
  world.refresh();
};
document.getElementById("plus")!.onclick = () => world.zoom(0.25);
document.getElementById("minus")!.onclick = () => world.zoom(-0.25);
document.getElementById("center")!.onclick = () => {
  if (world.ready) world.cameras.main.centerOn(world.actor.x, world.actor.y);
};
field.onkeydown = (e) => {
  if (!world.ready || round || state.paused) return;
  if (challengeOpen && !mineOpen) {
    const width=state.scene==='factory'?6:3,limit=state.scene==='factory'?30:state.scene==='farm'?3:8;
    const delta:Record<string,number>={ArrowUp:-width,ArrowDown:width,ArrowLeft:-1,ArrowRight:1};
    if(e.key in delta){e.preventDefault();challengeSelect(Math.max(0,Math.min(limit-1,challengeTarget+delta[e.key])))}
    return;
  }
  if (mineOpen) {
    const delta: Record<string, number> = {ArrowUp: -7, ArrowDown: 7, ArrowLeft: -1, ArrowRight: 1};
    if (e.key in delta) {
      e.preventDefault();
      const next = mineCell + delta[e.key];
      if (next >= 0 && next < 49 && (Math.abs(delta[e.key]) === 7 || Math.floor(next / 7) === Math.floor(mineCell / 7))) mineSelect(next);
    }
    return;
  }
  const dirs: Record<string, Point> = {
    ArrowUp: [0, -1],
    w: [0, -1],
    ArrowDown: [0, 1],
    s: [0, 1],
    ArrowLeft: [-1, 0],
    a: [-1, 0],
    ArrowRight: [1, 0],
    d: [1, 0],
  };
  const d = dirs[e.key];
  if (d) {
    e.preventDefault();
    world.walk([world.cell[0] + d[0], world.cell[1] + d[1]]);
  }
};
document.addEventListener("visibilitychange", () => {
  if (!game) return;
  if (document.hidden) game.loop.sleep();
  else if (!state.paused) {
    game.loop.wake();
    void sync().catch(() => {});
  }
});
document.querySelector<HTMLSelectElement>("#mine-cell")!.onchange = (e) => mineSelect(Number((e.target as HTMLSelectElement).value));
document.querySelector<HTMLSelectElement>('#challenge-target')!.onchange=(e)=>challengeSelect(Number((e.target as HTMLSelectElement).value));
document.getElementById('challenge-retry')!.onclick=()=>void sendChallenge('reload');
document.getElementById('challenge-open')!.onclick=async()=>{
  if(challengeOpen && state.challenge && !isChallengeEnded(state.challenge) && state.challenge.phase!=='paused') await sendChallenge('pause');
  challengeOpen=!challengeOpen; mineOpen=challengeOpen&&state.scene==='mine';
  world.tweens.killTweensOf(world.actor);world.route=[];world.goal=undefined;world.moving=false;
  renderControls();world.drawn='';world.refresh();world.frameMap();
};
async function boot() {
  mygo.on("work-state-v1", receive);
  await sync();
  game = new Phaser.Game({
    type: Phaser.CANVAS,
    parent: field,
    backgroundColor: "#323e36",
    banner: false,
    audio: { noAudio: true },
    fps: { target: 30, limit: 30 },
    scale: { mode: Phaser.Scale.RESIZE },
    scene: world,
  });
  new ResizeObserver(() => {
    if (field.clientWidth > 0 && field.clientHeight > 0 &&
        (game.scale.width !== field.clientWidth || game.scale.height !== field.clientHeight))
      game.scale.setParentSize(field.clientWidth, field.clientHeight);
  }).observe(field);
}
void boot().catch(() => {
  notice.textContent = "Scene unavailable / 场景未能加载";
});
