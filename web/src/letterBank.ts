import type { LetterBank, Round } from './api'
import { emptyClue, type ClueProgress } from './storage'

type Progress = Record<string, ClueProgress>

export function normalizeLetters(word: string): string {
  const letters = word.normalize('NFD').replace(/\p{M}/gu, '').toUpperCase()
  return /^[A-Z]*$/.test(letters) ? letters : ''
}

function reserve(remaining: LetterBank, letters: string): LetterBank | undefined {
  const next = { ...remaining }
  for (const letter of letters) {
    const count = next[letter] ?? 0
    if (count === 0) return
    next[letter] = count - 1
  }
  return next
}

export function reconcileBank(round: Round, saved: Progress) {
  let remaining = { ...round.letterBank }
  const progress: Progress = {}

  // Reserve confirmed answers and then the fixed positions of pending clues.
  for (const clue of round.clues) {
    const solved = saved[clue.id]?.solved
    if (solved) remaining = reserve(remaining, normalizeLetters(solved.answer)) ?? remaining
  }
  for (const clue of round.clues) {
    const entry = saved[clue.id]
    if (!entry?.solved && entry?.hints?.length) {
      const letters = entry.hints.map(({ letter }) => letter).join('')
      remaining = reserve(remaining, normalizeLetters(letters)) ?? remaining
    }
  }

  const needed = remaining

  for (const clue of round.clues) {
    const entry = saved[clue.id] ?? emptyClue
    const hintedPositions = new Set(entry.hints?.map(({ position }) => position))
    const draft = entry.solved ? [] : entry.draft.map((letter, position) =>
      letter && !hintedPositions.has(position) ? normalizeLetters(letter) : null)
    const validDraft = draft.length <= clue.length && draft.every((letter) => letter === null || letter.length === 1)
    const next = validDraft ? reserve(remaining, draft.join('')) : undefined
    if (next) remaining = next
    progress[clue.id] = { ...entry, draft: next ? draft : [] }
  }
  return { progress, remaining, needed }
}
