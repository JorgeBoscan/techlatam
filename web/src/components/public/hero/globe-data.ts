// The globe's data, ported from docs/design/pages/Main.dc.html (the hero's
// points globe): rough continent outlines as [lon, lat], Latin America as its
// own shape so it can be highlighted, the cities and the routes between them.
// `globePointSlices` turns them into the vertex buffer the shaders read, in slices (see there).

type Polygon = readonly (readonly [number, number])[];
type LonLat = readonly [number, number];
type Vec3 = readonly [number, number, number];
/** Kind (0 other land, 1 Latin America, 2 route, 3 city dot, 4 city ring), route position, seed, speed. */
type Info = readonly [number, number, number, number];
type Push = (p: Vec3, info: Info) => void;

// prettier-ignore
const LATAM: Polygon = [[-117,32.5],[-108,31.5],[-97,26],[-97.5,22],[-94,18.5],[-90.5,21],[-87,21.5],[-88,16],[-83.5,15],[-83,10],[-77.5,9],[-75,11],[-71.5,12.5],[-62,10.5],[-60,8.5],[-52,5],[-50,0],[-44,-2.5],[-35,-5],[-35,-9],[-39,-13],[-39,-18],[-41,-22],[-48,-26],[-48.5,-28],[-53,-34],[-57,-36],[-57,-38.5],[-62,-39],[-65,-42],[-65.5,-47],[-68,-50.5],[-68.5,-53],[-71,-54.5],[-74.5,-52],[-75.5,-47],[-73.5,-42],[-73.5,-37],[-71.5,-32],[-71,-26],[-70,-18],[-76,-14],[-81,-6],[-80,-1],[-79.5,1],[-78,4],[-77.5,7],[-79.5,8],[-83,8.5],[-86,11],[-88,13.2],[-92,14.5],[-96,15.7],[-101,17.5],[-105.5,20.5],[-105.5,23],[-109.5,25.5],[-112,29],[-114.5,30.5]];
// prettier-ignore
const LAND: readonly Polygon[] = [
      [[-168,66],[-162,60],[-152,58],[-137,58.5],[-130,54],[-124,48],[-124.5,42],[-120.5,34.5],[-117,32.5],[-108,31.5],[-97,26],[-97,28],[-94,29.5],[-89,30],[-84,30],[-82.5,27],[-80,25],[-80.5,31],[-76,35],[-74,40.5],[-70,42],[-66,44.5],[-61,45.5],[-55.5,47.5],[-60,53],[-64,60],[-78,62],[-82,57],[-92,58],[-95,62],[-90,67],[-110,68],[-125,70],[-140,70],[-156,71.5],[-166,68.5]],
      [[-55,60],[-42,60],[-20,70],[-20,80],[-60,82],[-72,77],[-55,70]],
      [[-17,21],[-16,14.5],[-12,7],[-8,4.5],[-2,5],[6,4],[9,4],[9.5,-1],[12,-6],[13.5,-11],[12,-17],[15,-27],[18,-34.5],[20,-35],[26,-34],[32.5,-28.5],[35.5,-24],[35,-20],[40.5,-15],[40,-10],[39,-5],[41,-2],[51,11.5],[43.5,12],[39,15.5],[35,24],[32.5,31],[25,32],[20,31],[10,34],[11,37],[3,36.8],[-2,35],[-6,35.8],[-9.5,32],[-10,28],[-13,27.5]],
      [[-9.5,37],[-9,43],[-1.5,43.5],[-4.5,48.5],[2,51],[5,53.5],[8.5,57],[10.5,54],[12,56],[18,60],[17,63],[21,65],[25,65.5],[22,70],[30,71],[40,67],[44,68.5],[55,68.5],[60,69.5],[70,73],[80,73.5],[100,78],[115,74],[140,72.5],[160,70],[180,69],[180,65],[170,60],[163,57],[156,51],[156,57.5],[143,59],[137,54],[141,48],[135,43],[129,40.5],[126,37],[126,34.5],[122,31],[122,25],[116,22.5],[110,21],[109,15],[105.5,9],[103,10.5],[100,13.5],[100.5,7],[103.5,1.5],[100,4],[98,8],[98,15],[94.5,16],[92,21.5],[87,21.5],[80.5,15.5],[77.5,8],[73,17],[70,22.5],[67,24.5],[61.5,25],[57,25.5],[56.5,27],[51.5,27.5],[48,30],[50.5,25],[55.5,22.5],[59,22.5],[52,16.5],[43.5,12.7],[42.5,16],[39,21.5],[35,28],[34.5,31.5],[36,36],[30,36.3],[26.5,38.5],[26,40.5],[23,40],[22.5,37],[21,38.5],[19.5,41.5],[13.5,45],[12.3,44.5],[16,41.5],[18.5,40],[16,38],[12.5,41.5],[10,44],[6.5,43],[3,43.3],[0,39],[-0.5,37.5],[-5.5,36]],
      [[113.5,-22],[114,-26.5],[115,-34],[118,-35],[123,-34],[129,-31.5],[135,-34.5],[138,-35.5],[140,-38],[146,-39],[150,-37.5],[153.5,-28],[153,-25],[146,-19],[142.5,-10.7],[141.5,-13],[140.5,-17.5],[136,-15],[137,-12],[132,-11.3],[129,-15],[126,-14],[122,-18],[119,-20]],
      [[-5.5,50],[1.5,51],[0,53.5],[-2,57],[-3,58.5],[-6,56.5],[-4.5,54.5],[-3,53.5],[-5,51.5]],
      [[130,31],[135,33.5],[140,35],[141.5,40],[142,45],[140,42],[139.5,38],[136,36],[131,34.5]],
      [[44,-25],[47,-25],[50,-15],[49,-12],[44,-17]],
      [[95,5.5],[98,4],[106,-6],[104,-5],[100,-1],[96,3]],
      [[109,1.5],[113,-3],[116,-4],[119,1],[117,7],[115,5],[111,2]],
      [[131,-1],[141,-2.5],[150.5,-10.5],[146,-8],[141,-9],[138,-8],[134.5,-4]]
    ];

const CITIES = new Map<string, LonLat>([
  ["sf", [-122.4, 37.8]],
  ["ny", [-74, 40.7]],
  ["lon", [-0.1, 51.5]],
  ["ber", [13.4, 52.5]],
  ["tor", [-79.4, 43.7]],
  ["mad", [-3.7, 40.4]],
  ["aus", [-97.7, 30.3]],
  ["ams", [4.9, 52.4]],
  ["lis", [-9.1, 38.7]],
  ["scl", [-70.6, -33.4]],
  ["sao", [-46.6, -23.5]],
  ["bog", [-74.1, 4.7]],
  ["cdmx", [-99.1, 19.4]],
  ["bue", [-58.4, -34.6]],
  ["lim", [-77, -12]],
  ["mvd", [-56.2, -34.9]],
  ["sjo", [-84.1, 9.9]],
  ["med", [-75.6, 6.2]],
]);
const ROUTES: readonly (readonly [string, string])[] = [
  ["sf", "scl"],
  ["ny", "bog"],
  ["lon", "sao"],
  ["ber", "bue"],
  ["tor", "cdmx"],
  ["mad", "lim"],
  ["aus", "med"],
  ["ams", "mvd"],
  ["lis", "sao"],
  ["sao", "scl"],
  ["cdmx", "sjo"],
  ["ny", "scl"],
];
const LATAM_CITIES = ["scl", "sao", "bog", "cdmx", "bue", "lim", "mvd", "sjo", "med"];

/** Floats per vertex: position (3), then the four of `Info`. */
export const POINT_STRIDE = 7;

const LATAM_SHAPE = shape(LATAM);
const LAND_SHAPES = LAND.map(shape);
const D = Math.PI / 180;
const SPHERE_POINTS = 14000;
const ROUTE_STEPS = 70;
/** Sphere points tested per slice: about 4 ms of work (cold), so the browser can run other tasks in between. */
const SLICE = 1000;

/** A polygon as flat arrays plus its bounding box, so most points are ruled out with four comparisons. */
interface Shape {
  readonly xs: Float64Array;
  readonly ys: Float64Array;
  readonly box: readonly [number, number, number, number];
}

function shape(poly: Polygon): Shape {
  const xs = Float64Array.from(poly, ([x]) => x);
  const ys = Float64Array.from(poly, ([, y]) => y);
  return { xs, ys, box: [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)] };
}

const outsideBox = (lon: number, lat: number, box: Shape["box"]): boolean =>
  lon < box[0] || lon > box[1] || lat < box[2] || lat > box[3];

/** Even-odd ray casting; the hot path of the build (14,000 points), hence the flat arrays and the box test. */
function inside(lon: number, lat: number, { xs, ys, box }: Shape): boolean {
  if (outsideBox(lon, lat, box)) {
    return false;
  }
  let c = false;
  for (let i = 0, j = xs.length - 1; i < xs.length; j = i++) {
    const [xi, yi, xj, yj] = [xs.at(i) ?? 0, ys.at(i) ?? 0, xs.at(j) ?? 0, ys.at(j) ?? 0];
    if (yi > lat !== yj > lat && lon < ((xj - xi) * (lat - yi)) / (yj - yi) + xi) {
      c = !c;
    }
  }
  return c;
}

function vec(lon: number, lat: number, h: number): Vec3 {
  return [Math.cos(lat * D) * Math.sin(lon * D) * h, Math.sin(lat * D) * h, Math.cos(lat * D) * Math.cos(lon * D) * h];
}

function city(key: string, h: number): Vec3 {
  const [lon, lat] = CITIES.get(key) ?? [0, 0];
  return vec(lon, lat, h);
}

/** Points spread on a golden-angle sphere: kind 1 inside Latin America, kind 0 on any other land. Yields every SLICE. */
function* landPoints(push: Push): Generator<void> {
  const ga = Math.PI * (3 - Math.sqrt(5));
  for (let i = 0; i < SPHERE_POINTS; i++) {
    const lat = Math.asin(1 - (2 * (i + 0.5)) / SPHERE_POINTS) / D;
    let lon = ((i * ga) / D) % 360;
    if (lon > 180) {
      lon -= 360;
    }
    if (inside(lon, lat, LATAM_SHAPE)) {
      push(vec(lon, lat, 1), [1, 0, 0, 0]);
    } else if (LAND_SHAPES.some((pl) => inside(lon, lat, pl))) {
      push(vec(lon, lat, 1), [0, 0, 0, 0]);
    }
    if (i % SLICE === SLICE - 1) {
      yield;
    }
  }
}

/** Kind 2: a great-circle arc lifted off the surface, with a head that travels along it. */
function routePoints(push: Push, from: string, to: string, index: number): void {
  const a = city(from, 1);
  const b = city(to, 1);
  const om = Math.acos(Math.min(1, a[0] * b[0] + a[1] * b[1] + a[2] * b[2]));
  const so = Math.sin(om);
  const seed = (index * 0.618) % 1;
  const speed = 0.11 + (index % 4) * 0.025;
  for (let i = 0; i <= ROUTE_STEPS; i++) {
    const t = i / ROUTE_STEPS;
    const w1 = Math.sin((1 - t) * om) / so;
    const w2 = Math.sin(t * om) / so;
    const h = 1 + Math.sin(Math.PI * t) * (0.05 + (0.22 * om) / Math.PI);
    push([(a[0] * w1 + b[0] * w2) * h, (a[1] * w1 + b[1] * w2) * h, (a[2] * w1 + b[2] * w2) * h], [2, t, seed, speed]);
  }
}

/**
 * The vertex buffer: land and Latin America, the routes, then a ring (kind 4) and a dot (kind 3) per Latin American
 * city. A generator: the sphere points are the slow part (about 56 ms cold), so it yields every SLICE of them and
 * the caller runs the next slice when the browser is idle; the buffer is its return value.
 */
export function* globePointSlices(): Generator<void, Float32Array> {
  const data: number[] = [];
  const push: Push = (p, info) => {
    data.push(...p, ...info);
  };
  yield* landPoints(push);
  ROUTES.forEach(([from, to], index) => {
    routePoints(push, from, to, index);
  });
  LATAM_CITIES.forEach((key, i) => {
    push(city(key, 1.005), [4, 0, (i * 0.37) % 1, 0]);
    push(city(key, 1.005), [3, 0, (i * 0.21) % 1, 0]);
  });
  return new Float32Array(data);
}

/** Latin America's point test, for the landing's countries map. */
export const inLatam = (lon: number, lat: number): boolean => inside(lon, lat, LATAM_SHAPE);
