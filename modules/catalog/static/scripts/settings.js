;(function () {
	if (location.search === '?saved') {
		document.getElementById('saved').hidden = false
		history.replaceState(null, '', location.pathname)
	}

	document.querySelectorAll('[data-copy]').forEach(function (button) {
		button.addEventListener('click', function () {
			var input = document.getElementById(button.dataset.copy)
			input.select()
			navigator.clipboard.writeText(input.value).then(function () {
				button.textContent = 'Copied'
				setTimeout(function () {
					button.textContent = 'Copy'
				}, 1500)
			})
		})
	})
})()
