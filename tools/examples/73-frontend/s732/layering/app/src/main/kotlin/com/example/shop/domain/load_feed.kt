package com.example.shop.domain

// domain 层：只有纯逻辑，不 import 任何网络/数据库/UI 框架
class LoadFeed(private val repo: FeedRepository) {
    fun run(page: Int): List<Post> = repo.page(page)
}

interface FeedRepository {
    fun page(page: Int): List<Post>
}

data class Post(val id: String, val liked: Boolean)
