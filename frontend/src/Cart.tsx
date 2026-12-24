import type { useCart } from './useCart'
import './Cart.css'

const money = new Intl.NumberFormat('ru-RU', {
  style: 'currency',
  currency: 'RUB',
})

type CartController = ReturnType<typeof useCart>

export default function Cart({
  cart,
}: {
  cart: CartController
}) {
  return (
    <section className="cart-panel">
      <div className="cart-heading">
        <h2>Корзина</h2>
        <span>{cart.count} порц.</span>
      </div>

      {cart.receipt && (
        <div className="order-receipt" role="status">
          <h3>Заказ №{cart.receipt.id}</h3>
          <p>Ваш заказ принят системой.</p>
          <p>
            Стоимость:{' '}
            <strong>
              {money.format(
                cart.receipt.total_minor / 100,
              )}
            </strong>
          </p>
          <p>Статус: новый</p>
          <p>Оплата: не оплачен</p>
        </div>
      )}

      {cart.items.length === 0 ? (
        <p className="muted">
          Добавьте блюда из меню
        </p>
      ) : (
        <>
          {cart.items.map(item => (
            <div
              className="cart-item"
              key={item.product_id}
            >
              <div>
                <strong>{item.name}</strong>
                <small>
                  {money.format(
                    item.expected_price_minor / 100,
                  )}
                  {' / порция'}
                </small>
              </div>

              <div className="cart-controls">
                <button
                  disabled={cart.locked}
                  onClick={() =>
                    cart.change(item.product_id, -1)
                  }
                  aria-label={`Уменьшить ${item.name}`}
                >
                  −
                </button>

                <span>{item.quantity}</span>

                <button
                  disabled={cart.locked}
                  onClick={() =>
                    cart.change(item.product_id, 1)
                  }
                  aria-label={`Добавить ${item.name}`}
                >
                  +
                </button>

                <button
                  disabled={cart.locked}
                  onClick={() =>
                    cart.remove(item.product_id)
                  }
                >
                  Удалить
                </button>
              </div>

              <strong>
                {money.format(
                  item.expected_price_minor *
                  item.quantity / 100,
                )}
              </strong>
            </div>
          ))}

          <div className="cart-total">
            <span>Итого</span>
            <strong>
              {money.format(cart.total / 100)}
            </strong>
          </div>

          {cart.pending && (
            <p className="cart-warning">
              Ожидается подтверждение заказа.
              Состав корзины временно заблокирован
              для защиты от дублирования.
            </p>
          )}

          <div className="cart-actions">
            <button
              disabled={cart.locked}
              onClick={cart.clear}
            >
              Очистить
            </button>

            <button
              disabled={cart.locked}
              onClick={cart.refreshPrices}
            >
              Обновить цены
            </button>

            <button
              className="primary"
              disabled={cart.busy}
              onClick={cart.checkout}
            >
              {cart.busy
                ? 'Обработка...'
                : cart.pending
                  ? 'Повторить отправку'
                  : 'Оформить заказ'}
            </button>
          </div>
        </>
      )}

      {cart.message && (
        <p className="cart-message" role="status">
          {cart.message}
        </p>
      )}
    </section>
  )
}
