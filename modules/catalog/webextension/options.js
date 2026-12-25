import { browser, callServer, hosts, loadConfig } from './api.js'

const [form, server, token, status, serverSettings] = [
	'form',
	'server',
	'token',
	'status',
	'server-settings',
].map((id) => document.querySelector(`#${id}`))

function showStatus(message, kind = '') {
	status.textContent = message
	status.className = kind
}

form.addEventListener('submit', async (event) => {
	event.preventDefault()
	const address = new URL(server.value)
	if (address.protocol !== 'http:' || !hosts.includes(address.hostname)) {
		showStatus(
			`The address must start with http:// and use ${hosts.join(' or ')}.`,
			'error',
		)
		return
	}
	try {
		// Firefox lets people turn off host permissions. This has to come before any other await.
		await browser.permissions.request({
			origins: hosts.map((host) => `http://${host}/*`),
		})
		const config = { server: address.origin, token: token.value.trim() }
		await browser.storage.local.set(config)
		serverSettings.href = `${config.server}/settings/`
		showStatus('Testing…')
		const { file } = await callServer(config)
		showStatus(`Connected. Websites will be added to ${file}`, 'success')
	} catch (error) {
		showStatus(error.message, 'error')
	}
})

const config = await loadConfig()
server.value = config.server
token.value = config.token
serverSettings.href = `${config.server}/settings/`
