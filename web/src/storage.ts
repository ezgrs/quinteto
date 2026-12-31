import { CLUES_PER_ROUND, isRecord, isRound, type HintLetter, type Round, type SolvedClue } from './api'

const prefix = 'palavra-em-pauta:v1:'
const practiceKey = prefix + 'practice'

export interface ClueProgress {
  draft: (string | null)[]
  hints?: HintLetter[]
  solved?: SolvedClue
}

export interface PracticeMemory {
  current?: Round
  recent: { themeId: string; clueIds: string[] }[]
}

export const emptyClue: ClueProgress = { draft: [] }

function read(key: string): unknown {
  try {
    const raw = window.localStorage.getItem(key)
    return raw ? JSON.parse(raw) : undefined
  } catch {
    return undefined
  }
}

function write(key: string, value: unknown) {
  try {
    window.localStorage.setItem(key, JSON.stringify(value))
  } catch {
    // The active round remains playable in React state.
  }
}

function isRecent(value: unknown): value is PracticeMemory['recent'][number] {
  return isRecord(value) && typeof value.themeId === 'string' && Array.isArray(value.clueIds) &&
    (value.clueIds.length === 3 || value.clueIds.length === CLUES_PER_ROUND) &&
    value.clueIds.every((id) => typeof id === 'string')
}

export function readPracticeMemory(): PracticeMemory {
  const record = read(practiceKey)
  if (!isRecord(record)) return { recent: [] }
  let current = record.current
  // Keep a saved round from the previous scoring rules playable on the new API.
  if (isRecord(current) && current.hintPenalty === 50 && current.minHintPoints === undefined) {
    current = { ...current, hintPenalty: 20, minHintPoints: 10 }
  }
  return {
    current: isRound(current) && current.mode === 'practice' ? current : undefined,
    recent: Array.isArray(record.recent) ? record.recent.filter(isRecent).slice(0, 2) : [],
  }
}

export function rememberPractice(memory: PracticeMemory, round: Round): PracticeMemory {
  const recent = [{ themeId: round.theme.id, clueIds: round.clues.map((clue) => clue.id) }, ...memory.recent].slice(0, 2)
  const next = { current: round, recent }
  write(practiceKey, next)
  if (memory.current) {
    try {
      for (const clue of memory.current.clues) {
        window.localStorage.removeItem(progressKey(memory.current, clue.id))
      }
    } catch {
      // Storage availability does not determine gameplay.
    }
  }
  return next
}

export function progressKey(round: Round, clueId: string) {
  return `${prefix}${round.mode}:${round.id}:${clueId}`
}

export function readClue(round: Round, clueId: string): ClueProgress {
  const value = read(progressKey(round, clueId))
  if (!isRecord(value)) return emptyClue
  const draft = typeof value.draft === 'string' ? Array.from(value.draft.normalize('NFC')) : value.draft
  const result: ClueProgress = { draft: [] }
  if (Array.isArray(draft) && draft.every((letter): letter is string | null => letter === null || typeof letter === 'string')) {
    result.draft = draft
  }
  const length = round.clues.find((clue) => clue.id === clueId)?.length ?? 0
  if (Array.isArray(value.hints) && value.hints.every((hint): hint is HintLetter =>
    isRecord(hint) && typeof hint.position === 'number' && Number.isInteger(hint.position) &&
    hint.position >= 0 && hint.position < length && typeof hint.letter === 'string' && /^\p{L}\p{M}*$/u.test(hint.letter)) &&
    new Set(value.hints.map((hint) => hint.position)).size === value.hints.length) {
    result.hints = value.hints
  } else if (typeof value.hint === 'string' && /^\p{L}\p{M}*$/u.test(value.hint)) {
    result.hints = [{ position: 0, letter: value.hint }]
  }
  if (isRecord(value.solved) && typeof value.solved.answer === 'string' &&
    typeof value.solved.explanation === 'string' &&
    typeof value.solved.points === 'number' && Number.isInteger(value.solved.points) &&
    value.solved.points >= 0 && value.solved.points <= round.pointsPerClue) {
    result.solved = {
      answer: value.solved.answer,
      explanation: value.solved.explanation,
      points: value.solved.points,
      revealed: value.solved.revealed === true,
    }
  }
  return result
}

export function writeClue(round: Round, clueId: string, value: ClueProgress) {
  write(progressKey(round, clueId), value)
}
