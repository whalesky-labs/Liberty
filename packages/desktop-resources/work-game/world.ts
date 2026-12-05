/// <reference path="./maps.ts" />

class WorkWorld extends Phaser.Scene {
  map!: PaintedMap;
  floor!: Map<string, Point>;
  actor!: Phaser.GameObjects.Image;
  shadow!: Phaser.GameObjects.Ellipse;
  objects: Phaser.GameObjects.GameObject[] = [];
  cell!: Point;
  route: Point[] = [];
  goal?: WorkObject;
  moving = false;
  ready = false;
  drawn = "";
  baseZoom = 1;
  magnification = 1;
  down?: { x: number; y: number; sx: number; sy: number };
  dragged = false;

  // Lift each painted vein out of its own plate so it occludes by its footprint.
  cutVein(slot: number, outline: Point[]) {
    const image = this.textures.get("painting").getSourceImage() as HTMLImageElement;
    const scale = image.width / 576;
    const xs = outline.map(p => p[0]), ys = outline.map(p => p[1]);
    const left = Math.min(...xs), top = Math.min(...ys);
    const texture = this.textures.createCanvas(`vein-${slot}`, Math.ceil((Math.max(...xs) - left) * scale), Math.ceil((Math.max(...ys) - top) * scale))!;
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
    for (let i = 1; i <= 8; i++) this.load.image(`dog${i}`, `art/dog-walk-0${i}.png`);
    if (state.scene === "farm") {
      this.load.image("soil", "art/plot-carrot-soil.png");
      for (const s of state.seeds ?? []) this.load.image(s.key, `art/crop-${s.key}-overlay.png`);
    } else if (state.scene !== "market") {
      this.load.image("pieces", "station-pieces.svg");
      const kind = state.scene === "convenience-store" ? "store" : state.scene;
      this.load.image("worker", `art/${kind}-worker-frame-1.png`);
    }
  }
  create() {
    // Leave the native retry/basic-view path available if the main painting failed to decode.
    if (!this.textures.exists("painting") || !this.textures.exists("dog1") ||
      (state.scene === "farm" && !this.textures.exists("soil")) ||
      (state.scene !== "farm" && state.scene !== "market" && !this.textures.exists("pieces"))) return;
    this.add.image(0, 0, "painting").setOrigin(0).setDisplaySize(576, 384).setDepth(-1);
    this.map.stations.forEach((s, i) => { if (s.silhouette) this.cutVein(i + 1, s.silhouette); });
    if (this.textures.exists("pieces")) {
      const row = state.scene === "mine" ? 0 : state.scene === "factory" ? 1 : 2;
      for (let i = 0; i < 3; i++) this.textures.get("pieces").add(i + 1, 0, i * 256, row * 256, 256, 256);
    }
    if (state.scene === "farm") this.textures.get("soil").add("bed", 0, 125, 211, 798, 622);
    this.floor = paintedFloor(this.map);
    this.cell = nearestTile(this.floor, ...this.map.spawn)!;
    const [x, y] = project(this.cell);
    this.shadow = this.add.ellipse(x, y, 20, 6, 0x443021, 0.32);
    this.actor = this.add.image(x, y, "dog1").setOrigin(0.5, 0.84).setDisplaySize(42, 35);
    this.actorDepth();
    this.cameras.main.setBounds(0, 0, 576, 384);
    this.frameMap();
    this.scale.on("resize", () => this.frameMap(true));
    this.input.on("pointerdown", (p: Phaser.Input.Pointer) => {
      this.dragged = false;
      this.down = { x: p.x, y: p.y, sx: this.cameras.main.scrollX, sy: this.cameras.main.scrollY };
    });
    this.input.on("pointermove", (p: Phaser.Input.Pointer) => {
      if (!p.isDown || !this.down) return;
      const d = this.down, cam = this.cameras.main;
      if (Math.hypot(p.x - d.x, p.y - d.y) > 6) this.dragged = true;
      if (this.dragged) cam.setScroll(d.sx + (d.x - p.x) / cam.zoom, d.sy + (d.y - p.y) / cam.zoom);
    });
    this.input.on("pointerup", (p: Phaser.Input.Pointer) => {
      this.down = undefined;
      if (this.dragged || state.paused) return;
      field.focus({ preventScroll: true });
      if (challengeOpen && !mineOpen) {
        const hit=this.input.hitTestPointer(p).find(item=>typeof item.getData("challengeTarget")==="number" && item.getData("challengeTarget")>=0);
        if(hit)challengeSelect(hit.getData("challengeTarget"));return;
      }
      if (mineOpen) {
        const hit = this.input.hitTestPointer(p).find(item => typeof item.getData("mineCell") === "number");
        if (hit) mineSelect(hit.getData("mineCell"));
        return;
      }
      const hit = this.input.hitTestPointer(p).find(item => item.getData("object"));
      const o = state.objects.find(entry => entry.id === hit?.getData("object"));
      if (o) {
        if (round) { void playPiece(o.slot - 1); return; }
        target.value = o.id;
        message = "";
        renderControls();
        this.refresh();
        if (o.action === "plant") seed.focus();
        this.approach(o, o.action !== "plant");
      } else if (!round) {
        const pt = this.cameras.main.getWorldPoint(p.x, p.y);
        this.walk(nearestTile(this.floor, pt.x, pt.y, 12));
      }
    });
    this.input.on("wheel", (_p: unknown, _over: unknown, _dx: number, dy: number) => this.zoom(dy < 0 ? 0.15 : -0.15));
    this.ready = true;
    renderControls();
    this.refresh();
    void sync("ready").catch(() => {});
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
    const center: Point = [cam.midPoint.x, cam.midPoint.y];
    this.baseZoom = Math.max(cam.width / 576, cam.height / 384,
      Math.min(cam.width / this.map.view[0], cam.height / this.map.view[1]));
    cam.setZoom(this.baseZoom * this.magnification);
    if (resize && this.ready) cam.centerOn(...center);
    else if (this.magnification === 1) cam.centerOn(...this.map.center);
    else cam.centerOn(this.actor.x, this.actor.y);
    if (resize && round) {
      const s = this.map.stations[round.steps[round.position]];
      this.reveal(s.foot[0], s.foot[1] - s.height / 2, 32);
    }
  }
  zoom(delta: number) {
    if (!this.ready) return;
    this.magnification = Phaser.Math.Clamp(this.magnification + delta, 1, 2.5);
    this.frameMap();
  }
  reveal(x: number, y: number, padding: number) {
    const cam = this.cameras.main;
    const dx = x - (cam.scrollX + cam.width / 2), dy = y - (cam.scrollY + cam.height / 2);
    if (Math.abs(dx) + padding > cam.displayWidth / 2 || Math.abs(dy) + padding > cam.displayHeight / 2) cam.centerOn(x, y);
  }
  walk(to?: Point, o?: WorkObject) {
    if (!to || !this.ready || this.moving || !this.floor.has(tileKey(to))) return;
    this.route = walkPath(this.cell, to, this.floor);
    if (!this.route.length && tileKey(this.cell) !== tileKey(to)) return;
    this.goal = o;
    this.advance();
  }
  approach(o: WorkObject, use = true) {
    const station = this.map.stations[o.slot - 1];
    if (!station || round || sending || challengeOpen) return;
    this.walk(nearestTile(this.floor, ...station.stand), use ? o : undefined);
  }
  actorDepth() {
    this.shadow.setPosition(this.actor.x, this.actor.y).setDepth(this.actor.y - 0.2);
    this.actor.setDepth(this.actor.y);
  }
  advance() {
    if (state.paused || document.hidden) return;
    const next = this.route.shift();
    if (!next) {
      const o = this.goal;
      this.goal = undefined;
      this.moving = false;
      this.actor.setTexture("dog1");
      if (o && selected()?.id === o.id && selected()?.revision === o.revision) interact(o);
      return;
    }
    this.moving = true;
    const [x, y] = project(next);
    this.actor.setFlipX(x < this.actor.x);
    this.cell = next;
    this.tweens.add({ targets: this.actor, x, y, duration: state.reduced ? 1 : 70,
      onUpdate: () => {
        this.actorDepth();
        if (!state.reduced) this.actor.setTexture(`dog${1 + Math.floor(this.time.now / 85) % 8}`);
      }, onComplete: () => this.advance(),
    });
  }
  refresh() {
    if (!this.ready) return;
    this.actor.setVisible(!challengeOpen); this.shadow.setVisible(!challengeOpen);
    document.getElementById("camera")!.hidden = challengeOpen;
    const expected = round?.steps[round.position];
    const key = JSON.stringify([state.objects.map(o => [o.id, o.name, o.status, o.revision, o.art]), target.value, round?.object.id, expected, state.locale, state.dark, mineOpen, state.mine?.id, state.mine?.revision, mineCell, challengeOpen, state.challenge?.revision, challengeTarget]);
    if (key === this.drawn) return;
    this.drawn = key;
    this.objects.forEach(a => a.destroy());
    this.objects = [];
    if (mineOpen) { drawMine(this); return; }
    if (challengeOpen) {drawChallenge(this);return;}
    for (const o of state.objects) {
      const s = this.map.stations[o.slot - 1];
      if (!s) continue;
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
      } else if (state.scene !== "market") {
        if (s.silhouette) {
          const left = Math.min(...s.silhouette.map(p => p[0])), top = Math.min(...s.silhouette.map(p => p[1]));
          const plate = this.textures.get("painting").getSourceImage();
          this.objects.push(this.add.image(left, top, `vein-${o.slot}`).setOrigin(0).setScale(576 / plate.width).setDepth(y));
        } else {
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
      if (round && active) this.reveal(x, y - s.height / 2, 32);
    }
  }
}
