import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, realpath, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { assertSecurityInstaller, assertWorkflow, checkNativeWorkflows, checkWorkflows, renderYaml, securityInstaller, workflows } from './workflows.mjs';
import { fullSuites } from './plan.mjs';
import { suiteCommands } from './run.mjs';

test('actual workflows match reviewed generated event and gate policy', async () => {
  await checkWorkflows();
  for (const [name, definition] of Object.entries(workflows)) assert.deepEqual(assertWorkflow(name, renderYaml(definition)), definition);
});
test('workflow inventory accepts only the reviewed entries', async context => {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'native-workflow-isolation-'));
  context.after(() => rm(directory, { recursive: true, force: true }));
  for (const [name, definition] of Object.entries(workflows)) await writeFile(path.join(directory, name), renderYaml(definition));
  await checkNativeWorkflows(directory);
  await checkWorkflows(directory);
  await writeFile(path.join(directory, 'unreviewed.yml'), 'on:\n  schedule: []\n');
  await assert.rejects(checkWorkflows(directory), /Unreviewed workflow/);
  await rm(path.join(directory, 'unreviewed.yml'));
  await writeFile(path.join(directory, 'unknown.yml'), 'on: push\n');
  await assert.rejects(checkNativeWorkflows(directory), /Unreviewed workflow/);
  await rm(path.join(directory, 'unknown.yml'));
  const changed = structuredClone(workflows['build-native.yml']);
  changed.jobs.build.needs = ['select'];
  await writeFile(path.join(directory, 'build-native.yml'), renderYaml(changed));
  await assert.rejects(checkNativeWorkflows(directory), /reviewed event, validation, permission or delivery policy/);
});
test('scanner authentication cannot drift or suppress download failures', () => {
  assertSecurityInstaller(securityInstaller);
  for (const [before, after] of [
    ['sha256sum --check', 'true'],
    ['sha256sum --check', 'sha256sum --check || true'],
    ['edcfc41d257db36148f065055655fe3fcfc434b0b423ea67468a84c207524e0c', '0'.repeat(64)],
    ['download/v2.5.0/', 'download/latest/'],
    ['set -euo pipefail', 'set +e'],
  ]) assert.throws(() => assertSecurityInstaller(securityInstaller.replace(before, after)));
});
test('ordinary CI selects suites without building candidate archives', () => {
  const quality = workflows['quality.yml'];
  assert.deepEqual(Object.keys(quality.on).sort(), ['pull_request', 'push', 'workflow_dispatch']);
  assert.deepEqual(quality.on.push.branches, ['main', 'codex/direct/**']);
  assert.equal(quality.concurrency['cancel-in-progress'], true);
  assert.equal(quality.jobs.checks.uses, './.github/workflows/ci-suite.yml');
  assert.equal(quality.jobs.full.uses, './.github/workflows/ci-full.yml');
  assert.ok(!JSON.stringify(quality).includes('build-native.yml'));
  assert.ok(!JSON.stringify(suiteCommands).includes('package-native.mjs'));
});
test('race and cross-compilation caches cannot be shadowed by the ordinary Go cache', () => {
  const steps = workflows['ci-suite.yml'].jobs.run.steps;
  const cache = steps.find(step => step.name === 'Go race and cross-compilation cache');
  assert.match(cache.if, /"race","matrix"/);
  assert.match(cache.with.key, /inputs.suite/);
  assert.match(cache.with.key, /github.sha/);
  assert.ok(cache.with['restore-keys'].endsWith('-'));
  assert.ok(steps.indexOf(cache) < steps.findIndex(step => step.name === 'Execute required suite'));
});
test('complete gate retains all suites, target vault execution and shared scanner coverage', async () => {
  assert.deepEqual(workflows['ci-full.yml'].jobs.checks.strategy.matrix.suite, fullSuites);
  for (const target of ['target-arm', 'target-intel', 'target-windows']) assert.ok(suiteCommands[target].some(args => args.includes('credentials_acceptance')));
  const scanner = await readFile(new URL('../check-dependency-governance.mjs', import.meta.url), 'utf8');
  assert.match(scanner, /const locks = \[\.\.\.OSV_LOCK_FILES\.filter\([^\n]+PYTHON_LOCK_FILES\[0\]\]/);
  assert.equal(suiteCommands.security.filter(args => args.includes('scripts/generate-sbom.mjs')).length, 1);
  assert.ok(!JSON.stringify(suiteCommands).includes('cargo'));
});
test('security-only manual result cannot satisfy the required code gate', () => {
  assert.match(workflows['quality.yml'].jobs.gate.name, /security-gate/);
  assert.match(workflows['quality.yml'].jobs.gate.name, /inputs.mode == 'security'/);
});
test('Native publication validates authorized source and preserves inputs before granting bot writes', () => {
  const release = workflows['release-native.yml'];
  assert.deepEqual(Object.keys(release.on), ['workflow_dispatch']);
  assert.equal(release.concurrency['cancel-in-progress'], false);
  assert.equal(release.jobs.quality.needs, 'prepare');
  assert.equal(release.jobs.quality.uses, './.github/workflows/ci-full.yml');
  assert.equal(release.jobs.quality.with.source_commit, '${{ needs.prepare.outputs.source_commit }}');
  assert.deepEqual(release.jobs.stage.needs, ['prepare', 'quality']);
  assert.deepEqual(release.jobs.publish.needs, ['prepare', 'quality', 'stage']);
  for (const [name, job] of Object.entries(release.jobs)) assert.equal(job.permissions.contents, name === 'publish' ? 'write' : 'read');
  const publication = release.jobs.publish.steps.find(step => step.run?.endsWith(' publish'));
  assert.equal(publication.env.GH_TOKEN, '${{ github.token }}');
  assert.equal(release.on.workflow_dispatch.inputs.recovery_run_id.required, false);
  assert.deepEqual(release.on.workflow_dispatch.inputs.release_channel.options, ['prerelease', 'stable']);
  assert.equal(release.on.workflow_dispatch.inputs.release_channel.default, 'prerelease');
  for (const name of ['prepare', 'stage', 'publish']) {
    const transaction = release.jobs[name].steps.find(step => step.run?.startsWith('node scripts/publish-native-release.mjs'));
    assert.equal(transaction.env.NATIVE_RECOVERY_RUN_ID, '${{ inputs.recovery_run_id }}');
    assert.equal(transaction.env.NATIVE_RELEASE_CHANNEL, '${{ inputs.release_channel }}');
  }
  assert.ok(release.jobs.publish.steps.find(step => step.name.startsWith('Download immutable')).with.name.includes('needs.stage.outputs.bundle_attempt'), 'Failed-job retries must download the completed stage attempt');
});

const mutations = [
  ['quality.yml', 'scheduled full runs', value => { value.on.schedule = [{ cron: '0 0 * * *' }]; }],
  ['quality.yml', 'privileged pull requests', value => { value.on.pull_request_target = null; }],
  ['quality.yml', 'top-level path filtering', value => { value.on.push.paths = ['apps/**']; }],
  ['quality.yml', 'untrusted planner', value => { value.jobs.plan.steps.at(-1).run = 'node scripts/ci/plan.mjs'; }],
  ['quality.yml', 'hidden cancellation', value => { value.jobs.gate.if = '${{ success() }}'; }],
  ['quality.yml', 'missing full dependency', value => { value.jobs.gate.needs.pop(); }],
  ['quality.yml', 'required gate without assertion', value => { value.jobs.gate.steps.at(-1).run = 'echo success'; }],
  ['quality.yml', 'duplicate push validation', value => { value.on.push.branches = ['**']; }],
  ['quality.yml', 'extra token privilege', value => { value.permissions['id-token'] = 'write'; }],
  ['ci-full.yml', 'missing security', value => { value.jobs.checks.strategy.matrix.suite = fullSuites.filter(suite => suite !== 'security'); }],
  ['ci-full.yml', 'missing target', value => { value.jobs.checks.strategy.matrix.suite = fullSuites.filter(suite => suite !== 'target-intel'); }],
  ['ci-full.yml', 'failures ignored', value => { value.jobs.checks['continue-on-error'] = true; }],
  ['ci-full.yml', 'skipped accepted as success', value => { value.jobs.gate.steps[0].run = 'test "$CHECKS_RESULT" != failure'; }],
  ['ci-suite.yml', 'floating checkout', value => { value.jobs.run.steps[0].uses = 'actions/checkout@v6'; }],
  ['ci-suite.yml', 'wrong pinned checkout', value => { value.jobs.run.steps[0].uses = 'actions/checkout@' + 'f'.repeat(40); }],
  ['ci-suite.yml', 'mutable checkout', value => { value.jobs.run.steps[0].with.ref = 'main'; }],
  ['ci-suite.yml', 'credential persistence', value => { value.jobs.run.steps[0].with['persist-credentials'] = true; }],
  ['ci-suite.yml', 'wrong Go', value => { value.jobs.run.steps.find(step => step.name === 'Setup Go').with['go-version'] = '1.27.3'; }],
  ['ci-suite.yml', 'unpinned package manager', value => { const step = value.jobs.run.steps.find(step => step.name === 'Pinned package manager'); step.run = step.run.replace('pnpm@10.30.3', 'pnpm@latest'); }],
  ['ci-suite.yml', 'unfrozen installation', value => { value.jobs.run.steps.find(step => step.name === 'Install root tooling').run = 'pnpm install'; }],
  ['ci-suite.yml', 'missing scanner verification', value => { value.jobs.run.steps.find(step => step.name === 'Install authenticated security scanners').run = 'echo installed'; }],
  ['ci-suite.yml', 'suppressed suite failure', value => { value.jobs.run.steps.find(step => step.name === 'Execute required suite').run += ' || true'; }],
  ['ci-suite.yml', 'missing artifact accepted', value => { value.jobs.run.steps.at(-1).with['if-no-files-found'] = 'ignore'; }],
  ['build-native.yml', 'selected gate used for delivery', value => { value.jobs.quality.uses = './.github/workflows/quality.yml'; }],
  ['build-native.yml', 'build without full gate', value => { value.jobs.build.needs = ['select']; }],
  ['build-native.yml', 'delivery without installer verification', value => { value.jobs.build.steps = value.jobs.build.steps.filter(step => step.name !== 'Build and verify platform installer'); }],
  ['build-native.yml', 'unreviewed publication job', value => { value.jobs.publish = { 'runs-on': 'ubuntu-latest', steps: [{ run: 'gh release create v1.2.3' }] }; }],
  ['ci-suite.yml', 'mutable publication source accepted', value => { value.jobs.run.steps.find(step => step.name === 'Require immutable validation source').run = 'true'; }],
  ['release-native.yml', 'automatic Native publication', value => { value.on.push = { branches: ['main'] }; }],
  ['release-native.yml', 'publication token on read-only stage', value => { value.jobs.stage.permissions.contents = 'write'; }],
  ['release-native.yml', 'publication without backup stage', value => { value.jobs.publish.needs = ['prepare', 'quality']; }],
  ['release-native.yml', 'publication without fresh source validation', value => { value.jobs.stage.needs = ['prepare']; }],
  ['release-native.yml', 'publication of a different validated source', value => { value.jobs.quality.with.source_commit = '${{ github.sha }}'; }],
  ['release-native.yml', 'publication through a personal token', value => { value.jobs.publish.steps.find(step => step.run?.endsWith(' publish')).env.GH_TOKEN = '${{ secrets.PAT }}'; }],
  ['release-native.yml', 'interrupted publication cancelled', value => { value.concurrency['cancel-in-progress'] = true; }],
  ['release-native.yml', 'failed-job retry loses its preserved bundle', value => { value.jobs.publish.steps.find(step => step.name.startsWith('Download immutable')).with.name = 'native-release-bundle-${{ github.run_id }}-${{ github.run_attempt }}'; }],
];
for (const [name, label, change] of mutations) test(`rejects ${label}`, () => {
  const value = structuredClone(workflows[name]); change(value);
  assert.throws(() => assertWorkflow(name, renderYaml(value)));
});

test('a different trusted planner protocol forces complete Native validation', () => {
  const bootstrap = workflows['quality.yml'].jobs.plan.steps.at(-1).run;
  assert.match(bootstrap, /planVersion === 2/);
  assert.match(bootstrap, /trusted-planner-version-change/);
  assert.deepEqual([...fullSuites], ['docs', 'native', 'python', 'policy', 'compat', 'race', 'matrix', 'target-arm', 'target-intel', 'target-windows', 'windows-release', 'security']);
});

for (const version of [1, 2, 999]) test(`trusted planner protocol ${version} executes or selects complete current validation`, async context => {
  const directory = await realpath(await mkdtemp(path.join(os.tmpdir(), 'native-ci-bootstrap-')));
  context.after(() => rm(directory, { recursive: true, force: true }));
  const git = (...args) => execFileSync('git', args, { cwd: directory, encoding: 'utf8' }).trim();
  git('init', '--quiet');
  await mkdir(path.join(directory, 'scripts/ci'), { recursive: true });
  await writeFile(path.join(directory, 'scripts/ci/plan.mjs'), `
import { appendFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
export const planVersion = ${version};
if (process.argv[1] === fileURLToPath(import.meta.url)) appendFileSync(process.env.GITHUB_OUTPUT, 'trusted=current\\n');
`);
  git('add', '.');
  git('-c', 'user.name=Synthetic CI', '-c', 'user.email=ci@example.invalid', '-c', 'commit.gpgsign=false', 'commit', '-qm', 'Synthetic planner');
  const head = git('rev-parse', 'HEAD');
  const output = path.join(directory, 'output');
  const result = spawnSync('bash', ['-euo', 'pipefail', '-c', workflows['quality.yml'].jobs.plan.steps.at(-1).run], {
    cwd: directory, encoding: 'utf8', env: { ...process.env, TRUSTED_BASE: head, RUNNER_TEMP: directory, GITHUB_SHA: head, GITHUB_OUTPUT: output },
  });
  assert.equal(result.status, 0, result.stderr);
  const contents = await readFile(output, 'utf8');
  if (version === 2) assert.equal(contents, 'trusted=current\n');
  else {
    const plan = JSON.parse(contents.split('\n')[0].slice('plan='.length));
    assert.equal(plan.full, true);
    assert.equal(plan.format, 2);
    assert.equal(plan.head, head);
    assert.deepEqual(plan.suites, fullSuites);
    assert.deepEqual(plan.reasons, ['trusted-planner-version-change']);
  }
});
