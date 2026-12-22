// SPDX-License-Identifier: MPL-2.0
import * as fs from 'node:fs/promises'
import * as path from 'node:path'
import { globby } from 'globby'
import { pkgRoot } from '#utilities/util.ts'
import type { Issues } from '#types'

/**
 * Check that default issue and pull request templates exist in the ".github" repository.
 *
 * See more: https://docs.github.com/en/communities/setting-up-your-project-for-healthy-contributions/creating-a-default-community-health-file
 */
export const issues: Issues = async function* issues({ project }) {
	if (project.type !== 'with-remotevcs') {
		throw new Error('Expected project to be associated with a remote forge')
	}

	// Check issue templates.
	{
		const allIssueFiles = await globby('ISSUE_TEMPLATE/*.{md,yml,yaml}', {
			caseSensitiveMatch: false,
		})
		const issueTemplates = allIssueFiles.filter((file) => {
			const base = path.basename(file).toLowerCase()
			return base !== 'config.yml' && base !== 'config.yaml'
		})
		const hasConfig = allIssueFiles.some((file) => {
			const base = path.basename(file).toLowerCase()
			return base === 'config.yml' || base === 'config.yaml'
		})

		if (issueTemplates.length === 0) {
			yield {
				id: 'issue-templates-must-exist',
				message: [
					'Expected to find issue templates in "ISSUE_TEMPLATE/"',
					'But, no issue templates were found',
				],
				fix: async () => {
					await fs.mkdir('ISSUE_TEMPLATE', { recursive: true })
					await Promise.all([
						fs.copyFile(
							path.join(pkgRoot(), 'config/gh-issue-template-bug-report.yml'),
							'ISSUE_TEMPLATE/bug-report.yml',
						),
						fs.copyFile(
							path.join(pkgRoot(), 'config/gh-issue-template-feature-request.yml'),
							'ISSUE_TEMPLATE/feature-request.yml',
						),
						...(hasConfig
							? []
							: [
									fs.copyFile(
										path.join(pkgRoot(), 'config/gh-issue-template-config.yml'),
										'ISSUE_TEMPLATE/config.yml',
									),
								]),
					])
				},
			}
		} else if (!hasConfig) {
			yield {
				id: 'issue-template-config-must-exist',
				message: [
					'Expected to find "ISSUE_TEMPLATE/config.yml"',
					'But, no issue template config file was found',
				],
				fix: async () => {
					await fs.mkdir('ISSUE_TEMPLATE', { recursive: true })
					await fs.copyFile(
						path.join(pkgRoot(), 'config/gh-issue-template-config.yml'),
						'ISSUE_TEMPLATE/config.yml',
					)
				},
			}
		}
	}

	// Check pull request template.
	{
		const prTemplates = await globby(
			['pull_request_template.md', 'PULL_REQUEST_TEMPLATE/*.md'],
			{ caseSensitiveMatch: false },
		)

		if (prTemplates.length === 0) {
			yield {
				id: 'pull-request-template-must-exist',
				message: [
					'Expected to find a PULL_REQUEST_TEMPLATE.md file',
					'But, no pull request template was found',
				],
				fix: () =>
					fs.copyFile(
						path.join(pkgRoot(), 'config/gh-pull-request-template.md'),
						'PULL_REQUEST_TEMPLATE.md',
					),
			}
		} else if (
			prTemplates.length === 1 &&
			prTemplates[0].toLowerCase() === 'pull_request_template.md' &&
			prTemplates[0] !== 'PULL_REQUEST_TEMPLATE.md'
		) {
			yield {
				id: 'pull-request-template-must-be-uppercase',
				message: [
					'Expected pull request template file with name of "PULL_REQUEST_TEMPLATE.md"',
					`But, found pull request template file with name of "${prTemplates[0]}"`,
				],
				fix: () => fs.rename(prTemplates[0], 'PULL_REQUEST_TEMPLATE.md'),
			}
		}
	}
}
