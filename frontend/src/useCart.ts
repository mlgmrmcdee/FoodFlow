import { useState, useRef } from 'react'

type Product = {
  id: number
  name: string
  price_minor: number
}

type CartItem = {
  product_id: number
  name: string
  quantity: number
  expected_price_minor: number
}

type OrderResult = {
  id: number
  status: string
  payment_status: string
  total_minor: number
  version: number
}

type PendingOrder = {
  key: string
  guest: string
  items: CartItem[]
}

type CartState = {
  items: CartItem[]
  pending: PendingOrder | null
}

const storageKey = 'foodflow-cart-v1'


function readCart(): CartState {
  try {
    const raw = localStorage.getItem(storageKey)

    if (raw) {
      const data = JSON.parse(raw) as CartState

      if (Array.isArray(data.items)) {
        return {
          items: data.items,
          pending: data.pending || null,
        }
      }
    }
  } catch {
    // Storage may be unavailable.
  }

  return { items: [], pending: null }
}

function saveCart(state: CartState) {
  localStorage.setItem(
    storageKey,
    JSON.stringify(state),
  )
}

function newGuestToken() {
  const bytes = crypto.getRandomValues(
    new Uint8Array(32),
  )

  return btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '')
}

export function useCart() {
  const [state, setState] = useState<CartState>(readCart)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [receipt, setReceipt] =
    useState<OrderResult | null>(null)

  const requestLock = useRef(false)

  const total = state.items.reduce(
    (sum, item) =>
      sum + item.expected_price_minor * item.quantity,
    0,
  )

  const count = state.items.reduce(
    (sum, item) => sum + item.quantity,
    0,
  )

  const locked = busy || state.pending !== null

  function update(next: CartState): boolean {
    try {
      saveCart(next)
      setState(next)
      return true
    } catch {
      setMessage(
        'Не удалось сохранить корзину в браузере',
      )
      return false
    }
  }

  function add(product: Product) {
    if (locked || requestLock.current) return

    setMessage('')
    setReceipt(null)

    const existing = state.items.find(
      item => item.product_id === product.id,
    )

    if (count >= 200) {
      setMessage('Максимум 200 порций в заказе')
      return
    }

    if (existing) {
      if (existing.quantity >= 100) {
        setMessage('Максимум 100 порций одного блюда')
        return
      }

      if (
        existing.expected_price_minor !==
        product.price_minor
      ) {
        setMessage(
          'Цена блюда изменилась. Обновите корзину',
        )
        return
      }

      update({
        pending: null,
        items: state.items.map(item =>
          item.product_id === product.id
            ? { ...item, quantity: item.quantity + 1 }
            : item,
        ),
      })
    } else {
      if (state.items.length >= 50) {
        setMessage('Максимум 50 разных блюд')
        return
      }

      update({
        pending: null,
        items: [
          ...state.items,
          {
            product_id: product.id,
            name: product.name,
            quantity: 1,
            expected_price_minor: product.price_minor,
          },
        ],
      })
    }
  }

  function change(id: number, delta: number) {
    if (locked || requestLock.current) return

    setMessage('')

    const item = state.items.find(
      entry => entry.product_id === id,
    )

    if (!item) return

    const quantity = item.quantity + delta

    if (
      quantity > 100 ||
      (delta > 0 && count >= 200)
    ) {
      setMessage('Достигнут лимит количества порций')
      return
    }

    update({
      pending: null,
      items: state.items
        .map(entry =>
          entry.product_id === id
            ? { ...entry, quantity }
            : entry,
        )
        .filter(entry => entry.quantity > 0),
    })
  }

  function remove(id: number) {
    if (locked || requestLock.current) return

    update({
      pending: null,
      items: state.items.filter(
        item => item.product_id !== id,
      ),
    })
  }

  function clear() {
    if (locked || requestLock.current) return

    update({ items: [], pending: null })
    setMessage('')
  }

  async function refreshPrices() {
    if (locked || requestLock.current) return

    requestLock.current = true
    setBusy(true)
    setMessage('')

    try {
      const response = await fetch('/api/menu', {
        signal: AbortSignal.timeout(10000),
        cache: 'no-store',
      })

      if (!response.ok) {
        throw new Error('Menu unavailable')
      }

      const menu = await response.json() as {
        products: Product[]
      }

      const items = state.items.flatMap(item => {
        const product = menu.products.find(
          p => p.id === item.product_id,
        )

        if (!product) return []

        return [{
          ...item,
          name: product.name,
          expected_price_minor: product.price_minor,
        }]
      })

      if (update({ items, pending: null })) {
        setMessage(
          'Цены обновлены. Недоступные блюда удалены. ' +
          'Проверьте состав и стоимость заказа.',
        )
      }
    } catch {
      setMessage('Не удалось обновить корзину')
    } finally {
      requestLock.current = false
      setBusy(false)
    }
  }

  async function checkout() {
    if (
      requestLock.current ||
      busy ||
      state.items.length === 0
    ) return

    requestLock.current = true
    setBusy(true)
    setMessage('')
    setReceipt(null)

    try {
      let pending = state.pending

      if (!pending) {
        pending = {
          key: crypto.randomUUID(),
          guest: newGuestToken(),
          items: state.items.map(item => ({ ...item })),
        }

        if (!update({
          items: state.items,
          pending,
        })) {
          return
        }
      }

      const response = await fetch('/api/orders', {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          'Idempotency-Key': pending.key,
          'X-Guest-Token': pending.guest,
        },
        body: JSON.stringify({
          items: pending.items.map(item => ({
            product_id: item.product_id,
            quantity: item.quantity,
            expected_price_minor:
              item.expected_price_minor,
          })),
        }),
        signal: AbortSignal.timeout(12000),
      })

      if (response.status === 409) {
        const data = await response.json() as {
          error?: string
        }

        if (
          data.error === 'price changed' ||
          data.error === 'product unavailable'
        ) {
          if (update({
            items: pending.items,
            pending: null,
          })) {
            setMessage(
              'Меню изменилось. Нажмите ' +
              '«Обновить цены» и проверьте корзину.',
            )
          }
        } else {
          setMessage(
            'Конфликт заказа. Не создавайте новый ' +
            'заказ до выяснения его состояния.',
          )
        }

        return
      }

      if (!response.ok) {
        setMessage(
          'Не удалось подтвердить заказ. ' +
          'Повторите отправку с тем же номером запроса.',
        )
        return
      }

      const result =
        await response.json() as OrderResult

      if (
        !Number.isSafeInteger(result.id) ||
        result.id <= 0 ||
        !Number.isSafeInteger(result.total_minor) ||
        result.total_minor < 0
      ) {
        throw new Error('Invalid order response')
      }

      setReceipt(result)

      if (update({
        items: [],
        pending: null,
      })) {
        setMessage('Заказ успешно оформлен')
      }
    } catch {
      setMessage(
        'Ответ сервера не получен. ' +
        'Заказ мог быть создан. ' +
        'Нажмите «Повторить отправку».',
      )
    } finally {
      requestLock.current = false
      setBusy(false)
    }
  }

  return {
    items: state.items,
    pending: state.pending,
    total,
    count,
    locked,
    busy,
    message,
    receipt,
    add,
    change,
    remove,
    clear,
    checkout,
    refreshPrices,
  }
}
