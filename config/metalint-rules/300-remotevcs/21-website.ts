import type { Issues } from '#types'
import { filesMustHaveContent } from '#utilities/metalint-utils.ts'
import { octokit, pkgRoot } from '#utilities/util.ts'
import { globby } from 'globby'
import path from 'node:path'
import fs from 'node:fs/promises'

export const issues: Issues = async function* issues({ project }) {
	if (project.type !== 'with-remotevcs') {
		throw new Error(`Expected project to be associated with a remote forge`)
	}

	if (project.name.startsWith('.github')) {
		const workflows = await globby('.github/workflows/*.{yml,yaml}', {
			cwd: project.rootDir,
			dot: true,
		})
		if (workflows.length > 0) {
			yield {
				id: 'github-actions-workflows-must-not-exist',
				message: ['Expected to see no GitHub Actions workflows', ...workflows.sort()],
				fix: async () => {
					await Promise.all(
						workflows.map((workflow) =>
							fs.rm(path.join(project.rootDir, workflow), { force: true }),
						),
					)
				},
			}
		}
		return
	}

	yield* filesMustHaveContent('github-actions-website', {
		'.github/workflows/website.yaml': await fs.readFile(
			path.join(pkgRoot(), 'config/gh-actions-website.yaml'),
			'utf-8',
		),
	})

	const pages = await octokit.rest.repos
		.getPages({ owner: project.owner, repo: project.name })
		.catch((error) => {
			if (error.status !== 404) {
				throw error
			}
			return undefined
		})

	if (pages?.data.build_type !== 'workflow') {
		yield {
			id: 'github-pages-must-use-actions',
			message: [
				'Expected GitHub Pages to build using GitHub Actions',
				pages
					? `But, GitHub Pages has build type "${pages.data.build_type}"`
					: 'But, GitHub Pages is not enabled',
			],
			fix: async () => {
				if (pages) {
					await octokit.rest.repos.updateInformationAboutPagesSite({
						owner: project.owner,
						repo: project.name,
						build_type: 'workflow',
					})
				} else {
					await octokit.rest.repos.createPagesSite({
						owner: project.owner,
						repo: project.name,
						build_type: 'workflow',
					})
				}
			},
		}
	}

	const { data } = await octokit.rest.repos.get({
		owner: project.owner,
		repo: project.name,
	})

	// Keep the trailing slash GitHub Pages uses for its default project URL.
	const expectedURL = project.name.includes('.')
		? `https://${project.name}`
		: `https://${project.owner}.github.io/${project.name}/`
	const fixHomepage = () =>
		octokit.rest.repos.update({
			owner: project.owner,
			repo: project.name,
			homepage: expectedURL,
		})

	if (!data.homepage) {
		yield {
			id: 'must-have-homepage-url',
			message: [
				'Expected GitHub repository to have a homepage URL',
				'But, no homepage URL was found',
			],
			fix: fixHomepage,
		}
	} else if (data.homepage !== expectedURL) {
		yield {
			id: 'homepage-url-must-match',
			message: [
				`Expected GitHub repository to have a homepage URL of "${expectedURL}"`,
				`But, homepage URL of "${data.homepage}" was found`,
			],
			fix: fixHomepage,
		}
	}
}
