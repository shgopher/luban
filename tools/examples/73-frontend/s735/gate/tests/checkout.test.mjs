import test from 'node:test'
import assert from 'node:assert/strict'
import { sum } from '../src/checkout.js'

test('sum 空数组为 0', () => { assert.equal(sum([]), 0) })
test('sum 应付等于 19900 分（这条是故意挂的）', () => { assert.equal(sum([{ price: 9900, qty: 2 }]), 19900) })
