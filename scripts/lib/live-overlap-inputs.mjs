// Optional overlap assets share the managed runtime's fixed inventory policy.
export function overlapComponents(manifest, platformID) {
  const v = manifest.liveOverlap;
  if (!v || v.engineVersion !== '1.18.1' || v.engineLicense !== 'MIT' || v.separatorLicense !== 'Apache-2.0' || v.detectorLicense !== 'MIT' || v.files?.length !== 5 || v.engines?.length !== 3) throw new Error('Overlap manifest is incomplete');
  const platforms = new Set();
  for (const a of v.engines) {
    if (!['darwin-aarch64', 'darwin-x64', 'windows-x64'].includes(a.platformId) || platforms.has(a.platformId) || !a.files?.length || a.files.length > 512) throw new Error('Overlap platform inventory is invalid');
    platforms.add(a.platformId);
  }
  for (const a of [...v.files, ...v.engines]) {
    const url = new URL(a.url);
    if (url.protocol !== 'https:' || url.username || url.password || url.hash || /\/latest\//.test(url.pathname) || !/^[a-f0-9]{64}$/.test(a.sha256) || !Number.isSafeInteger(a.size) || a.size <= 0 || a.size > 64 * 1024 ** 2) throw new Error('Overlap asset must be immutable and hash pinned');
    const seen = new Set();
    for (const f of a.files ?? [a]) {
      if (!/^[A-Za-z0-9_./+-]+$/.test(f.path) || f.path.split('/').some(p => !p || p === '.' || p === '..') || seen.has(f.path.toLowerCase()) || !/^[a-f0-9]{64}$/.test(f.sha256) || !Number.isSafeInteger(f.size) || f.size < 0 || f.size > 64 * 1024 ** 2) throw new Error('Overlap inventory is unsafe');
      seen.add(f.path.toLowerCase());
    }
  }
  const engines = platformID ? v.engines.filter(e => e.platformId === platformID) : v.engines;
  if (!engines.length) throw new Error('Overlap runtime unavailable for platform');
  const purl = `pkg:pypi/onnxruntime@${v.engineVersion}`;
  return [{type: 'library', name: 'onnxruntime', version: v.engineVersion, purl, 'bom-ref': purl,
    hashes: engines.map(e => ({alg: 'SHA-256', content: e.sha256})), licenses: [{license: {id: 'MIT'}}],
    properties: [{name: 'liberty:dependency-role', value: 'optional-live-overlap'}, {name: 'liberty:source-lock', value: 'packages/desktop-resources/runtime/runtime-manifest.json'}]}];
}
