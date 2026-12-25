import config from '@hyperupcall/scripts-nodejs/config-eslint.js'

export default [
	...config,
	{
		// The catalog scripts are for browsers and mostly third-party.
		ignores: ['vendor/*', 'modules/catalog/static/scripts/*'],
	},
	{
		// The web extension runs in browsers, not Node.js.
		files: ['modules/catalog/webextension/*.js'],
		languageOptions: { globals: { document: 'readonly', window: 'readonly' } },
		rules: { 'n/no-unsupported-features/node-builtins': 'off' },
	},
]
