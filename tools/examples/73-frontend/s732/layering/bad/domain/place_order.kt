package com.example.shop.domain

import okhttp3.OkHttpClient

// 反例：domain 直接 import 了 OkHttp，单测必须 mock 网络
class PlaceOrder(private val http: OkHttpClient) {
    fun run(): Boolean = true
}
