type Point = [number, number];

interface Station {
  foot: Point;
  stand: Point;
  width: number;
  height: number;
  silhouette?: Point[];
}
interface PaintedMap {
  plate: string;
  // Composition and foot positions use the same 576 x 384 plane as the paintings.
  center: Point;
  view: Point;
  spawn: Point;
  laneWidth: number;
  lanes: Point[][];
  stations: Station[];
}

const maps: Record<MapKey, PaintedMap> = {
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
      { foot: [146, 208], stand: [170, 225], width: 69, height: 39, silhouette: [[102,197],[110,180],[128,169],[149,167],[167,178],[185,186],[192,201],[179,211],[142,214],[116,207]] },
      { foot: [410, 216], stand: [428, 232], width: 60, height: 48, silhouette: [[372,199],[382,184],[397,182],[410,167],[425,171],[429,196],[422,210],[399,216],[378,208]] },
      { foot: [324, 307], stand: [389, 294], width: 79, height: 61, silhouette: [[284,287],[292,279],[300,277],[304,260],[314,263],[319,251],[327,246],[335,254],[335,268],[344,260],[348,271],[354,273],[359,289],[350,300],[332,310],[308,306],[289,300]] },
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

const tileKey = ([u, v]: Point) => `${u},${v}`;
const project = ([u, v]: Point): Point => [288 + (u - v) * 8, (u + v) * 4];
const neighbors = ([u, v]: Point): Point[] => [[u + 1, v], [u, v + 1], [u - 1, v], [u, v - 1]];

function paintedFloor(map: PaintedMap) {
  const floor = new Map<string, Point>();
  for (const lane of map.lanes) {
    for (let i = 1; i < lane.length; i++) {
      const [x, y] = lane[i - 1], dx = lane[i][0] - x, dy = lane[i][1] - y;
      const length = dx * dx + dy * dy;
      for (let u = -18; u <= 66; u++) for (let v = -18; v <= 66; v++) {
        const tile: Point = [u, v], [px, py] = project(tile);
        const t = Math.max(0, Math.min(1, ((px - x) * dx + (py - y) * dy) / length));
        if (Math.hypot(px - x - t * dx, py - y - t * dy) <= map.laneWidth)
          floor.set(tileKey(tile), tile);
      }
    }
  }
  return floor;
}

function nearestTile(floor: Map<string, Point>, x: number, y: number, radius = Infinity) {
  let best: Point | undefined;
  for (const tile of floor.values()) {
    const [px, py] = project(tile), distance = Math.hypot(x - px, y - py);
    if (distance < radius) { radius = distance; best = tile; }
  }
  return best;
}

function walkPath(start: Point, goal: Point, floor: Map<string, Point>): Point[] {
  const queue = [start], previous = new Map<string, Point | null>([[tileKey(start), null]]);
  for (let i = 0; i < queue.length; i++) {
    const p = queue[i];
    if (tileKey(p) === tileKey(goal)) {
      const path: Point[] = [];
      for (let n = p; previous.get(tileKey(n)); n = previous.get(tileKey(n))!) path.unshift(n);
      return path;
    }
    for (const next of neighbors(p)) {
      const key = tileKey(next);
      if (floor.has(key) && !previous.has(key)) { previous.set(key, p); queue.push(next); }
    }
  }
  return [];
}
