// SPDX-License-Identifier: MPL-2.0
import * as fs from 'node:fs/promises'
import type { Issues } from '#types'

import { findCodeOfConductFiles } from '#utilities/metalint-utils.ts'

/**
 * Check if the code of Conduct file (if it exists) conforms to my rules.
 *
 * If the project is hosted on GitHub, there should be a Code of Conduct file. But,
 * the code of conduct file must exist in the organization's ".github" repository.
 */
export const issues: Issues = async function* issues() {
	const files = await findCodeOfConductFiles()

	for (const file of files) {
		const content = await fs.readFile(file, 'utf-8')
		if (content.startsWith('\n')) {
			yield {
				id: 'must-not-start-with-newline',
				message: ['Expected code of conduct to not start with a newline'],
			}
		}
	}
}
