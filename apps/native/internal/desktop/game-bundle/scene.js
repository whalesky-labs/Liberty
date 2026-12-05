"use strict";
const maps = {
    farm: {
        plate: "farm-background.png", center: [288, 195], view: [524, 344],
        spawn: [280, 269], laneWidth: 17,
        lanes: [
            [[74, 260], [280, 269], [495, 260]],
            [[74, 260], [68, 169], [110, 125], [281, 108], [475, 122], [504, 181], [495, 260]],
            [[280, 269], [275, 325]], [[185, 262], [187, 126]], [[384, 265], [384, 121]],
        ],
        stations: [
            { foot: [131, 241], stand: [132, 260], width: 117, height: 96 },
            { foot: [284, 229], stand: [283, 265], width: 123, height: 101 },
            { foot: [439, 242], stand: [439, 262], width: 117, height: 96 },
        ],
    },
    mine: {
        plate: "mine-map.webp", center: [290, 186], view: [510, 317],
        spawn: [238, 206], laneWidth: 11,
        lanes: [
            [[107, 212], [171, 226], [238, 206], [295, 186], [325, 166], [375, 149]],
            [[295, 186], [275, 154], [232, 129]], [[295, 186], [327, 203], [369, 221], [428, 232]],
            [[369, 221], [392, 247], [409, 270], [389, 294]],
        ],
        stations: [
            { foot: [146, 208], stand: [170, 225], width: 69, height: 39, silhouette: [[102, 197], [110, 180], [128, 169], [149, 167], [167, 178], [185, 186], [192, 201], [179, 211], [142, 214], [116, 207]] },
            { foot: [410, 216], stand: [428, 232], width: 60, height: 48, silhouette: [[372, 199], [382, 184], [397, 182], [410, 167], [425, 171], [429, 196], [422, 210], [399, 216], [378, 208]] },
            { foot: [324, 307], stand: [389, 294], width: 79, height: 61, silhouette: [[284, 287], [292, 279], [300, 277], [304, 260], [314, 263], [319, 251], [327, 246], [335, 254], [335, 268], [344, 260], [348, 271], [354, 273], [359, 289], [350, 300], [332, 310], [308, 306], [289, 300]] },
        ],
    },
    factory: {
        plate: "factory-map.webp", center: [288, 185], view: [494, 300],
        spawn: [286, 203], laneWidth: 10,
        lanes: [
            [[97, 239], [153, 231], [204, 214], [286, 203], [345, 184], [412, 160], [468, 144]],
            [[204, 214], [224, 246], [241, 284], [295, 306], [324, 286], [309, 243], [286, 203]],
            [[324, 286], [392, 267], [455, 241]],
        ],
        stations: [
            { foot: [179, 260], stand: [224, 246], width: 35, height: 35 },
            { foot: [265, 175], stand: [286, 203], width: 35, height: 35 },
            { foot: [447, 197], stand: [412, 160], width: 35, height: 35 },
        ],
    },
    "convenience-store": {
        plate: "convenience-store-map.webp", center: [285, 176], view: [443, 270],
        spawn: [282, 223], laneWidth: 9,
        lanes: [
            [[137, 200], [180, 213], [242, 223], [282, 223], [344, 226], [398, 204], [416, 177]],
            [[282, 223], [271, 195], [271, 166], [287, 143], [323, 140]],
            [[282, 223], [274, 252], [283, 278]],
        ],
        stations: [
            { foot: [329, 183], stand: [344, 226], width: 39, height: 39 },
            { foot: [414, 162], stand: [416, 177], width: 39, height: 39 },
            { foot: [210, 175], stand: [180, 213], width: 38, height: 38 },
        ],
    },
    market: {
        plate: "niuma-market.webp", center: [288, 190], view: [576, 360],
        spawn: [292, 325], laneWidth: 15,
        lanes: [[[62, 299], [163, 311], [292, 325], [399, 310], [508, 295]]],
        stations: [
            { foot: [323, 261], stand: [326, 319], width: 64, height: 80 },
            { foot: [71, 263], stand: [62, 299], width: 64, height: 80 },
            { foot: [197, 260], stand: [185, 315], width: 64, height: 80 },
            { foot: [449, 262], stand: [449, 302], width: 64, height: 80 },
        ],
    },
};
const tileKey = ([u, v]) => `${u},${v}`;
const project = ([u, v]) => [288 + (u - v) * 8, (u + v) * 4];
const neighbors = ([u, v]) => [[u + 1, v], [u, v + 1], [u - 1, v], [u, v - 1]];
function paintedFloor(map) {
    const floor = new Map();
    for (const lane of map.lanes) {
        for (let i = 1; i < lane.length; i++) {
            const [x, y] = lane[i - 1], dx = lane[i][0] - x, dy = lane[i][1] - y;
            const length = dx * dx + dy * dy;
            for (let u = -18; u <= 66; u++)
                for (let v = -18; v <= 66; v++) {
                    const tile = [u, v], [px, py] = project(tile);
                    const t = Math.max(0, Math.min(1, ((px - x) * dx + (py - y) * dy) / length));
                    if (Math.hypot(px - x - t * dx, py - y - t * dy) <= map.laneWidth)
                        floor.set(tileKey(tile), tile);
                }
        }
    }
    return floor;
}
function nearestTile(floor, x, y, radius = Infinity) {
    let best;
    for (const tile of floor.values()) {
        const [px, py] = project(tile), distance = Math.hypot(x - px, y - py);
        if (distance < radius) {
            radius = distance;
            best = tile;
        }
    }
    return best;
}
function walkPath(start, goal, floor) {
    const queue = [start], previous = new Map([[tileKey(start), null]]);
    for (let i = 0; i < queue.length; i++) {
        const p = queue[i];
        if (tileKey(p) === tileKey(goal)) {
            const path = [];
            for (let n = p; previous.get(tileKey(n)); n = previous.get(tileKey(n)))
                path.unshift(n);
            return path;
        }
        for (const next of neighbors(p)) {
            const key = tileKey(next);
            if (floor.has(key) && !previous.has(key)) {
                previous.set(key, p);
                queue.push(next);
            }
        }
    }
    return [];
}
/// <reference path="./maps.ts" />
class WorkWorld extends Phaser.Scene {
    constructor() {
        super(...arguments);
        this.objects = [];
        this.route = [];
        this.moving = false;
        this.ready = false;
        this.drawn = "";
        this.baseZoom = 1;
        this.magnification = 1;
        this.dragged = false;
    }
    // Lift each painted vein out of its own plate so it occludes by its footprint.
    cutVein(slot, outline) {
        const image = this.textures.get("painting").getSourceImage();
        const scale = image.width / 576;
        const xs = outline.map(p => p[0]), ys = outline.map(p => p[1]);
        const left = Math.min(...xs), top = Math.min(...ys);
        const texture = this.textures.createCanvas(`vein-${slot}`, Math.ceil((Math.max(...xs) - left) * scale), Math.ceil((Math.max(...ys) - top) * scale));
        const ctx = texture.context;
        ctx.save();
        ctx.scale(scale, scale);
        ctx.translate(-left, -top);
        ctx.beginPath();
        outline.forEach(([x, y], i) => i ? ctx.lineTo(x, y) : ctx.moveTo(x, y));
        ctx.closePath();
        ctx.clip();
        ctx.drawImage(image, 0, 0, 576, 384);
        ctx.restore();
        texture.refresh();
    }
    preload() {
        this.map = maps[state.scene];
        this.load.image("painting", `art/${this.map.plate}`);
        for (let i = 1; i <= 8; i++)
            this.load.image(`dog${i}`, `art/dog-walk-0${i}.png`);
        if (state.scene === "farm") {
            this.load.image("soil", "art/plot-carrot-soil.png");
            for (const s of state.seeds ?? [])
                this.load.image(s.key, `art/crop-${s.key}-overlay.png`);
        }
        else if (state.scene !== "market") {
            this.load.image("pieces", "station-pieces.svg");
            const kind = state.scene === "convenience-store" ? "store" : state.scene;
            this.load.image("worker", `art/${kind}-worker-frame-1.png`);
        }
    }
    create() {
        // Leave the native retry/basic-view path available if the main painting failed to decode.
        if (!this.textures.exists("painting") || !this.textures.exists("dog1") ||
            (state.scene === "farm" && !this.textures.exists("soil")) ||
            (state.scene !== "farm" && state.scene !== "market" && !this.textures.exists("pieces")))
            return;
        this.add.image(0, 0, "painting").setOrigin(0).setDisplaySize(576, 384).setDepth(-1);
        this.map.stations.forEach((s, i) => { if (s.silhouette)
            this.cutVein(i + 1, s.silhouette); });
        if (this.textures.exists("pieces")) {
            const row = state.scene === "mine" ? 0 : state.scene === "factory" ? 1 : 2;
            for (let i = 0; i < 3; i++)
                this.textures.get("pieces").add(i + 1, 0, i * 256, row * 256, 256, 256);
        }
        if (state.scene === "farm")
            this.textures.get("soil").add("bed", 0, 125, 211, 798, 622);
        this.floor = paintedFloor(this.map);
        this.cell = nearestTile(this.floor, ...this.map.spawn);
        const [x, y] = project(this.cell);
        this.shadow = this.add.ellipse(x, y, 20, 6, 0x443021, 0.32);
        this.actor = this.add.image(x, y, "dog1").setOrigin(0.5, 0.84).setDisplaySize(42, 35);
        this.actorDepth();
        this.cameras.main.setBounds(0, 0, 576, 384);
        this.frameMap();
        this.scale.on("resize", () => this.frameMap(true));
        this.input.on("pointerdown", (p) => {
            this.dragged = false;
            this.down = { x: p.x, y: p.y, sx: this.cameras.main.scrollX, sy: this.cameras.main.scrollY };
        });
        this.input.on("pointermove", (p) => {
            if (!p.isDown || !this.down)
                return;
            const d = this.down, cam = this.cameras.main;
            if (Math.hypot(p.x - d.x, p.y - d.y) > 6)
                this.dragged = true;
            if (this.dragged)
                cam.setScroll(d.sx + (d.x - p.x) / cam.zoom, d.sy + (d.y - p.y) / cam.zoom);
        });
        this.input.on("pointerup", (p) => {
            this.down = undefined;
            if (this.dragged || state.paused)
                return;
            field.focus({ preventScroll: true });
            if (challengeOpen && !mineOpen) {
                const hit = this.input.hitTestPointer(p).find(item => typeof item.getData("challengeTarget") === "number" && item.getData("challengeTarget") >= 0);
                if (hit)
                    challengeSelect(hit.getData("challengeTarget"));
                return;
            }
            if (mineOpen) {
                const hit = this.input.hitTestPointer(p).find(item => typeof item.getData("mineCell") === "number");
                if (hit)
                    mineSelect(hit.getData("mineCell"));
                return;
            }
            const hit = this.input.hitTestPointer(p).find(item => item.getData("object"));
            const o = state.objects.find(entry => entry.id === hit?.getData("object"));
            if (o) {
                if (round) {
                    void playPiece(o.slot - 1);
                    return;
                }
                target.value = o.id;
                message = "";
                renderControls();
                this.refresh();
                if (o.action === "plant")
                    seed.focus();
                this.approach(o, o.action !== "plant");
            }
            else if (!round) {
                const pt = this.cameras.main.getWorldPoint(p.x, p.y);
                this.walk(nearestTile(this.floor, pt.x, pt.y, 12));
            }
        });
        this.input.on("wheel", (_p, _over, _dx, dy) => this.zoom(dy < 0 ? 0.15 : -0.15));
        this.ready = true;
        renderControls();
        this.refresh();
        void sync("ready").catch(() => { });
    }
    frameMap(resize = false) {
        const cam = this.cameras.main;
        if (challengeOpen) {
            cam.removeBounds();
            cam.setZoom(Math.min(cam.width / 520, cam.height / 360));
            cam.centerOn(288, 180);
            return;
        }
        cam.setBounds(0, 0, 576, 384);
        const center = [cam.midPoint.x, cam.midPoint.y];
        this.baseZoom = Math.max(cam.width / 576, cam.height / 384, Math.min(cam.width / this.map.view[0], cam.height / this.map.view[1]));
        cam.setZoom(this.baseZoom * this.magnification);
        if (resize && this.ready)
            cam.centerOn(...center);
        else if (this.magnification === 1)
            cam.centerOn(...this.map.center);
        else
            cam.centerOn(this.actor.x, this.actor.y);
        if (resize && round) {
            const s = this.map.stations[round.steps[round.position]];
            this.reveal(s.foot[0], s.foot[1] - s.height / 2, 32);
        }
    }
    zoom(delta) {
        if (!this.ready)
            return;
        this.magnification = Phaser.Math.Clamp(this.magnification + delta, 1, 2.5);
        this.frameMap();
    }
    reveal(x, y, padding) {
        const cam = this.cameras.main;
        const dx = x - (cam.scrollX + cam.width / 2), dy = y - (cam.scrollY + cam.height / 2);
        if (Math.abs(dx) + padding > cam.displayWidth / 2 || Math.abs(dy) + padding > cam.displayHeight / 2)
            cam.centerOn(x, y);
    }
    walk(to, o) {
        if (!to || !this.ready || this.moving || !this.floor.has(tileKey(to)))
            return;
        this.route = walkPath(this.cell, to, this.floor);
        if (!this.route.length && tileKey(this.cell) !== tileKey(to))
            return;
        this.goal = o;
        this.advance();
    }
    approach(o, use = true) {
        const station = this.map.stations[o.slot - 1];
        if (!station || round || sending || challengeOpen)
            return;
        this.walk(nearestTile(this.floor, ...station.stand), use ? o : undefined);
    }
    actorDepth() {
        this.shadow.setPosition(this.actor.x, this.actor.y).setDepth(this.actor.y - 0.2);
        this.actor.setDepth(this.actor.y);
    }
    advance() {
        if (state.paused || document.hidden)
            return;
        const next = this.route.shift();
        if (!next) {
            const o = this.goal;
            this.goal = undefined;
            this.moving = false;
            this.actor.setTexture("dog1");
            if (o && selected()?.id === o.id && selected()?.revision === o.revision)
                interact(o);
            return;
        }
        this.moving = true;
        const [x, y] = project(next);
        this.actor.setFlipX(x < this.actor.x);
        this.cell = next;
        this.tweens.add({ targets: this.actor, x, y, duration: state.reduced ? 1 : 70,
            onUpdate: () => {
                this.actorDepth();
                if (!state.reduced)
                    this.actor.setTexture(`dog${1 + Math.floor(this.time.now / 85) % 8}`);
            }, onComplete: () => this.advance(),
        });
    }
    refresh() {
        if (!this.ready)
            return;
        this.actor.setVisible(!challengeOpen);
        this.shadow.setVisible(!challengeOpen);
        document.getElementById("camera").hidden = challengeOpen;
        const expected = round?.steps[round.position];
        const key = JSON.stringify([state.objects.map(o => [o.id, o.name, o.status, o.revision, o.art]), target.value, round?.object.id, expected, state.locale, state.dark, mineOpen, state.mine?.id, state.mine?.revision, mineCell, challengeOpen, state.challenge?.revision, challengeTarget]);
        if (key === this.drawn)
            return;
        this.drawn = key;
        this.objects.forEach(a => a.destroy());
        this.objects = [];
        if (mineOpen) {
            drawMine(this);
            return;
        }
        if (challengeOpen) {
            drawChallenge(this);
            return;
        }
        for (const o of state.objects) {
            const s = this.map.stations[o.slot - 1];
            if (!s)
                continue;
            const [x, y] = s.foot, active = round ? o.slot - 1 === expected : o.id === target.value;
            if (state.scene === "farm") {
                this.objects.push(this.add.image(x, y, "soil", "bed").setOrigin(0.5, 1).setDisplaySize(s.width, s.height).setDepth(0));
                if (o.art) {
                    const crop = o.art.slice(5, -12);
                    if (this.textures.exists(crop)) {
                        const size = o.status === "mature" ? 1 : o.status === "needs_water" ? .86 : .69;
                        this.objects.push(this.add.image(x, y - s.height * .51, crop).setDisplaySize(s.width * size, s.height * size).setDepth(y - 1));
                    }
                }
            }
            else if (state.scene !== "market") {
                if (s.silhouette) {
                    const left = Math.min(...s.silhouette.map(p => p[0])), top = Math.min(...s.silhouette.map(p => p[1]));
                    const plate = this.textures.get("painting").getSourceImage();
                    this.objects.push(this.add.image(left, top, `vein-${o.slot}`).setOrigin(0).setScale(576 / plate.width).setDepth(y));
                }
                else {
                    this.objects.push(this.add.image(x, y, "pieces", o.slot).setOrigin(.5, .87).setDisplaySize(s.width, s.height).setDepth(y));
                }
                if (!round && o.status !== "idle" && this.textures.exists("worker")) {
                    this.objects.push(this.add.image(x - s.width * .52, y + 8, "worker").setOrigin(.5, .94).setDisplaySize(35, 35).setDepth(y + 8));
                }
            }
            const caption = round ? labels()[o.slot - 1] : o.name;
            const labelY = state.scene === "farm" ? y + 6 : y - s.height + 2;
            const label = this.add.text(x, labelY, caption, {
                fontFamily: "system-ui,sans-serif", fontSize: "9px", fontStyle: "bold", color: active ? "#332716" : "#fff8e4",
                resolution: 3, padding: { x: 5, y: 2 },
            }).setOrigin(.5, 1).setDepth(502);
            const plaque = this.add.graphics().setDepth(501), left = x - label.width / 2, top = labelY - label.height;
            plaque.fillStyle(0x241c16, .28).fillRoundedRect(left + .5, top + 1.6, label.width, label.height, 3);
            plaque.fillStyle(active ? 0xffdf91 : 0x343934, active ? 1 : .94).fillRoundedRect(left, top, label.width, label.height, 3);
            plaque.lineStyle(.7, active ? 0x966d33 : 0xe6cf98).strokeRoundedRect(left, top, label.width, label.height, 3);
            plaque.fillTriangle(x - 2.8, labelY - .5, x + 2.8, labelY - .5, x, labelY + 3.5);
            const hitTop = Math.min(y - s.height, top), hitBottom = Math.max(y + 4, labelY + 4);
            this.objects.push(plaque, label, this.add.zone(x, (hitTop + hitBottom) / 2, Math.max(s.width, label.width), hitBottom - hitTop)
                .setInteractive({ useHandCursor: true }).setData("object", o.id).setDepth(y + 1));
            if (round && active)
                this.reveal(x, y - s.height / 2, 32);
        }
    }
}
let mineOpen = false, mineCell = 45;
const mineNames = {
    unknown: ["Unexplored", "未探索"], wall: ["Bedrock", "基岩"], floor: ["Passage", "通路"],
    entrance: ["Exit", "出口"], rock: ["Rock · 2 energy", "岩石 · 2 体力"],
    copper: ["Copper · 1 energy", "铜矿 · 1 体力"], hardCopper: ["Hard copper · 2 energy", "硬铜矿 · 2 体力"],
    crystal: ["Crystal · 1 energy", "晶矿 · 1 体力"],
};
const mineLevels = [["Nearby deposits", "近处矿群"], ["Hard-rock shortcut", "硬岩捷径"], ["Crystal pocket", "晶矿岔路"]];
function mineSelect(index) {
    mineCell = index;
    renderMine();
    world.refresh();
}
async function sendMine(action) {
    if (sending || state.paused)
        return;
    const level = Number(document.querySelector("#mine-level").value);
    const m = state.mine;
    if (action === "start") {
        mineOpen = true;
        mineCell = 45;
    }
    await sendChallenge(action, mineCell, 0, level);
    world.refresh();
}
function renderMine() {
    document.getElementById("mine-panel").hidden = !mineOpen;
    document.getElementById("actions").hidden = mineOpen;
    if (!mineOpen)
        return;
    const m = state.mine?.round;
    const playing = m?.phase === "playing", paused = m?.phase === "paused";
    const ended = m && !playing && !paused;
    const level = document.querySelector("#mine-level");
    options(level, mineLevels.map((n, i) => [String(i), text(...n)]));
    level.setAttribute("aria-label", text("Mine layout", "矿图"));
    level.disabled = !!m && !ended;
    if (m && !ended)
        level.value = String(m.level);
    document.getElementById("mine-guide").textContent = text("Bring 2 copper back to the exit. Move: 1 energy. Dig: 1–2. Copper uses 1 pack slot, crystal 2. Select an adjacent tile, then act. No time limit; progress is saved automatically.", "带回 2 块铜矿完成委托。移动耗 1 体力，开采耗 1–2；铜矿占 1 格，晶矿占 2 格。选相邻格再操作。不限时，进度自动保存，可稍后继续。");
    const status = document.getElementById("mine-status");
    status.textContent = m ? text(`Energy ${m.energy}/18 · Pack ${m.load}/4 · Copper ${m.copper}/2 · Crystal ${m.crystal} · Return: ${m.returnCost} energy`, `体力 ${m.energy}/18 · 背包 ${m.load}/4 · 铜矿 ${m.copper}/2 · 晶矿 ${m.crystal} · 返程需 ${m.returnCost} 体力`) : text("Three layouts. Free entry, no LP or inventory cost.", "三张矿图，免费开局，不消耗 LP 或库存。");
    const result = document.getElementById("mine-result");
    result.textContent = "";
    if (paused)
        result.textContent = text("Paused. Continue when ready.", "已暂停，准备好后点击继续。");
    else if (m?.phase === "returned")
        result.textContent = text(`${m.contract ? "Contract complete" : "Returned without the contract"} · ${m.score} points · ${m.moves} moves, ${m.scans} scans, ${m.spent} energy spent. Try the same map with another route.`, `${m.contract ? "委托完成" : "已返回，委托未完成"} · ${m.score} 分 · 移动 ${m.moves} 次，探测 ${m.scans} 次，消耗 ${m.spent} 体力。可以重试同图，比较另一条路线。`);
    else if (m?.phase === "exhausted")
        result.textContent = text("Out of energy before reaching the exit. This haul scores 0. Reserve the displayed return cost next time.", "体力耗尽，未能返回，本次收获计 0 分。下次为界面显示的返程消耗预留体力。");
    else if (m?.phase === "abandoned")
        result.textContent = text("Expedition ended. Choose a layout to try again.", "本局已结束，可选择矿图重新出发。");
    else if (m && m.energy < m.returnCost)
        result.textContent = text("Not enough energy for the known return route.", "剩余体力已不足以沿已知路线返回。");
    const cells = document.querySelector("#mine-cell");
    options(cells, (m?.cells ?? []).map(c => [String(c.index), `${c.index % 7 + 1},${Math.floor(c.index / 7) + 1} · ${text(...mineNames[c.kind])}${c.copper || c.crystal ? text(` · loose ${c.copper} copper, ${c.crystal} crystal`, ` · 地面铜矿 ${c.copper}，晶矿 ${c.crystal}`) : ""}`]));
    cells.value = String(mineCell);
    cells.setAttribute("aria-label", text("Mine tile (column, row)", "矿格（列、行）"));
    cells.hidden = !m;
    const cell = m?.cells[mineCell];
    const adjacent = !!m && Math.abs(m.position % 7 - mineCell % 7) + Math.abs(Math.floor(m.position / 7) - Math.floor(mineCell / 7)) === 1;
    const local = !!m && (adjacent || mineCell === m.position);
    const cost = cell && ["rock", "hardCopper"].includes(cell.kind) ? 2 : 1;
    const definitions = [
        ["start", m ? "Play again" : "Start expedition", m ? "再开一局" : "开始探索", !m || !!ended],
        ["move", "Move · 1", "移动 · 1", !!playing && adjacent && ["floor", "entrance"].includes(cell?.kind ?? "") && m.energy >= 1],
        ["mine", `Dig · ${cost}`, `开采 · ${cost}`, !!playing && adjacent && ["rock", "copper", "hardCopper", "crystal"].includes(cell?.kind ?? "") && m.energy >= cost],
        ["scan", "Scan · 1", "探测 · 1", !!playing && adjacent && m.energy >= 1 && m.cells.some(c => c.kind === "unknown" && Math.abs(c.index % 7 - mineCell % 7) + Math.abs(Math.floor(c.index / 7) - Math.floor(mineCell / 7)) <= 1)],
        ["takeCopper", "Pick up copper", "拾取铜矿", !!playing && local && !!cell?.copper && m.load < 4],
        ["takeCrystal", "Pick up crystal", "拾取晶矿", !!playing && local && !!cell?.crystal && m.load <= 2],
        ["dropCopper", "Drop copper", "放下铜矿", !!playing && mineCell === m.position && m.copper > 0],
        ["dropCrystal", "Drop crystal", "放下晶矿", !!playing && mineCell === m.position && m.crystal > 0],
        ["extract", "Return & score", "返回结算", !!playing && m.position === 45],
        [paused ? "resume" : "pause", paused ? "Continue" : "Pause", paused ? "继续" : "暂停", !!playing || !!paused],
        ["abandon", "End expedition", "结束本局", !!playing || !!paused],
    ];
    const buttons = document.getElementById("mine-actions");
    if (!buttons.childElementCount)
        definitions.forEach(() => buttons.append(document.createElement("button")));
    definitions.forEach(([action, en, zh, enabled], i) => {
        const b = buttons.children[i];
        b.textContent = text(en, zh);
        b.dataset.action = action;
        b.disabled = !enabled || sending || state.paused || state.challengeBusy;
        b.onclick = () => void sendMine(action);
    });
}
// Rendered by the existing Phaser scene. Input and visual selection never own
// energy, ore or completion state; those arrive from the native rule engine.
function drawMine(w) {
    const layer = w.add.container(0, 0).setDepth(1000);
    w.objects.push(layer);
    const bg = w.add.graphics().fillStyle(0x182830).fillRect(-1200, -800, 3000, 2000);
    layer.add(bg);
    const m = state.mine?.round;
    for (let index = 0; index < 49; index++) {
        const x = 288 + (index % 7 - Math.floor(index / 7)) * 32;
        const y = 38 + (index % 7 + Math.floor(index / 7)) * 23;
        const cell = m?.cells[index], kind = cell?.kind ?? "unknown";
        const fill = { unknown: 0x253b45, wall: 0x40515b, floor: 0x6b7779, entrance: 0x4b8a7d, rock: 0x58616c, copper: 0xb4774c, hardCopper: 0x8a684d, crystal: 0x527b93 };
        const g = w.add.graphics();
        g.fillStyle(fill[kind]).fillPoints([{ x, y: y - 21 }, { x: x + 30, y }, { x, y: y + 21 }, { x: x - 30, y }], true);
        g.lineStyle(index === mineCell ? 3 : 1, index === mineCell ? 0xffda83 : 0x8a9ca0, index === mineCell ? 1 : .35)
            .strokePoints([{ x, y: y - 21 }, { x: x + 30, y }, { x, y: y + 21 }, { x: x - 30, y }], true);
        const marker = index === m?.position ? "●" : kind === "entrance" ? "↥" : kind === "copper" || kind === "hardCopper" ? "Cu" : kind === "crystal" ? "◆" : kind === "rock" ? "2" : kind === "unknown" ? "?" : cell?.copper || cell?.crystal ? "+" : "";
        const label = w.add.text(x, y, marker, { fontFamily: "system-ui,sans-serif", fontSize: "17px", color: index === m?.position ? "#fff2bd" : "#ffffff", resolution: 2 }).setOrigin(.5);
        const hit = w.add.zone(x, y, 60, 42).setInteractive(new Phaser.Geom.Polygon([30, 0, 60, 21, 30, 42, 0, 21]), Phaser.Geom.Polygon.Contains).setData("mineCell", index);
        layer.add([g, label, hit]);
    }
}
let challengeOpen = false, challengeTarget = 0;
const productNames = [["Bread", "面包"], ["Fruit", "水果"], ["Milk", "牛奶"]];
const cropNames = [["Wheat", "小麦"], ["Carrot", "胡萝卜"], ["Tomato", "番茄"]];
const challengeNames = { mine: ["Mine expedition", "矿场探索"], factory: ["Little production line", "小小流水线"], farm: ["Six-day harvest", "六日菜篮"], "convenience-store": ["Evening rush", "晚高峰值班"] };
const levelNames = {
    mine: mineLevels,
    factory: [["First split", "第一次分流"], ["Route around the wall", "绕过障碍"], ["Compact workshop", "紧凑车间"]],
    farm: [["Sunny week", "晴天菜篮"], ["Rain before rush orders", "雨天急单"], ["Crop rotation", "轮作挑战"]],
    "convenience-store": [["Quick orders", "单件快单"], ["Full baskets", "双件大单"], ["Concentrated demand", "集中客流"]],
};
const isChallengeEnded = (s) => !!s && ["completed", "returned", "failed", "exhausted", "abandoned"].includes(s.phase);
async function sendChallenge(action, target = challengeTarget, value = 0, chosenLevel) {
    if (sending || state.paused || state.challengeBusy)
        return;
    const s = state.challenge;
    const level = chosenLevel ?? Number(document.querySelector('#challenge-level').value);
    await send({ id: '', revision: '', action: 'challenge', name: '', status: '', label: '', slot: 0 }, 'challenge', 0, {
        rulesVersion: 1, id: s?.id ?? '', revision: s?.revision ?? 0, action, target, value, level,
    });
    for (let i = 0; state.challengeBusy && i < 150; i++) {
        await new Promise(resolve => setTimeout(resolve, 20));
        await sync().catch(() => { });
    }
    renderControls();
    world.refresh();
}
function challengeSelect(index) { challengeTarget = index; renderChallenge(); world.refresh(); }
function challengeButton(action, en, zh, enabled, value = 0, target = challengeTarget) {
    const b = document.createElement('button');
    b.textContent = text(en, zh);
    b.dataset.action = action;
    b.dataset.value = String(value);
    b.disabled = !enabled || sending || state.paused || state.challengeBusy;
    b.onclick = () => void sendChallenge(action, target, value);
    return b;
}
function renderChallenge() {
    const entry = document.getElementById('challenge-entry'), open = document.querySelector('#challenge-open');
    entry.hidden = state.scene === 'market';
    open.textContent = challengeOpen ? text('Back to jobs', '返回日常') : text(...(challengeNames[state.scene] ?? ['Play', '自由开局']));
    open.disabled = !!round || sending || state.challengeBusy || !world.ready;
    document.getElementById('challenge-panel').hidden = !challengeOpen || state.scene === 'mine';
    document.getElementById('actions').hidden = challengeOpen;
    const s = state.challenge;
    const retry = document.querySelector('#challenge-retry');
    retry.hidden = !challengeOpen || !state.challengeError;
    retry.textContent = text('Retry saved game', '重试读取存档');
    retry.disabled = sending || state.challengeBusy || state.paused;
    const records = document.getElementById('challenge-records');
    records.hidden = !challengeOpen;
    records.textContent = state.challengeError ? text('Could not read or save this game. Retry to reconcile saved progress.', '读取或保存失败，请重试核对存档。') :
        text('Challenge book · ', '挑战册 · ') + (s?.records.length ? s.records.map(r => `${text(...levelNames[state.scene][r.level])}: ${r.best} ${text('best', '最高分')} / ${r.completions} ${text('finishes', '次完成')}`).join(' · ') : text('No records yet. Progress is saved automatically.', '暂无纪录。局面自动保存，可随时回来继续。'));
    if (!challengeOpen || state.scene === 'mine')
        return;
    const ended = isChallengeEnded(s), ready = s?.phase === 'ready', paused = s?.phase === 'paused', playing = s?.phase === 'playing', setup = s?.phase === 'setup';
    const level = document.querySelector('#challenge-level');
    options(level, levelNames[state.scene].map((name, i) => [String(i), text(...name)]));
    level.setAttribute('aria-label', text('Challenge', '挑战关卡'));
    level.disabled = !(ready || ended);
    if (s && !ready && !ended)
        level.value = String(s.level);
    const targets = document.querySelector('#challenge-target');
    targets.setAttribute('aria-label', text('Selected object', '选中对象'));
    const buttons = document.getElementById('challenge-actions');
    const active = !!playing && !paused;
    const controls = [challengeButton('start', ended ? 'Play again' : 'Start challenge', ended ? '再开一局' : '开始挑战', !!ready || ended)];
    let status = '', guide = '', result = '', details = '';
    if (paused)
        result = text('Paused. Continue when ready.', '已暂停，准备好后点击继续。');
    if (ended)
        result = text(`Finished · ${s.score} points. Try another plan or another challenge.`, `本局结束 · ${s.score} 分。可以改用另一种方案，或选择其他关卡。`);
    if (state.scene === 'convenience-store') {
        const r = s?.shop;
        guide = text('Two trays, shelf capacity 6. Pack costs 1 beat, checkout 1, restock up to 3 units costs 3. Preview the next two arrivals; serve before patience runs out. Plan at your own pace.', '两个托盘、货架容量 6。配一件耗 1 拍、收银 1 拍、补同类最多 3 件耗 3 拍。预告后两位顾客；耐心耗尽就离店，思考不限时。');
        status = r ? text(`Beat ${r.beat} · Served ${r.served}/8 · Lost ${r.lost} · Stock `, `第 ${r.beat} 拍 · 已服务 ${r.served}/8 · 流失 ${r.lost} · 库存 `) + r.stock.map((n, i) => `${text(...productNames[i])} ${n}`).join(' / ') : '';
        const waiting = r?.customers.filter(c => c.status === 'waiting') ?? [];
        options(targets, waiting.map(c => [String(c.id), `${text('Customer', '顾客')} ${c.id + 1} · ${text('Patience', '耐心')} ${c.patience}`]));
        if (!waiting.some(c => c.id === challengeTarget) && waiting.length)
            challengeTarget = waiting[0].id;
        targets.value = String(challengeTarget);
        const customer = waiting.find(c => c.id === challengeTarget);
        details = (customer ? text('Selected order: ', '当前订单：') + customer.wants.map((n, i) => n ? `${text(...productNames[i])} ${customer.packed[i]}/${n}` : '').filter(Boolean).join(' / ') : '') + text(' · Next: ', ' · 后续：') + (r?.customers.filter(c => c.status === 'upcoming').slice(0, 2).map(c => `#${c.id + 1} +${c.arrival - (r?.beat ?? 0)} ${text('beats', '拍')} · ` + c.wants.map((n, i) => n ? `${text(...productNames[i])}×${n}` : '').filter(Boolean).join('/')).join('; ') ?? '');
        for (let i = 0; i < 3; i++) {
            if (setup) {
                controls.push(challengeButton('stock', `${text(...productNames[i])} −`, `${text(...productNames[i])} −`, !!r && r.stock[i] > 0, r ? Math.max(0, r.stock[i] - 1) : 0, i));
                controls.push(challengeButton('stock', `${text(...productNames[i])} +`, `${text(...productNames[i])} +`, !!r && r.stock.reduce((a, b) => a + b, 0) < 6, r ? Math.min(6, r.stock[i] + 1) : 0, i));
            }
            else {
                controls.push(challengeButton('pack', `Pack ${productNames[i][0]}`, `配${productNames[i][1]}`, active && !!customer && !!r && r.stock[i] > 0 && customer.packed[i] < customer.wants[i], i));
                controls.push(challengeButton('restock', `Restock ${productNames[i][0]}`, `补${productNames[i][1]}`, active && !!r && r.stock.reduce((a, b) => a + b, 0) < 6, 0, i));
            }
        }
        controls.push(challengeButton('open', 'Open shop', '开门营业', !!setup), challengeButton('checkout', 'Checkout', '收银', active && !!customer && customer.packed.every((v, i) => v === customer.wants[i])), challengeButton('wait', 'Wait 1 beat', '等待 1 拍', active));
        if (ended && r)
            result += text(` ${r.served} served, ${r.lost} left; ${r.restocks} restocks cost ${r.restocks * 3} beats.`, ` 服务 ${r.served} 人，流失 ${r.lost} 人；补货 ${r.restocks} 次占用 ${r.restocks * 3} 拍。`);
    }
    else if (state.scene === 'farm') {
        const r = s?.garden;
        guide = text('Six game days, 3 labor/day. Plant or harvest: 1 labor; water all beds: 1. Rain waters for free. End day to grow; harvest the next day. Deliver before deadlines. Level 3 adds rotation penalties.', '六个游戏日，每日 3 劳力。播种或收获耗 1，浇全部田耗 1；雨天自动浇水。日终生长、次日收获，截止前交单。第三关连续同种作物多需一天。');
        status = r ? text(`Day ${r.day}/6 · Labor ${r.labor}/3 · ${r.weather[r.day - 1] ? 'Rain' : 'Sun'} · Delivered ${r.delivered}/3 · Harvest `, `第 ${r.day}/6 日 · 劳力 ${r.labor}/3 · ${r.weather[r.day - 1] ? '雨天' : '晴天'} · 交付 ${r.delivered}/3 · 收成 `) + r.inventory.map((n, i) => `${text(...cropNames[i])} ${n}`).join(' / ') : '';
        options(targets, [0, 1, 2].map(i => [String(i), `${text('Plot', '地块')} ${i + 1}`]));
        targets.value = String(challengeTarget);
        const plot = r?.plots[challengeTarget];
        details = (plot && plot.crop >= 0 ? `${text(...cropNames[plot.crop])} ${plot.growth}/${plot.needed} · ` : '') + (r?.orders.map(o => `${text(...cropNames[o.crop])}: ${text('day', '第')}${o.due} ${o.status === 'delivered' ? text('delivered', '已交付') : o.status === 'missed' ? text('missed', '已错过') : text('due', '日截止')}`).join(' / ') ?? '');
        cropNames.forEach((name, i) => controls.push(challengeButton('plant', `Plant ${name[0]}`, `种${name[1]}`, active && !!r && r.labor > 0 && plot?.crop === -1, i)));
        controls.push(challengeButton('harvest', 'Harvest', '收获', active && !!r && r.labor > 0 && !!plot && plot.crop >= 0 && plot.growth >= plot.needed), challengeButton('water', 'Water all', '浇全部田', active && !!r && r.labor > 0 && !r.watered && !r.weather[r.day - 1]));
        r?.orders.forEach((o, i) => controls.push(challengeButton('deliver', `Deliver ${cropNames[o.crop][0]}`, `交付${cropNames[o.crop][1]}`, active && o.status === 'open' && r.inventory[o.crop] > 0, 0, i)));
        controls.push(challengeButton('endDay', 'End this day', '结束今天', active));
        if (ended && r)
            result += text(` ${r.delivered}/3 orders delivered. Missed deadlines: ${r.orders.filter(o => o.status === 'missed').length}.`, ` 完成 ${r.delivered}/3 单，错过 ${r.orders.filter(o => o.status === 'missed').length} 单截止日。`);
    }
    else if (state.scene === 'factory') {
        const r = s?.factory;
        guide = text('Route A: press → exit; B: press → assembler → exit. Splitters send A straight, B clockwise. Arrows show outputs. Place/rotate before testing; reset keeps the layout. Each step advances one beat.', 'A：压制→出口；B：压制→装配→出口。分流器让 A 直行、B 顺时针转向。箭头为出料方向。试运行前布置，重置保留布局；每次推进一拍。');
        status = r ? text(`Beat ${r.tick}/${r.limit} · Delivered A ${r.delivered[0]}/3, B ${r.delivered[1]}/3 · Tiles ${r.used}/${r.budget}`, `第 ${r.tick}/${r.limit} 拍 · 交付 A ${r.delivered[0]}/3，B ${r.delivered[1]}/3 · 占地 ${r.used}/${r.budget}`) : '';
        options(targets, Array.from({ length: 30 }, (_, i) => [String(i), `${i % 6 + 1},${Math.floor(i / 6) + 1} · ${factoryLabel(r?.tiles[i].kind ?? 'empty')}`]));
        targets.value = String(challengeTarget);
        const editable = active && r?.tick === 0 && !['source', 'exit', 'wall'].includes(r.tiles[challengeTarget]?.kind);
        for (const [action, en, zh] of [['belt', 'Belt →', '传送带 →'], ['press', 'Press →', '压制台 →'], ['assembler', 'Assembler →', '装配台 →'], ['splitter', 'Splitter →↓', '分流器 →↓'], ['buffer', 'Buffer →', '缓冲区 →'], ['rotate', 'Rotate', '旋转'], ['erase', 'Remove', '移除']])
            controls.push(challengeButton(action, en, zh, !!editable));
        controls.push(challengeButton('step', 'Step 1 beat', '推进 1 拍', active), challengeButton('reset', 'Reset trial', '重置试运行', (active || ended) && !!r && r.tick > 0));
        details = text('Input sequence: ', '原料顺序：') + (r?.input.map(v => v === 0 ? 'A' : 'B').join(' → ') ?? '');
        const tile = r?.tiles[challengeTarget];
        if (tile?.blocked)
            status += ` · ${blockLabel(tile.blocked)}`;
        if (ended && r)
            result += text(` ${r.tick} beats; ${r.used} tiles. Reset trial to refine this layout.`, ` 用时 ${r.tick} 拍，占地 ${r.used} 格。可重置试运行，继续改进当前布局。`);
    }
    controls.push(challengeButton(paused ? 'resume' : 'pause', paused ? 'Continue' : 'Pause', paused ? '继续' : '暂停', active || !!setup || !!paused), challengeButton('abandon', 'End challenge', '结束本局', active || !!setup || !!paused));
    // Keep existing button nodes during native replies so keyboard focus survives.
    if (buttons.childElementCount !== controls.length)
        buttons.replaceChildren(...controls);
    else
        controls.forEach((fresh, i) => { const b = buttons.children[i]; b.textContent = fresh.textContent; b.dataset.action = fresh.dataset.action; b.dataset.value = fresh.dataset.value; b.disabled = fresh.disabled; b.onclick = fresh.onclick; });
    document.getElementById('challenge-guide').textContent = guide;
    document.getElementById('challenge-status').textContent = status || text('Choose a challenge. Your progress is saved automatically.', '选择关卡开始，进度会自动保存。');
    document.getElementById('challenge-result').textContent = result;
    document.getElementById('challenge-details').textContent = details;
}
function factoryLabel(kind) { const labels = { empty: ['Empty', '空地'], source: ['Input', '进料'], exit: ['Output', '出货'], wall: ['Wall', '障碍'], belt: ['Belt', '传送带'], press: ['Press', '压制'], assembler: ['Assembly', '装配'], splitter: ['Split', '分流'], buffer: ['Buffer', '缓冲'] }; return text(...(labels[kind] ?? ['', ''])); }
function blockLabel(kind) { const labels = { processing: ['Processing', '加工中'], noRoute: ['No output route', '缺少出料路线'], wrongStage: ['Wrong processing stage', '工序不匹配'], downstream: ['Downstream blocked', '下游堵塞'] }; return text(...labels[kind]); }
function drawChallenge(w) {
    const layer = w.add.container(0, 0).setDepth(1000);
    w.objects.push(layer);
    layer.add(w.add.graphics().fillStyle(state.dark ? 0x182830 : 0xf1eadb).fillRect(-1200, -800, 3000, 2000));
    const ink = state.dark ? '#f4efdf' : '#263d40';
    const label = (x, y, content, size = 15) => { const t = w.add.text(x, y, content, { fontFamily: 'system-ui,sans-serif', fontSize: `${size}px`, color: ink, resolution: 2, wordWrap: { width: 150 }, align: 'center' }).setOrigin(.5); layer.add(t); return t; };
    const box = (x, y, width, height, index, fill) => { const g = w.add.graphics().fillStyle(state.dark && fill === 0x9bbdab ? 0x345560 : fill).fillRoundedRect(x - width / 2, y - height / 2, width, height, 8).lineStyle(index === challengeTarget ? 3 : 1, index === challengeTarget ? 0xc58c38 : 0x879790).strokeRoundedRect(x - width / 2, y - height / 2, width, height, 8); layer.add(g); layer.add(w.add.zone(x, y, width, height).setInteractive({ useHandCursor: true }).setData('challengeTarget', index)); };
    const s = state.challenge;
    label(288, 24, text(...challengeNames[state.scene]), 20).setWordWrapWidth(520);
    if (s?.shop) {
        const r = s.shop;
        productNames.forEach((n, i) => { box(112 + i * 174, 78, 158, 64, -1, 0x9bbdab); label(112 + i * 174, 78, `${text(...n)} × ${r.stock[i]}`); });
        const waiting = r.customers.filter(c => c.status === 'waiting');
        waiting.forEach((c, i) => { box(112 + i * 174, 195, 158, 142, c.id, state.dark ? 0x345560 : 0xffffff); label(112 + i * 174, 151, `${text('Customer', '顾客')} ${c.id + 1} · ${c.patience}`, 17); label(112 + i * 174, 204, c.wants.map((n, j) => n ? `${text(...productNames[j])} ${c.packed[j]}/${n}` : '').filter(Boolean).join('\n')); });
        if (isChallengeEnded(s)) {
            label(288, 190, text(`All 8 customers accounted for\nServed ${r.served} · Lost ${r.lost}`, `八位顾客已全部结算\n服务 ${r.served} · 流失 ${r.lost}`), 20).setWordWrapWidth(500);
        }
        const preview = r.customers.filter(c => c.status === 'upcoming').slice(0, 2).map(c => `#${c.id + 1} +${c.arrival - r.beat}: ` + c.wants.map((n, i) => n ? `${text(...productNames[i])}×${n}` : '').filter(Boolean).join(' ')).join('\n');
        label(288, 310, text('Next: ', '接下来：') + preview, 13).setWordWrapWidth(510);
    }
    else if (s?.garden) {
        const r = s.garden;
        r.plots.forEach((p, i) => { box(112 + i * 174, 132, 158, 140, i, 0x9bbdab); label(112 + i * 174, 91, `${text('Plot', '地块')} ${i + 1}`); label(112 + i * 174, 137, p.crop < 0 ? text('Ready to plant', '等待播种') : `${text(...cropNames[p.crop])}\n${p.growth}/${p.needed}`); label(112 + i * 174, 179, p.crop >= 0 && p.growth >= p.needed ? text('Harvest ready', '可收获') : '', 12); });
        r.orders.forEach((o, i) => { label(112 + i * 174, 248, `${text(...cropNames[o.crop])}\n${text('Due day', '截止日')} ${o.due}\n${o.status === 'delivered' ? text('Delivered', '已交付') : o.status === 'missed' ? text('Missed', '已错过') : text('Open order', '待交付')}`, 14); });
        label(288, 322, r.weather.map((rain, i) => `${i + 1}:${rain ? text('Rain', '雨') : text('Sun', '晴')}`).join('  '), 13).setWordWrapWidth(520);
    }
    else if (s?.factory) {
        const r = s.factory;
        r.tiles.forEach((t, i) => { const x = 70 + i % 6 * 87, y = 68 + Math.floor(i / 6) * 58; box(x, y, 79, 52, i, t.kind === 'wall' ? 0x6b7074 : t.kind === 'empty' ? (state.dark ? 0x2a434b : 0xe1dccf) : 0x9bbdab); const arrow = ['→', '↓', '←', '↑'][t.direction]; label(x, y - 10, factoryLabel(t.kind) + (t.kind === 'empty' || t.kind === 'wall' || t.kind === 'exit' ? '' : arrow), 11).setColor(t.kind === 'wall' ? '#ffffff' : ink); label(x, y + 10, t.parts.map(p => `${p.product === 0 ? 'A' : 'B'}${p.stage}`).join(' ') + (t.blocked ? ' !' : ''), 13); });
    }
    else
        label(288, 175, text('Choose a level and start.', '选择关卡，开始挑战。'), 20).setWordWrapWidth(450);
}
/// <reference path="./world.ts" />
/// <reference path="./mine.ts" />
/// <reference path="./challenge.ts" />
const field = document.querySelector("#field");
const target = document.querySelector("#target");
const seed = document.querySelector("#seed");
const act = document.querySelector("#act");
const notice = document.querySelector("#notice");
const roundPanel = document.querySelector("#round");
let state, sending = false, message = "", game;
let round;
const text = (en, zh) => (state.locale === "en-US" ? en : zh);
const names = {
    farm: ["Farm", "农场种菜"],
    market: ["Niuma Market", "牛马市场"],
    factory: ["Factory", "工厂打螺丝"],
    mine: ["Mine", "矿场挖矿"],
    "convenience-store": ["Convenience Store", "便利店值班"],
};
const actions = {
    enter: ["Enter", "进入"],
    plant: ["Plant", "播种"],
    water: ["Water", "浇水"],
    harvest: ["Harvest", "采收"],
    start: ["Start job", "开始打工"],
    care: ["Care", "照看"],
    claim: ["Claim", "领取"],
};
const selected = () => state.objects.find((entry) => entry.id === target.value);
function options(select, values) {
    if (values.length === select.length &&
        values.every(([id, name], i) => select.options[i].value === id && select.options[i].text === name))
        return;
    const current = select.value;
    select.replaceChildren(...values.map(([id, name]) => new Option(name, id)));
    select.value = values.some(([id]) => id === current) ? current : (values[0]?.[0] ?? "");
}
function labels() {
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
    document.querySelector("h1").textContent = text(title[0], title[1]);
    document.documentElement.lang = state.locale;
    document.body.classList.toggle("dark", state.dark);
    document.body.dataset.map = state.scene;
    options(target, state.objects.map((o) => [o.id, `${o.name} · ${o.label}`]));
    options(seed, (state.seeds ?? []).map((s) => [s.key, s.name]));
    const o = selected();
    if (round &&
        (round.object.id !== o?.id || round.object.revision !== o?.revision))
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
        const b = document.getElementById(id);
        b.title = name;
        b.setAttribute("aria-label", name);
    }
    roundPanel.hidden = !round;
    if (round) {
        const parts = labels();
        const step = round.steps[round.position];
        const prompt = state.scene === "mine"
            ? text("Excavate", "开采")
            : state.scene === "factory"
                ? text("Fit part", "装配零件")
                : text("Order", "顾客订单");
        roundPanel.querySelector("span").textContent =
            `${prompt} ${round.position + 1}/${round.steps.length} · ${parts[step]}`;
        const pieces = document.querySelector("#pieces");
        if (!pieces.childElementCount)
            parts.forEach((name, i) => {
                const b = document.createElement("button");
                b.textContent = name;
                b.onclick = () => void playPiece(i);
                pieces.append(b);
            });
        Array.from(pieces.children).forEach((button, i) => button.classList.toggle("requested", i === step));
        const cancel = document.querySelector("#cancel");
        cancel.textContent = text("Leave round", "结束本局");
    }
    else
        document.querySelector("#pieces").replaceChildren();
    renderMine();
    renderChallenge();
}
function receive(next) {
    if (next.protocol !== 1 ||
        (state && (state.session !== next.session || next.frame <= state.frame)))
        return;
    state = next;
    if (next.challenge?.mine)
        state.mine = { id: next.challenge.id, revision: next.challenge.revision, round: { ...next.challenge.mine, phase: next.challenge.phase } };
    if (next.scene === "factory") {
        const a = next.assembly, o = selected();
        if (a && !a.ended && o)
            round = {
                object: o,
                steps: a.order.map((n) => n - 1),
                position: a.position,
            };
        else
            round = undefined;
    }
    renderControls();
    world.refresh();
    if (game) {
        if (state.paused || document.hidden)
            game.loop.sleep();
        else if (!game.loop.running)
            game.loop.wake();
    }
}
async function sync(path = "state") {
    const res = await fetch(path);
    if (!res.ok)
        throw new Error("state");
    receive(await res.json());
}
async function send(o, action = o.action, part = 0, challenge) {
    if (sending || state.paused)
        return;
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
            message = text("The map changed. Select the action again.", "地图状态已变化，请重新选择操作。");
        await sync();
    }
    catch {
        message = text("Connection interrupted. Checking the saved map…", "连接中断，正在核对存档…");
        void sync().catch(() => { });
    }
    finally {
        sending = false;
        renderControls();
    }
}
function interact(o) {
    if (!o.action || sending || state.paused || round)
        return;
    if (state.busy) {
        message = text("Map refreshing. Choose the action again.", "地图正在刷新，请再选择一次操作。");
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
        steps: state.scene === "mine"
            ? [first, (first + 1) % 3, (first + 2) % 3]
            : [first % 2, 1 - (first % 2), 2],
        position: 0,
    };
    message = "";
    renderControls();
    world.refresh();
}
async function playPiece(i) {
    if (!round || sending || state.paused)
        return;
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
        if (s)
            world.reveal(s.foot[0], s.foot[1] - s.height / 2, 32);
    }
};
act.onclick = () => {
    const o = selected();
    if (o)
        world.approach(o);
};
document.querySelector("#cancel").onclick = () => {
    if (round && state.scene === "factory") {
        void send(round.object, "leave");
        return;
    }
    round = undefined;
    renderControls();
    world.refresh();
};
document.getElementById("plus").onclick = () => world.zoom(0.25);
document.getElementById("minus").onclick = () => world.zoom(-0.25);
document.getElementById("center").onclick = () => {
    if (world.ready)
        world.cameras.main.centerOn(world.actor.x, world.actor.y);
};
field.onkeydown = (e) => {
    if (!world.ready || round || state.paused)
        return;
    if (challengeOpen && !mineOpen) {
        const width = state.scene === 'factory' ? 6 : 3, limit = state.scene === 'factory' ? 30 : state.scene === 'farm' ? 3 : 8;
        const delta = { ArrowUp: -width, ArrowDown: width, ArrowLeft: -1, ArrowRight: 1 };
        if (e.key in delta) {
            e.preventDefault();
            challengeSelect(Math.max(0, Math.min(limit - 1, challengeTarget + delta[e.key])));
        }
        return;
    }
    if (mineOpen) {
        const delta = { ArrowUp: -7, ArrowDown: 7, ArrowLeft: -1, ArrowRight: 1 };
        if (e.key in delta) {
            e.preventDefault();
            const next = mineCell + delta[e.key];
            if (next >= 0 && next < 49 && (Math.abs(delta[e.key]) === 7 || Math.floor(next / 7) === Math.floor(mineCell / 7)))
                mineSelect(next);
        }
        return;
    }
    const dirs = {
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
    if (!game)
        return;
    if (document.hidden)
        game.loop.sleep();
    else if (!state.paused) {
        game.loop.wake();
        void sync().catch(() => { });
    }
});
document.querySelector("#mine-cell").onchange = (e) => mineSelect(Number(e.target.value));
document.querySelector('#challenge-target').onchange = (e) => challengeSelect(Number(e.target.value));
document.getElementById('challenge-retry').onclick = () => void sendChallenge('reload');
document.getElementById('challenge-open').onclick = async () => {
    if (challengeOpen && state.challenge && !isChallengeEnded(state.challenge) && state.challenge.phase !== 'paused')
        await sendChallenge('pause');
    challengeOpen = !challengeOpen;
    mineOpen = challengeOpen && state.scene === 'mine';
    world.tweens.killTweensOf(world.actor);
    world.route = [];
    world.goal = undefined;
    world.moving = false;
    renderControls();
    world.drawn = '';
    world.refresh();
    world.frameMap();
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
