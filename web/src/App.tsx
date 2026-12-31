import { useEffect, useRef, useState } from 'react'
import { api, ApiError, isRound, type Mode, type Round } from './api'
import { Game } from './Game'
import { appPath } from './paths'
import { readPracticeMemory, rememberPractice, type PracticeMemory } from './storage'

const practicePath = appPath('treino')
const dailyPath = appPath()
const datedPath = appPath('desafio/')

function getPage(path: string): { mode: Mode; date?: string } {
  if (path === practicePath) return { mode: 'practice' }
  if (path.startsWith(datedPath)) return { mode: 'daily', date: path.slice(datedPath.length) }
  return { mode: 'daily' }
}

const page = getPage(window.location.pathname)

export function App() {
  const [initialMemory] = useState<PracticeMemory>(() => page.mode === 'practice' ? readPracticeMemory() : { recent: [] })
  const memory = useRef(initialMemory)
  const [round, setRound] = useState<Round | undefined>(memory.current.current)
  const [error, setError] = useState<string>()
  const [loading, setLoading] = useState(!round)
  const [request, setRequest] = useState(0)

  useEffect(() => {
    if (request === 0 && memory.current.current) return
    const controller = new AbortController()
    const fetchRound = page.mode === 'daily'
      ? api.daily(page.date, controller.signal)
      : api.practice(memory.current.recent, controller.signal)

    fetchRound.then((next) => {
      if (controller.signal.aborted) return
      if (!isRound(next) || next.mode !== page.mode) throw new Error('Rodada incompatível')
      if (next.mode === 'practice') memory.current = rememberPractice(memory.current, next)
      setRound(next)
    }).catch((failure: unknown) => {
      if (controller.signal.aborted) return
      const unavailable = page.mode === 'daily' && failure instanceof ApiError && failure.status === 404
      setError(unavailable ? 'Ainda não há um desafio disponível para essa data.' : 'Não deu para carregar a rodada. Tente de novo.')
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false)
    })

    return () => controller.abort()
  }, [request])

  function loadRound() {
    setError(undefined)
    setLoading(true)
    setRequest((current) => current + 1)
  }

  return (
    <>
      <a className="skip-link" href="#jogo">Ir para o jogo</a>
      <header className="site-header">
        <div className="header-inner">
          <a className="brand" href={dailyPath} aria-label="Quinteto, página inicial">
            <span className="brand-mark" aria-hidden="true">q<span>.</span></span>
            <span>Quinteto<span className="brand-dot" aria-hidden="true">.</span></span>
          </a>
          <nav className="mode-nav" aria-label="Modos de jogo">
            <a href={dailyPath} aria-current={page.mode === 'daily' ? 'page' : undefined}>Desafio diário</a>
            <a href={practicePath} aria-current={page.mode === 'practice' ? 'page' : undefined}>Treino livre</a>
          </nav>
        </div>
      </header>

      <main className="page" id="jogo">
        <h1 className="visually-hidden">{page.mode === 'daily' ? 'Desafio diário' : 'Treino livre'}</h1>

        {round ? (
          <Game key={round.id} round={round} onNext={loadRound} loadingNext={loading} nextError={error} />
        ) : (
          <section className="game-card game-placeholder" aria-busy={loading}>
            {loading ? <p role="status">Carregando pistas…</p> : (
              <>
                <p role="alert">{error}</p>
                <button className="button button-primary" onClick={loadRound}>Tentar de novo</button>
                {page.mode === 'daily' && <a className="text-link" href={practicePath}>Ir para o treino →</a>}
              </>
            )}
          </section>
        )}
      </main>

      <footer className="site-footer">
        <span>Quinteto</span>
        <span>Sinônimos e antônimos em português</span>
      </footer>
    </>
  )
}
