// Reload the page when the server reports a different site version than the one
// this page was rendered from. Hidden tabs disconnect, since browsers only allow
// six HTTP/1.1 connections per host; they catch up when they become visible.
;(function () {
	var version = document.currentScript.dataset.version
	var source = null

	function update() {
		if (document.hidden) {
			if (source) source.close()
			source = null
		} else if (!source) {
			source = new EventSource('/events')
			source.onmessage = function (event) {
				if (event.data !== version) location.reload()
			}
		}
	}

	document.addEventListener('visibilitychange', update)
	addEventListener('pagehide', function () {
		if (source) source.close()
		source = null
	})
	addEventListener('pageshow', update)
	update()
})()
