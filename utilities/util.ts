import { execFile, spawn } from 'node:child_process'
import fs from 'node:fs/promises'
import os from 'node:os'
import path from 'node:path'
import { loadEnvFile } from 'node:process'
import * as readline from 'node:readline'
import type { Dirent } from 'node:fs'
import { promisify, styleText } from 'node:util'
import { Octokit } from 'octokit'
import * as jsonc from 'jsonc-parser'
import Ajv from 'ajv'
import toml from 'smol-toml'
import type { Config, ConfigFile, ManifestConfig } from '#types'
import { getDevConfig } from '#utilities/dev-config.ts'
import { fileURLToPath } from 'node:url'
import _ from 'lodash'

try {
	loadEnvFile(new URL('../.env', import.meta.url))
} catch (error) {
	if ((error as NodeJS.ErrnoException).code !== 'ENOENT') throw error
}

const execFileAsync = promisify(execFile)

const ajv = new Ajv({ allErrors: true })
const toolSchema = {
	type: 'object',
	additionalProperties: false,
	properties: {
		filetypes: {
			type: 'array',
			minItems: 1,
			items: { type: 'string', minLength: 1 },
		},
		run: {
			type: 'array',
			minItems: 1,
			items: [{ type: 'string', minLength: 1 }],
			additionalItems: { type: 'string' },
		},
	},
}
const manifestSchema = {
	type: 'object',
	additionalProperties: false,
	properties: {
		package_json_author: { type: 'string', minLength: 1 },
		package_json_publisher: { type: 'string', minLength: 1 },
		funding_yml_github: { type: 'string', minLength: 1 },
	},
}
const configSchema = {
	type: 'object',
	definitions: { tool: toolSchema, manifest: manifestSchema },
	properties: {
		fullname: { type: 'string', minLength: 1 },
		public_email: { type: 'string', minLength: 1 },
		website: { type: 'string', minLength: 1 },
		manifest: { $ref: '#/definitions/manifest' },
		formatters: {
			type: 'object',
			additionalProperties: { $ref: '#/definitions/tool' },
		},
		linters: {
			type: 'object',
			additionalProperties: { $ref: '#/definitions/tool' },
		},
		rules: {
			type: 'object',
			additionalProperties: { enum: ['off'] },
		},
		updateVersionDirectories: {
			type: 'array',
			items: { type: 'string' },
		},
		format: {
			type: 'object',
			additionalProperties: false,
			properties: {
				filetypes: {
					type: 'object',
					additionalProperties: {
						anyOf: [{ type: 'string', minLength: 1 }, { const: false }],
					},
				},
			},
		},
		lint: false,
	},
}
// Project tool definitions can override individual fields of global tools.
const validateConfig = ajv.compile(configSchema)
const validateMergedConfig = ajv.compile({
	...configSchema,
	required: ['fullname', 'public_email', 'website', 'manifest', 'formatters', 'linters'],
	definitions: {
		tool: { ...toolSchema, required: ['filetypes', 'run'] },
		manifest: {
			...manifestSchema,
			required: ['package_json_author', 'package_json_publisher', 'funding_yml_github'],
		},
	},
})

export async function loadConfigFile(
	filepath: string,
	validate = false,
): Promise<ConfigFile> {
	let text: string
	try {
		text = await fs.readFile(filepath, 'utf-8')
	} catch (error) {
		if ((error as NodeJS.ErrnoException).code === 'ENOENT') return {}
		throw error
	}

	let config: ConfigFile
	try {
		config = toml.parse(text) as ConfigFile
	} catch (error) {
		throw new Error(`${filepath}: ${error.message}`, { cause: error })
	}
	if (validate && !validateConfig(config)) {
		throw new Error(
			`${filepath}: ${ajv.errorsText(validateConfig.errors, { dataVar: 'config' })}`,
		)
	}
	return config
}

export async function loadConfig(rootDir: string): Promise<Config> {
	const global = await loadConfigFile(
		path.join(pkgRoot(), 'config/dev-global.toml'),
		true,
	)
	const project = await loadConfigFile(path.resolve(rootDir, 'dev.toml'), true)
	const merged = _.mergeWith({}, global, project, (_value, override) =>
		Array.isArray(override) ? [...override] : undefined,
	)
	if (!validateMergedConfig(merged)) {
		throw new Error(
			`Merged configuration for ${rootDir}: ${ajv.errorsText(validateMergedConfig.errors, { dataVar: 'config' })}`,
		)
	}
	const config = merged as Config
	const variables = {
		fullname: config.fullname,
		public_email: config.public_email,
		website: config.website,
	}
	for (const key of Object.keys(config.manifest) as (keyof ManifestConfig)[]) {
		config.manifest[key] = config.manifest[key].replace(
			/\{(\w+)\}/gu,
			(_, name: string) => {
				if (!Object.hasOwn(variables, name)) {
					throw new Error(`manifest.${key}: unknown variable {${name}}`)
				}
				return variables[name as keyof typeof variables]
			},
		)
	}
	return config
}

export function ignoreDirectories() {
	return [
		'node_modules',
		'__pycache__',
		'target',
		'.data',
		'.git',
		'.hg',
		'.svn',
		'.venv',
		'venv',
		'.ruff_cache',
		'.mypy_cache',
		'.pytest_cache',
		'dist',
		'build',
		'.next',
		'.nuxt',
		'.svelte-kit',
		'.astro',
		'.turbo',
		'.parcel-cache',
		'.cache',
		'.vite',
		'dist',
		'out',
		'coverage',
	]
}

export function ignoreDirectoriesGlob() {
	return ignoreDirectories().map((dir) => `**/${dir}/**`)
}

export const octokit = new Octokit({ auth: process.env.GITHUB_AUTH_TOKEN })

export async function fileExists(filepath: string): Promise<boolean> {
	return await fs
		.stat(filepath)
		.then(() => true)
		.catch(() => false)
}

export async function getGitRemoteName(cwd = process.cwd()): Promise<string | undefined> {
	const { stdout } = await execFileAsync('git', ['remote'], { cwd })
	// Value of "." occurs when a branch tracks another local branch.
	const remotes = stdout.split(/\r?\n/u).filter((name) => name && name !== '.')
	if (remotes.length === 0) {
		return undefined
	}

	const { stdout: branchName } = await execFileAsync(
		'git',
		['branch', '--show-current'],
		{ cwd },
	)
	if (branchName) {
		const branchRemote = await getConfig(`branch.${branchName.trim()}.remote`)
		if (branchRemote && remotes.includes(branchRemote)) {
			return branchRemote
		}
	}

	const defaultRemote = await getConfig('clone.defaultRemoteName')
	if (defaultRemote && remotes.includes(defaultRemote)) {
		return defaultRemote
	}

	if (remotes.includes('origin')) {
		return 'origin'
	}

	return remotes.length === 1 ? remotes[0] : undefined

	async function getConfig(key: string): Promise<string | undefined> {
		try {
			const { stdout } = await execFileAsync('git', ['config', '--get', key], { cwd })
			return stdout.trim() || undefined
		} catch (error) {
			// Exit status 1 means the key is unset.
			if (error.code === 1) return undefined
			throw error
		}
	}
}

export function parseGitHubRepository(
	remoteUrl: string,
): { owner: string; repo: string } | undefined {
	// Extract the trailing owner/repo from SSH or URL remotes.
	const url = remoteUrl
		.trim()
		.replace(/\/$/u, '')
		.replace(/\.git$/u, '')
	const match = url.match(/[:/](?<owner>[\w-]+)\/(?<repo>[\w.-]+)$/u)
	if (!match?.groups) {
		return undefined
	}

	const { owner, repo } = match.groups
	if (repo === '.' || repo === '..') {
		return undefined
	}

	if (!owner.match(/^[\w-]+/) || !repo.match(/^[\w-]+/)) {
		// TODO: ~3 at end. Repo Depot.
		// throw new Error(
		// 	`The "owner" or "name" of the GitHub repository contains invalid characters`,
		// )
	}

	return { owner, repo }
}

export function pkgRoot(packageName?: string) {
	if (!packageName) {
		return path.dirname(import.meta.dirname)
	}

	return path.dirname(fileURLToPath(import.meta.resolve(packageName)))
}

/** Abort a prompt when stdin ends so the command can report the missing input. */
export async function withPromptInput<Options, Result>(
	run: (options: Options & { signal: AbortSignal }) => Promise<Result>,
	options: NoInfer<Options>,
): Promise<Result> {
	const input = process.stdin
	const error = new Error('Input ended before the prompt was answered.')
	if (input.readableEnded || input.destroyed) throw error

	const controller = new AbortController()
	const onEnd = () => controller.abort(error)
	input.once('end', onEnd)
	input.once('close', onEnd)
	try {
		return await run({ ...options, signal: controller.signal }).then((answer) => {
			controller.signal.throwIfAborted()
			return answer
		})
	} finally {
		input.off('end', onEnd)
		input.off('close', onEnd)
	}
}

/** Ask the user a question on the terminal and return their answer. */
export function prompt(message: string): Promise<string> {
	return new Promise((resolve, reject) => {
		const rl = readline.createInterface({
			input: process.stdin,
			output: process.stdout,
		})
		rl.once('close', () =>
			reject(new Error('Input ended before the prompt was answered.')),
		)
		rl.question(message, (answer) => {
			resolve(answer)
			rl.close()
		})
	})
}

async function getServiceListDir(): Promise<string> {
	return (await getDevConfig()).paths.serviceListDir
}
const USER_UNIT_DIRS = [
	path.join(os.homedir(), '.config', 'systemd', 'user'),
	path.join(os.homedir(), '.local', 'share', 'systemd', 'user'),
]
const WANTS_DIR = path.join(
	os.homedir(),
	'.config',
	'systemd',
	'user',
	'default.target.wants',
)

export type ServiceInfo = {
	name: string
	unit: string
	unitPath: string | null
	unitIsSymlink: boolean
	symlinkStatus: 'enabled' | 'disabled' | 'unknown'
	symlinkTarget: string | null
	port: string | null
	isActive: boolean
	activeState: string
}

type RunnerParam = {
	orgDir: string
	orgEntry: Dirent
	repoDir: string
	repoEntry: Dirent
}

type RunnerOptions = {
	ignores?: string[]
}

export async function forEachRepository(
	organizationsDir: string,
	options: RunnerOptions,
	fn: (arg0: RunnerParam) => Promise<void>,
) {
	if (typeof options === 'function') {
		fn = options
		options = {}
	}

	for (const orgEntry of await fs.readdir(organizationsDir, {
		withFileTypes: true,
	})) {
		const orgDir = path.join(orgEntry.parentPath, orgEntry.name)
		if (!orgEntry.isDirectory()) {
			continue
		}

		for (const repoEntry of await fs.readdir(orgDir, {
			withFileTypes: true,
		})) {
			const repoDir = path.join(repoEntry.parentPath, repoEntry.name)
			if (!repoEntry.isDirectory()) {
				continue
			}

			if (Array.isArray(options.ignores)) {
				const shouldSkip = options.ignores.some((ignoreEntry) => {
					if (ignoreEntry === orgEntry.name) {
						return true
					}

					if (ignoreEntry === `${orgEntry.name}/${repoEntry.name}`) {
						return true
					}

					return false
				})

				if (shouldSkip) {
					continue
				}
			}

			await fn({ orgDir, orgEntry, repoDir, repoEntry })
		}
	}
}

async function listRegisteredServices(): Promise<string[]> {
	try {
		const entries = await fs.readdir(await getServiceListDir(), { withFileTypes: true })
		return entries
			.filter((entry) => entry.isFile() && entry.name.endsWith('.ini'))
			.map((entry) => entry.name.slice(0, -'.ini'.length))
			.sort((a, b) => a.localeCompare(b))
	} catch (error) {
		if ((error as NodeJS.ErrnoException).code === 'ENOENT') return []
		throw error
	}
}

function normalizeServiceName(service: string): string {
	return service.endsWith('.service') ? service.slice(0, -'.service'.length) : service
}

async function resolveUnitPath(unit: string): Promise<string | null> {
	try {
		const { stdout } = await execFileAsync('systemctl', [
			'--user',
			'show',
			unit,
			'--property=FragmentPath',
			'--value',
		])
		const fragmentPath = stdout.trim()
		if (fragmentPath) return fragmentPath
	} catch {
		// fall through to filesystem lookup
	}

	for (const dir of USER_UNIT_DIRS) {
		const candidate = path.join(dir, unit)
		try {
			await fs.access(candidate)
			return candidate
		} catch {
			continue
		}
	}
	return null
}

async function resolveSymlinkStatus(
	unit: string,
): Promise<{ status: ServiceInfo['symlinkStatus']; target: string | null }> {
	try {
		const { stdout } = await execFileAsync('systemctl', ['--user', 'is-enabled', unit])
		const state = stdout.trim()
		if (state === 'enabled') {
			const wantsLink = path.join(WANTS_DIR, unit)
			try {
				const target = await fs.readlink(wantsLink)
				return { status: 'enabled', target }
			} catch {
				return { status: 'enabled', target: null }
			}
		}
		if (state === 'disabled' || state === 'static' || state === 'masked') {
			return { status: 'disabled', target: null }
		}
	} catch {
		// fall through to filesystem check
	}

	const wantsLink = path.join(WANTS_DIR, unit)
	try {
		const target = await fs.readlink(wantsLink)
		return { status: 'enabled', target }
	} catch (error) {
		if ((error as NodeJS.ErrnoException).code === 'ENOENT') {
			return { status: 'disabled', target: null }
		}
		try {
			await fs.lstat(wantsLink)
			return { status: 'enabled', target: null }
		} catch {
			return { status: 'unknown', target: null }
		}
	}
}

const PORT_ENV_RE = /^\s*Environment=(?:'|")?PORT=(\d+)(?:'|")?\s*$/m

async function parsePortFromUnit(unitPath: string | null): Promise<string | null> {
	if (!unitPath) return null
	try {
		const content = await fs.readFile(unitPath, 'utf8')
		return content.match(PORT_ENV_RE)?.[1] ?? null
	} catch {
		return null
	}
}

async function unitPathIsSymlink(unitPath: string | null): Promise<boolean> {
	if (!unitPath) return false
	try {
		const stat = await fs.lstat(unitPath)
		return stat.isSymbolicLink()
	} catch {
		return false
	}
}

export async function getServiceData(): Promise<ServiceInfo[]> {
	const names = await listRegisteredServices()

	return Promise.all(
		names.map(async (name) => {
			const unit = `${name}.service`
			const [unitPath, symlink, isActive, activeState] = await Promise.all([
				resolveUnitPath(unit),
				resolveSymlinkStatus(unit),
				execFileAsync('systemctl', ['--user', 'is-active', '--quiet', unit])
					.then(() => true)
					.catch(() => false),
				execFileAsync('systemctl', [
					'--user',
					'show',
					unit,
					'--property=ActiveState',
					'--value',
				])
					.then(({ stdout }) => stdout.trim() || 'unknown')
					.catch(() => 'unknown'),
			])
			const [port, unitIsSymlink] = await Promise.all([
				parsePortFromUnit(unitPath),
				unitPathIsSymlink(unitPath),
			])

			return {
				name,
				unit,
				unitPath,
				unitIsSymlink,
				symlinkStatus: symlink.status,
				symlinkTarget: symlink.target,
				port,
				isActive,
				activeState,
			}
		}),
	)
}

export async function updateServicePort(
	service: string,
	port: string,
): Promise<ServiceInfo> {
	const name = normalizeServiceName(service)
	const registered = await listRegisteredServices()
	if (!registered.includes(name)) {
		throw new Error(`Unknown service: ${service}`)
	}
	if (!/^\d+$/.test(port)) {
		throw new Error(`Invalid port: ${port}`)
	}

	const unit = `${name}.service`
	const unitPath = await resolveUnitPath(unit)
	if (!unitPath) {
		throw new Error(`Unit file not found for ${name}`)
	}

	const stat = await fs.lstat(unitPath)
	if (!stat.isSymbolicLink()) {
		throw new Error(`Unit file is not a symlink: ${unitPath}`)
	}

	const content = await fs.readFile(unitPath, 'utf8')
	if (!PORT_ENV_RE.test(content)) {
		throw new Error(`No Environment=PORT= line in ${unitPath}`)
	}
	const updated = content.replace(PORT_ENV_RE, `Environment=PORT=${port}`)
	await fs.writeFile(unitPath, updated, 'utf8')

	try {
		await execFileAsync('systemctl', ['--user', 'daemon-reload'])
	} catch {
		// best-effort; file is already updated
	}

	const services = await getServiceData()
	const result = services.find((s) => s.name === name)
	if (!result) throw new Error(`Service not found after port update: ${name}`)
	return result
}

export async function controlService(
	service: string,
	action: 'start' | 'stop' | 'restart' | 'enable' | 'disable',
): Promise<ServiceInfo> {
	const name = normalizeServiceName(service)
	const registered = await listRegisteredServices()
	if (!registered.includes(name)) {
		throw new Error(`Unknown service: ${service}`)
	}
	const unit = `${name}.service`
	await execFileAsync('systemctl', ['--user', action, unit])
	const services = await getServiceData()
	const updated = services.find((s) => s.name === name)
	if (!updated) throw new Error(`Service not found after ${action}: ${name}`)
	return updated
}

export async function launchServiceTerminal(
	service: string,
	action: 'status' | 'journal',
): Promise<{ terminal: string }> {
	const unit = `${normalizeServiceName(service)}.service`
	const cmd =
		action === 'status'
			? `systemctl --user status ${unit}; echo; read -p 'Press Enter to close...'`
			: `journalctl --user -f -u ${unit}`

	const terminals = [
		{ bin: 'kitty', args: ['bash', '-c', cmd] },
		{ bin: 'alacritty', args: ['-e', 'bash', '-c', cmd] },
		{ bin: 'foot', args: ['bash', '-c', cmd] },
		{ bin: 'gnome-terminal', args: ['--', 'bash', '-c', cmd] },
		{ bin: 'xterm', args: ['-e', 'bash', '-c', cmd] },
	]

	for (const { bin, args } of terminals) {
		try {
			await execFileAsync('which', [bin])
			const proc = spawn(bin, args, { detached: true, stdio: 'ignore' })
			proc.unref()
			return { terminal: bin }
		} catch {
			continue
		}
	}

	throw new Error(
		'No terminal emulator found. Please install kitty, alacritty, foot, gnome-terminal, or xterm.',
	)
}

export async function mergeYAML(file1: string, file2: string): Promise<string> {
	const { stdout } = await execFileAsync('yq', [
		'eval-all',
		'. as $item ireduce ({}; . * $item)',
		file1,
		file2,
	])
	return stdout
}

export async function mergeTOML(file1: string, file2: string): Promise<string> {
	const mergetomlPy = path.join(import.meta.dirname, 'mergetoml.py')
	const { stdout } = await execFileAsync('uv', ['run', mergetomlPy, file1, file2])
	return stdout
}

export function mergeJSONWithComments(
	originalText: string,
	ast: any,
	newSettings: Record<string, any>,
): string {
	const replacements: Array<{ key: string; oldValue: any; newValue: any }> = []
	const arrayMerges: Array<{ key: string; added: any[] }> = []
	const additions: Array<{ key: string }> = []

	function deepEquals(a: any, b: any): boolean {
		if (a === b) return true
		if (a == null || b == null) return false
		if (typeof a !== typeof b) return false

		if (Array.isArray(a) && Array.isArray(b)) {
			if (a.length !== b.length) return false
			return a.every((val, idx) => deepEquals(val, b[idx]))
		}

		if (typeof a === 'object' && typeof b === 'object') {
			const keysA = Object.keys(a)
			const keysB = Object.keys(b)
			if (keysA.length !== keysB.length) return false
			return keysA.every((key) => deepEquals(a[key], b[key]))
		}

		return false
	}

	const existingJson = ast.type === 'JSONObjectExpression' ? jsonASTToValue(ast) : {}

	function deepMerge(
		newObj: Record<string, any>,
		existingObj: any,
		pathPrefix: string[] = [],
	): any {
		const result: Record<string, any> = { ...existingObj }

		for (const [key, newValue] of Object.entries(newObj)) {
			const path = [...pathPrefix, key]
			const pathStr = path.join('.')
			const existingValue = existingObj?.[key]

			if (existingValue === undefined) {
				result[key] = newValue
				additions.push({ key: pathStr })
			} else if (Array.isArray(newValue) && Array.isArray(existingValue)) {
				const elementsToAdd: any[] = []
				for (const newElement of newValue) {
					const exists = existingValue.some((existingElement) =>
						deepEquals(newElement, existingElement),
					)
					if (!exists) {
						elementsToAdd.push(newElement)
					}
				}

				if (elementsToAdd.length > 0) {
					result[key] = [...existingValue, ...elementsToAdd]
					arrayMerges.push({ key: pathStr, added: elementsToAdd })
				}
			} else if (
				typeof newValue === 'object' &&
				newValue !== null &&
				!Array.isArray(newValue) &&
				typeof existingValue === 'object' &&
				existingValue !== null &&
				!Array.isArray(existingValue)
			) {
				result[key] = deepMerge(newValue, existingValue, path)
			} else {
				result[key] = newValue
				replacements.push({
					key: pathStr,
					oldValue: existingValue,
					newValue,
				})
			}
		}

		return result
	}

	const mergedJson = deepMerge(newSettings, existingJson)

	for (const { key } of additions) {
		// console.info(`  ${styleText('green', 'ADD')} ${key}`)
	}
	for (const { key, oldValue, newValue } of replacements) {
		// console.info(
		// 	`  ${styleText('yellow', 'REPLACE')} ${key}: ${JSON.stringify(oldValue)} → ${JSON.stringify(
		// 		newValue,
		// 	)}`,
		// )
	}
	for (const { key, added } of arrayMerges) {
		// console.info(
		// 	`  ${styleText('cyan', 'MERGE')} ${key}: added ${added.length} new element(s): ${JSON.stringify(
		// 		added,
		// 	)}`,
		// )
	}

	let output = originalText

	for (const [key, value] of Object.entries(mergedJson)) {
		const edits = jsonc.modify(output, [key], value, {
			formattingOptions: { tabSize: 1, insertSpaces: false },
		})
		output = jsonc.applyEdits(output, edits)
	}

	return output
}

export function overrideFile() {}

function jsonASTToValue(node: any): any {
	if (!node) return undefined

	switch (node.type) {
		case 'JSONObjectExpression': {
			const obj: Record<string, any> = {}
			if (node.properties) {
				for (const prop of node.properties) {
					if (prop.key?.type === 'JSONLiteral') {
						obj[prop.key.value] = jsonASTToValue(prop.value)
					}
				}
			}
			return obj
		}
		case 'JSONArrayExpression':
			return node.elements ? node.elements.map(jsonASTToValue) : []

		case 'JSONLiteral':
			return node.value

		case 'JSONIdentifier':
			return node.name === 'true' ? true : node.name === 'false' ? false : null

		default:
			return undefined
	}
}
