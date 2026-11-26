import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useEffect, useId, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { getSuggestions, type ProductItem } from '../api/catalog'
import { Price } from './Price'
import styles from './SearchBox.module.css'

const DEBOUNCE_MS = 200

/** Returns `value` once it has stopped changing for `ms`. */
function useDebounced<T>(value: T, ms: number): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setDebounced(value), ms)
    return () => clearTimeout(id)
  }, [value, ms])
  return debounced
}

/**
 * Global header search with autocomplete (ARIA combobox pattern).
 *
 * - Debounced 200 ms so we don't query on every keystroke.
 * - Stale requests are cancelled: React Query passes an AbortSignal to the
 *   fetch and aborts it when the query key changes (the user typed more).
 * - ↑/↓ move through suggestions, Enter opens the highlighted product or
 *   runs a full search, Esc closes the list.
 */
export function SearchBox({ initialQuery }: { initialQuery: string }) {
  const navigate = useNavigate()
  const listId = useId()
  const inputRef = useRef<HTMLInputElement>(null)

  const [text, setText] = useState(initialQuery)
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1) // highlighted suggestion, -1 = none

  const q = useDebounced(text.trim(), DEBOUNCE_MS)
  const suggestions = useQuery({
    queryKey: ['suggest', q],
    queryFn: ({ signal }) => getSuggestions(q, signal),
    enabled: open && q !== '',
    // Keep showing the previous list while the next one loads, so the
    // dropdown doesn't flicker on every keystroke.
    placeholderData: keepPreviousData,
  })
  const items = q === '' ? [] : (suggestions.data?.items ?? [])
  const showList = open && items.length > 0

  function close() {
    setOpen(false)
    setActive(-1)
  }

  function goToProduct(item: ProductItem) {
    close()
    inputRef.current?.blur()
    navigate(`/product/${item.slug}`)
  }

  function submitSearch() {
    close()
    inputRef.current?.blur()
    const trimmed = text.trim()
    navigate(trimmed ? `/store?${new URLSearchParams({ q: trimmed })}` : '/store')
  }

  function onKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' && items.length > 0) {
      e.preventDefault() // don't move the caret
      setOpen(true)
      setActive((i) => (i + 1) % items.length)
    } else if (e.key === 'ArrowUp' && items.length > 0) {
      e.preventDefault()
      setActive((i) => (i <= 0 ? items.length - 1 : i - 1))
    } else if (e.key === 'Escape') {
      close()
    }
  }

  return (
    <form
      className={styles.search}
      role="search"
      onSubmit={(e) => {
        e.preventDefault()
        if (showList && active >= 0) goToProduct(items[active])
        else submitSearch()
      }}
    >
      <svg className={styles.icon} viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="11" cy="11" r="7" fill="none" stroke="currentColor" strokeWidth="2" />
        <path d="m20 20-4-4" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
      </svg>
      <input
        ref={inputRef}
        className={styles.input}
        type="search"
        placeholder="Search for games, gift cards and more"
        aria-label="Search"
        role="combobox"
        aria-expanded={showList}
        aria-controls={listId}
        aria-autocomplete="list"
        aria-activedescendant={showList && active >= 0 ? `${listId}-${active}` : undefined}
        autoComplete="off"
        value={text}
        onChange={(e) => {
          setText(e.target.value)
          setOpen(true)
          // New text means a new list; the old index would point at a different product.
          setActive(-1)
        }}
        onFocus={() => setOpen(true)}
        // Delay so a click on a suggestion lands before the list unmounts.
        onBlur={() => setTimeout(close, 150)}
        onKeyDown={onKeyDown}
      />

      {showList && (
        <ul id={listId} className={styles.list} role="listbox" aria-label="Suggestions">
          {items.map((item, i) => (
            <li
              key={item.id}
              id={`${listId}-${i}`}
              role="option"
              aria-selected={i === active}
              className={i === active ? `${styles.option} ${styles.active}` : styles.option}
              // mousedown, not click: fires before the input's blur.
              onMouseDown={(e) => {
                e.preventDefault()
                goToProduct(item)
              }}
              onMouseEnter={() => setActive(i)}
            >
              {item.cover_url ? (
                <img className={styles.thumb} src={item.cover_url} alt="" loading="lazy" />
              ) : (
                <span className={styles.thumb} aria-hidden="true" />
              )}
              <span className={styles.text}>
                <span className={styles.title}>
                  <Highlight text={item.title} query={text.trim()} />
                </span>
                <span className={styles.meta}>
                  {item.platform.name} · {item.region.name}
                </span>
              </span>
              <span className={styles.price}>
                {item.min_price_cents !== null ? <Price cents={item.min_price_cents} /> : 'Out of stock'}
              </span>
            </li>
          ))}
          <li
            role="option"
            aria-selected={false}
            className={`${styles.option} ${styles.all}`}
            onMouseDown={(e) => {
              e.preventDefault()
              submitSearch()
            }}
          >
            See all results for “{text.trim()}”
          </li>
        </ul>
      )}
    </form>
  )
}

/**
 * Bolds the part of `text` the user typed. Matching is a plain
 * case-insensitive substring, so typo matches ("eldn") show no highlight;
 * that's honest: those letters really aren't in the title.
 */
function Highlight({ text, query }: { text: string; query: string }) {
  const i = query ? text.toLowerCase().indexOf(query.toLowerCase()) : -1
  if (i < 0) return <>{text}</>
  return (
    <>
      {text.slice(0, i)}
      <mark className={styles.mark}>{text.slice(i, i + query.length)}</mark>
      {text.slice(i + query.length)}
    </>
  )
}
