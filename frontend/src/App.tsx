import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import './App.css'
import Cart from './Cart'
import StaffOrders from './StaffOrders'
import { useCart } from './useCart'

type User = {
  id: number
  login: string
  role: string
}

type Category = {
  id: number
  name: string
  active: boolean
  sort_order: number
}

type Product = {
  id: number
  category_id: number
  name: string
  description: string
  price_minor: number
  active: boolean
}

type Menu = {
  categories: Category[]
  products: Product[]
}

type CategoryForm = Omit<Category, 'id'>
type ProductForm = Omit<Product, 'id' | 'price_minor'> & {
  price: string
}

const emptyMenu: Menu = {
  categories: [],
  products: [],
}

const emptyCategory: CategoryForm = {
  name: '',
  active: true,
  sort_order: 0,
}

const emptyProduct: ProductForm = {
  category_id: 0,
  name: '',
  description: '',
  price: '',
  active: true,
}

const roleNames: Record<string, string> = {
  admin: 'Администратор',
  cashier: 'Кассир',
  cook: 'Повар',
  waiter: 'Официант',
}

const money = new Intl.NumberFormat('ru-RU', {
  style: 'currency',
  currency: 'RUB',
})

class ApiError extends Error {
  status: number

  constructor(status: number) {
    const messages: Record<number, string> = {
      400: 'Проверьте введённые данные',
      401: 'Необходима авторизация',
      403: 'Недостаточно прав',
      404: 'Запись не найдена',
      409: 'Запись с таким названием уже существует',
      429: 'Слишком много запросов. Повторите позже',
      503: 'Сервис временно недоступен',
    }

    super(messages[status] || 'Ошибка сервера')
    this.status = status
  }
}

async function api<T>(
  path: string,
  method = 'GET',
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: body === undefined
      ? undefined
      : { 'Content-Type': 'application/json' },
    body: body === undefined
      ? undefined
      : JSON.stringify(body),
    signal: signal || AbortSignal.timeout(10000),
  })

  if (!response.ok) {
    throw new ApiError(response.status)
  }

  return response.json() as Promise<T>
}

function errorMessage(error: unknown) {
  if (error instanceof ApiError) {
    return error.message
  }

  return 'Не удалось связаться с сервером'
}

function parsePrice(value: string): number | null {
  const normalized = value.trim().replace(',', '.')

  if (!/^\d{1,7}(\.\d{1,2})?$/.test(normalized)) {
    return null
  }

  const [whole, fraction = ''] = normalized.split('.')
  const minor = Number(whole) * 100 +
    Number(fraction.padEnd(2, '0'))

  return minor <= 100000000 ? minor : null
}

export default function App() {
  const cart = useCart()
  const [user, setUser] = useState<User | null>(null)
  const [view, setView] = useState<'menu' | 'admin' | 'staff'>('menu')
  const [showLogin, setShowLogin] = useState(false)
  const [login, setLogin] = useState('')
  const [password, setPassword] = useState('')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const [loading, setLoading] = useState(true)
  const [menu, setMenu] = useState<Menu>(emptyMenu)
  const [category, setCategory] =
    useState<CategoryForm>(emptyCategory)
  const [product, setProduct] =
    useState<ProductForm>(emptyProduct)
  const [categoryID, setCategoryID] =
    useState<number | null>(null)
  const [productID, setProductID] =
    useState<number | null>(null)

  const admin = user?.role === 'admin'
  const adminView = admin && view === 'admin'
  const staff = !!user && ['admin', 'cashier', 'cook', 'waiter'].includes(user.role)
  const staffView = staff && view === 'staff'

  useEffect(() => {
    const controller = new AbortController()

    api<User>(
      '/api/auth/me',
      'GET',
      undefined,
      controller.signal,
    )
      .then(result => {
        if (controller.signal.aborted) return

        setUser(result)

        if (['admin', 'cashier', 'cook', 'waiter'].includes(result.role)) {
          setView('staff')
        }
      })
      .catch(error => {
        if (controller.signal.aborted) return
        if (error instanceof ApiError &&
            error.status === 401) return

        setMessage(errorMessage(error))
      })

    return () => controller.abort()
  }, [])

  const loadMenu = useCallback(async (
    signal?: AbortSignal,
  ) => {
    const path = adminView
      ? '/api/admin/menu'
      : '/api/menu'

    const data = await api<Menu>(
      path, 'GET', undefined, signal,
    )

    if (!signal?.aborted) {
      setMenu(data)
    }
  }, [adminView])

  useEffect(() => {
    const controller = new AbortController()
    const timeout = window.setTimeout(
      () => controller.abort('timeout'),
      10000,
    )

    const path = adminView
      ? '/api/admin/menu'
      : '/api/menu'

    api<Menu>(path, 'GET', undefined, controller.signal)
      .then(data => {
        if (!controller.signal.aborted) {
          setMenu(data)
        }
      })
      .catch(error => {
        if (controller.signal.reason !== 'cleanup') {
          setMessage(errorMessage(error))
        }
      })
      .finally(() => {
        if (controller.signal.reason !== 'cleanup') {
          setLoading(false)
        }
        window.clearTimeout(timeout)
      })

    return () => {
      controller.abort('cleanup')
      window.clearTimeout(timeout)
    }
  }, [adminView])

  function navigate(next: 'menu' | 'admin' | 'staff') {
    if (view === next) return
    const nextAdmin = admin && next === 'admin'

    if (nextAdmin !== adminView) {
      setLoading(true)
      setMenu(emptyMenu)
    }

    setMessage('')
    setView(next)
  }

  async function submitLogin(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setMessage('')

    try {
      const result = await api<User>(
        '/api/auth/login',
        'POST',
        { login, password },
      )

      setUser(result)
      setPassword('')
      setShowLogin(false)

      if (['admin', 'cashier', 'cook', 'waiter'].includes(result.role)) {
        navigate('staff')
      }
    } catch (error) {
      setMessage(
        error instanceof ApiError && error.status === 401
          ? 'Неверный логин или пароль'
          : errorMessage(error),
      )
    } finally {
      setBusy(false)
    }
  }

  async function logout() {
    setBusy(true)
    setMessage('')

    try {
      await api('/api/auth/logout', 'POST')
      setUser(null)
      setPassword('')
      setCategoryID(null)
      setProductID(null)
      setCategory(emptyCategory)
      setProduct(emptyProduct)
      navigate('menu')
    } catch (error) {
      setMessage(errorMessage(error))
    } finally {
      setBusy(false)
    }
  }

  async function saveCategory(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setMessage('')

    try {
      const path = categoryID === null
        ? '/api/admin/categories'
        : `/api/admin/categories/${categoryID}`

      await api(
        path,
        categoryID === null ? 'POST' : 'PUT',
        category,
      )

      setCategory(emptyCategory)
      setCategoryID(null)
      setMessage('Категория сохранена')

      try {
        await loadMenu()
      } catch {
        setMessage('Категория сохранена. Обновите меню')
      }
    } catch (error) {
      setMessage(errorMessage(error))
    } finally {
      setBusy(false)
    }
  }

  async function saveProduct(e: FormEvent) {
    e.preventDefault()

    const price = parsePrice(product.price)

    if (price === null) {
      setMessage('Укажите корректную цену')
      return
    }

    setBusy(true)
    setMessage('')

    try {
      const path = productID === null
        ? '/api/admin/products'
        : `/api/admin/products/${productID}`

      await api(
        path,
        productID === null ? 'POST' : 'PUT',
        {
          category_id: product.category_id,
          name: product.name,
          description: product.description,
          price_minor: price,
          active: product.active,
        },
      )

      setProduct(emptyProduct)
      setProductID(null)
      setMessage('Блюдо сохранено')

      try {
        await loadMenu()
      } catch {
        setMessage('Блюдо сохранено. Обновите меню')
      }
    } catch (error) {
      setMessage(errorMessage(error))
    } finally {
      setBusy(false)
    }
  }

  function editCategory(c: Category) {
    setCategoryID(c.id)
    setCategory({
      name: c.name,
      active: c.active,
      sort_order: c.sort_order,
    })
  }

  function editProduct(p: Product) {
    setProductID(p.id)
    setProduct({
      category_id: p.category_id,
      name: p.name,
      description: p.description,
      price: (p.price_minor / 100).toFixed(2),
      active: p.active,
    })
  }

  async function refresh() {
    setBusy(true)
    setMessage('')

    try {
      await loadMenu()
    } catch (error) {
      setMessage(errorMessage(error))
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <header className="topbar">
        <div className="brand">FoodFlow</div>

        <nav>
          <button
            disabled={busy}
            className={view === 'menu' ? 'selected' : ''}
            onClick={() => navigate('menu')}
          >
            Меню
          </button>

          {staff && (
            <button
              disabled={busy}
              className={staffView ? 'selected' : ''}
              onClick={() => navigate('staff')}
            >
              Заказы
            </button>
          )}

          {admin && (
            <button
              disabled={busy}
              className={adminView ? 'selected' : ''}
              onClick={() => navigate('admin')}
            >
              Управление
            </button>
          )}
        </nav>

        <div className="account">
          {user ? (
            <>
              <span>
                {user.login} · {roleNames[user.role] || user.role}
              </span>
              <button disabled={busy} onClick={logout}>
                Выйти
              </button>
            </>
          ) : (
            <button onClick={() => setShowLogin(!showLogin)}>
              Вход для сотрудников
            </button>
          )}
        </div>
      </header>

      <main className="page">
        {showLogin && !user && (
          <section className="panel login-panel">
            <h2>Вход в систему</h2>

            <form onSubmit={submitLogin}>
              <label>
                Логин
                <input
                  autoComplete="username"
                  value={login}
                  onChange={e => setLogin(e.target.value)}
                  required
                  maxLength={100}
                />
              </label>

              <label>
                Пароль
                <input
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={e => setPassword(e.target.value)}
                  required
                  maxLength={256}
                />
              </label>

              <button className="primary" disabled={busy}>
                Войти
              </button>
            </form>
          </section>
        )}

        {message && (
          <div className="message" role="status">
            {message}
          </div>
        )}

        {staffView && user ? (
          <StaffOrders key={user.id} role={user.role} />
        ) : (
          <>
        <div className="page-heading">
          <div>
            <h1>{adminView ? 'Управление меню' : 'Меню заведения'}</h1>
            <p className="muted">
              {adminView
                ? 'Категории, блюда, цены и доступность'
                : 'Выберите блюда из нашего меню'}
            </p>
          </div>

          <button disabled={busy || loading} onClick={refresh}>
            Обновить
          </button>
        </div>

        {loading ? (
          <p>Загрузка меню...</p>
        ) : adminView ? (
          <div className="admin-grid">
            <section className="panel">
              <h2>Категории</h2>

              <form onSubmit={saveCategory}>
                <h3>
                  {categoryID === null
                    ? 'Новая категория'
                    : 'Редактирование категории'}
                </h3>

                <label>
                  Название
                  <input
                    value={category.name}
                    onChange={e => setCategory({
                      ...category, name: e.target.value,
                    })}
                    required
                    maxLength={120}
                  />
                </label>

                <label>
                  Порядок отображения
                  <input
                    type="number"
                    min={0}
                    max={100000}
                    value={category.sort_order}
                    onChange={e => setCategory({
                      ...category,
                      sort_order: Number(e.target.value),
                    })}
                    required
                  />
                </label>

                <label className="check">
                  <input
                    type="checkbox"
                    checked={category.active}
                    onChange={e => setCategory({
                      ...category, active: e.target.checked,
                    })}
                  />
                  Активна
                </label>

                <div className="actions">
                  <button className="primary" disabled={busy}>
                    Сохранить
                  </button>

                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => {
                      setCategoryID(null)
                      setCategory(emptyCategory)
                    }}
                  >
                    Сбросить
                  </button>
                </div>
              </form>

              <div className="records">
                {menu.categories.map(c => (
                  <div className="record" key={c.id}>
                    <div>
                      <strong>{c.name}</strong>
                      <small>
                        {c.active ? 'Активна' : 'Скрыта'}
                      </small>
                    </div>
                    <button
                      disabled={busy}
                      onClick={() => editCategory(c)}
                    >
                      Изменить
                    </button>
                  </div>
                ))}
              </div>
            </section>

            <section className="panel">
              <h2>Блюда</h2>

              <form onSubmit={saveProduct}>
                <h3>
                  {productID === null
                    ? 'Новое блюдо'
                    : 'Редактирование блюда'}
                </h3>

                <label>
                  Категория
                  <select
                    value={product.category_id || ''}
                    onChange={e => setProduct({
                      ...product,
                      category_id: Number(e.target.value),
                    })}
                    required
                  >
                    <option value="">Выберите категорию</option>

                    {menu.categories.map(c => (
                      <option key={c.id} value={c.id}>
                        {c.name}{c.active ? '' : ' (скрыта)'}
                      </option>
                    ))}
                  </select>
                </label>

                <label>
                  Название
                  <input
                    value={product.name}
                    onChange={e => setProduct({
                      ...product, name: e.target.value,
                    })}
                    required
                    maxLength={120}
                  />
                </label>

                <label>
                  Описание
                  <textarea
                    value={product.description}
                    onChange={e => setProduct({
                      ...product,
                      description: e.target.value,
                    })}
                    maxLength={2000}
                  />
                </label>

                <label>
                  Цена, руб.
                  <input
                    inputMode="decimal"
                    placeholder="150.00"
                    value={product.price}
                    onChange={e => setProduct({
                      ...product, price: e.target.value,
                    })}
                    required
                  />
                </label>

                <label className="check">
                  <input
                    type="checkbox"
                    checked={product.active}
                    onChange={e => setProduct({
                      ...product, active: e.target.checked,
                    })}
                  />
                  Доступно для заказа
                </label>

                <div className="actions">
                  <button
                    className="primary"
                    disabled={busy || menu.categories.length === 0}
                  >
                    Сохранить
                  </button>

                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => {
                      setProductID(null)
                      setProduct(emptyProduct)
                    }}
                  >
                    Сбросить
                  </button>
                </div>
              </form>

              <div className="records">
                {menu.products.map(p => (
                  <div className="record" key={p.id}>
                    <div>
                      <strong>{p.name}</strong>
                      <small>
                        {money.format(p.price_minor / 100)}
                        {' · '}
                        {p.active ? 'Доступно' : 'Скрыто'}
                      </small>
                    </div>

                    <button
                      disabled={busy}
                      onClick={() => editProduct(p)}
                    >
                      Изменить
                    </button>
                  </div>
                ))}
              </div>
            </section>
          </div>
        ) : (
          <>
            {menu.products.length === 0 && (
              <section className="panel empty">
                Меню пока не заполнено
              </section>
            )}

            {menu.categories.map(c => {
              const items = menu.products.filter(
                p => p.category_id === c.id,
              )

              if (items.length === 0) return null

              return (
                <section className="menu-section" key={c.id}>
                  <h2>{c.name}</h2>

                  <div className="menu-grid">
                    {items.map(p => (
                      <article className="dish" key={p.id}>
                        <h3>{p.name}</h3>
                        <p>{p.description}</p>
                        <strong className="price">
                          {money.format(p.price_minor / 100)}
                        </strong>
                        <button
                          className="primary dish-add"
                          disabled={cart.locked}
                          onClick={() => cart.add(p)}
                        >
                          Добавить в корзину
                        </button>
                      </article>
                    ))}
                  </div>
                </section>
              )
            })}
          </>
        )}
      {!adminView && <Cart cart={cart} />}
          </>
        )}
      </main>
    </>
  )
}

