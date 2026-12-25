import { browser, callServer, loadConfig } from './api.js'

const [form, title, url, description, add, status, settings] = [
	'form',
	'title',
	'url',
	'description',
	'add',
	'status',
	'settings',
].map((id) => document.querySelector(`#${id}`))

/** Runs in the page. */
function readDescription() {
	for (const selector of [
		'meta[name="description" i]',
		'meta[property="og:description" i]',
		'meta[name="twitter:description" i]',
	]) {
		const content = document.querySelector(selector)?.content?.trim()
		if (content) return content
	}
	return ''
}

function showStatus(message, kind = '') {
	status.textContent = message
	status.className = kind
}

settings.addEventListener('click', async () => {
	await browser.runtime.openOptionsPage()
	window.close()
})

form.addEventListener('submit', async (event) => {
	event.preventDefault()
	add.disabled = true
	showStatus('Adding…')
	try {
		const { added, file } = await callServer(await loadConfig(), {
			description: description.value,
			title: title.value,
			url: url.value,
		})
		const name = file.split('/').pop()
		// The server only reports `added` after reading the website back from the file.
		if (added) {
			showStatus(`Added to ${name}`, 'success')
		} else {
			showStatus(`Already in ${name}, so nothing was added`)
		}
	} catch (error) {
		showStatus(error.message, 'error')
		add.disabled = false
	}
})

// Allow adding again after a change.
form.addEventListener('input', () => {
	add.disabled = false
	showStatus('')
})

const [tab] = await browser.tabs.query({ active: true, currentWindow: true })
const config = await loadConfig()
title.value = tab?.title ?? ''
url.value = tab?.url ?? ''

if (!/^https?:/.test(url.value)) {
	showStatus('Only http and https pages can be added.', 'error')
} else if (config.token) {
	add.disabled = false
	add.focus()
} else {
	showStatus('Connect to your catalog in Settings first.', 'error')
}

try {
	const [{ result }] = await browser.scripting.executeScript({
		func: readDescription,
		target: { tabId: tab.id },
	})
	description.value ||= (result ?? '').replaceAll(/\s+/g, ' ')
} catch {
	// Browsers do not allow reading some pages, such as their extension stores.
}
