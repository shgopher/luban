import test from 'node:test'
import assert from 'node:assert/strict'
import { formatPrice, discount } from '../src/app.js'

test('formatPrice 分转元保留两位', () => { assert.equal(formatPrice(19900), '¥199.00') })
test('discount 拒绝非法折扣', () => { assert.throws(() => discount(100, 1.5), /bad rate/) })
