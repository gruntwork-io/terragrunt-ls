/* --------------------------------------------------------------------------------------------
 * Copyright (c) Microsoft Corporation. All rights reserved.
 * Licensed under the MIT License. See License.txt in the project root for license information.
 * ------------------------------------------------------------------------------------------ */

import { workspace, ExtensionContext } from 'vscode';
import * as vscode from 'vscode';
import * as path from 'path';

import {
	LanguageClient,
	LanguageClientOptions,
	ServerOptions,
	TransportKind,
} from 'vscode-languageclient/node';

let client: LanguageClient;

// documentSelector is the files the server attaches to. The terragrunt language covers only the
// file names that package.json lists, which leaves out root.hcl and the files that units
// include, so the selector matches the extension instead.
const documentSelector = [{ scheme: 'file', pattern: '**/*.hcl' }];

// activate starts the language client and returns it.
export async function activate(context: ExtensionContext): Promise<LanguageClient> {
	const isDevMode = context.extensionMode === vscode.ExtensionMode.Development;

	const serverOptions: ServerOptions = {
		run: {
			command: isDevMode
				? context.asAbsolutePath(path.join('node_modules', '.bin', 'nodemon'))
				: context.asAbsolutePath(path.join('out', 'terragrunt-ls')),
			args: isDevMode
				? [
						'-q',
						'--watch',
						'./**/*.go',
						'--signal',
						'SIGTERM',
						'--exec',
						'go',
						'run',
						'./main.go',
						...serverArgs(),
					]
				: serverArgs(),
			transport: TransportKind.stdio,
			options: isDevMode
				? {
						cwd: context.asAbsolutePath('..'),
						env: { ...process.env, TG_LS_LOG: 'debug.log' },
					}
				: undefined,
		},
		debug: {
			command: context.asAbsolutePath(path.join('node_modules', '.bin', 'nodemon')),
			args: [
				'-q',
				'--watch',
				'./**/*.go',
				'--signal',
				'SIGTERM',
				'--exec',
				'go',
				'run',
				'./main.go',
				...serverArgs(),
			],
			transport: TransportKind.stdio,
			options: {
				cwd: context.asAbsolutePath('..'),
				env: { ...process.env, TG_LS_LOG: 'debug.log' },
			},
		},
	};

	// Options to control the language client
	const clientOptions: LanguageClientOptions = {
		documentSelector,
		synchronize: {
			// Notify the server about file changes to Terragrunt files
			fileEvents: workspace.createFileSystemWatcher('**/*.hcl'),
		},
	};

	// Create the language client and start the client.
	client = new LanguageClient(
		'terragrunt-ls',
		'Terragrunt Language Server',
		serverOptions,
		clientOptions,
	);

	// The server reads its flags only at startup, so a change to these settings
	// needs a reload.
	context.subscriptions.push(
		workspace.onDidChangeConfiguration(async (event) => {
			if (
				!event.affectsConfiguration('terragrunt-ls.allow') &&
				!event.affectsConfiguration('terragrunt-ls.allowCmds') &&
				!event.affectsConfiguration('terragrunt-ls.fetchDocs')
			) {
				return;
			}

			const choice = await vscode.window.showInformationMessage(
				'Reload the window to apply the new Terragrunt language server settings.',
				'Reload Window',
			);
			if (choice === 'Reload Window') {
				await vscode.commands.executeCommand('workbench.action.reloadWindow');
			}
		}),
	);

	// Starting the client launches the server. Awaiting it makes a failed start
	// fail activation rather than leave an unhandled rejection.
	await client.start();
	// src/test/sweep.ts reads the client's document selector and watches it for server exits.
	return client;
}

// serverArgs converts the terragrunt-ls.allow, terragrunt-ls.allowCmds and
// terragrunt-ls.fetchDocs settings into server flags. package.json gives the
// settings machine scope, which stops a repository's .vscode/settings.json from
// setting them.
function serverArgs(): string[] {
	const config = workspace.getConfiguration('terragrunt-ls');
	const allow = config.get<string[]>('allow', []);
	const allowCmds = config.get<string[]>('allowCmds', []);
	const fetchDocs = config.get<boolean>('fetchDocs', true);

	return [
		...allow.map((capability) => `--allow=${capability}`),
		...allowCmds.flatMap((pattern) => ['--allow-cmd', pattern]),
		...(fetchDocs ? [] : ['--no-docs-fetch']),
	];
}

export function deactivate(): Thenable<void> | undefined {
	if (!client) {
		return undefined;
	}
	return client.stop();
}
