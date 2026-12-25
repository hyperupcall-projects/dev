import config from '@hyperupcall/scripts-nodejs/config-eslint.js'

export default [
	...config,
	{
		// The catalog scripts are for browsers and mostly third-party.
		ignores: ['vendor/*', 'modules/catalog/static/scripts/*'],
	},
]
