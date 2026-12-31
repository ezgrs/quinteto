import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { api, type Clue, type HintLetter, type Round, type SolvedClue } from './api'
import { normalizeLetters, reconcileBank } from './letterBank'
import { appPath } from './paths'
import { emptyClue, progressKey, readClue, writeClue, type ClueProgress } from './storage'

interface Props {
  round: Round
  onNext: () => void
  loadingNext: boolean
  nextError?: string
}

interface Feedback {
  clueId: string
  message: string
  kind: 'error' | 'success'
}

function clueLetters(clue: Clue, { solved, hints, draft }: ClueProgress) {
  if (solved) return Array.from(solved.answer.normalize('NFC').toUpperCase())
  const fixed = new Map(hints?.map(({ position, letter }) => [position, letter.normalize('NFC').toUpperCase()]))
  return Array.from({ length: clue.length }, (_, position) => fixed.get(position) ?? draft[position] ?? '')
}

function FilledBoxes({ clue, progress }: { clue: Clue; progress: ClueProgress }) {
  const letters = clueLetters(clue, progress)
  const hintedPositions = new Set(progress.solved ? [] : progress.hints?.map(({ position }) => position))
  return (
    <span className="tiles" aria-hidden="true">
      {letters.map((letter, index) => (
        <span key={index} className={'tile' + (hintedPositions.has(index) ? ' tile-hint' : letter ? ' tile-filled' : '')}>
          {letter}
        </span>
      ))}
    </span>
  )
}

function ClueContent({ clue, number, progress }: { clue: Clue; number: number; progress: ClueProgress }) {
  return (
    <>
      <span className="clue-number" aria-hidden="true">
        {number}
        {progress.solved && <span className="clue-check">✓</span>}
      </span>
      <span className="clue-prompt">
        {clue.relation
          ? <>{clue.relation === 'synonym' ? 'Sinônimo de' : 'Antônimo de'} <strong>{clue.term}</strong></>
          : clue.prompt}
        {progress.solved?.revealed && <small className="clue-revealed-label"> Revelada</small>}
        <span className="visually-hidden">
          {progress.solved
            ? `${progress.solved.revealed ? '' : '. Resolvida'}. Resposta: ${progress.solved.answer}.`
            : `. ${clue.length} letras.`}
        </span>
      </span>
      <FilledBoxes clue={clue} progress={progress} />
    </>
  )
}

const dateFormat = new Intl.DateTimeFormat('pt-BR', { day: '2-digit', month: '2-digit', timeZone: 'UTC' })

function nextPendingId(clues: Clue[], progress: Record<string, ClueProgress>, afterId: string) {
  const start = clues.findIndex((clue) => clue.id === afterId) + 1
  const ordered = [...clues.slice(start), ...clues.slice(0, start)]
  return ordered.find((clue) => !progress[clue.id]?.solved)?.id
}

function mostHints(...lists: (HintLetter[] | undefined)[]): HintLetter[] {
  return lists.reduce<HintLetter[]>((most, list) => list && list.length > most.length ? list : most, [])
}

function potentialPoints(round: Round, clue: Clue, step: number) {
  return step === clue.length ? 0 : Math.max(round.minHintPoints, round.pointsPerClue - step * round.hintPenalty)
}

function draftsClearedByHint(clues: Clue[], before: Record<string, ClueProgress>, after: Record<string, ClueProgress>, hintedId: string) {
  return clues.filter(({ id }) => id !== hintedId && before[id]?.draft.some(Boolean) && !after[id]?.draft.some(Boolean))
}

const clearedDraftMessage = 'Rascunhos que precisavam das letras reveladas foram limpos.'

export function Game({ round, onNext, loadingNext, nextError }: Props) {
  const [snapshot, setSnapshot] = useState(() => reconcileBank(round,
    Object.fromEntries(round.clues.map((clue) => [clue.id, readClue(round, clue.id)]))))
  const { progress, remaining, needed } = snapshot
  const latest = useRef(snapshot)
  const [activeId, setActiveId] = useState<string>()
  const [pending, setPending] = useState<'guess' | 'hint'>()
  const inFlight = useRef(false)
  const needsFocus = useRef(true)
  const keyboard = useRef<HTMLElement>(null)
  const resultHeading = useRef<HTMLHeadingElement>(null)
  const hintDialog = useRef<HTMLDialogElement>(null)
  const [hintTarget, setHintTarget] = useState<{ clue: Clue; step: number }>()
  const [feedback, setFeedback] = useState<Feedback>()
  const [draftNotice, setDraftNotice] = useState<string>()
  const [shareStatus, setShareStatus] = useState<string>()
  const [manualShare, setManualShare] = useState<string>()

  const solvedCount = round.clues.filter((clue) => progress[clue.id]?.solved).length
  const score = round.clues.reduce((sum, clue) => sum + (progress[clue.id]?.solved?.points ?? 0), 0)
  const hintsUsed = round.clues.reduce((sum, clue) => sum + (progress[clue.id]?.hints?.length ?? 0), 0)
  const revealedCount = round.clues.filter((clue) => progress[clue.id]?.solved?.revealed).length
  const revealedSummary = revealedCount > 0 ? ` · ${revealedCount} ${revealedCount === 1 ? 'palavra revelada' : 'palavras reveladas'}` : ''
  const maxScore = round.clues.length * round.pointsPerClue
  const completed = solvedCount === round.clues.length
  const pendingClues = round.clues.filter((clue) => !progress[clue.id]?.solved)
  const activeClue = pendingClues.find((clue) => clue.id === activeId) ?? pendingClues[0]
  const selectedId = activeClue?.id
  const activeProgress = activeClue ? progress[activeClue.id] ?? emptyClue : emptyClue
  const activeHints = activeProgress.hints ?? []
  const activeLetters = activeClue ? clueLetters(activeClue, activeProgress) : []
  const hasDraft = activeProgress.draft.some(Boolean)
  const lastHint = activeClue?.length === activeHints.length + 1
  const confirmingReveal = hintTarget !== undefined && hintTarget.step === hintTarget.clue.length
  const previousHintPoints = hintTarget ? potentialPoints(round, hintTarget.clue, hintTarget.step - 1) : 0
  const nextHintPoints = hintTarget ? potentialPoints(round, hintTarget.clue, hintTarget.step) : 0
  const hasRoom = activeLetters.includes('')
  const canConfirm = Boolean(activeClue && !hasRoom)
  const visibleLetters = Object.entries(remaining)
    .filter(([letter]) => (needed[letter] ?? 0) > 0)
    .sort(([a], [b]) => a.localeCompare(b))

  useEffect(() => {
    if (!needsFocus.current) return
    needsFocus.current = false
    if (completed) resultHeading.current?.focus()
    else keyboard.current?.focus({ preventScroll: true })
  }, [selectedId, completed])

  useEffect(() => {
    if (hintTarget) hintDialog.current?.showModal()
  }, [hintTarget])

  useEffect(() => {
    function sync(event: StorageEvent) {
      const clue = round.clues.find((item) => progressKey(round, item.id) === event.key)
      if (!clue) return
      const saved = readClue(round, clue.id)
      const previous = latest.current.progress
      const current = previous[clue.id] ?? emptyClue
      const hints = mostHints(current.hints, saved.hints)
      const newlySolved = saved.solved && !current.solved
      const newlyHinted = hints.length > (current.hints?.length ?? 0) || (newlySolved && saved.solved?.revealed)
      const advance = newlySolved && selectedId === clue.id
      if (advance) {
        hintDialog.current?.close()
        if (keyboard.current?.contains(document.activeElement)) needsFocus.current = true
      }
      latest.current = reconcileBank(round, {
        ...previous,
        [clue.id]: { ...saved, solved: current.solved ?? saved.solved, hints },
      })
      setSnapshot(latest.current)
      if (newlyHinted && draftsClearedByHint(round.clues, previous, latest.current.progress, clue.id).length) {
        setDraftNotice(clearedDraftMessage)
      }
      if (advance) {
        setActiveId(nextPendingId(round.clues, latest.current.progress, clue.id))
      }
    }
    window.addEventListener('storage', sync)
    return () => window.removeEventListener('storage', sync)
  }, [round, selectedId])

  function record(clue: Clue, change: Partial<ClueProgress>) {
    const previous = latest.current.progress
    const current = previous[clue.id] ?? emptyClue
    const saved = readClue(round, clue.id)
    const next = {
      ...current,
      ...change,
      hints: mostHints(current.hints, saved.hints, change.hints),
      solved: current.solved ?? saved.solved ?? change.solved,
    }
    latest.current = reconcileBank(round, { ...previous, [clue.id]: next })
    const updated = latest.current.progress
    writeClue(round, clue.id, updated[clue.id] ?? emptyClue)
    if (next.hints.length > (current.hints?.length ?? 0) || next.solved?.revealed && !current.solved) {
      const cleared = draftsClearedByHint(round.clues, previous, updated, clue.id)
      for (const other of cleared) {
        const stored = readClue(round, other.id)
        const prior = previous[other.id] ?? emptyClue
        if (stored.solved || (stored.hints?.length ?? 0) > (prior.hints?.length ?? 0)) continue
        const priorLetters = clueLetters(other, prior)
        const storedLetters = clueLetters(other, { ...stored, hints: prior.hints })
        const sameDraft = priorLetters.every((letter, position) => normalizeLetters(letter) === normalizeLetters(storedLetters[position] ?? ''))
        if (sameDraft) writeClue(round, other.id, { ...stored, draft: [] })
      }
      if (cleared.length) setDraftNotice(clearedDraftMessage)
    }
    setSnapshot(latest.current)
  }

  function select(clue: Clue) {
    if (inFlight.current || latest.current.progress[clue.id]?.solved) return
    if (selectedId !== clue.id) setFeedback(undefined)
    setActiveId(clue.id)
    keyboard.current?.focus({ preventScroll: true })
  }

  function finishClue(clue: Clue, solved: SolvedClue, hints?: HintLetter[]) {
    if (latest.current.progress[clue.id]?.solved || readClue(round, clue.id).solved) return

    record(clue, { solved, hints })
    setFeedback({ clueId: clue.id, kind: 'success', message: solved.revealed
      ? `Resposta revelada. ${solved.answer}, zero pontos.`
      : `Correto. ${solved.answer}, mais ${solved.points} pontos.` })
    needsFocus.current = true
    setActiveId(nextPendingId(round.clues, latest.current.progress, clue.id))
  }

  function addLetter(letter: string) {
    if (!activeClue || inFlight.current || (latest.current.remaining[letter] ?? 0) === 0) return
    const current = latest.current.progress[activeClue.id] ?? emptyClue
    if (current.solved) return
    const position = clueLetters(activeClue, current).indexOf('')
    if (position === -1) return
    const draft = Array.from({ length: activeClue.length }, (_, index) => index === position ? letter : current.draft[index] ?? null)
    record(activeClue, { draft })
    if (feedback?.kind === 'error') setFeedback(undefined)
    return clueLetters(activeClue, latest.current.progress[activeClue.id] ?? emptyClue).every(Boolean)
  }

  function erase(clear = false) {
    if (!activeClue || inFlight.current) return
    const current = latest.current.progress[activeClue.id] ?? emptyClue
    const lastPosition = current.draft.map(Boolean).lastIndexOf(true)
    if (current.solved || lastPosition === -1) return
    record(activeClue, { draft: clear ? [] : current.draft.slice(0, lastPosition) })
    if (feedback?.kind === 'error') setFeedback(undefined)
  }

  function useShortcut(event: KeyboardEvent<HTMLElement>) {
    if (!activeClue || event.ctrlKey || event.metaKey || event.altKey || event.nativeEvent.isComposing || hintDialog.current?.open) return
    if (event.key === 'Enter') {
      if (event.repeat || (event.target instanceof HTMLElement && event.target.closest('button, a'))) return
      event.preventDefault()
      void submit()
    } else if (event.key === 'Backspace') {
      event.preventDefault()
      erase()
    } else {
      const letter = normalizeLetters(event.key)
      if (letter.length !== 1) return
      event.preventDefault()
      addLetter(letter)
    }
  }

  async function submit() {
    const clue = activeClue
    if (!clue || inFlight.current) return
    const current = latest.current.progress[clue.id] ?? emptyClue
    const saved = readClue(round, clue.id)
    if (current.solved || saved.solved) return
    const hints = mostHints(current.hints, saved.hints)
    const letters = clueLetters(clue, { ...current, hints })
    if (letters.includes('')) return

    inFlight.current = true
    setPending('guess')
    setFeedback(undefined)
    setDraftNotice(undefined)
    try {
      const result = await api.guess(round, clue, normalizeLetters(letters.join('')), hints.length)
      if (!result.correct) {
        setFeedback({ clueId: clue.id, kind: 'error', message: 'Ainda não é essa. Você pode editar o palpite e tentar de novo.' })
        return
      }
      finishClue(clue, { answer: result.answer, explanation: result.explanation, points: result.points })
    } catch {
      setFeedback({ clueId: clue.id, kind: 'error', message: 'Não deu para conferir. Seu palpite continua aqui.' })
    } finally {
      inFlight.current = false
      setPending(undefined)
      keyboard.current?.focus({ preventScroll: true })
    }
  }

  async function reveal(clue: Clue, step: number) {
    const current = latest.current.progress[clue.id] ?? emptyClue
    const saved = readClue(round, clue.id)
    if (inFlight.current || current.solved || saved.solved || mostHints(current.hints, saved.hints).length >= step) return

    inFlight.current = true
    setPending('hint')
    setFeedback(undefined)
    setDraftNotice(undefined)
    try {
      const hint = await api.hint(round, clue, step)
      if (hint.revealed) {
        finishClue(clue, { ...hint.revealed, points: hint.points, revealed: true }, hint.letters)
      } else if (!latest.current.progress[clue.id]?.solved && hint.step > (latest.current.progress[clue.id]?.hints?.length ?? 0)) {
        record(clue, { hints: hint.letters })
        const letter = hint.letters.at(-1)
        if (letter) {
          setFeedback({ clueId: clue.id, kind: 'success', message: `Letra ${letter.position + 1}: ${letter.letter.toUpperCase()}.` })
        }
      }
    } catch {
      setFeedback({ clueId: clue.id, kind: 'error', message: 'Não deu para carregar a dica. Tente de novo.' })
    } finally {
      inFlight.current = false
      setPending(undefined)
      keyboard.current?.focus({ preventScroll: true })
    }
  }

  function confirmHint() {
    if (!hintDialog.current?.open || !hintTarget) return
    const { clue, step } = hintTarget
    hintDialog.current.close()
    if (selectedId === clue.id) void reveal(clue, step)
  }

  async function share() {
    if (!round.date) return
    const url = new URL(appPath('desafio/' + round.date), window.location.origin).href
    const text = [
      `Quinteto · ${round.date.split('-').reverse().join('/')}`,
      `${score}/${maxScore} pontos · ${solvedCount}/${round.clues.length} palavras · ${hintsUsed} ${hintsUsed === 1 ? 'dica' : 'dicas'}${revealedSummary}`,
      url,
    ].join('\n')
    try {
      if (navigator.share) {
        await navigator.share({ title: 'Quinteto', text })
        return
      }
      await navigator.clipboard.writeText(text)
      setShareStatus('Resultado copiado.')
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') return
      setManualShare(text)
      setShareStatus('Selecione e copie seu resultado.')
    }
  }

  return (
    <div className="game-layout">
      <section className="game-card" aria-labelledby="clues-title" onKeyDown={useShortcut}>
        <div className="card-header">
          <div className="card-heading">
            <h2 id="clues-title">{round.theme.title.trim() || 'Pistas'}</h2>
            {round.date && (
              <time dateTime={round.date}>{dateFormat.format(new Date(round.date + 'T00:00:00Z'))}</time>
            )}
          </div>
          <span className="mobile-score" role="status" aria-label={`${score} de ${maxScore} pontos`}>{score}/{maxScore} pts</span>
        </div>
        <ol className="clue-list">
          {round.clues.map((clue, index) => {
            const status = progress[clue.id] ?? emptyClue
            const selected = selectedId === clue.id
            const row = <ClueContent clue={clue} number={index + 1} progress={status} />
            return (
              <li key={clue.id} className={'clue' + (selected ? ' clue-active' : '') + (status.solved ? ' clue-solved' : '') +
                (status.solved?.revealed ? ' clue-revealed' : '')}>
                {status.solved ? (
                  <div className="clue-row">{row}</div>
                ) : (
                  <button
                    type="button"
                    className="clue-row clue-select"
                    aria-pressed={selected}
                    aria-controls="letter-keyboard"
                    disabled={Boolean(pending)}
                    onClick={() => select(clue)}
                  >
                    {row}
                  </button>
                )}

              </li>
            )
          })}
        </ol>
        {!completed && (
          <section className="letter-keyboard" id="letter-keyboard" ref={keyboard} tabIndex={-1} aria-label="Teclado de letras">
            <p className="visually-hidden" role="status">
              {activeLetters.some(Boolean) ? 'Palpite: ' + activeLetters.map((letter) => letter || 'vazio').join(' ') : 'Nenhuma letra no palpite.'}
            </p>
            <div className="letter-keys">
              {visibleLetters.map(([letter, count]) => (
                <button
                  key={letter}
                  className="letter-key"
                  type="button"
                  aria-label={`Letra ${letter}, ${count} ${count === 1 ? 'disponível' : 'disponíveis'}`}
                  disabled={Boolean(pending) || !hasRoom || count === 0}
                  onClick={(event) => {
                    const filled = addLetter(letter)
                    if (event.detail > 0 || latest.current.remaining[letter] === 0 || filled) {
                      keyboard.current?.focus({ preventScroll: true })
                    }
                  }}
                >
                  <span>{letter}</span>
                  <small>{count}</small>
                </button>
              ))}
            </div>
            <div className="keyboard-actions">
              <button type="button" className="button button-secondary" disabled={Boolean(pending) || !hasDraft} onClick={() => {
                erase()
                keyboard.current?.focus({ preventScroll: true })
              }}>Apagar</button>
              <button type="button" className="button button-secondary" disabled={Boolean(pending) || !hasDraft} onClick={() => {
                erase(true)
                keyboard.current?.focus({ preventScroll: true })
              }}>Limpar</button>
              <button
                type="button"
                className="button button-secondary"
                aria-label={lastHint ? 'Revelar resposta' : 'Usar dica'}
                aria-haspopup="dialog"
                aria-busy={pending === 'hint'}
                disabled={Boolean(pending) || !activeClue}
                onClick={(event) => {
                  if (!activeClue) return
                  event.currentTarget.focus()
                  setHintTarget({ clue: activeClue, step: activeHints.length + 1 })
                }}
              >{lastHint ? 'Revelar' : 'Dica'}</button>
              <button type="button" className="button button-primary" disabled={Boolean(pending) || !canConfirm} onClick={() => void submit()}>
                {pending === 'guess' ? 'Conferindo…' : 'Conferir'}
              </button>
            </div>
            {feedback?.kind === 'error' && feedback.clueId === selectedId && (
              <p className="feedback-error" role="alert">{feedback.message}</p>
            )}
          </section>
        )}
        <span className="visually-hidden" role="status">{feedback?.kind === 'success' ? feedback.message : ''}</span>
        {draftNotice && <p className="draft-notice" role="status">{draftNotice}</p>}

        <dialog className="hint-dialog" ref={hintDialog} onClose={() => setHintTarget(undefined)} aria-labelledby="hint-title" aria-describedby="hint-description">
          <h2 id="hint-title">{confirmingReveal ? 'Revelar resposta?' : 'Usar dica?'}</h2>
          {hintTarget && (
            <p id="hint-description">
              {confirmingReveal
                ? 'A resposta inteira será revelada e a pista será concluída com zero pontos.'
                : <>
                  {hintTarget.step === 1 ? 'A primeira letra' : 'Mais uma letra'} será preenchida.{' '}
                  {nextHintPoints === previousHintPoints
                    ? `Esta palavra continua valendo ${nextHintPoints} pontos.`
                    : `Esta palavra valerá ${nextHintPoints} pontos em vez de ${previousHintPoints}.`}
                </>}
            </p>
          )}
          <div className="hint-dialog-actions">
            <button type="button" className="button button-secondary" onClick={() => hintDialog.current?.close()}>Cancelar</button>
            <button type="button" className="button button-primary" onClick={confirmHint}>{confirmingReveal ? 'Revelar resposta' : 'Revelar letra'}</button>
          </div>
        </dialog>

        {completed && (
          <div className="round-result">
            <h2 tabIndex={-1} ref={resultHeading}>Rodada completa!</h2>
            <p>{score} de {maxScore} pontos · {hintsUsed} {hintsUsed === 1 ? 'dica usada' : 'dicas usadas'}{revealedSummary}</p>
            {round.mode === 'daily'
              ? <button className="button button-primary" onClick={() => void share()}>Compartilhar resultado</button>
              : <button className="button button-primary" onClick={onNext} disabled={loadingNext}>{loadingNext ? 'Carregando…' : 'Jogar outra →'}</button>}
            {nextError && <p className="feedback-error" role="alert">{nextError}</p>}
            {shareStatus && <p role="status">{shareStatus}</p>}
            {manualShare && <textarea readOnly aria-label="Resultado para copiar" value={manualShare} onFocus={(event) => event.currentTarget.select()} />}
          </div>
        )}
      </section>

      <aside className="score-card" aria-label="Resumo da rodada">
        <h2>Pontuação</h2>
        <p className="score-number" role="status" aria-label={`${score} de ${maxScore} pontos`}>{score}<span> / {maxScore}</span></p>
        <progress value={solvedCount} max={round.clues.length} aria-label={`${solvedCount} de ${round.clues.length} palavras resolvidas`} />
        <p className="score-note">{round.pointsPerClue} sem dicas · {round.hintPenalty} a menos por dica, até o mínimo de {round.minHintPoints} no acerto</p>
      </aside>
    </div>
  )
}
