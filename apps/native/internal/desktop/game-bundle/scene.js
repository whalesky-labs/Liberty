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
        if (!station || round || sending)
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
        const expected = round?.steps[round.position];
        const key = JSON.stringify([state.objects.map(o => [o.id, o.name, o.status, o.revision, o.art]), target.value, round?.object.id, expected, state.locale]);
        if (key === this.drawn)
            return;
        this.drawn = key;
        this.objects.forEach(a => a.destroy());
        this.objects = [];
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
/// <reference path="./world.ts" />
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
    notice.textContent = message || state.notice;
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
}
function receive(next) {
    if (next.protocol !== 1 ||
        (state && (state.session !== next.session || next.frame <= state.frame)))
        return;
    state = next;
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
async function send(o, action = o.action, part = 0) {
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
}
void boot().catch(() => {
    notice.textContent = "Scene unavailable / 场景未能加载";
});
