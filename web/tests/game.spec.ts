import { readFileSync } from 'node:fs'
import { expect, test, type Page } from '@playwright/test'
import type { Clue, Round } from '../src/api'
import { normalizeLetters } from '../src/letterBank'

type CatalogClue = Pick<Clue, 'id' | 'relation' | 'term' | 'context'> & { answer: string }

const dailyPath = '/desafio/2026-12-30'
const catalog = JSON.parse(readFileSync(new URL('../../testdata/catalog-fixture.json', import.meta.url), 'utf-8')) as {
  daily: { date: string; theme: Round['theme']; clues: CatalogClue[] }[]
  practice: { theme: Round['theme']; clues: CatalogClue[] }[]
}
const daily = catalog.daily.find((day) => dailyPath.endsWith(day.date))!
const [first, second, third] = daily.clues as [CatalogClue, CatalogClue, CatalogClue, ...CatalogClue[]]
const practiceClues = new Map(catalog.practice.flatMap((theme) => theme.clues.map((clue) => [clue.id, clue] as const)))

function keyboard(page: Page) {
  return page.getByRole('region', { name: 'Teclado de letras' })
}

function key(page: Page, letter: string) {
  return keyboard(page).getByRole('button', { name: new RegExp(`^Letra ${letter},`) })
}

function clueButton(page: Page, clue: CatalogClue) {
  return page.getByRole('button', { name: new RegExp(`de ${clue.term}[. ]`) })
}

async function pressLetters(page: Page, word: string) {
  for (const letter of normalizeLetters(word).toLowerCase()) await page.keyboard.press(letter)
}

async function guess(page: Page, clue: CatalogClue) {
  await clueButton(page, clue).click()
  await pressLetters(page, clue.answer)
  await page.keyboard.press('Enter')
}

test('the daily challenge uses five clues and shares the score without spoilers', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.addInitScript(() => Object.defineProperty(navigator, 'share', { value: undefined }))
  await page.goto(dailyPath)
  await expect(page).toHaveTitle('Quinteto — Sinônimos e antônimos')
  await expect(page.getByRole('link', { name: 'Quinteto, página inicial' })).toBeVisible()
  await expect(page.getByRole('contentinfo')).toContainText('Quinteto')
  await expect(page.getByRole('heading', { name: 'Desafio diário' })).toBeVisible()
  await expect(page.getByRole('heading', { name: daily.theme.title, exact: true })).toBeVisible()
  await expect(page.getByText(/^\d+ de \d+ resolvidas$/)).toHaveCount(0)
  await expect(page.locator('.clue-select')).toHaveCount(5)
  await expect(page.getByRole('textbox')).toHaveCount(0)
  await expect(page.getByText('Abrir treino', { exact: false })).toHaveCount(0)
  await expect(page.getByText('Selecione uma pista para jogar.')).toHaveCount(0)
  await expect(clueButton(page, first)).toHaveAttribute('aria-pressed', 'true')
  await expect(key(page, 'G')).toBeEnabled()
  await expect(key(page, 'B')).toHaveCount(0)

  await expect(keyboard(page)).toBeFocused()
  await page.keyboard.press('g')
  await expect(clueButton(page, first).locator('.tile').first()).toHaveText('G')
  await page.keyboard.press('Backspace')
  await expect(key(page, 'G')).toHaveAccessibleName('Letra G, 1 disponível')
  await page.getByRole('button', { name: 'Usar dica' }).click()
  const confirmation = page.getByRole('dialog', { name: 'Usar dica?' })
  await expect(confirmation).toContainText('80 pontos em vez de 100')
  await confirmation.getByRole('button', { name: 'Revelar letra' }).click()
  await expect(clueButton(page, first).locator('.tile-hint')).toHaveText('G')
  await expect(page.getByText('Letra 1: G.', { exact: true })).toHaveCount(1)
  await expect(page.getByText('Letras reveladas', { exact: false })).toHaveCount(0)
  await expect(key(page, 'G')).toHaveCount(0)

  await pressLetters(page, 'arra')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('alert')).toHaveText(/Ainda não é essa/)
  await expect(clueButton(page, first).locator('.tile')).toHaveText([...'GARRA'])
  await page.getByRole('button', { name: 'Limpar' }).click()
  await expect(clueButton(page, first).locator('.tile')).toHaveText(['G', '', '', '', ''])
  await pressLetters(page, first.answer.slice(1))
  await expect(page.getByRole('button', { name: 'Conferir' })).toBeEnabled()
  await page.keyboard.press('Enter')
  await expect(page.locator('.clue-solved .tile')).toHaveText([...first.answer.toUpperCase()])
  await expect(key(page, 'G')).toHaveCount(0)
  await expect(key(page, 'R')).toHaveAccessibleName('Letra R, 3 disponíveis')
  await expect(page.getByRole('status', { name: '80 de 500 pontos' })).toBeVisible()
  await expect(keyboard(page)).toBeFocused()
  await expect(clueButton(page, second)).toHaveAttribute('aria-pressed', 'true')
  await pressLetters(page, second.answer)
  await page.keyboard.press('Enter')
  await expect(clueButton(page, third)).toHaveAttribute('aria-pressed', 'true')

  for (const clue of daily.clues.slice(2)) await guess(page, clue)
  await expect(page.getByRole('heading', { name: 'Rodada completa!' })).toBeFocused()
  await expect(page.getByText('480 de 500 pontos · 1 dica usada')).toBeVisible()
  await expect(keyboard(page)).toHaveCount(0)
  await page.getByRole('button', { name: 'Compartilhar resultado' }).click()
  await expect(page.getByText('Resultado copiado.')).toBeVisible()
  const text = await page.evaluate(() => navigator.clipboard.readText())
  expect(text).toMatch(/^Quinteto · /)
  expect(text).toContain('480/500 pontos')
  expect(text).toContain('5/5 palavras')
  expect(text).toContain(dailyPath)
  for (const clue of daily.clues) expect(text.toLowerCase()).not.toContain(clue.answer)
})

test('drafts share the bank, release letters on erase, and survive reload', async ({ page }) => {
  await page.goto(dailyPath)
  await clueButton(page, first).click()
  await key(page, 'Z').click()
  await expect(key(page, 'Z')).toHaveAccessibleName('Letra Z, 0 disponíveis')
  await clueButton(page, second).click()
  await expect(key(page, 'Z')).toBeDisabled()
  await page.keyboard.press('z')
  await expect(clueButton(page, second).locator('.tile')).toHaveText(['', '', '', '', ''])
  await keyboard(page).dispatchEvent('keydown', { key: 'ú', bubbles: true, cancelable: true })
  await expect(key(page, 'U')).toHaveAccessibleName('Letra U, 1 disponível')
  await page.keyboard.press('Backspace')
  await expect(key(page, 'U')).toHaveAccessibleName('Letra U, 2 disponíveis')

  await pressLetters(page, 'umi')
  await page.reload()
  await expect(clueButton(page, first)).toHaveAttribute('aria-pressed', 'true')
  await expect(keyboard(page)).toBeFocused()
  await expect(clueButton(page, first).locator('.tile').first()).toHaveText('Z')
  await expect(clueButton(page, second).locator('.tile')).toHaveText(['U', 'M', 'I', '', ''])
  await expect(key(page, 'Z')).toHaveAccessibleName('Letra Z, 0 disponíveis')
  await clueButton(page, first).click()
  await page.getByRole('button', { name: 'Apagar' }).click()
  await expect(key(page, 'Z')).toHaveAccessibleName('Letra Z, 1 disponível')
  await clueButton(page, second).click()
  await page.getByRole('button', { name: 'Limpar' }).click()
  await expect(key(page, 'U')).toHaveAccessibleName('Letra U, 2 disponíveis')
})

test('hides exhausted confirmed letters and keeps letters reserved by a draft', async ({ page }) => {
  await page.goto(dailyPath)
  await clueButton(page, second).click()
  await pressLetters(page, 'rrr')
  await guess(page, first)

  await expect(key(page, 'G')).toHaveCount(0)
  await expect(key(page, 'R')).toHaveAccessibleName('Letra R, 0 disponíveis')
  await expect(key(page, 'R')).toBeDisabled()

  await page.reload()
  await expect(key(page, 'G')).toHaveCount(0)
  await expect(key(page, 'R')).toBeDisabled()
  await page.getByRole('button', { name: 'Apagar' }).click()
  await expect(key(page, 'R')).toHaveAccessibleName('Letra R, 1 disponível')
  await expect(key(page, 'R')).toBeEnabled()
})

test('advances from the solved clue, skips solved clues and wraps around', async ({ page }) => {
  const fourth = daily.clues[3]!
  const fifth = daily.clues[4]!
  await page.goto(dailyPath)
  await expect(keyboard(page)).toBeFocused()
  await pressLetters(page, first.answer[0]!)

  await guess(page, second)
  await expect(clueButton(page, third)).toHaveAttribute('aria-pressed', 'true')
  await expect(clueButton(page, first)).toHaveAttribute('aria-pressed', 'false')
  await expect(keyboard(page)).toBeFocused()

  await guess(page, fourth)
  await expect(clueButton(page, fifth)).toHaveAttribute('aria-pressed', 'true')
  await guess(page, third)
  await expect(clueButton(page, fifth)).toHaveAttribute('aria-pressed', 'true')
  await guess(page, fifth)
  await expect(clueButton(page, first)).toHaveAttribute('aria-pressed', 'true')
  await expect(clueButton(page, first).locator('.tile').first()).toHaveText(first.answer[0]!.toUpperCase())
  await expect(keyboard(page)).toBeFocused()

  await pressLetters(page, first.answer.slice(1))
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Rodada completa!' })).toBeFocused()
})

test('training uses five clues with blocked storage and excludes the previous round', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 760 })
  await page.addInitScript(() => {
    Object.defineProperty(window, 'localStorage', {
      get() { throw new DOMException('Storage unavailable', 'SecurityError') },
    })
  })
  const initial = page.waitForResponse('**/api/v1/practice/rounds')
  await page.goto('/treino')
  const initialRound = await (await initial).json() as Round
  await expect(page).toHaveTitle('Quinteto — Sinônimos e antônimos')
  await expect(page.getByRole('link', { name: 'Quinteto, página inicial' })).toBeVisible()
  await expect(page.getByRole('heading', { name: initialRound.theme.title, exact: true })).toBeVisible()
  await expect(page.locator('.clue-select')).toHaveCount(5)
  await expect(page.getByRole('button', { name: /Sinônimo de/ }).first()).toBeVisible()
  await expect(page.getByRole('button', { name: /Antônimo de/ }).first()).toBeVisible()
  await expect(page.getByText('Jogar o desafio', { exact: false })).toHaveCount(0)
  expect(await page.locator('body').evaluate((body) => body.scrollWidth)).toBe(320)
  for (const clue of initialRound.clues) await guess(page, practiceClues.get(clue.id)!)

  const next = page.waitForResponse('**/api/v1/practice/rounds')
  await page.getByRole('button', { name: 'Jogar outra' }).click()
  const nextRound = await (await next).json() as Round
  expect(nextRound.theme.id).not.toBe(initialRound.theme.id)
  await expect(page.getByRole('heading', { name: nextRound.theme.title, exact: true })).toBeVisible()
  await expect(page.getByRole('status', { name: '0 de 500 pontos' })).toBeVisible()
  await expect(clueButton(page, practiceClues.get(nextRound.clues[0]!.id)!)).toHaveAttribute('aria-pressed', 'true')
  await expect(keyboard(page)).toBeFocused()
  await expect(page.getByRole('button', { name: 'Usar dica' })).toBeEnabled()
  await expect(page.getByRole('button', { name: 'Conferir' })).toBeDisabled()
})

test('the active clue advances when another tab solves it', async ({ page, context }) => {
  await page.goto(dailyPath)
  await clueButton(page, second).click()
  await expect(clueButton(page, second)).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('button', { name: 'Usar dica' }).click()
  const dialog = page.getByRole('dialog', { name: 'Usar dica?' })
  await expect(dialog).toBeVisible()
  const other = await context.newPage()
  await other.goto(dailyPath)
  await guess(other, second)
  await expect(clueButton(page, third)).toHaveAttribute('aria-pressed', 'true')
  await expect(clueButton(page, first)).toHaveAttribute('aria-pressed', 'false')
  await expect(dialog).toHaveCount(0)
  await expect(page.getByRole('status', { name: '100 de 500 pontos' })).toBeVisible()
  await guess(other, first)
  await expect(key(page, 'G')).toHaveCount(0)
  await expect(clueButton(page, third)).toHaveAttribute('aria-pressed', 'true')
  await other.close()
})

test.describe('touch input', () => {
  test.use({ hasTouch: true, viewport: { width: 320, height: 740 } })

  test('taps use the same bank and a network failure keeps the draft', async ({ page }) => {
    await page.goto(dailyPath)
    const header = page.locator('.card-header')
    await expect(header.getByRole('heading', { name: daily.theme.title, exact: true })).toBeVisible()
    await expect(header.locator('time')).toBeVisible()
    await expect(header.getByRole('status', { name: '0 de 500 pontos' })).toBeVisible()
    await expect(clueButton(page, first)).toHaveAttribute('aria-pressed', 'true')
    await expect(keyboard(page)).toBeFocused()
    expect(await page.evaluate(() => window.scrollY)).toBe(0)
    await page.route('**/api/v1/guesses', (route) => route.abort())
    for (const letter of normalizeLetters(first.answer)) await key(page, letter).tap()
    await expect(key(page, 'G')).toHaveAccessibleName('Letra G, 0 disponíveis')
    await page.getByRole('button', { name: 'Conferir' }).tap()
    await expect(page.getByRole('alert')).toHaveText(/Seu palpite continua aqui/)
    await expect(clueButton(page, first).locator('.tile')).toHaveText([...first.answer.toUpperCase()])
    await expect(key(page, 'G')).toHaveAccessibleName('Letra G, 0 disponíveis')
    expect(await page.locator('body').evaluate((body) => body.scrollWidth)).toBe(320)
  })
})

test('canceling or failing to reveal a hint preserves the draft and full points', async ({ page }) => {
  let attempts = 0
  await page.route('**/api/v1/hints', (route) => {
    attempts++
    return route.abort()
  })
  await page.goto(dailyPath)
  await clueButton(page, first).click()
  await pressLetters(page, first.answer)
  const hint = page.getByRole('button', { name: 'Usar dica' })
  const dialog = page.getByRole('dialog', { name: 'Usar dica?' })
  const cancel = dialog.getByRole('button', { name: 'Cancelar' })

  await hint.press('Enter')
  await expect(cancel).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(hint).toBeFocused()
  expect(attempts).toBe(0)

  await hint.click()
  await dialog.getByRole('button', { name: 'Revelar letra' }).click()
  await expect(page.getByRole('alert')).toHaveText(/Não deu para carregar a dica/)
  await expect(hint).toBeEnabled()
  await expect(clueButton(page, first).locator('.tile')).toHaveText([...first.answer.toUpperCase()])
  expect(attempts).toBe(1)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('status', { name: '100 de 500 pontos' })).toBeVisible()
})

test('a hint replaces only its own slot and returns the displaced letter', async ({ page }) => {
  await page.goto(dailyPath)
  await expect(keyboard(page)).toBeFocused()
  await pressLetters(page, 'za')
  await expect(key(page, 'Z')).toBeDisabled()
  await page.getByRole('button', { name: 'Usar dica' }).click()
  await page.getByRole('button', { name: 'Revelar letra' }).click()

  const tiles = clueButton(page, first).locator('.tile')
  await expect(tiles).toHaveText(['G', 'A', '', '', ''])
  await expect(key(page, 'G')).toHaveCount(0)
  await expect(key(page, 'Z')).toHaveAccessibleName('Letra Z, 1 disponível')
  await page.reload()
  await expect(tiles).toHaveText(['G', 'A', '', '', ''])
  await page.getByRole('button', { name: 'Apagar' }).click()
  await expect(tiles).toHaveText(['G', '', '', '', ''])
  await expect(page.getByRole('button', { name: 'Apagar' })).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Limpar' })).toBeDisabled()
  await expect(key(page, 'G')).toHaveCount(0)

  await clueButton(page, second).click()
  await pressLetters(page, 'u')
  await expect(key(page, 'U')).toHaveAccessibleName('Letra U, 1 disponível')
  await page.getByRole('button', { name: 'Usar dica' }).click()
  await page.getByRole('button', { name: 'Revelar letra' }).click()
  await expect(clueButton(page, second).locator('.tile-hint')).toHaveText('Ú')
  await expect(key(page, 'U')).toHaveAccessibleName('Letra U, 1 disponível')
  await expect(page.getByRole('button', { name: 'Apagar' })).toBeDisabled()
})

test('progressive hints survive reload and the final reveal spends letters without awarding points', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.addInitScript(() => Object.defineProperty(navigator, 'share', { value: undefined }))
  await page.goto(dailyPath)
  await clueButton(page, second).click()
  await pressLetters(page, 'g')
  await expect(clueButton(page, second).locator('.tile').first()).toHaveText('G')
  await clueButton(page, first).click()

  const tiles = clueButton(page, first).locator('.tile')
  const hintedLetters = () => tiles.evaluateAll((boxes) => boxes.map((box) =>
    box.classList.contains('tile-hint') ? box.textContent : null))
  const partialDialog = page.getByRole('dialog', { name: 'Usar dica?' })
  for (const [index, points] of [80, 60, 40, 20].entries()) {
    await page.getByRole('button', { name: 'Usar dica' }).click()
    await expect(partialDialog).toContainText(`${points} pontos em vez de ${points + 20}`)
    const request = page.waitForRequest('**/api/v1/hints')
    await partialDialog.getByRole('button', { name: 'Revelar letra' }).click()
    expect((await request).postDataJSON().step).toBe(index + 1)
    await expect(clueButton(page, first).locator('.tile-hint')).toHaveCount(index + 1)
    await expect(clueButton(page, second).locator('.tile').first()).toBeEmpty()
    if (index === 0) {
      await expect(page.getByText(/Rascunhos.*foram limpos/)).toBeVisible()
      await expect(key(page, 'G')).toHaveCount(0)
    }
    if (index === 1) {
      const savedHints = await hintedLetters()
      await page.reload()
      await expect.poll(hintedLetters).toEqual(savedHints)
    }
  }

  const reveal = page.getByRole('button', { name: 'Revelar resposta' })
  const finalDialog = page.getByRole('dialog', { name: 'Revelar resposta?' })
  await reveal.click()
  await expect(finalDialog).toContainText('zero pontos')
  await finalDialog.getByRole('button', { name: 'Cancelar' }).click()
  await expect(clueButton(page, first)).toHaveAttribute('aria-pressed', 'true')
  await expect(clueButton(page, first).locator('.tile-hint')).toHaveCount(4)
  await reveal.click()
  await finalDialog.getByRole('button', { name: 'Revelar resposta' }).click()
  await expect(page.locator('.clue-revealed .tile')).toHaveText([...first.answer.toUpperCase()])
  await expect(page.getByText('Revelada', { exact: true })).toBeVisible()
  await expect(clueButton(page, second)).toHaveAttribute('aria-pressed', 'true')
  await expect(clueButton(page, second).locator('.tile').first()).toBeEmpty()
  await expect(key(page, 'G')).toHaveCount(0)
  await expect(page.getByRole('status', { name: '0 de 500 pontos' })).toBeVisible()

  await page.reload()
  await expect(page.locator('.clue-revealed .tile')).toHaveText([...first.answer.toUpperCase()])
  await expect(clueButton(page, second).locator('.tile').first()).toBeEmpty()
  for (const clue of daily.clues.slice(1)) await guess(page, clue)
  await expect(page.getByText('400 de 500 pontos · 5 dicas usadas · 1 palavra revelada')).toBeVisible()
  await page.getByRole('button', { name: 'Compartilhar resultado' }).click()
  await expect(page.getByText('Resultado copiado.')).toBeVisible()
  const shared = await page.evaluate(() => navigator.clipboard.readText())
  expect(shared).toContain('400/500 pontos · 5/5 palavras · 5 dicas · 1 palavra revelada')
  for (const clue of daily.clues) expect(shared.toLowerCase()).not.toContain(clue.answer)
})

test('an open confirmation in another tab keeps the same hint step', async ({ page, context }) => {
  await page.goto(dailyPath)
  await expect(keyboard(page)).toBeFocused()
  await pressLetters(page, 'g')
  await expect(key(page, 'G')).toHaveAccessibleName('Letra G, 0 disponíveis')
  await page.getByRole('button', { name: 'Usar dica' }).click()
  const firstDialog = page.getByRole('dialog', { name: 'Usar dica?' })
  await expect(firstDialog).toContainText('80 pontos em vez de 100')

  const other = await context.newPage()
  await other.goto(dailyPath)
  await other.getByRole('button', { name: 'Usar dica' }).click()
  await other.getByRole('button', { name: 'Revelar letra' }).click()
  await expect(page.locator('.tile-hint')).toHaveCount(1)
  await expect(key(page, 'G')).toHaveCount(0)
  await expect(clueButton(page, first).locator('.tile')).toHaveText(['G', '', '', '', ''])
  await expect(firstDialog).toContainText('80 pontos em vez de 100')
  await firstDialog.getByRole('button', { name: 'Revelar letra' }).click()
  await expect(firstDialog).toBeHidden()
  await expect(page.locator('.tile-hint')).toHaveCount(1)

  await page.getByRole('button', { name: 'Usar dica' }).click()
  await expect(firstDialog).toContainText('60 pontos em vez de 80')
  await firstDialog.getByRole('button', { name: 'Revelar letra' }).click()
  await expect(other.locator('.tile-hint')).toHaveCount(2)
  const tiles = clueButton(other, first).locator('.tile')
  const editable = await tiles.evaluateAll((boxes, answer) => boxes
    .map((box, position) => box.classList.contains('tile-hint') ? '' : answer[position]).join(''), first.answer)
  await pressLetters(other, editable)
  await expect(tiles).toHaveText([...first.answer.toUpperCase()])
  await other.keyboard.press('Enter')
  await expect(page.getByRole('status', { name: '60 de 500 pontos' })).toBeVisible()
  await other.close()
})

test('five-clue mode preserves old daily progress and starts a new practice round', async ({ page }) => {
  const oldTheme = catalog.practice[0]!
  const oldClues = oldTheme.clues.slice(0, 3).map(({ answer, ...clue }) => ({
    ...clue, prompt: clue.context, length: answer.length,
  }))
  await page.addInitScript(({ date, first, second, third, theme, oldClues }) => {
    if (sessionStorage.getItem('legacy-fixture')) return
    sessionStorage.setItem('legacy-fixture', 'ready')
    const prefix = 'palavra-em-pauta:v1:'
    const dailyKey = prefix + 'daily:' + date + ':'
    localStorage.setItem(dailyKey + first.id, JSON.stringify({
      draft: first.answer,
      hint: 'g',
      solved: { answer: first.answer, explanation: 'Exemplo salvo.', points: 50 },
    }))
    localStorage.setItem(dailyKey + second.id, JSON.stringify({ draft: 'ÚMI', hint: 'ú' }))
    localStorage.setItem(dailyKey + third.id, JSON.stringify({ draft: 'ZZ' }))
    localStorage.setItem(prefix + 'practice', JSON.stringify({
      current: { id: 'treino-antigo', mode: 'practice', theme, clues: oldClues, pointsPerClue: 100, hintPenalty: 50 },
      recent: [{ themeId: theme.id, clueIds: oldClues.map((clue) => clue.id) }],
    }))
  }, { date: daily.date, first, second, third, theme: oldTheme.theme, oldClues })

  await page.goto(dailyPath)
  await expect(page.getByRole('status', { name: '50 de 500 pontos' })).toBeVisible()
  await expect(clueButton(page, second)).toHaveAttribute('aria-pressed', 'true')
  await expect(clueButton(page, second).locator('.tile')).toHaveText(['Ú', 'M', 'I', '', ''])
  await expect(key(page, 'U')).toHaveAccessibleName('Letra U, 1 disponível')
  await expect(clueButton(page, second).locator('.tile-hint')).toHaveText('Ú')
  await expect(clueButton(page, third).locator('.tile')).toHaveText(['', '', '', ''])

  const practiceResponse = page.waitForResponse('**/api/v1/practice/rounds')
  await page.getByRole('link', { name: 'Treino livre' }).click()
  const response = await practiceResponse
  expect(response.request().postDataJSON().recentThemeIds).toEqual([oldTheme.theme.id])
  const round = await response.json() as Round
  expect(round.id).not.toBe('treino-antigo')
  await expect(page.locator('.clue-select')).toHaveCount(5)
})

test('does not offer a free-text fallback when an old server lacks a letter bank', async ({ page }) => {
  await page.route('**/api/v1/challenges/2026-12-30', async (route) => {
    const response = await route.fetch()
    const { letterBank, ...round } = await response.json() as Round
    await route.fulfill({ response, json: { ...round, clues: round.clues.slice(0, 3) } })
  })
  await page.goto(dailyPath)
  await expect(page.getByRole('alert')).toHaveText('Não deu para carregar a rodada. Tente de novo.')
  await expect(page.getByRole('button', { name: 'Tentar de novo' })).toBeVisible()
  await expect(page.getByRole('textbox')).toHaveCount(0)
})

test('a ten-letter clue stays in one row on desktop and stacks the boxes on mobile', async ({ page }) => {
  const group = catalog.practice.find(({ theme }) => theme.id === 'test-sons')!
  const longClue = group.clues.find(({ term }) => term === 'harmonioso')!
  const chosen = [...group.clues.slice(0, 4), longClue]
  const letterBank: Round['letterBank'] = {}
  for (const clue of chosen) {
    for (const letter of normalizeLetters(clue.answer)) letterBank[letter] = (letterBank[letter] ?? 0) + 1
  }
  const saved: Omit<Round, 'minHintPoints'> = {
    id: 'treino-salvo',
    mode: 'practice',
    theme: group.theme,
    clues: chosen.map(({ answer, ...clue }) => ({ ...clue, prompt: clue.context, length: answer.length })),
    letterBank,
    pointsPerClue: 100,
    hintPenalty: 50,
  }
  await page.addInitScript((current) => {
    localStorage.setItem('palavra-em-pauta:v1:practice', JSON.stringify({ current, recent: [] }))
  }, saved)

  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/treino')
  const row = clueButton(page, longClue)
  await expect(row).toHaveAccessibleName(/Antônimo de harmonioso.*10 letras/)
  const prompt = row.locator('.clue-prompt')
  const boxes = row.locator('.tile')
  await expect(boxes).toHaveCount(10)
  const desktopPrompt = (await prompt.boundingBox())!
  const desktopBox = (await boxes.first().boundingBox())!
  expect(desktopBox.x).toBeGreaterThanOrEqual(desktopPrompt.x + desktopPrompt.width)
  expect(Math.abs(desktopBox.y + desktopBox.height / 2 - desktopPrompt.y - desktopPrompt.height / 2)).toBeLessThan(1)

  await page.setViewportSize({ width: 320, height: 740 })
  const mobilePrompt = (await prompt.boundingBox())!
  const mobileFirstBox = (await boxes.first().boundingBox())!
  const mobileLastBox = (await boxes.last().boundingBox())!
  expect(mobileFirstBox.x).toBe(mobilePrompt.x)
  expect(mobileFirstBox.y).toBeGreaterThanOrEqual(mobilePrompt.y + mobilePrompt.height)
  expect(mobileFirstBox.y).toBe(mobileLastBox.y)
  expect(mobileLastBox.x + mobileLastBox.width).toBeLessThanOrEqual(320)

  await guess(page, longClue)
  await expect(page.locator('.clue-solved .tile')).toHaveText([...longClue.answer.toUpperCase()])
})
