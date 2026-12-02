
const fs = require('node:fs');
const { createRequire } = require('node:module');
const path = require('node:path');
const { performance } = require('node:perf_hooks');

const [client, base] = process.argv.slice(2);
const endpoint = new URL(base);
if (endpoint.hostname !== '127.0.0.1' || endpoint.protocol !== 'http:') throw Error('Loopback only');
const accounts = JSON.parse(fs.readFileSync(0, 'utf8'));
const fromClient = createRequire(path.join(path.resolve(client), 'package.json'));
const babel = fromClient('@babel/core');
const commonJS = fromClient('@babel/plugin-transform-modules-commonjs');
const serviceDir = path.join(client, 'src', 'services');
const modules = {};
for (const name of ['RemoteAlbumService', 'PhoneAlbumService']) {
  const source = fs.readFileSync(path.join(serviceDir, name + '.js'), 'utf8');
  modules[name] = babel.transformSync(source, {
    babelrc: false, configFile: false, plugins: [commonJS],
  }).code;
}
function evaluate(name, dependencies) {
  const module = { exports: {} };
  const load = id => {
    if (!Object.hasOwn(dependencies, id)) throw Error('Unmapped client dependency: ' + id);
    return dependencies[id];
  };
  new Function('require', 'module', 'exports', modules[name])(load, module, module.exports);
  return module.exports.default;
}

async function run({ token, fixtures }, index) {
  const measurements = [];
  async function request(method, url, body, options = {}) {
    const target = new URL(url);
    for (const [key, value] of Object.entries(options.params || {})) target.searchParams.set(key, value);
    if (target.origin !== endpoint.origin) throw Error('Unexpected target');
    const bytes = body === undefined ? undefined : typeof body === 'string' ? body : JSON.stringify(body);
    const start = performance.now();
    const response = await fetch(target, {
      method, body: bytes, redirect: 'error',
      headers: { 'Content-Type': 'application/json', ...options.headers },
      signal: options.signal || AbortSignal.timeout(options.timeout || 30000),
    }).catch(err => { throw Error(err.message + ': ' + (err.cause?.message || 'no detail')); });
    const data = await response.text();
    if (method === 'POST' && /^\/album\/\d+\/assets$/.test(target.pathname)) {
      measurements.push({ bytes: Buffer.byteLength(bytes), items: JSON.parse(bytes).length,
        ms: performance.now() - start, status: response.status });
    }
    if (!response.ok) throw Error(method + ' ' + target.pathname + ' HTTP ' + response.status + ' ' + data.slice(0, 120));
    return { status: response.status, data: data ? JSON.parse(data) : null };
  }
  const remote = evaluate('RemoteAlbumService', {
    axios: { get: (u,o) => request('GET',u,undefined,o), post: (u,b,o) => request('POST',u,b,o), isCancel: () => false },
    './AuthService': {getServerUrl: () => base, getToken: () => token},
    '../models/LomoCollection': {},
  });
  const idToHash = new Map(fixtures.map((hash, i) => [String(i + 1), hash]));
  const ids = [...idToHash.keys()];
  const media = {
    MediaType: { photo: 'photo', video: 'video' },
    getAlbumsAsync: async () => [{id: 'fixture', title: 'Synthetic Album', assetCount: ids.length}],
    getAssetsAsync: async ({ first, after }) => {
      const start = Number(after || 0);
      const end = Math.min(start + first, ids.length);
      return {assets: ids.slice(start, end).map(id => ({id})), hasNextPage: end < ids.length, endCursor: String(end)};
    },
    getAssetInfoAsync: async () => ({albumId: 'fixture'}),
  };
  const phone = evaluate('PhoneAlbumService', {
    'expo-media-library': media,
    'react-native': { Platform: {OS: 'android'} },
    './AssetDBService': { getBackupRowsByIds: async requested => requested.map(id => ({id, hash: idToHash.get(id)})) },
    './RemoteAlbumService': remote,
  });
  const started = performance.now();
  const first = await phone.copyAlbumsToServer(ids);
  if (first.albums !== 1 || first.added !== ids.length) throw Error('Wrong first-sync count');
  const seconds = (performance.now() - started) / 1000;
  const album = (await remote.getAlbums({strict: true})).find(a => a.name === 'Synthetic Album');
  const saved = await remote.getAllAlbumAssetHashes(album.id, {strict: true});
  if (saved.size !== ids.length || fixtures.some(h => !saved.has(h))) throw Error('Wrong persisted membership');
  if ((await phone.copyAlbumsToServer(ids)).added !== 0) throw Error('Retry was not idempotent');
  const ms = measurements.map(x => x.ms).sort((a,b) => a-b);
  return {client: index+1, assets: ids.length, batches: measurements.length,
    maxItems: Math.max(...measurements.map(x => x.items)), maxBytes: Math.max(...measurements.map(x => x.bytes)),
    statuses: [...new Set(measurements.map(x=>x.status))], p95Ms: +ms[Math.ceil(ms.length*.95)-1].toFixed(2),
    firstSyncSeconds: +seconds.toFixed(2), idempotent: true};
}
const started = performance.now();
Promise.all(accounts.map(run)).then(results => {
  console.log(JSON.stringify({wallSeconds:+((performance.now()-started)/1000).toFixed(2),results},null,2));
}).catch(err => {console.error(err.message);process.exitCode=1;});
