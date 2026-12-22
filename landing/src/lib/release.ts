// One fetch of the latest GitHub Release, shared by the hero button and the
// download list, and one guess at the visitor's platform. Both fail soft:
// with no release the static links stand, and an unknown platform leaves
// the hero on its macOS default.

// The code itself; builds are published from a separate repo (below).
export const SOURCE = 'https://github.com/zillalikestocode/queryflow-studio';

export const RELEASES = 'https://github.com/zillalikestocode/queryflow-releases/releases/latest';

export type Asset = { name: string; browser_download_url: string; size: number };
export type Release = { tag_name: string; assets: Asset[] };

export type Platform = 'mac-arm' | 'mac-intel' | 'windows' | 'linux';

// Filename suffix per platform, as the release workflow names them.
export const suffix: Record<Platform, string> = {
	'mac-arm': '_aarch64.dmg',
	'mac-intel': '_x64.dmg',
	windows: '-setup.exe',
	linux: '.AppImage'
};

export const label: Record<Platform, string> = {
	'mac-arm': 'macOS',
	'mac-intel': 'macOS',
	windows: 'Windows',
	linux: 'Linux'
};

let pending: Promise<Release | null> | null = null;

// Unauthenticated: 60 requests an hour per visitor IP, which a landing page
// never approaches. Any failure resolves to null so callers keep their
// fallbacks — this can only improve the page, never break it.
export function latestRelease(): Promise<Release | null> {
	pending ??= fetch('https://api.github.com/repos/zillalikestocode/queryflow-releases/releases/latest', {
		headers: { Accept: 'application/vnd.github+json' }
	})
		.then((r) => (r.ok ? (r.json() as Promise<Release>) : null))
		.catch(() => null);
	return pending;
}

export function assetFor(rel: Release, p: Platform): Asset | undefined {
	return rel.assets.find((a) => a.name.endsWith(suffix[p]));
}

// Browsers report every Mac as "MacIntel", including Apple silicon. The GPU
// renderer string is the one honest signal: Apple silicon reports an
// "Apple M…" or "Apple GPU" renderer, Intel Macs report AMD/Intel. Unknown
// defaults to Apple silicon — every Mac sold since 2020.
function macIsArm(): boolean {
	try {
		const gl = document.createElement('canvas').getContext('webgl');
		const ext = gl?.getExtension('WEBGL_debug_renderer_info');
		const renderer = ext ? String(gl?.getParameter(ext.UNMASKED_RENDERER_WEBGL)) : '';
		if (/apple (m\d|gpu)/i.test(renderer)) return true;
		if (/intel|amd|radeon/i.test(renderer)) return false;
	} catch {
		// Canvas blocked or WebGL absent: fall through to the default.
	}
	return true;
}

export function detectPlatform(): Platform | null {
	const ua = navigator.userAgent;
	// Phones and tablets get nothing — there is no build for them.
	if (/iphone|ipad|android/i.test(ua)) return null;
	if (/mac/i.test(navigator.platform) || /macintosh/i.test(ua)) return macIsArm() ? 'mac-arm' : 'mac-intel';
	if (/win/i.test(navigator.platform) || /windows/i.test(ua)) return 'windows';
	if (/linux|x11/i.test(navigator.platform) || /linux/i.test(ua)) return 'linux';
	return null;
}
