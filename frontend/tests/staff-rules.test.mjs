import test from 'node:test'
import assert from 'node:assert/strict'
import {
  allowedActions,
  statuses,
} from '../src/staffRules.ts'

const rules = [
  ['cashier', 'new', 'accepted'],
  ['cashier', 'new', 'cancelled'],
  ['cashier', 'accepted', 'cancelled'],
  ['cook', 'accepted', 'preparing'],
  ['cook', 'preparing', 'ready'],
  ['waiter', 'ready', 'completed'],
]

test('staff permission matrix', () => {
  const roles = [
    'admin',
    'cashier',
    'cook',
    'waiter',
    'guest',
    'unknown',
  ]

  const states = [...statuses, 'unknown']
  const payments = ['unpaid', 'paid', 'refunded']

  let checked = 0

  for (const role of roles) {
    for (const state of states) {
      for (const payment of payments) {
        for (const target of states) {
          const expected = rules.some(
            ([allowedRole, from, to]) =>
              (role === 'admin' || role === allowedRole) &&
              from === state &&
              to === target &&
              !(target === 'cancelled' && payment === 'paid'),
          )

          assert.equal(
            allowedActions(role, state, payment).includes(target),
            expected,
            `${role}: ${state} -> ${target} (${payment})`,
          )

          checked++
        }
      }
    }
  }

  console.log(`PASS ${checked} permission combinations`)
})

test('terminal states have no actions', () => {
  for (const role of ['admin', 'cashier', 'cook', 'waiter']) {
    assert.deepEqual(
      allowedActions(role, 'completed', 'unpaid'),
      [],
    )

    assert.deepEqual(
      allowedActions(role, 'cancelled', 'unpaid'),
      [],
    )
  }
})

test('paid orders cannot be cancelled', () => {
  for (const role of ['admin', 'cashier']) {
    for (const status of ['new', 'accepted']) {
      assert.equal(
        allowedActions(role, status, 'paid').includes('cancelled'),
        false,
      )
    }
  }
})
