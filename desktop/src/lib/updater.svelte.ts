// One updater for the whole app: the startup check, the account dialog and
// the bottom-right toast all read and drive the same state, so a download
// started at launch is what "Check for updates" reports on a minute later.
//
// Download and install are deliberately separate calls. `install()` replaces
// the running app (and on Windows runs the installer, which exits it), so it
// only happens after the user says so; the download itself is silent.
import { isTauri } from '@tauri-apps/api/core';
import { getVersion } from '@tauri-apps/api/app';
import { check, type Update } from '@tauri-apps/plugin-updater';
import { relaunch } from '@tauri-apps/plugin-process';

export type UpdateState =
	| 'idle'
	| 'checking'
	| 'none'
	| 'downloading'
	| 'ready'
	| 'installing'
	| 'error';

export const updater = $state({
	inApp: isTauri(),
	current: '',
	state: 'idle' as UpdateState,
	/** Version waiting to be installed, once known. */
	version: '',
	progress: 0,
	error: '',
	/** The toast was waved away; the account dialog still offers the restart. */
	dismissed: false
});

let update: Update | null = null;

export async function loadVersion() {
	if (updater.inApp && !updater.current) updater.current = await getVersion();
}

/**
 * Check, and if there is something, download it straight away. `quiet` is
 * the startup call: a failed check there is logged, not shown — the user did
 * not ask, and a flaky network on launch is not their problem to solve.
 */
export async function checkForUpdate(quiet = false) {
	if (!updater.inApp) return;
	if (updater.state === 'downloading' || updater.state === 'ready' || updater.state === 'installing') return;

	updater.state = 'checking';
	updater.error = '';
	try {
		update = await check();
	} catch (err) {
		updater.state = quiet ? 'idle' : 'error';
		updater.error = String(err);
		if (quiet) console.warn('update check', err);
		return;
	}
	if (!update) {
		updater.state = 'none';
		return;
	}

	updater.version = update.version;
	updater.state = 'downloading';
	updater.progress = 0;
	let total = 0;
	let got = 0;
	try {
		await update.download((e) => {
			if (e.event === 'Started') total = e.data.contentLength ?? 0;
			if (e.event === 'Progress' && total) {
				got += e.data.chunkLength;
				updater.progress = Math.round((got / total) * 100);
			}
		});
		updater.state = 'ready';
		updater.dismissed = false;
	} catch (err) {
		updater.state = 'error';
		updater.error = String(err);
		if (quiet) console.warn('update download', err);
	}
}

export async function installAndRestart() {
	if (!update || updater.state !== 'ready') return;
	updater.state = 'installing';
	try {
		await update.install();
		await relaunch();
	} catch (err) {
		updater.state = 'error';
		updater.error = String(err);
	}
}
