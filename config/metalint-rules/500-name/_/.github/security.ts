// SPDX-License-Identifier: MPL-2.0
import * as fs from 'node:fs/promises'
import * as path from 'node:path'
import Handlebars from 'handlebars'
import { globby } from 'globby'
import { pkgRoot } from '#utilities/util.ts'
import type { Issues } from '#types'

/**
 * Check that a SECURITY.md file exists in the ".github" repository.
 *
 * See more: https://docs.github.com/en/communities/setting-up-your-project-for-healthy-contributions/creating-a-default-community-health-file
 */
export const issues: Issues = async function* issues({ project, config }) {
	if (project.type !== 'with-remotevcs') {
		throw new Error('Expected project to be associated with a remote forge')
	}

	const files = await globby('security.md', { caseSensitiveMatch: false })
	if (files.length === 0) {
		yield {
			id: 'must-exist',
			message: [
				'Expected to find a SECURITY.md file',
				'But, no SECURITY.md file was found',
			],
			fix: async () => {
				const content = Handlebars.compile(
					await fs.readFile(path.join(pkgRoot(), 'config/gh-security.md.hbs'), 'utf-8'),
				)({
					email: config.public_email,
				})
				await fs.writeFile('SECURITY.md', content)
			},
		}
	} else if (files.length === 1 && files[0] !== 'SECURITY.md') {
		yield {
			id: 'must-be-uppercase',
			message: [
				'Expected security file with name of "SECURITY.md"',
				`But, found security file with name of "${files[0]}"`,
			],
			fix: () => fs.rename(files[0], 'SECURITY.md'),
		}
	}
}
