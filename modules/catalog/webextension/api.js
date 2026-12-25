export const browser = globalThis.browser ?? globalThis.chrome

/** The hosts in "host_permissions" of the manifest. */
export const hosts = ['localhost', '127.0.0.1']

/** Calls /api/todo of the catalog server: adds `website`, or only checks the connection. */
export async function callServer({ server, token }, website) {
	let response
	try {
		response = await fetch(`${server}/api/todo`, {
			body: website && JSON.stringify(website),
			headers: {
				Authorization: `Bearer ${token}`,
				...(website && { 'Content-Type': 'application/json' }),
			},
			method: website ? 'POST' : 'GET',
			signal: AbortSignal.timeout(5000),
		})
	} catch {
		throw new Error(`Could not reach the catalog at ${server}. Is it running?`)
	}
	let data
	try {
		data = await response.json()
	} catch {
		// Not JSON, so not a catalog; reported below.
	}
	if (!response.ok || typeof data?.file !== 'string' || typeof data.added !== 'boolean') {
		throw new Error(
			data?.error ??
				`The server at ${server} did not respond like a catalog (${response.status}).`,
		)
	}
	return data
}

export async function loadConfig() {
	return await browser.storage.local.get({ server: 'http://localhost:6006', token: '' })
}
