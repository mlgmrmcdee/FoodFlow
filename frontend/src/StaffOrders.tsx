import { useEffect, useRef, useState } from 'react'
import {
  statuses,
  statusNames,
  paymentNames,
  actionNames,
  allowedActions,
} from './staffRules'
import type { Status } from './staffRules'
import './StaffOrders.css'

type Order = {
  id: number
  table_id: number | null
  status: string
  payment_status: string
  total_minor: number
  version: number
  created_at: string
  updated_at: string
}

type Item = {
  product_id: number
  product_name: string
  unit_price_minor: number
  quantity: number
  line_total_minor: number
}

type History = {
  old_status: string | null
  new_status: string
  actor_id: number | null
  created_at: string
}

type Details = {
  order: Order
  items: Item[]
  history: History[]
}

type OrderPage = {
  orders: Order[]
  next_before: number | null
}

const titles: Record<string, string> = {
  admin: 'Управление заказами',
  cashier: 'Рабочее место кассира',
  cook: 'Рабочее место повара',
  waiter: 'Рабочее место официанта',
}

const descriptions: Record<string, string> = {
  admin: 'Контроль заказов и истории обслуживания',
  cashier: 'Приём и отмена заказов',
  cook: 'Приготовление и готовность блюд',
  waiter: 'Выдача готовых заказов',
}

const defaults: Record<string, string> = {
  admin: '',
  cashier: 'new',
  cook: 'accepted',
  waiter: 'ready',
}

const money = new Intl.NumberFormat('ru-RU', {
  style: 'currency',
  currency: 'RUB',
})

function formatDate(value: string) {
  return new Date(value).toLocaleString('ru-RU')
}

class StaffError extends Error {
  status: number

  constructor(status: number) {
    const messages: Record<number, string> = {
      400: 'Некорректный запрос',
      401: 'Сессия завершена. Войдите повторно',
      403: 'Недостаточно прав для операции',
      404: 'Заказ не найден',
      409: 'Заказ уже изменён или операция недоступна',
      429: 'Слишком много запросов',
      503: 'Сервис временно недоступен',
    }

    super(messages[status] || 'Ошибка сервера')
    this.status = status
  }
}

function errorText(error: unknown) {
  return error instanceof StaffError
    ? error.message
    : 'Нет связи с сервером. Обновите данные'
}

async function request<T>(
  path: string,
  signal: AbortSignal,
  method = 'GET',
  body?: unknown,
): Promise<T> {
  const response = await fetch(path, {
    method,
    credentials: 'same-origin',
    signal: AbortSignal.any([
      signal,
      AbortSignal.timeout(10000),
    ]),
    headers: body === undefined
      ? undefined
      : { 'Content-Type': 'application/json' },
    body: body === undefined
      ? undefined
      : JSON.stringify(body),
  })

  if (!response.ok) {
    throw new StaffError(response.status)
  }

  return response.json() as Promise<T>
}

function getPage(
  filter: string,
  signal: AbortSignal,
  before?: number,
) {
  const params = new URLSearchParams({ limit: '30' })

  if (filter) {
    params.set('status', filter)
  }

  if (before !== undefined) {
    params.set('before', String(before))
  }

  return request<OrderPage>(
    `/api/staff/orders?${params}`,
    signal,
  )
}

function getDetails(id: number, signal: AbortSignal) {
  return request<Details>(
    `/api/staff/orders/${id}`,
    signal,
  )
}

export default function StaffOrders({
  role,
}: {
  role: string
}) {
  const [filter, setFilter] = useState(defaults[role] ?? '')
  const [orders, setOrders] = useState<Order[]>([])
  const [cursor, setCursor] = useState<number | null>(null)
  const [detail, setDetail] = useState<Details | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [revision, setRevision] = useState(0)
  const [sessionLost, setSessionLost] = useState(false)

  const lifetime = useRef<AbortController | null>(null)
  const lock = useRef(false)

  useEffect(() => {
    const controller = new AbortController()
    lifetime.current = controller

    return () => controller.abort()
  }, [])

  useEffect(() => {
    const controller = new AbortController()

    getPage(filter, controller.signal)
      .then(page => {
        if (controller.signal.aborted) return

        setOrders(page.orders)
        setCursor(page.next_before)
      })
      .catch(error => {
        if (controller.signal.aborted) return

        setMessage(errorText(error))
        setOrders([])
        setCursor(null)

        if (
          error instanceof StaffError &&
          error.status === 401
        ) {
          setSessionLost(true)
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setLoading(false)
        }
      })

    return () => controller.abort()
  }, [filter, revision])

  function refresh() {
    setLoading(true)
    setMessage('')
    setDetail(null)
    setRevision(value => value + 1)
  }

  function changeFilter(value: string) {
    setFilter(value)
    setOrders([])
    setCursor(null)
    setDetail(null)
    setMessage('')
    setLoading(true)
  }

  function handleError(error: unknown) {
    setMessage(errorText(error))

    if (
      error instanceof StaffError &&
      error.status === 401
    ) {
      setSessionLost(true)
      setOrders([])
      setDetail(null)
      setCursor(null)
    }
  }

  async function execute(
    task: (signal: AbortSignal) => Promise<void>,
  ) {
    const signal = lifetime.current?.signal

    if (
      !signal ||
      signal.aborted ||
      lock.current ||
      sessionLost
    ) return

    lock.current = true
    setBusy(true)
    setMessage('')

    try {
      await task(signal)
    } catch (error) {
      if (!signal.aborted) {
        handleError(error)
      }
    } finally {
      lock.current = false

      if (!signal.aborted) {
        setBusy(false)
      }
    }
  }

  function openOrder(id: number) {
    setDetail(null)

    void execute(async signal => {
      const result = await getDetails(id, signal)

      if (!signal.aborted) {
        setDetail(result)
      }
    })
  }

  function loadMore() {
    if (cursor === null) return

    void execute(async signal => {
      const page = await getPage(filter, signal, cursor)

      if (signal.aborted) return

      setOrders(previous => {
        const ids = new Set(previous.map(order => order.id))

        return [
          ...previous,
          ...page.orders.filter(order => !ids.has(order.id)),
        ]
      })

      setCursor(page.next_before)
    })
  }

  function changeStatus(status: Status) {
    if (!detail) return

    const order = detail.order

    if (!allowedActions(
      role,
      order.status,
      order.payment_status,
    ).includes(status)) return

    if (
      status === 'cancelled' &&
      !window.confirm(`Отменить заказ №${order.id}?`)
    ) return

    void execute(async signal => {
      let resultMessage = 'Статус заказа изменён'

      try {
        await request(
          `/api/staff/orders/${order.id}/status`,
          signal,
          'PATCH',
          {
            status,
            version: order.version,
          },
        )
      } catch (error) {
        if (signal.aborted) return

        if (
          error instanceof StaffError &&
          error.status === 401
        ) throw error

        resultMessage = error instanceof StaffError
          ? error.message
          : 'Результат операции неизвестен. Проверяем заказ'
      }

      if (signal.aborted) return

      setDetail(null)
      setLoading(true)
      setRevision(value => value + 1)

      try {
        const current = await getDetails(order.id, signal)

        if (!signal.aborted) {
          setDetail(current)
          setMessage(resultMessage)
        }
      } catch (error) {
        if (signal.aborted) return

        if (
          error instanceof StaffError &&
          error.status === 401
        ) throw error

        setMessage(
          resultMessage +
          '. Не удалось обновить карточку заказа',
        )
      }
    })
  }

  const actions = detail
    ? allowedActions(
        role,
        detail.order.status,
        detail.order.payment_status,
      )
    : []

  const disabled = busy || loading || sessionLost

  return (
    <section className="staff-workspace">
      <div className="page-heading">
        <div>
          <h1>{titles[role] || 'Заказы'}</h1>
          <p className="muted">{descriptions[role]}</p>
        </div>

        <button disabled={disabled} onClick={refresh}>
          Обновить заказы
        </button>
      </div>

      {message && (
        <div className="message" role="status">
          {message}
        </div>
      )}

      <div className="staff-toolbar">
        <label>
          Статус заказа
          <select
            value={filter}
            disabled={disabled}
            onChange={event => changeFilter(event.target.value)}
          >
            <option value="">Все заказы</option>

            {statuses.map(status => (
              <option key={status} value={status}>
                {statusNames[status]}
              </option>
            ))}
          </select>
        </label>

        <span className="muted">
          Загружено: {orders.length}
        </span>
      </div>

      <div className="staff-layout">
        <section className="staff-list">
          {loading && <p>Загрузка заказов...</p>}

          {!loading && orders.length === 0 && (
            <div className="panel">
              Заказы не найдены
            </div>
          )}

          {orders.map(order => (
            <article
              className={
                'staff-order panel' +
                (detail?.order.id === order.id
                  ? ' staff-selected'
                  : '')
              }
              key={order.id}
            >
              <div className="staff-order-heading">
                <strong>Заказ №{order.id}</strong>

                <span className={`staff-status status-${order.status}`}>
                  {statusNames[order.status] || order.status}
                </span>
              </div>

              <div className="staff-meta">
                {formatDate(order.created_at)}
              </div>

              <div>
                {order.table_id === null
                  ? 'Стол не назначен'
                  : `Стол ID: ${order.table_id}`}
              </div>

              <div className="staff-order-heading">
                <strong>
                  {money.format(order.total_minor / 100)}
                </strong>

                <span className="staff-meta">
                  {paymentNames[order.payment_status]}
                </span>
              </div>

              <button
                disabled={disabled}
                onClick={() => openOrder(order.id)}
              >
                Открыть заказ
              </button>
            </article>
          ))}

          {cursor !== null && (
            <button disabled={disabled} onClick={loadMore}>
              Загрузить ещё
            </button>
          )}
        </section>

        <section className="panel staff-detail">
          {!detail ? (
            <p className="muted">
              Выберите заказ для просмотра
            </p>
          ) : (
            <>
              <div className="staff-order-heading">
                <h2>Заказ №{detail.order.id}</h2>

                <button
                  disabled={busy}
                  onClick={() => setDetail(null)}
                >
                  Закрыть
                </button>
              </div>

              <span className={`staff-status status-${detail.order.status}`}>
                {statusNames[detail.order.status]}
              </span>

              <p className="staff-meta">
                Версия: {detail.order.version}
                {' · '}
                {paymentNames[detail.order.payment_status]}
              </p>

              <h3>Состав заказа</h3>

              {detail.items.map((item, index) => (
                <div
                  className="staff-item"
                  key={`${item.product_id}-${index}`}
                >
                  <div>
                    <strong>{item.product_name}</strong>
                    <div className="staff-meta">
                      {money.format(item.unit_price_minor / 100)}
                      {' × '}
                      {item.quantity}
                    </div>
                  </div>

                  <strong>
                    {money.format(item.line_total_minor / 100)}
                  </strong>
                </div>
              ))}

              <div className="staff-total">
                Итого: {money.format(detail.order.total_minor / 100)}
              </div>

              <div className="staff-actions">
                {actions.map(status => (
                  <button
                    key={status}
                    disabled={disabled}
                    className={
                      status === 'cancelled'
                        ? 'staff-danger'
                        : 'primary'
                    }
                    onClick={() => changeStatus(status)}
                  >
                    {actionNames[status]}
                  </button>
                ))}
              </div>

              {actions.length === 0 && (
                <p className="muted">
                  Нет доступных действий для этого заказа
                </p>
              )}

              <h3>История статусов</h3>

              <div className="staff-history">
                {detail.history.map((entry, index) => (
                  <div className="staff-history-entry" key={index}>
                    <strong>
                      {entry.old_status
                        ? statusNames[entry.old_status]
                        : 'Создание'}
                      {' → '}
                      {statusNames[entry.new_status]}
                    </strong>

                    <div className="staff-meta">
                      {formatDate(entry.created_at)}
                    </div>

                    <div className="staff-meta">
                      {entry.actor_id === null
                        ? 'Посетитель / система'
                        : `Сотрудник ID: ${entry.actor_id}`}
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}
        </section>
      </div>
    </section>
  )
}
