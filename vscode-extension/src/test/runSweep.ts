import * as fs from 'fs';
import * as os from 'os';
import * as path from 'path';
import { runTests } from '@vscode/test-electron';

// Opens a folder of fixtures in VS Code with this extension loaded and runs sweep.ts inside it,
// which follows an e2e plan and writes a record per file. test/e2e in the repository root
// launches this and checks the records.
//
// Usage: node out/test/runSweep.js <fixtures dir> <plan.json> <records.jsonl>
// VSCODE_VERSION overrides the VS Code release.

// The goldens record what this release shows. Pinning it keeps a new VS Code release from
// failing the sweep until this and the goldens change together. .github/workflows/e2e.yml
// caches VS Code by this file's hash.
const vscodeVersion = '1.149.0';

async function main(): Promise<void> {
	const [root, plan, records] = process.argv.slice(2);
	if (records === undefined) {
		throw new Error('usage: node runSweep.js <fixtures dir> <plan.json> <records.jsonl>');
	}

	const extension = path.resolve(__dirname, '..', '..');

	// VS Code creates its IPC socket in the user data dir. Under a deep checkout, the default
	// .vscode-test/user-data pushes the socket path past the 107-character Unix limit.
	const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'tg-ls-sweep-'));
	try {
		fs.mkdirSync(path.join(userDataDir, 'User'));
		fs.writeFileSync(
			path.join(userDataDir, 'User', 'settings.json'),
			JSON.stringify({
				// Docs fetched from the docs site would make hovers depend on the network.
				'terragrunt-ls.fetchDocs': false,
				// Completion would otherwise add words from open documents to the server's items.
				'editor.wordBasedSuggestions': 'off',
				// The fixtures are a git repository, which the built-in git extension would scan.
				'git.enabled': false,
				'workbench.startupEditor': 'none',
				'extensions.autoUpdate': false,
				'telemetry.telemetryLevel': 'off',
			}),
		);

		await runTests({
			version: process.env.VSCODE_VERSION ?? vscodeVersion,
			extensionDevelopmentPath: extension,
			extensionTestsPath: path.join(__dirname, 'sweep'),
			extensionTestsEnv: { TG_LS_SWEEP_PLAN: plan, TG_LS_SWEEP_RECORDS: records },
			launchArgs: [
				root,
				'--disable-extensions',
				'--disable-workspace-trust',
				`--user-data-dir=${userDataDir}`,
			],
		});
	} finally {
		fs.rmSync(userDataDir, { recursive: true, force: true });
	}
}

main().catch((err) => {
	console.error(err);
	process.exit(1);
});
