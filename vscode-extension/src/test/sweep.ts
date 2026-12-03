import * as fs from 'fs';
import * as path from 'path';
import * as vscode from 'vscode';
import { LanguageClient, State } from 'vscode-languageclient/node';

// The plan and record formats are e2e.Plan and e2e.Record in internal/e2e of the repository.
interface Probe {
	line: number;
	character: number;
	ops: string[];
	triggerCharacter?: string;
}

interface Plan {
	root: string;
	files: { path: string; probes: Probe[] }[];
}

interface LSPRange {
	start: { line: number; character: number };
	end: { line: number; character: number };
}

interface ProbeResult {
	line: number;
	character: number;
	hover?: string;
	definition?: { uri: string; range: LSPRange }[];
	references?: { uri: string; range: LSPRange }[];
	prepareRename?: LSPRange;
	rename?: { uri: string; range: LSPRange; newText: string }[];
	completion?: string[];
}

interface FileRecord {
	path: string;
	attached: boolean;
	published: boolean;
	publishMillis: number;
	diagnostics?: { range: LSPRange; severity: number; source: string; message: string }[];
	probes?: ProbeResult[];
	formatted?: string | null;
	errors: string[];
}

// The server parses a file before it publishes diagnostics. Fixtures that call AWS
// functions take up to 24 seconds.
const publishTimeoutMs = 60_000;

// A restarted server parses every open document again, among them each AWS fixture
// that the sweep has opened.
const restartTimeoutMs = 5 * publishTimeoutMs;

const renameTo = 'renamed';

// The client rejects prepareRename with this message where nothing can be renamed. Any other
// rejection carries the server's error.
const cannotRename = "The element can't be renamed.";

let serverStops = 0;

// Runs inside the VS Code that runSweep.ts launches. VS Code fails the run when the promise rejects.
export async function run(): Promise<void> {
	const plan: Plan = JSON.parse(fs.readFileSync(env('TG_LS_SWEEP_PLAN'), 'utf8'));
	const out = fs.openSync(env('TG_LS_SWEEP_RECORDS'), 'w');

	const extension = vscode.extensions.getExtension('Gruntwork.terragrunt-ls');
	if (extension === undefined) {
		throw new Error('extension Gruntwork.terragrunt-ls is not installed');
	}
	const client: LanguageClient = await extension.activate();
	client.onDidChangeState((event) => {
		if (event.newState === State.Stopped) {
			serverStops++;
		}
	});

	const published = new Set<string>();
	vscode.languages.onDidChangeDiagnostics((event) => {
		for (const uri of event.uris) {
			published.add(uri.toString());
		}
	});

	try {
		for (const file of plan.files) {
			const stops = serverStops;
			const record = await runFile(
				client,
				path.join(plan.root, file.path),
				file.path,
				file.probes,
				published,
			);
			fs.writeSync(out, JSON.stringify(record) + '\n');

			if (serverStops !== stops) {
				await waitForRestart(client, plan.root);
			}
		}
	} finally {
		fs.closeSync(out);
	}
}

async function runFile(
	client: LanguageClient,
	fsPath: string,
	relPath: string,
	probes: Probe[],
	published: Set<string>,
): Promise<FileRecord> {
	// The client starts the server again after it exits, and the new server answers the
	// requests that reach it and publishes diagnostics again. Stopping at the exit keeps the
	// results from depending on how long the restart takes.
	const stops = serverStops;
	const exited = () => serverStops !== stops;

	const started = Date.now();
	const document = await vscode.workspace.openTextDocument(fsPath);
	const record: FileRecord = {
		path: relPath,
		attached: false,
		published: false,
		publishMillis: 0,
		errors: [],
	};

	// The client opens the documents that its selector matches on the server.
	const selector = client.protocol2CodeConverter.asDocumentSelector(
		client.clientOptions.documentSelector ?? [],
	);
	if (vscode.languages.match(selector, document) === 0) {
		return record;
	}

	record.attached = true;
	await vscode.window.showTextDocument(document);

	const uri = document.uri;
	record.published = await waitFor(() => published.has(uri.toString()), publishTimeoutMs);
	record.publishMillis = Date.now() - started;
	record.diagnostics = vscode.languages.getDiagnostics(uri).map((d) => ({
		range: lspRange(d.range),
		severity: d.severity + 1,
		source: d.source ?? '',
		message: d.message,
	}));

	record.probes = [];
	for (const probe of probes) {
		if (exited()) {
			break;
		}
		record.probes.push(await runProbe(document, probe, record.errors, exited));
	}

	if (exited()) {
		record.errors.push(
			`terragrunt-ls exited after ${record.probes.length} of ${probes.length} probes`,
		);
	} else {
		record.formatted = await format(document, record.errors);
	}

	await vscode.commands.executeCommand('workbench.action.closeActiveEditor');
	return record;
}

// Waits for the server that the client started after the last one exited to parse the
// documents that the client sends it again, so that those parses do not count against the
// next file. The server handles messages in order, so it answers a hover on a file that is
// not open only once it has parsed them.
async function waitForRestart(client: LanguageClient, root: string): Promise<void> {
	if (!(await waitFor(() => client.state === State.Running, publishTimeoutMs))) {
		throw new Error('terragrunt-ls did not start again after it exited');
	}

	const cancel = new vscode.CancellationTokenSource();
	const timer = setTimeout(() => cancel.cancel(), restartTimeoutMs);
	try {
		await client.sendRequest(
			'textDocument/hover',
			{
				textDocument: { uri: vscode.Uri.file(path.join(root, 'not-open.hcl')).toString() },
				position: { line: 0, character: 0 },
			},
			cancel.token,
		);
	} finally {
		clearTimeout(timer);
		cancel.dispose();
	}
}

async function runProbe(
	document: vscode.TextDocument,
	probe: Probe,
	errors: string[],
	exited: () => boolean,
): Promise<ProbeResult> {
	const uri = document.uri;
	const position = new vscode.Position(probe.line, probe.character);
	const result: ProbeResult = { line: probe.line, character: probe.character };
	const at = `${probe.line}:${probe.character}`;

	const command = async <T>(name: string, ...args: unknown[]): Promise<T | undefined> => {
		try {
			return await vscode.commands.executeCommand<T>(name, uri, position, ...args);
		} catch (err) {
			errors.push(`${name} at ${at}: ${String(err)}`);
			return undefined;
		}
	};

	if (probe.ops.includes('hover') && !exited()) {
		const hovers = await command<vscode.Hover[]>('vscode.executeHoverProvider');
		if (hovers !== undefined && hovers.length > 0) {
			result.hover = hovers
				.flatMap((hover) => hover.contents)
				.map((content) => (typeof content === 'string' ? content : content.value))
				.join('\n');
		}
	}

	if (probe.ops.includes('definition') && !exited()) {
		const defs = await command<(vscode.Location | vscode.LocationLink)[]>(
			'vscode.executeDefinitionProvider',
		);
		result.definition = defs?.map(location);
	}

	if (probe.ops.includes('references') && !exited()) {
		const refs = await command<vscode.Location[]>('vscode.executeReferenceProvider');
		result.references = refs?.map(location);
	}

	if (probe.ops.includes('rename') && !exited()) {
		const prepared = await vscode.commands
			.executeCommand<{ range: vscode.Range } | vscode.Range | undefined>(
				'vscode.prepareRename',
				uri,
				position,
			)
			.then(
				(value) => value,
				(err) => {
					if (!(err instanceof Error && err.message === cannotRename)) {
						errors.push(`vscode.prepareRename at ${at}: ${String(err)}`);
					}
					return undefined;
				},
			);
		if (prepared !== undefined) {
			result.prepareRename = lspRange(prepared instanceof vscode.Range ? prepared : prepared.range);
			const edit = await command<vscode.WorkspaceEdit>(
				'vscode.executeDocumentRenameProvider',
				renameTo,
			);
			result.rename = edit?.entries().flatMap(([target, edits]) =>
				edits.map((e) => ({
					uri: target.toString(),
					range: lspRange(e.range),
					newText: e.newText,
				})),
			);
		}
	}

	if (probe.ops.includes('completion') && !exited()) {
		const list = await command<vscode.CompletionList>(
			'vscode.executeCompletionItemProvider',
			probe.triggerCharacter,
		);
		result.completion = list?.items.map((item) =>
			typeof item.label === 'string' ? item.label : item.label.label,
		);
	}

	return result;
}

// Requests formatting and returns the document's text after applying the edits.
//
// The edits apply to a copy of the text. Editing the document itself would send didChange,
// and the server would parse the file again while the sweep waits on the next one.
async function format(document: vscode.TextDocument, errors: string[]): Promise<string | null> {
	let edits: vscode.TextEdit[] | undefined;
	try {
		edits = await vscode.commands.executeCommand<vscode.TextEdit[]>(
			'vscode.executeFormatDocumentProvider',
			document.uri,
			{ tabSize: 2, insertSpaces: true },
		);
	} catch (err) {
		errors.push(`vscode.executeFormatDocumentProvider: ${String(err)}`);
		return null;
	}

	// LSP edits do not overlap, and their ranges refer to the text before any of them
	// applies, so applying them from the end leaves the earlier ranges valid.
	let text = document.getText();
	const sorted = [...(edits ?? [])].sort(
		(a, b) => document.offsetAt(b.range.start) - document.offsetAt(a.range.start),
	);
	for (const edit of sorted) {
		text =
			text.slice(0, document.offsetAt(edit.range.start)) +
			edit.newText +
			text.slice(document.offsetAt(edit.range.end));
	}
	return text;
}

function location(l: vscode.Location | vscode.LocationLink): { uri: string; range: LSPRange } {
	if (l instanceof vscode.Location) {
		return { uri: l.uri.toString(), range: lspRange(l.range) };
	}
	return { uri: l.targetUri.toString(), range: lspRange(l.targetSelectionRange ?? l.targetRange) };
}

function lspRange(r: vscode.Range): LSPRange {
	return {
		start: { line: r.start.line, character: r.start.character },
		end: { line: r.end.line, character: r.end.character },
	};
}

async function waitFor(done: () => boolean, timeoutMs: number): Promise<boolean> {
	const deadline = Date.now() + timeoutMs;
	while (!done()) {
		if (Date.now() > deadline) {
			return false;
		}
		await new Promise((resolve) => setTimeout(resolve, 10));
	}
	return true;
}

function env(name: string): string {
	const value = process.env[name];
	if (value === undefined) {
		throw new Error(`${name} is not set`);
	}
	return value;
}
