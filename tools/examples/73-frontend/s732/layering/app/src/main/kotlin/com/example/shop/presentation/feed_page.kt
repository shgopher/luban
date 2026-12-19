package com.example.shop.presentation

import com.example.shop.domain.LoadFeed
import com.example.shop.domain.Post

// presentation 层：只调用 domain 用例，不认识 DTO、不认识 OkHttp
class FeedPage(private val loadFeed: LoadFeed) {
    fun render(page: Int): List<Post> = loadFeed.run(page)
}
