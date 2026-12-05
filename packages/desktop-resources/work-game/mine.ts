interface MineState {
  id: string; revision: number;
  round: {
    rulesVersion: number; level: number; phase: string; position: number;
    energy: number; copper: number; crystal: number; load: number;
    returnCost: number; score: number; contract: boolean; spent: number; moves: number; scans: number;
    cells: { index: number; kind: string; copper: number; crystal: number }[];
  };
}
let mineOpen = false, mineCell = 45;
const mineNames: Record<string, [string, string]> = {
  unknown: ["Unexplored", "未探索"], wall: ["Bedrock", "基岩"], floor: ["Passage", "通路"],
  entrance: ["Exit", "出口"], rock: ["Rock · 2 energy", "岩石 · 2 体力"],
  copper: ["Copper · 1 energy", "铜矿 · 1 体力"], hardCopper: ["Hard copper · 2 energy", "硬铜矿 · 2 体力"],
  crystal: ["Crystal · 1 energy", "晶矿 · 1 体力"],
};
const mineLevels: [string, string][] = [["Nearby deposits", "近处矿群"], ["Hard-rock shortcut", "硬岩捷径"], ["Crystal pocket", "晶矿岔路"]];
function mineSelect(index: number) {
  mineCell = index;
  renderMine(); world.refresh();
}
async function sendMine(action: string) {
  if (sending || state.paused) return;
  const level = Number(document.querySelector<HTMLSelectElement>("#mine-level")!.value);
  const m = state.mine;
  if (action === "start") { mineOpen = true; mineCell = 45; }
  await sendChallenge(action,mineCell,0,level);
  world.refresh();
}
function renderMine() {
  document.getElementById("mine-panel")!.hidden = !mineOpen;
  document.getElementById("actions")!.hidden = mineOpen;
  if (!mineOpen) return;
  const m = state.mine?.round;
  const playing = m?.phase === "playing", paused = m?.phase === "paused";
  const ended = m && !playing && !paused;
  const level = document.querySelector<HTMLSelectElement>("#mine-level")!;
  options(level, mineLevels.map((n, i) => [String(i), text(...n)]));
  level.setAttribute("aria-label", text("Mine layout", "矿图"));
  level.disabled = !!m && !ended;
  if (m && !ended) level.value = String(m.level);
  document.getElementById("mine-guide")!.textContent = text(
    "Bring 2 copper back to the exit. Move: 1 energy. Dig: 1–2. Copper uses 1 pack slot, crystal 2. Select an adjacent tile, then act. No time limit; progress is saved automatically.",
    "带回 2 块铜矿完成委托。移动耗 1 体力，开采耗 1–2；铜矿占 1 格，晶矿占 2 格。选相邻格再操作。不限时，进度自动保存，可稍后继续。",
  );
  const status = document.getElementById("mine-status")!;
  status.textContent = m ? text(
    `Energy ${m.energy}/18 · Pack ${m.load}/4 · Copper ${m.copper}/2 · Crystal ${m.crystal} · Return: ${m.returnCost} energy`,
    `体力 ${m.energy}/18 · 背包 ${m.load}/4 · 铜矿 ${m.copper}/2 · 晶矿 ${m.crystal} · 返程需 ${m.returnCost} 体力`,
  ) : text("Three layouts. Free entry, no LP or inventory cost.", "三张矿图，免费开局，不消耗 LP 或库存。");
  const result = document.getElementById("mine-result")!;
  result.textContent = "";
  if (paused) result.textContent = text("Paused. Continue when ready.", "已暂停，准备好后点击继续。");
  else if (m?.phase === "returned") result.textContent = text(
    `${m.contract ? "Contract complete" : "Returned without the contract"} · ${m.score} points · ${m.moves} moves, ${m.scans} scans, ${m.spent} energy spent. Try the same map with another route.`,
    `${m.contract ? "委托完成" : "已返回，委托未完成"} · ${m.score} 分 · 移动 ${m.moves} 次，探测 ${m.scans} 次，消耗 ${m.spent} 体力。可以重试同图，比较另一条路线。`,
  );
  else if (m?.phase === "exhausted") result.textContent = text("Out of energy before reaching the exit. This haul scores 0. Reserve the displayed return cost next time.", "体力耗尽，未能返回，本次收获计 0 分。下次为界面显示的返程消耗预留体力。");
  else if (m?.phase === "abandoned") result.textContent = text("Expedition ended. Choose a layout to try again.", "本局已结束，可选择矿图重新出发。");
  else if (m && m.energy < m.returnCost) result.textContent = text("Not enough energy for the known return route.", "剩余体力已不足以沿已知路线返回。");
  const cells = document.querySelector<HTMLSelectElement>("#mine-cell")!;
  options(cells, (m?.cells ?? []).map(c => [String(c.index), `${c.index % 7 + 1},${Math.floor(c.index / 7) + 1} · ${text(...mineNames[c.kind])}${c.copper || c.crystal ? text(` · loose ${c.copper} copper, ${c.crystal} crystal`, ` · 地面铜矿 ${c.copper}，晶矿 ${c.crystal}`) : ""}`]));
  cells.value = String(mineCell);
  cells.setAttribute("aria-label", text("Mine tile (column, row)", "矿格（列、行）"));
  cells.hidden = !m;
  const cell = m?.cells[mineCell];
  const adjacent = !!m && Math.abs(m.position % 7 - mineCell % 7) + Math.abs(Math.floor(m.position / 7) - Math.floor(mineCell / 7)) === 1;
  const local = !!m && (adjacent || mineCell === m.position);
  const cost = cell && ["rock", "hardCopper"].includes(cell.kind) ? 2 : 1;
  const definitions: [string, string, string, boolean][] = [
    ["start", m ? "Play again" : "Start expedition", m ? "再开一局" : "开始探索", !m || !!ended],
    ["move", "Move · 1", "移动 · 1", !!playing && adjacent && ["floor", "entrance"].includes(cell?.kind ?? "") && m!.energy >= 1],
    ["mine", `Dig · ${cost}`, `开采 · ${cost}`, !!playing && adjacent && ["rock", "copper", "hardCopper", "crystal"].includes(cell?.kind ?? "") && m!.energy >= cost],
    ["scan", "Scan · 1", "探测 · 1", !!playing && adjacent && m!.energy >= 1 && m!.cells.some(c => c.kind === "unknown" && Math.abs(c.index % 7 - mineCell % 7) + Math.abs(Math.floor(c.index / 7) - Math.floor(mineCell / 7)) <= 1)],
    ["takeCopper", "Pick up copper", "拾取铜矿", !!playing && local && !!cell?.copper && m!.load < 4],
    ["takeCrystal", "Pick up crystal", "拾取晶矿", !!playing && local && !!cell?.crystal && m!.load <= 2],
    ["dropCopper", "Drop copper", "放下铜矿", !!playing && mineCell === m!.position && m!.copper > 0],
    ["dropCrystal", "Drop crystal", "放下晶矿", !!playing && mineCell === m!.position && m!.crystal > 0],
    ["extract", "Return & score", "返回结算", !!playing && m!.position === 45],
    [paused ? "resume" : "pause", paused ? "Continue" : "Pause", paused ? "继续" : "暂停", !!playing || !!paused],
    ["abandon", "End expedition", "结束本局", !!playing || !!paused],
  ];
  const buttons = document.getElementById("mine-actions")!;
  if (!buttons.childElementCount) definitions.forEach(() => buttons.append(document.createElement("button")));
  definitions.forEach(([action, en, zh, enabled], i) => {
    const b = buttons.children[i] as HTMLButtonElement;
    b.textContent = text(en, zh); b.dataset.action = action;
    b.disabled = !enabled || sending || state.paused || state.challengeBusy;
    b.onclick = () => void sendMine(action);
  });
}

// Rendered by the existing Phaser scene. Input and visual selection never own
// energy, ore or completion state; those arrive from the native rule engine.
function drawMine(w: WorkWorld) {
  const layer = w.add.container(0, 0).setDepth(1000);
  w.objects.push(layer);
  const bg = w.add.graphics().fillStyle(0x182830).fillRect(-1200, -800, 3000, 2000);
  layer.add(bg);
  const m = state.mine?.round;
  for (let index = 0; index < 49; index++) {
    const x = 288 + (index % 7 - Math.floor(index / 7)) * 32;
    const y = 38 + (index % 7 + Math.floor(index / 7)) * 23;
    const cell = m?.cells[index], kind = cell?.kind ?? "unknown";
    const fill: Record<string, number> = { unknown: 0x253b45, wall: 0x40515b, floor: 0x6b7779, entrance: 0x4b8a7d, rock: 0x58616c, copper: 0xb4774c, hardCopper: 0x8a684d, crystal: 0x527b93 };
    const g = w.add.graphics();
    g.fillStyle(fill[kind]).fillPoints([{x, y:y-21},{x:x+30,y},{x,y:y+21},{x:x-30,y}], true);
    g.lineStyle(index === mineCell ? 3 : 1, index === mineCell ? 0xffda83 : 0x8a9ca0, index === mineCell ? 1 : .35)
      .strokePoints([{x,y:y-21},{x:x+30,y},{x,y:y+21},{x:x-30,y}], true);
    const marker = index === m?.position ? "●" : kind === "entrance" ? "↥" : kind === "copper" || kind === "hardCopper" ? "Cu" : kind === "crystal" ? "◆" : kind === "rock" ? "2" : kind === "unknown" ? "?" : cell?.copper || cell?.crystal ? "+" : "";
    const label = w.add.text(x, y, marker, {fontFamily:"system-ui,sans-serif", fontSize:"17px", color:index === m?.position ? "#fff2bd" : "#ffffff", resolution:2}).setOrigin(.5);
    const hit = w.add.zone(x, y, 60, 42).setInteractive(new Phaser.Geom.Polygon([30,0,60,21,30,42,0,21]), Phaser.Geom.Polygon.Contains).setData("mineCell", index);
    layer.add([g, label, hit]);
  }
}
