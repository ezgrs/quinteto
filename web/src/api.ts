import { appPath } from './paths'

export type Mode = 'daily' | 'practice'

export const CLUES_PER_ROUND = 5
export type LetterBank = Record<string, number>

export interface Clue {
  id: string
  prompt: string
  relation: 'synonym' | 'antonym'
  term: string
  context: string
  exampleWithBlank?: string
  length: number
}

export interface Round {
  id: string
  mode: Mode
  date?: string
  theme: { id: string; title: string }
  clues: Clue[]
  letterBank: LetterBank
  pointsPerClue: number
  hintPenalty: number
  minHintPoints: number
}

export interface SolvedClue {
  answer: string
  explanation: string
  points: number
  revealed?: boolean
}

export interface HintLetter {
  position: number
  letter: string
}

interface HintResult {
  step: number
  letters: HintLetter[]
  points: number
  revealed?: Pick<SolvedClue, 'answer' | 'explanation'>
}

type GuessResult = ({ correct: true } & SolvedClue) | { correct: false; points: 0 }

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function isClue(value: unknown): value is Clue {
  return isRecord(value) && typeof value.id === 'string' && typeof value.prompt === 'string' &&
    (value.relation === 'synonym' || value.relation === 'antonym') &&
    typeof value.term === 'string' && value.term.length > 0 && typeof value.context === 'string' &&
    typeof value.length === 'number' && Number.isInteger(value.length) && value.length >= 3 && value.length <= 10
}

export function isRound(value: unknown): value is Round {
  if (!isRecord(value) || typeof value.id !== 'string' ||
    (value.mode !== 'daily' && value.mode !== 'practice') ||
    (value.mode === 'daily' ? typeof value.date !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(value.date) : value.date !== undefined) ||
    !isRecord(value.theme) || typeof value.theme.id !== 'string' || typeof value.theme.title !== 'string' ||
    !Array.isArray(value.clues) || value.clues.length !== CLUES_PER_ROUND || !value.clues.every(isClue) ||
    !isRecord(value.letterBank) || typeof value.pointsPerClue !== 'number' || value.pointsPerClue <= 0 ||
    typeof value.hintPenalty !== 'number' || value.hintPenalty < 0 || value.hintPenalty > value.pointsPerClue ||
    typeof value.minHintPoints !== 'number' || value.minHintPoints <= 0 || value.minHintPoints > value.pointsPerClue) return false

  let size = 0
  for (const [letter, count] of Object.entries(value.letterBank)) {
    if (!/^[A-Z]$/.test(letter) || typeof count !== 'number' || !Number.isInteger(count) || count < 1) return false
    size += count
  }
  return new Set(value.clues.map((clue) => clue.id)).size === CLUES_PER_ROUND &&
    size === value.clues.reduce((total, clue) => total + clue.length, 0)
}

export class ApiError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

interface RequestOptions {
  body?: object
  signal?: AbortSignal
}

async function request<T>(path: string, { body, signal }: RequestOptions = {}): Promise<T> {
  const response = await fetch(appPath('api/v1' + path), {
    method: body ? 'POST' : 'GET',
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
    signal,
  })
  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    throw new ApiError(response.status, payload?.error?.message ?? 'Algo deu errado. Tente de novo.')
  }
  return response.json()
}

function clueContext(round: Round, clue: Clue) {
  return { mode: round.mode, date: round.date, clueId: clue.id }
}

export const api = {
  daily(date: string | undefined, signal: AbortSignal) {
    return request<unknown>('/challenges/' + (date ? encodeURIComponent(date) : 'today'), { signal })
  },
  practice(recent: { themeId: string; clueIds: string[] }[], signal?: AbortSignal) {
    return request<unknown>('/practice/rounds', {
      body: {
        recentThemeIds: recent.map((round) => round.themeId),
        recentClueIds: recent.flatMap((round) => round.clueIds),
      },
      signal,
    })
  },
  guess(round: Round, clue: Clue, guess: string, hintCount: number) {
    return request<GuessResult>('/guesses', { body: { ...clueContext(round, clue), guess, hintCount } })
  },
  hint(round: Round, clue: Clue, step: number) {
    return request<HintResult>('/hints', { body: { ...clueContext(round, clue), step } })
  },
}
