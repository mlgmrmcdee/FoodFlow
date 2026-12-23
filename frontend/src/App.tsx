import { useEffect, useState } from 'react'
import './App.css'
export default function App() {
  const [status, setStatus] = useState('Проверка подключения...')
  useEffect(() => {
    const controller = new AbortController()
    const timeout = window.setTimeout(() => { setStatus('Превышено время ожидания'); controller.abort() }, 5000)
    fetch('/api/ready', { signal: controller.signal })
      .then(response => { if (!response.ok) throw new Error('Unavailable'); if (!controller.signal.aborted) setStatus('Сервер и база данных подключены') })
      .catch(() => { if (!controller.signal.aborted) setStatus('Сервис недоступен') })
      .finally(() => window.clearTimeout(timeout))
    return () => { window.clearTimeout(timeout); controller.abort() }
  }, [])
  return <main><h1>FoodFlow</h1><p>Система управления заказами</p><p role="status">{status}</p></main>
}
