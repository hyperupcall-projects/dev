import type { Issues } from '#types'
import { execa } from 'execa'

export const issues: Issues = async function* issues({ project }) {
	if (project.type !== 'with-remotevcs') {
		throw new Error(`Expected project to be associated with a remote forge`)
	}

	if (project.name.startsWith('.github')) {
		return
	}

	const result = await execa('zizmor', ['--no-progress', '--strict-collection', '.'], {
		cwd: project.rootDir,
		reject: false,
	})

	if (result.exitCode === 3) {
		yield { skip: true, message: 'No GitHub Actions files found to audit with zizmor' }
		return
	}

	if (result.failed) {
		yield {
			id: 'must-pass',
			message: [
				'Expected GitHub Actions files to pass zizmor',
				result.shortMessage,
				result.stdout,
				result.stderr,
			].filter((message): message is string => Boolean(message)),
		}
	}
}
