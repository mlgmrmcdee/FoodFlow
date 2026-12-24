export const statuses = [
  'new',
  'accepted',
  'preparing',
  'ready',
  'completed',
  'cancelled',
] as const

export type Status = typeof statuses[number]

export const statusNames: Record<string, string> = {
  new: 'Новый',
  accepted: 'Принят',
  preparing: 'Готовится',
  ready: 'Готов',
  completed: 'Завершён',
  cancelled: 'Отменён',
}

export const paymentNames: Record<string, string> = {
  unpaid: 'Не оплачен',
  paid: 'Оплачен',
  refunded: 'Возврат',
}

export const actionNames: Record<string, string> = {
  accepted: 'Принять заказ',
  preparing: 'Начать приготовление',
  ready: 'Заказ готов',
  completed: 'Завершить заказ',
  cancelled: 'Отменить заказ',
}

export function allowedActions(
  role: string,
  status: string,
  payment: string,
): Status[] {
  const actions: Status[] = []

  if (role === 'admin' || role === 'cashier') {
    if (status === 'new') {
      actions.push('accepted')
    }

    if (
      (status === 'new' || status === 'accepted') &&
      payment !== 'paid'
    ) {
      actions.push('cancelled')
    }
  }

  if (role === 'admin' || role === 'cook') {
    if (status === 'accepted') {
      actions.push('preparing')
    }

    if (status === 'preparing') {
      actions.push('ready')
    }
  }

  if (
    (role === 'admin' || role === 'waiter') &&
    status === 'ready'
  ) {
    actions.push('completed')
  }

  return actions
}
