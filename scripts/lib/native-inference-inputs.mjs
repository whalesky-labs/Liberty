import assert from 'node:assert/strict';

export function nativeInferenceComponents(manifest) {
  const v = manifest.nativeInference;
  if (!v) return [];
  assert.equal(v.platformId, 'darwin-x64');
  assert.equal(v.installer.name, 'micromamba');
  assert.ok(v.packages.length >= 3 && v.packages.length <= 160);
  const seen = new Set();
  return [v.installer, ...v.packages].map(a => {
    const url = new URL(a.url);
    assert.equal(url.protocol, 'https:');
    assert.equal(url.host, 'conda.anaconda.org');
    assert.ok(url.pathname.startsWith('/conda-forge/') && decodeURIComponent(url.pathname).endsWith('/' + a.fileName));
    assert.ok(!url.username && !url.password && !url.hash && !url.search);
    assert.match(a.name, /^[a-z0-9_-]+$/);
    assert.match(a.sha256, /^[a-f0-9]{64}$/);
    assert.ok(!seen.has(a.name) && a.bytes > 0 && a.bytes <= 512 * 1024 ** 2 && a.license);
    assert.ok(!['python', 'readline'].includes(a.name), 'Native inference must retain the pinned standalone interpreter');
    seen.add(a.name);
    const purl = `pkg:generic/conda-forge/${a.name}@${a.version}?download_url=${encodeURIComponent(a.url)}`;
    return { type: 'library', name: a.name, version: a.version, purl, 'bom-ref': purl,
      hashes: [{alg:'SHA-256',content:a.sha256}], licenses:[{expression:a.license}],
      externalReferences:[{type:'distribution',url:a.url}],
      properties:[{name:'liberty:source-lock',value:'packages/desktop-resources/runtime/runtime-manifest.json'},
        {name:'liberty:dependency-role',value:'intel-native-inference'},
        {name:'liberty:vulnerability-coverage',value:'Native conda inventory; PyPI scan does not cover these native libraries.'}] };
  });
}
